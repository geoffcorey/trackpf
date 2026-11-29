// Package engine runs the live quote monitor for every tracked symbol and
// pushes quotes and portfolio valuations to the UI.
//
// Data flow: ticker monitor callbacks → store (dedupe) → periodic flush that
// emits changed quotes and recomputed valuations. The engine reacts to data
// changes (services.Change) by re-syncing symbols, reloading lots, or
// rebuilding the monitor when the base currency or refresh interval changes.
package engine

import (
	"context"
	"log"
	"sort"
	"strconv"
	"sync"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
	"trackpf/internal/services"
	c "trackpf/internal/ticker/common"
	"trackpf/internal/ticker/monitor"
)

// Monitor is the subset of ticker's monitor.Monitor the engine uses.
type Monitor interface {
	SetOnUpdate(monitor.ConfigUpdateFns) error
	Start()
	SetAssetGroup(c.AssetGroup, int) error
	GetAssetGroupQuote(ignoreCache ...bool) c.AssetGroupQuote
	Stop()
}

// MonitorFactory builds a monitor; tests substitute a fake.
type MonitorFactory func(market.MonitorConfig) (Monitor, error)

// Config configures an Engine.
type Config struct {
	DB            *db.DB
	Cache         c.Cache
	Logger        *log.Logger
	Emit          func(name string, data any) // must not block
	NewMonitor    MonitorFactory              // nil → market.NewMonitor
	FlushInterval time.Duration               // default 250ms
	RetryInterval time.Duration               // symbol sync retry after errors; default 30s
}

// Engine owns the quote monitor and derived valuations.
type Engine struct {
	cfg     Config
	changes chan services.Change
	syncMu  sync.Mutex // serializes SetAssetGroup calls
	cancel  context.CancelFunc
	done    chan struct{}

	mu        sync.Mutex
	settings  services.Settings
	mon       Monitor
	gen       int // monitor generation; callbacks from older monitors are ignored
	version   int // asset group version vector
	tracked   map[string]bool
	quotes    map[string]c.AssetQuote
	updatedAt map[string]int64
	changed   map[string]bool
	dirty     bool // valuations need recomputing
	lots      []gen.Lot
	portfolio []int64 // portfolio IDs in display order
	names     map[string]string
	classes   map[string]string
	status    Status
	sentStat  Status
	retryAt   time.Time
}

// New creates an engine. Call Start to begin.
func New(cfg Config) *Engine {
	if cfg.NewMonitor == nil {
		cfg.NewMonitor = func(mc market.MonitorConfig) (Monitor, error) { return market.NewMonitor(mc) }
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 250 * time.Millisecond
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = 30 * time.Second
	}
	if cfg.Emit == nil {
		cfg.Emit = func(string, any) {}
	}
	if cfg.Logger == nil {
		cfg.Logger = log.New(log.Writer(), "engine: ", log.LstdFlags)
	}
	return &Engine{
		cfg:       cfg,
		changes:   make(chan services.Change, 32),
		tracked:   map[string]bool{},
		quotes:    map[string]c.AssetQuote{},
		updatedAt: map[string]int64{},
		changed:   map[string]bool{},
		names:     map[string]string{},
	}
}

// Start loads data, starts the monitor, and runs the event loop until Stop.
func (e *Engine) Start(ctx context.Context) error {
	settings, err := services.NewSettingsService(e.cfg.DB, nil).Get(ctx)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.settings = settings
	e.mu.Unlock()
	if err := e.reloadLots(ctx); err != nil {
		return err
	}
	if err := e.startMonitor(); err != nil {
		return err
	}
	e.syncSymbols(ctx)

	ctx, e.cancel = context.WithCancel(ctx)
	e.done = make(chan struct{})
	go e.loop(ctx)
	return nil
}

// Stop halts the event loop and the monitor.
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
		<-e.done
	}
	e.mu.Lock()
	mon := e.mon
	e.mon = nil
	e.status.Running = false
	e.mu.Unlock()
	if mon != nil {
		mon.Stop()
	}
}

// Notify tells the engine data changed (wired to services.Notifier). Never blocks.
func (e *Engine) Notify(ch services.Change) {
	select {
	case e.changes <- ch:
	default:
		e.cfg.Logger.Printf("change queue full, dropping %q", ch)
	}
}

