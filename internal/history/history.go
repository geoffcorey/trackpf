// Package history serves price charts and portfolio value over time.
//
// Daily closes are cached in SQLite (quote_daily) and refreshed incrementally.
// Portfolio history is computed on demand from lots × daily closes × daily FX,
// so editing or back-dating a lot corrects the whole series.
package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
	"trackpf/internal/services"
)

// Fetcher retrieves price history (market.Lookup in production).
type Fetcher interface {
	Daily(ctx context.Context, symbol string, from time.Time) (market.Series, error)
	Intraday(ctx context.Context, symbol string) (market.Series, error)
}

// Point is one chart sample: T in unix milliseconds.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Chart is a symbol's price series in its trading currency.
type Chart struct {
	Symbol    string  `json:"symbol"`
	Currency  string  `json:"currency"`
	Range     string  `json:"range"`
	PrevClose float64 `json:"prevClose"` // 1D only: previous session close
	Points    []Point `json:"points"`
}

// ValuePoint is a portfolio's value and cost basis on a day, in base currency.
type ValuePoint struct {
	T     int64   `json:"t"`
	Value float64 `json:"value"`
	Cost  float64 `json:"cost"`
}

// PortfolioChart is a portfolio (ID 0 = all portfolios) over time.
type PortfolioChart struct {
	PortfolioID int64        `json:"portfolioId"`
	Currency    string       `json:"currency"`
	Range       string       `json:"range"`
	Points      []ValuePoint `json:"points"`
	// Missing lists symbols (or FX pairs) with no history; their lots are excluded.
	Missing []string `json:"missing"`
}

// Ranges accepted by the chart methods.
var Ranges = []string{"1D", "1W", "1M", "3M", "6M", "YTD", "1Y", "5Y"}

const (
	refreshAfter   = 4 * time.Hour   // re-fetch recent daily bars after this
	intradayTTL    = 3 * time.Minute // sparkline / 1D cache
	maxConcurrent  = 4               // parallel upstream requests
	minFetchSpan   = 366 * 24 * time.Hour
	sparklinePoint = 60
)

// HistoryService is registered with Wails (name is used for the TS binding).
type HistoryService struct {
	db  *db.DB
	f   Fetcher
	now func() time.Time
	sem chan struct{}

	mu       sync.Mutex
	locks    map[string]*sync.Mutex // per-symbol fetch locks
	intraday map[string]cachedSeries
}

type cachedSeries struct {
	s  market.Series
	at time.Time
}

func New(d *db.DB, f Fetcher) *HistoryService {
	return &HistoryService{
		db: d, f: f, now: time.Now,
		sem:      make(chan struct{}, maxConcurrent),
		locks:    map[string]*sync.Mutex{},
		intraday: map[string]cachedSeries{},
	}
}

// SymbolChart returns price history for symbol over rng ("1D" … "5Y").
func (s *HistoryService) SymbolChart(ctx context.Context, symbol, rng string) (Chart, error) {
	symbol = market.NormalizeSymbol(symbol)
	out := Chart{Symbol: symbol, Range: rng, Points: []Point{}}
	if rng == "1D" {
		series, err := s.intradaySeries(ctx, symbol)
		if err != nil {
			return out, err
		}
		out.Currency, out.PrevClose = series.Currency, series.PrevClose
		for _, b := range series.Bars {
			out.Points = append(out.Points, Point{T: b.Time * 1000, V: b.Close})
		}
		return out, nil
	}
	from, err := s.rangeStart(rng)
	if err != nil {
		return out, err
	}
	meta, err := s.ensureDaily(ctx, symbol, from)
	if err != nil {
		return out, err
	}
	out.Currency = meta.Currency
	rows, err := s.db.ListDaily(ctx, gen.ListDailyParams{Symbol: symbol, Day: from.Format(time.DateOnly)})
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Points = append(out.Points, Point{T: dayMillis(r.Day), V: r.Close})
	}
	return out, nil
}

