package engine

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/market"
	"trackpf/internal/services"
	c "trackpf/internal/ticker/common"
	"trackpf/internal/ticker/monitor"
)

// fakeMonitor records calls and lets tests push quotes through the callbacks.
type fakeMonitor struct {
	mu      sync.Mutex
	cfg     market.MonitorConfig
	fns     monitor.ConfigUpdateFns
	groups  []c.AssetGroup
	started bool
	stopped bool
}

func (f *fakeMonitor) SetOnUpdate(fns monitor.ConfigUpdateFns) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fns = fns
	return nil
}
func (f *fakeMonitor) Start()                                       { f.mu.Lock(); f.started = true; f.mu.Unlock() }
func (f *fakeMonitor) Stop()                                        { f.mu.Lock(); f.stopped = true; f.mu.Unlock() }
func (f *fakeMonitor) GetAssetGroupQuote(...bool) c.AssetGroupQuote { return c.AssetGroupQuote{} }

func (f *fakeMonitor) state() (cfg market.MonitorConfig, started, stopped bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cfg, f.started, f.stopped
}
func (f *fakeMonitor) SetAssetGroup(g c.AssetGroup, v int) error {
	f.mu.Lock()
	f.groups = append(f.groups, g)
	f.mu.Unlock()
	return nil
}

func (f *fakeMonitor) lastSymbols() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.groups) == 0 {
		return nil
	}
	var out []string
	for _, s := range f.groups[len(f.groups)-1].SymbolsBySource {
		out = append(out, s.Symbols...)
	}
	sort.Strings(out)
	return out
}

func (f *fakeMonitor) push(quotes ...c.AssetQuote) {
	f.mu.Lock()
	fn := f.fns.OnUpdateAssetGroupQuote
	f.mu.Unlock()
	fn(c.AssetGroupQuote{AssetQuotes: quotes}, 0)
}

type stubLookup map[string]market.SymbolInfo

func (s stubLookup) Verify(_ context.Context, sym string) (market.SymbolInfo, error) {
	if i, ok := s[market.NormalizeSymbol(sym)]; ok {
		return i, nil
	}
	return market.SymbolInfo{}, market.ErrSymbolNotFound
}
func (s stubLookup) Search(context.Context, string, int) ([]market.SearchResult, error) {
	return nil, nil
}

type recorder struct {
	mu     sync.Mutex
	events []struct {
		name string
		data any
	}
}

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, struct {
		name string
		data any
	}{name, data})
}

func (r *recorder) take(name string) []any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []any
	var rest = r.events[:0]
	for _, ev := range r.events {
		if ev.name == name {
			out = append(out, ev.data)
		} else {
			rest = append(rest, ev)
		}
	}
	r.events = rest
	return out
}

type harness struct {
	t          *testing.T
	ctx        context.Context
	db         *db.DB
	eng        *Engine
	rec        *recorder
	monMu      sync.Mutex
	monitors   []*fakeMonitor
	portfolios *services.PortfolioService
	watchlists *services.WatchlistService
	settings   *services.SettingsService
	portfolio  int64
	watchlist  int64
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	store, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	h := &harness{t: t, ctx: ctx, db: store, rec: &recorder{}}
	lookup := stubLookup{
		"AAPL":   {Symbol: "AAPL", Source: "yahoo", Name: "Apple Inc.", Currency: "USD"},
		"MSFT":   {Symbol: "MSFT", Source: "yahoo", Name: "Microsoft", Currency: "USD"},
		"SAP.DE": {Symbol: "SAP.DE", Source: "yahoo", Name: "SAP SE", Currency: "EUR"},
		"BTC.CB": {Symbol: "BTC.CB", Source: "coinbase", Name: "Bitcoin", Currency: "USD"},
	}
	h.portfolios = services.NewPortfolioService(store, lookup, nil)
	h.watchlists = services.NewWatchlistService(store, lookup, nil)
	h.settings = services.NewSettingsService(store, nil)

	p, _ := h.portfolios.Create(ctx, "Main")
	h.portfolio = p.ID
	ok(h.portfolios.AddLot(ctx, p.ID, services.LotInput{Symbol: "AAPL", Quantity: "10", UnitCost: "150"}))
	ok(h.portfolios.AddLot(ctx, p.ID, services.LotInput{Symbol: "SAP.DE", Quantity: "4", UnitCost: "100"}))
	w, _ := h.watchlists.Create(ctx, "Watch")
	h.watchlist = w.ID
	ok(h.watchlists.AddSymbol(ctx, w.ID, "MSFT"))

	h.eng = New(Config{
		DB:   store,
		Emit: h.rec.emit,
		NewMonitor: func(cfg market.MonitorConfig) (Monitor, error) {
			m := &fakeMonitor{cfg: cfg}
			h.monMu.Lock()
			h.monitors = append(h.monitors, m)
			h.monMu.Unlock()
			return m, nil
		},
		FlushInterval: 5 * time.Millisecond,
	})
	return h
}