// Snapshot returns current quotes, valuations, and status for initial render.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	quotes := make([]Quote, 0, len(e.quotes))
	for sym := range e.quotes {
		quotes = append(quotes, e.quoteDTO(sym))
	}
	sort.Slice(quotes, func(i, j int) bool { return quotes[i].Symbol < quotes[j].Symbol })
	return Snapshot{Quotes: quotes, Valuations: e.valuations(), Status: e.statusLocked()}
}

// Refresh fetches fresh quotes immediately, bypassing the poll interval.
func (e *Engine) Refresh() {
	e.mu.Lock()
	mon, gen := e.mon, e.gen
	e.mu.Unlock()
	if mon == nil {
		return
	}
	go func() {
		gq := mon.GetAssetGroupQuote(true)
		e.storeAll(gen, gq.AssetQuotes)
	}()
}

func (e *Engine) loop(ctx context.Context) {
	defer close(e.done)
	tick := time.NewTicker(e.cfg.FlushInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ch := <-e.changes:
			e.handleChange(ctx, ch)
		case <-tick.C:
			e.mu.Lock()
			retry := !e.retryAt.IsZero() && time.Now().After(e.retryAt)
			e.mu.Unlock()
			if retry {
				e.syncSymbols(ctx)
			}
			e.flush()
		}
	}
}

func (e *Engine) handleChange(ctx context.Context, ch services.Change) {
	switch ch {
	case services.ChangeWatchlists:
		e.syncSymbols(ctx)
	case services.ChangePortfolios:
		if err := e.reloadLots(ctx); err != nil {
			e.recordError(err)
		}
		e.syncSymbols(ctx)
	case services.ChangeSettings:
		settings, err := services.NewSettingsService(e.cfg.DB, nil).Get(ctx)
		if err != nil {
			e.recordError(err)
			return
		}
		e.mu.Lock()
		old := e.settings
		e.settings = settings
		e.dirty = true
		e.mu.Unlock()
		if old.BaseCurrency != settings.BaseCurrency || old.RefreshIntervalSeconds != settings.RefreshIntervalSeconds {
			// The monitor's FX target and poll interval are fixed at construction.
			if err := e.startMonitor(); err != nil {
				e.recordError(err)
				return
			}
			e.syncSymbols(ctx)
		}
	}
}

// startMonitor (re)creates the monitor for the current settings.
func (e *Engine) startMonitor() error {
	e.mu.Lock()
	settings := e.settings
	old := e.mon
	e.gen++
	gen := e.gen
	e.mon = nil
	// Quotes carry FX rates for the old target currency; drop them.
	if old != nil {
		e.quotes = map[string]c.AssetQuote{}
		e.updatedAt = map[string]int64{}
		e.changed = map[string]bool{}
		e.dirty = true
	}
	e.mu.Unlock()
	if old != nil {
		old.Stop()
	}

	mon, err := e.cfg.NewMonitor(market.MonitorConfig{
		RefreshIntervalSeconds: settings.RefreshIntervalSeconds,
		BaseCurrency:           settings.BaseCurrency,
		Cache:                  e.cfg.Cache,
		Logger:                 log.New(&errorRecorder{e: e}, "", 0),
	})
	if err != nil {
		return err
	}
	err = mon.SetOnUpdate(monitor.ConfigUpdateFns{
		OnUpdateAssetQuote: func(_ string, q c.AssetQuote, _ int) {
			e.storeAll(gen, []c.AssetQuote{q})
		},
		OnUpdateAssetGroupQuote: func(gq c.AssetGroupQuote, _ int) {
			e.storeAll(gen, gq.AssetQuotes)
		},
	})
	if err != nil {
		return err
	}
	mon.Start()

	e.mu.Lock()
	e.mon = mon
	e.status.Running = true
	e.mu.Unlock()
	return nil
}

// syncSymbols points the monitor at every symbol in watchlists and lots.
func (e *Engine) syncSymbols(ctx context.Context) {
	symbols, err := e.cfg.DB.ListTrackedSymbols(ctx)
	if err != nil {
		e.recordError(err)
		return
	}
	tracked := make(map[string]bool, len(symbols))
	for _, s := range symbols {
		tracked[s] = true
	}

	e.mu.Lock()
	e.tracked = tracked
	for sym := range e.quotes {
		if !tracked[sym] {
			delete(e.quotes, sym)
			delete(e.updatedAt, sym)
			delete(e.changed, sym)
		}
	}
	e.version++
	version, mon := e.version, e.mon
	e.retryAt = time.Time{}
	e.dirty = true
	e.mu.Unlock()

	if mon == nil {
		return
	}
	group := market.BuildAssetGroup("trackpf", symbols, nil)
	// SetAssetGroup does a synchronous fetch (up to a few seconds); don't
	// block the event loop. Serialize, and skip if superseded meanwhile.
	go func() {
		e.syncMu.Lock()
		defer e.syncMu.Unlock()
		e.mu.Lock()
		stale := version != e.version || mon != e.mon
		e.mu.Unlock()
		if stale {
			return
		}
		if err := mon.SetAssetGroup(group, version); err != nil {
			e.recordError(err)
			e.mu.Lock()
			if version == e.version {
				e.retryAt = time.Now().Add(e.cfg.RetryInterval)
			}
			e.mu.Unlock()
		}
	}()
}