// Sparklines returns recent intraday closes per symbol (downsampled), for
// table sparklines. Symbols that fail to load are omitted.
func (s *HistoryService) Sparklines(ctx context.Context, symbols []string) (map[string][]float64, error) {
	out := make(map[string][]float64, len(symbols))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, sym := range symbols {
		sym := market.NormalizeSymbol(sym)
		wg.Add(1)
		go func() {
			defer wg.Done()
			series, err := s.intradaySeries(ctx, sym)
			if err != nil || len(series.Bars) < 2 {
				return
			}
			vals := make([]float64, 0, len(series.Bars)+1)
			if series.PrevClose > 0 {
				vals = append(vals, series.PrevClose) // first point = reference
			}
			for _, b := range series.Bars {
				vals = append(vals, b.Close)
			}
			mu.Lock()
			out[sym] = downsample(vals, sparklinePoint)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out, nil
}

// PortfolioHistory returns daily value and cost basis (base currency) for a
// portfolio, or all portfolios when portfolioID is 0.
func (s *HistoryService) PortfolioHistory(ctx context.Context, portfolioID int64, rng string) (PortfolioChart, error) {
	settings, err := services.NewSettingsService(s.db, nil).Get(ctx)
	if err != nil {
		return PortfolioChart{}, err
	}
	base := settings.BaseCurrency
	out := PortfolioChart{PortfolioID: portfolioID, Currency: base, Range: rng, Points: []ValuePoint{}, Missing: []string{}}
	if rng == "1D" {
		return out, fmt.Errorf("1D is not available for portfolios; use 1W or longer")
	}
	from, err := s.rangeStart(rng)
	if err != nil {
		return out, err
	}

	var lots []gen.Lot
	if portfolioID == 0 {
		lots, err = s.db.ListAllLots(ctx)
	} else {
		lots, err = s.db.ListLots(ctx, portfolioID)
	}
	if err != nil || len(lots) == 0 {
		return out, err
	}

	// Seed forward-fill with a little history before the range start.
	seedFrom := from.AddDate(0, 0, -10)
	fromDay := from.Format(time.DateOnly)

	prices := map[string]priced{}
	currencies := map[string]string{}
	load := func(symbol string) (priced, string, error) {
		if p, ok := prices[symbol]; ok {
			return p, currencies[symbol], nil
		}
		meta, err := s.ensureDaily(ctx, symbol, seedFrom)
		if err != nil {
			return priced{}, "", err
		}
		rows, err := s.db.ListDaily(ctx, gen.ListDailyParams{Symbol: symbol, Day: seedFrom.Format(time.DateOnly)})
		if err != nil {
			return priced{}, "", err
		}
		p := priced{}
		for _, r := range rows {
			p.days = append(p.days, r.Day)
			p.closes = append(p.closes, r.Close)
		}
		prices[symbol], currencies[symbol] = p, meta.Currency
		return p, meta.Currency, nil
	}

	type held struct {
		since    string // acquired_on or "" (held throughout)
		qty      float64
		costBase float64 // cost basis converted at the latest FX rate (matches live valuation)
		price    priced
		fx       *priced // nil when already in base currency
		fxFactor float64
	}
	var holdings []held
	missing := map[string]bool{}
	allDays := map[string]bool{}

	for _, l := range lots {
		p, ccy, err := load(l.Symbol)
		if err != nil || len(p.days) == 0 {
			missing[l.Symbol] = true
			continue
		}
		h := held{since: l.AcquiredOn.String, qty: parseFloat(l.Quantity), price: p, fxFactor: 1}
		pair, factor := fxPair(ccy, base)
		h.fxFactor = factor
		if pair != "" {
			fp, _, err := load(pair)
			if err != nil || len(fp.days) == 0 {
				missing[pair] = true
				continue
			}
			h.fx = &fp
		}
		latestRate := h.fxFactor
		if h.fx != nil {
			latestRate *= h.fx.closes[len(h.fx.closes)-1]
		}
		h.costBase = (parseFloat(l.Quantity)*parseFloat(l.UnitCost) + parseFloat(l.FixedCost)) * latestRate
		holdings = append(holdings, h)
		for _, d := range p.days {
			if d >= fromDay {
				allDays[d] = true
			}
		}
	}
	for m := range missing {
		out.Missing = append(out.Missing, m)
	}
	sort.Strings(out.Missing)

	days := make([]string, 0, len(allDays))
	for d := range allDays {
		days = append(days, d)
	}
	sort.Strings(days)

	// Walk days with a forward-fill cursor per series.
	cursor := make([]int, len(holdings))
	fxCursor := make([]int, len(holdings))
	for _, day := range days {
		var value, cost float64
		any, complete := false, true
		for i, h := range holdings {
			if h.since != "" && h.since > day {
				continue
			}
			price, ok := asOf(h.price, day, &cursor[i])
			if !ok {
				complete = false
				break
			}
			rate := h.fxFactor
			if h.fx != nil {
				r, ok := asOf(*h.fx, day, &fxCursor[i])
				if !ok {
					complete = false
					break
				}
				rate *= r
			}
			value += h.qty * price * rate
			cost += h.costBase
			any = true
		}
		if any && complete {
			out.Points = append(out.Points, ValuePoint{T: dayMillis(day), Value: value, Cost: cost})
		}
	}
	return out, nil
}

// priced is a symbol's closes, days ascending.
type priced struct {
	days   []string
	closes []float64
}

// asOf returns the last close on or before day, advancing cursor (days ascending).
func asOf(p priced, day string, cursor *int) (float64, bool) {
	for *cursor+1 < len(p.days) && p.days[*cursor+1] <= day {
		*cursor++
	}
	if len(p.days) == 0 || p.days[*cursor] > day {
		return 0, false
	}
	return p.closes[*cursor], true
}

// fxPair returns the Yahoo FX symbol converting ccy to base and a scale factor
// for minor units (GBp pence, ZAc cents, ILA agorot). Empty pair = no lookup needed.
func fxPair(ccy, base string) (string, float64) {
	factor := 1.0
	major := ccy
	switch ccy {
	case "GBp", "GBX":
		major, factor = "GBP", 0.01
	case "ZAc":
		major, factor = "ZAR", 0.01
	case "ILA":
		major, factor = "ILS", 0.01
	}
	major = strings.ToUpper(major)
	if major == base || major == "" {
		return "", factor
	}
	return major + base + "=X", factor
}

// ensureDaily makes sure quote_daily covers [from, today] for symbol,
// fetching what's missing. Stale-but-present data is used if a fetch fails.
func (s *HistoryService) ensureDaily(ctx context.Context, symbol string, from time.Time) (gen.HistoryMeta, error) {
	lock := s.symbolLock(symbol)
	lock.Lock()
	defer lock.Unlock()

	now := s.now()
	fromDay := from.Format(time.DateOnly)
	meta, err := s.db.GetHistoryMeta(ctx, symbol)
	hasMeta := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return meta, err
	}
	coversRange := hasMeta && meta.FromDay <= fromDay
	fresh := hasMeta && now.Sub(time.Unix(meta.FetchedAt, 0)) < refreshAfter
	if coversRange && fresh {
		return meta, nil
	}

	fetchFrom := now.Add(-10 * 24 * time.Hour) // incremental top-up
	if !coversRange {
		fetchFrom = from
		if span := now.Sub(fetchFrom); span < minFetchSpan {
			fetchFrom = now.Add(-minFetchSpan) // fetch a year at least, to avoid churn
		}
	}

	s.sem <- struct{}{}
	series, err := s.f.Daily(ctx, symbol, fetchFrom)
	<-s.sem
	if err != nil {
		if hasMeta {
			return meta, nil // serve stale cache
		}
		return meta, err
	}

	err = db.InTx(ctx, s.db, func(q *gen.Queries) error {
		for _, b := range series.Bars {
			if err := q.UpsertDaily(ctx, gen.UpsertDailyParams{Symbol: symbol, Day: b.Day, Close: b.Close}); err != nil {
				return err
			}
		}
		return q.UpsertHistoryMeta(ctx, gen.UpsertHistoryMetaParams{
			Symbol: symbol, Currency: series.Currency,
			FromDay: fetchFrom.Format(time.DateOnly), FetchedAt: now.Unix(),
		})
	})
	if err != nil {
		return meta, err
	}
	return s.db.GetHistoryMeta(ctx, symbol)
}

func (s *HistoryService) intradaySeries(ctx context.Context, symbol string) (market.Series, error) {
	s.mu.Lock()
	c, ok := s.intraday[symbol]
	s.mu.Unlock()
	if ok && s.now().Sub(c.at) < intradayTTL {
		return c.s, nil
	}
	s.sem <- struct{}{}
	series, err := s.f.Intraday(ctx, symbol)
	<-s.sem
	if err != nil {
		if ok {
			return c.s, nil
		}
		return series, err
	}
	s.mu.Lock()
	s.intraday[symbol] = cachedSeries{s: series, at: s.now()}
	s.mu.Unlock()
	return series, nil
}

func (s *HistoryService) symbolLock(symbol string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.locks[symbol]
	if !ok {
		l = &sync.Mutex{}
		s.locks[symbol] = l
	}
	return l
}

func (s *HistoryService) rangeStart(rng string) (time.Time, error) {
	now := s.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch rng {
	case "1W":
		return today.AddDate(0, 0, -7), nil
	case "1M":
		return today.AddDate(0, -1, 0), nil
	case "3M":
		return today.AddDate(0, -3, 0), nil
	case "6M":
		return today.AddDate(0, -6, 0), nil
	case "YTD":
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC), nil
	case "1Y":
		return today.AddDate(-1, 0, 0), nil
	case "5Y":
		return today.AddDate(-5, 0, 0), nil
	}
	return time.Time{}, fmt.Errorf("unknown range %q", rng)
}

func dayMillis(day string) int64 {
	t, _ := time.Parse(time.DateOnly, day)
	return t.UnixMilli()
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// downsample keeps at most n points, always including the last.
func downsample(v []float64, n int) []float64 {
	if len(v) <= n {
		return v
	}
	out := make([]float64, 0, n)
	step := float64(len(v)-1) / float64(n-1)
	for i := 0; i < n; i++ {
		out = append(out, v[int(float64(i)*step+0.5)])
	}
	return out
}