// ok unwraps a (value, error) result in test setup, panicking on error.
func ok[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (h *harness) mon() *fakeMonitor {
	h.monMu.Lock()
	defer h.monMu.Unlock()
	return h.monitors[len(h.monitors)-1]
}

func (h *harness) monitorCount() int {
	h.monMu.Lock()
	defer h.monMu.Unlock()
	return len(h.monitors)
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func usd(sym string, price, change float64) c.AssetQuote {
	return c.AssetQuote{
		Symbol:     sym,
		Name:       sym + " Corp   padded",
		Class:      c.AssetClassStock,
		Currency:   c.Currency{FromCurrencyCode: "USD"},
		QuotePrice: c.QuotePrice{Price: price, Change: change, ChangePercent: change / (price - change) * 100},
		Exchange:   c.Exchange{IsActive: true, IsRegularTradingSession: true},
	}
}

func eur(sym string, price float64, rateToUSD float64) c.AssetQuote {
	q := usd(sym, price, 0)
	q.Currency = c.Currency{FromCurrencyCode: "EUR"}
	if rateToUSD > 0 {
		q.Currency.ToCurrencyCode = "USD"
		q.Currency.Rate = rateToUSD
	}
	q.Exchange = c.Exchange{IsActive: false}
	return q
}

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestEngineQuotesAndValuations(t *testing.T) {
	h := newHarness(t)
	if err := h.eng.Start(h.ctx); err != nil {
		t.Fatal(err)
	}
	defer h.eng.Stop()

	m := h.mon()
	if cfg, started, _ := m.state(); !started || cfg.BaseCurrency != "USD" || cfg.RefreshIntervalSeconds != 5 {
		t.Fatalf("monitor not started with settings: %+v", cfg)
	}
	eventually(t, "initial symbol sync", func() bool {
		return reflect.DeepEqual(m.lastSymbols(), []string{"AAPL", "MSFT", "SAP.DE"})
	})

	// Quotes arrive; SAP.DE has no FX rate yet.
	m.push(usd("AAPL", 200, 2), usd("MSFT", 400, -4), eur("SAP.DE", 110, 0), usd("UNTRACKED", 1, 0))
	eventually(t, "quotes event", func() bool { return len(h.rec.take(EventQuotes)) > 0 })
	snap := h.eng.Snapshot()
	if len(snap.Quotes) != 3 {
		t.Fatalf("snapshot quotes = %d, want 3 (untracked ignored): %+v", len(snap.Quotes), snap.Quotes)
	}
	if snap.Quotes[0].Name != "Apple Inc." {
		t.Errorf("quote name should come from symbols table, got %q", snap.Quotes[0].Name)
	}
	if snap.Quotes[2].MarketState != MarketClosed || snap.Quotes[0].MarketState != MarketOpen {
		t.Errorf("market states: %+v", snap.Quotes)
	}
	total := snap.Valuations.Total
	if total.Complete || !reflect.DeepEqual(total.Pending, []string{"SAP.DE"}) {
		t.Errorf("total should be pending SAP.DE FX: complete=%v pending=%v", total.Complete, total.Pending)
	}

	// FX rate arrives (ticker re-sends the group with rates attached).
	m.push(usd("AAPL", 200, 2), usd("MSFT", 400, -4), eur("SAP.DE", 110, 1.1))
	eventually(t, "complete valuation", func() bool { return h.eng.Snapshot().Valuations.Total.Complete })
	snap = h.eng.Snapshot()
	total = snap.Valuations.Total
	approx(t, "total value", total.Value, 10*200+4*110*1.1)
	approx(t, "total cost", total.Cost, 10*150+4*100*1.1)
	approx(t, "total day change", total.DayChange, 10*2)
	if len(snap.Valuations.Portfolios) != 1 || snap.Valuations.Portfolios[0].PortfolioID != h.portfolio {
		t.Fatalf("portfolio valuations: %+v", snap.Valuations.Portfolios)
	}
	pos := snap.Valuations.Portfolios[0].Positions
	if len(pos) != 2 || pos[0].Symbol != "AAPL" || pos[1].Currency != "USD" {
		t.Errorf("positions (sorted by value desc, converted): %+v", pos)
	}
	approx(t, "SAP price in USD", pos[1].Price, 121)

	// Identical quote: no new quotes event. Let pending flushes drain first.
	time.Sleep(30 * time.Millisecond)
	h.rec.take(EventQuotes)
	m.push(usd("AAPL", 200, 2))
	time.Sleep(30 * time.Millisecond)
	if ev := h.rec.take(EventQuotes); len(ev) != 0 {
		t.Errorf("duplicate quote emitted: %+v", ev)
	}
	m.push(usd("AAPL", 201, 3))
	eventually(t, "changed quote", func() bool {
		for _, ev := range h.rec.take(EventQuotes) {
			qs := ev.([]Quote)
			if len(qs) == 1 && qs[0].Symbol == "AAPL" && qs[0].Price == 201 {
				return true
			}
		}
		return false
	})

	// Removing MSFT from the watchlist re-syncs symbols and prunes its quote.
	if err := h.watchlists.RemoveSymbol(h.ctx, h.watchlist, "MSFT"); err != nil {
		t.Fatal(err)
	}
	h.eng.Notify(services.ChangeWatchlists)
	eventually(t, "resync without MSFT", func() bool {
		return reflect.DeepEqual(m.lastSymbols(), []string{"AAPL", "SAP.DE"})
	})
	for _, q := range h.eng.Snapshot().Quotes {
		if q.Symbol == "MSFT" {
			t.Error("MSFT quote not pruned")
		}
	}

	// New lot: valuation reflects it after a portfolios change.
	ok(h.portfolios.AddLot(h.ctx, h.portfolio, services.LotInput{Symbol: "AAPL", Quantity: "5", UnitCost: "100", FixedCost: "10"}))
	h.eng.Notify(services.ChangePortfolios)
	eventually(t, "valuation with new lot", func() bool {
		return math.Abs(h.eng.Snapshot().Valuations.Total.Cost-(15*0+10*150+5*100+10+4*100*1.1)) < 1e-6
	})
}

func TestEngineRebuildsMonitorOnCurrencyChange(t *testing.T) {
	h := newHarness(t)
	if err := h.eng.Start(h.ctx); err != nil {
		t.Fatal(err)
	}
	defer h.eng.Stop()
	first := h.mon()
	first.push(usd("AAPL", 200, 2))
	eventually(t, "first quote", func() bool { return len(h.eng.Snapshot().Quotes) == 1 })

	ok(h.settings.Update(h.ctx, services.Settings{BaseCurrency: "EUR", RefreshIntervalSeconds: 5, Theme: "dark"}))
	h.eng.Notify(services.ChangeSettings)
	eventually(t, "monitor rebuilt", func() bool { return h.monitorCount() == 2 })
	second := h.mon()
	_, _, firstStopped := first.state()
	if secondCfg, _, _ := second.state(); !firstStopped || secondCfg.BaseCurrency != "EUR" {
		t.Errorf("old stopped=%v, new base=%q", firstStopped, secondCfg.BaseCurrency)
	}
	eventually(t, "new monitor synced", func() bool { return len(second.lastSymbols()) == 3 })
	if n := len(h.eng.Snapshot().Quotes); n != 0 {
		t.Errorf("quotes with old FX target should be cleared, have %d", n)
	}
	if got := h.eng.Snapshot().Valuations.Total.Currency; got != "EUR" {
		t.Errorf("valuation currency = %q", got)
	}

	// Late callback from the old monitor is ignored.
	first.push(usd("AAPL", 999, 0))
	time.Sleep(20 * time.Millisecond)
	if n := len(h.eng.Snapshot().Quotes); n != 0 {
		t.Errorf("stale-generation quote stored")
	}

	// Theme-only change doesn't rebuild.
	ok(h.settings.Update(h.ctx, services.Settings{BaseCurrency: "EUR", RefreshIntervalSeconds: 5, Theme: "light"}))
	h.eng.Notify(services.ChangeSettings)
	time.Sleep(30 * time.Millisecond)
	if h.monitorCount() != 2 {
		t.Errorf("theme change rebuilt monitor")
	}
}

func TestEngineStatusRecordsMonitorErrors(t *testing.T) {
	h := newHarness(t)
	if err := h.eng.Start(h.ctx); err != nil {
		t.Fatal(err)
	}
	defer h.eng.Stop()
	cfg, _, _ := h.mon().state()
	cfg.Logger.Printf("failed to get quotes: 429")
	eventually(t, "status event", func() bool {
		for _, ev := range h.rec.take(EventStatus) {
			if ev.(Status).LastError == "failed to get quotes: 429" {
				return true
			}
		}
		return false
	})
	if s := h.eng.Snapshot().Status; !s.Running || s.Symbols != 3 {
		t.Errorf("status = %+v", s)
	}
}