func (e *Engine) reloadLots(ctx context.Context) error {
	lots, err := e.cfg.DB.ListAllLots(ctx)
	if err != nil {
		return err
	}
	portfolios, err := e.cfg.DB.ListPortfolios(ctx)
	if err != nil {
		return err
	}
	symbols, err := e.cfg.DB.ListSymbols(ctx)
	if err != nil {
		return err
	}
	ids := make([]int64, len(portfolios))
	for i, p := range portfolios {
		ids[i] = p.ID
	}
	names := make(map[string]string, len(symbols))
	classes := make(map[string]string, len(symbols))
	for _, s := range symbols {
		names[s.Symbol] = s.Name
		classes[s.Symbol] = s.AssetClass
	}
	e.mu.Lock()
	e.lots, e.portfolio, e.names, e.classes = lots, ids, names, classes
	e.dirty = true
	e.mu.Unlock()
	return nil
}

// storeAll records quotes from monitor generation gen, marking real changes.
func (e *Engine) storeAll(gen int, quotes []c.AssetQuote) {
	now := time.Now().UnixMilli()
	e.mu.Lock()
	defer e.mu.Unlock()
	if gen != e.gen {
		return
	}
	for _, q := range quotes {
		sym := market.NormalizeSymbol(q.Symbol)
		if !e.tracked[sym] {
			continue
		}
		if prev, ok := e.quotes[sym]; ok && prev == q {
			continue
		}
		e.quotes[sym] = q
		e.updatedAt[sym] = now
		e.changed[sym] = true
		e.dirty = true
		e.status.LastUpdateAt = now
	}
}

// flush emits changed quotes, recomputed valuations, and status changes.
func (e *Engine) flush() {
	e.mu.Lock()
	var quotes []Quote
	if len(e.changed) > 0 {
		quotes = make([]Quote, 0, len(e.changed))
		for sym := range e.changed {
			if _, ok := e.quotes[sym]; ok {
				quotes = append(quotes, e.quoteDTO(sym))
			}
		}
		e.changed = map[string]bool{}
	}
	var vals *Valuations
	if e.dirty {
		v := e.valuations()
		vals = &v
		e.dirty = false
	}
	status := e.statusLocked()
	statusChanged := status != e.sentStat
	e.sentStat = status
	e.mu.Unlock()

	if len(quotes) > 0 {
		e.cfg.Emit(EventQuotes, quotes)
	}
	if vals != nil {
		e.cfg.Emit(EventValuations, *vals)
	}
	if statusChanged {
		e.cfg.Emit(EventStatus, status)
	}
}

func (e *Engine) statusLocked() Status {
	s := e.status
	s.Symbols = len(e.tracked)
	return s
}

func (e *Engine) recordError(err error) {
	e.cfg.Logger.Printf("%v", err)
	e.mu.Lock()
	e.status.LastError = err.Error()
	e.status.LastErrorAt = time.Now().UnixMilli()
	e.mu.Unlock()
}

// errorRecorder receives the monitor's log output (it logs only errors).
type errorRecorder struct{ e *Engine }

func (w *errorRecorder) Write(p []byte) (int, error) {
	msg := string(p)
	for len(msg) > 0 && (msg[len(msg)-1] == '\n' || msg[len(msg)-1] == '\r') {
		msg = msg[:len(msg)-1]
	}
	w.e.cfg.Logger.Printf("monitor: %s", msg)
	w.e.mu.Lock()
	w.e.status.LastError = msg
	w.e.status.LastErrorAt = time.Now().UnixMilli()
	w.e.mu.Unlock()
	return len(p), nil
}

// ---- conversions (callers hold e.mu) ----

func (e *Engine) quoteDTO(sym string) Quote {
	q := e.quotes[sym]
	name := e.names[sym]
	if name == "" {
		name = q.Name
	}
	return Quote{
		Symbol:        sym,
		Name:          name,
		Currency:      q.Currency.FromCurrencyCode,
		Price:         q.QuotePrice.Price,
		Change:        q.QuotePrice.Change,
		ChangePercent: q.QuotePrice.ChangePercent,
		PrevClose:     q.QuotePrice.PricePrevClose,
		Open:          q.QuotePrice.PriceOpen,
		DayHigh:       q.QuotePrice.PriceDayHigh,
		DayLow:        q.QuotePrice.PriceDayLow,
		High52:        q.QuoteExtended.FiftyTwoWeekHigh,
		Low52:         q.QuoteExtended.FiftyTwoWeekLow,
		Volume:        q.QuoteExtended.Volume,
		MarketCap:     q.QuoteExtended.MarketCap,
		MarketState:   marketState(q.Exchange),
		UpdatedAt:     e.updatedAt[sym],
	}
}

func marketState(x c.Exchange) MarketState {
	switch {
	case x.IsRegularTradingSession && x.IsActive:
		return MarketOpen
	case x.IsActive:
		return MarketExtended
	default:
		return MarketClosed
	}
}

func (e *Engine) valuations() Valuations {
	base := e.settings.BaseCurrency
	byPortfolio := make(map[int64][]c.Lot)
	all := make([]c.Lot, 0, len(e.lots))
	for _, l := range e.lots {
		lot := c.Lot{
			Symbol:    l.Symbol,
			Quantity:  parseFloat(l.Quantity),
			UnitCost:  parseFloat(l.UnitCost),
			FixedCost: parseFloat(l.FixedCost),
		}
		byPortfolio[l.PortfolioID] = append(byPortfolio[l.PortfolioID], lot)
		all = append(all, lot)
	}
	out := Valuations{Total: e.valuation(0, base, all), Portfolios: make([]Valuation, 0, len(e.portfolio))}
	for _, id := range e.portfolio {
		out.Portfolios = append(out.Portfolios, e.valuation(id, base, byPortfolio[id]))
	}
	return out
}

func (e *Engine) valuation(id int64, base string, lots []c.Lot) Valuation {
	v := market.Valuate(base, lots, e.quotes)
	out := Valuation{
		PortfolioID:        id,
		Currency:           base,
		Value:              v.Summary.Value,
		Cost:               v.Summary.Cost,
		DayChange:          v.Summary.DayChange.Amount,
		DayChangePercent:   v.Summary.DayChange.Percent,
		TotalChange:        v.Summary.TotalChange.Amount,
		TotalChangePercent: v.Summary.TotalChange.Percent,
		Positions:          make([]Position, 0, len(v.Assets)),
		Pending:            []string{},
	}
	valued := make(map[string]bool, len(v.Assets))
	for _, a := range v.Assets {
		valued[a.Symbol] = true
		// ticker leaves values unconverted (in the trading currency) when it
		// has no FX rate yet; such totals would mix currencies.
		if a.Currency.ToCurrencyCode != base && a.Class != c.AssetClassCurrency {
			out.Pending = append(out.Pending, a.Symbol)
		}
		name := e.names[a.Symbol]
		if name == "" {
			name = a.Name
		}
		out.Positions = append(out.Positions, Position{
			Symbol:             a.Symbol,
			Name:               name,
			Quantity:           a.Position.Quantity,
			Price:              a.QuotePrice.Price,
			Value:              a.Position.Value,
			Cost:               a.Position.Cost,
			UnitCost:           a.Position.UnitCost,
			DayChange:          a.Position.DayChange.Amount,
			DayChangePercent:   a.Position.DayChange.Percent,
			TotalChange:        a.Position.TotalChange.Amount,
			TotalChangePercent: a.Position.TotalChange.Percent,
			Weight:             a.Position.Weight,
			AssetClass:         e.classes[a.Symbol],
			Currency:           a.Currency.ToCurrencyCode,
			MarketState:        marketState(a.Exchange),
		})
	}
	seen := map[string]bool{}
	for _, l := range lots {
		if !valued[l.Symbol] && !seen[l.Symbol] {
			seen[l.Symbol] = true
			out.Pending = append(out.Pending, l.Symbol)
		}
	}
	sort.Strings(out.Pending)
	sort.Slice(out.Positions, func(i, j int) bool { return out.Positions[i].Value > out.Positions[j].Value })
	out.Complete = len(out.Pending) == 0
	return out
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
