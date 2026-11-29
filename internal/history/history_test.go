package history

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/market"
	"trackpf/internal/services"
)

type fakeFetcher struct {
	mu       sync.Mutex
	daily    map[string]market.Series
	intraday map[string]market.Series
	calls    map[string]int
	lastFrom map[string]time.Time
	fail     bool
}

func (f *fakeFetcher) Daily(_ context.Context, sym string, from time.Time) (market.Series, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[sym]++
	f.lastFrom[sym] = from
	s, ok := f.daily[sym]
	if f.fail || !ok {
		return market.Series{}, market.ErrSymbolNotFound
	}
	out := market.Series{Currency: s.Currency}
	for _, b := range s.Bars {
		if b.Day >= from.Format(time.DateOnly) {
			out.Bars = append(out.Bars, b)
		}
	}
	return out, nil
}

func (f *fakeFetcher) Intraday(_ context.Context, sym string) (market.Series, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls["intraday:"+sym]++
	s, ok := f.intraday[sym]
	if !ok {
		return market.Series{}, market.ErrSymbolNotFound
	}
	return s, nil
}

// bars builds daily bars from a start day; NaN skips a day (no trading).
func bars(start string, closes ...float64) []market.Bar {
	t, _ := time.Parse(time.DateOnly, start)
	var out []market.Bar
	for i, c := range closes {
		d := t.AddDate(0, 0, i)
		if !math.IsNaN(c) {
			out = append(out, market.Bar{Time: d.Unix(), Day: d.Format(time.DateOnly), Close: c})
		}
	}
	return out
}

var skip = math.NaN()

type env struct {
	ctx        context.Context
	db         *db.DB
	f          *fakeFetcher
	svc        *HistoryService
	portfolios *services.PortfolioService
	now        time.Time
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

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	store, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	// Mon 2026-11-02 … Sun 2026-11-08 (weekend = 7th, 8th)
	f := &fakeFetcher{
		daily: map[string]market.Series{
			"AAPL":     {Currency: "USD", Bars: bars("2026-11-02", 100, 101, 102, 103, 104, skip, skip)},
			"SAP.DE":   {Currency: "EUR", Bars: bars("2026-11-02", 50, 50, 51, 52, 53, skip, skip)},
			"BTC.CB":   {Currency: "USD", Bars: bars("2026-11-02", 1000, 1010, 1020, 1030, 1040, 1050, 1060)},
			"EURUSD=X": {Currency: "USD", Bars: bars("2026-11-02", 1.10, 1.10, 1.12, 1.12, 1.20, skip, skip)},
			"VOD.L":    {Currency: "GBp", Bars: bars("2026-11-02", 7000, 7000, 7000, 7000, 7000, skip, skip)},
			"GBPUSD=X": {Currency: "USD", Bars: bars("2026-11-02", 1.25, 1.25, 1.25, 1.25, 1.25, skip, skip)},
		},
		intraday: map[string]market.Series{
			"AAPL": {Currency: "USD", PrevClose: 99, Bars: bars("2026-11-08", 100, 101, 102)},
		},
		calls: map[string]int{}, lastFrom: map[string]time.Time{},
	}
	lookup := stubLookup{
		"AAPL":   {Symbol: "AAPL", Source: "yahoo", Currency: "USD"},
		"SAP.DE": {Symbol: "SAP.DE", Source: "yahoo", Currency: "EUR"},
		"BTC.CB": {Symbol: "BTC.CB", Source: "coinbase", Currency: "USD"},
		"VOD.L":  {Symbol: "VOD.L", Source: "yahoo", Currency: "GBp"},
		"NOPE.X": {Symbol: "NOPE.X", Source: "yahoo", Currency: "USD"},
	}
	e := &env{ctx: ctx, db: store, f: f, svc: New(store, f), portfolios: services.NewPortfolioService(store, lookup, nil)}
	e.now = time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	e.svc.now = func() time.Time { return e.now }
	return e
}

func (e *env) lot(t *testing.T, pid int64, sym, qty, unit, date string) {
	t.Helper()
	if _, err := e.portfolios.AddLot(e.ctx, pid, services.LotInput{Symbol: sym, Quantity: qty, UnitCost: unit, AcquiredOn: date}); err != nil {
		t.Fatal(err)
	}
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestPortfolioHistory(t *testing.T) {
	e := newEnv(t)
	p, _ := e.portfolios.Create(e.ctx, "Main")
	e.lot(t, p.ID, "AAPL", "10", "90", "")            // held throughout
	e.lot(t, p.ID, "SAP.DE", "4", "40", "2026-11-04") // bought Wednesday
	e.lot(t, p.ID, "BTC.CB", "0.5", "800", "")        // trades weekends

	got, err := e.svc.PortfolioHistory(e.ctx, p.ID, "1W")
	if err != nil {
		t.Fatal(err)
	}
	if got.Currency != "USD" || len(got.Missing) != 0 {
		t.Fatalf("chart meta = %+v", got)
	}
	if len(got.Points) != 7 {
		t.Fatalf("points = %d, want 7 (Mon–Sun via BTC days): %+v", len(got.Points), got.Points)
	}
	day := func(i int) ValuePoint { return got.Points[i] }

	// Mon: AAPL 10×100 + BTC 0.5×1000; SAP not yet held.
	near(t, "Mon value", day(0).Value, 1000+500)
	// Wed: AAPL 1020 + SAP 4×51×1.12 + BTC 510
	near(t, "Wed value", day(2).Value, 1020+4*51*1.12+510)
	// Sat: AAPL and SAP forward-filled from Fri, FX from Fri, BTC Sat close.
	near(t, "Sat value", day(5).Value, 1040+4*53*1.20+525)
	near(t, "Sun value", day(6).Value, 1040+4*53*1.20+530)
	// Cost: SAP lot only counts from Wednesday; converted at the latest rate (1.20).
	near(t, "Mon cost", day(0).Cost, 900+400)
	near(t, "Wed cost", day(2).Cost, 900+4*40*1.20+400)
	if day(1).T >= day(2).T {
		t.Error("points not ascending")
	}
}

func TestPortfolioHistoryMinorCurrencyAndMissing(t *testing.T) {
	e := newEnv(t)
	p, _ := e.portfolios.Create(e.ctx, "UK")
	e.lot(t, p.ID, "VOD.L", "100", "6500", "") // pence
	e.lot(t, p.ID, "NOPE.X", "1", "1", "")     // no history available

	got, err := e.svc.PortfolioHistory(e.ctx, p.ID, "1W")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Missing, []string{"NOPE.X"}) {
		t.Errorf("missing = %v", got.Missing)
	}
	if len(got.Points) != 5 {
		t.Fatalf("points = %d", len(got.Points))
	}
	near(t, "VOD value (100 × 7000p × £0.01 × 1.25)", got.Points[0].Value, 8750)
	near(t, "VOD cost", got.Points[0].Cost, 100*6500*0.01*1.25)
}

func TestAllPortfoliosAndEmpty(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.PortfolioHistory(e.ctx, 0, "1M")
	if err != nil || len(got.Points) != 0 {
		t.Fatalf("empty = %+v, %v", got, err)
	}
	a, _ := e.portfolios.Create(e.ctx, "A")
	b, _ := e.portfolios.Create(e.ctx, "B")
	e.lot(t, a.ID, "AAPL", "1", "1", "")
	e.lot(t, b.ID, "AAPL", "2", "1", "")
	got, _ = e.svc.PortfolioHistory(e.ctx, 0, "1W")
	near(t, "combined Mon", got.Points[0].Value, 300)
	if _, err := e.svc.PortfolioHistory(e.ctx, 0, "1D"); err == nil {
		t.Error("1D should be rejected for portfolios")
	}
	if _, err := e.svc.PortfolioHistory(e.ctx, 0, "2W"); err == nil {
		t.Error("unknown range should error")
	}
}

func TestDailyCacheRefresh(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.SymbolChart(e.ctx, "aapl", "1M"); err != nil {
		t.Fatal(err)
	}
	if e.f.calls["AAPL"] != 1 {
		t.Fatalf("calls = %d", e.f.calls["AAPL"])
	}
	// First fetch spans at least a year even for 1M.
	if span := e.now.Sub(e.f.lastFrom["AAPL"]); span < 365*24*time.Hour {
		t.Errorf("first fetch span = %v", span)
	}

	c, _ := e.svc.SymbolChart(e.ctx, "AAPL", "3M")
	if e.f.calls["AAPL"] != 1 || len(c.Points) != 5 || c.Currency != "USD" {
		t.Errorf("cached 3M: calls=%d points=%d", e.f.calls["AAPL"], len(c.Points))
	}

	// After refreshAfter, only recent days are re-fetched.
	e.now = e.now.Add(5 * time.Hour)
	e.svc.SymbolChart(e.ctx, "AAPL", "3M")
	if e.f.calls["AAPL"] != 2 || e.now.Sub(e.f.lastFrom["AAPL"]) > 11*24*time.Hour {
		t.Errorf("incremental refresh: calls=%d from=%v", e.f.calls["AAPL"], e.f.lastFrom["AAPL"])
	}

	// A longer range than cached triggers a full fetch.
	e.svc.SymbolChart(e.ctx, "AAPL", "5Y")
	if e.f.calls["AAPL"] != 3 {
		t.Errorf("5Y should refetch: calls=%d", e.f.calls["AAPL"])
	}

	// Upstream down: stale cache still served.
	e.f.fail = true
	e.now = e.now.Add(5 * time.Hour)
	c, err := e.svc.SymbolChart(e.ctx, "AAPL", "1M")
	if err != nil || len(c.Points) != 5 {
		t.Errorf("stale serve: %v, %d points", err, len(c.Points))
	}
	// Never-fetched symbol with upstream down: error.
	if _, err := e.svc.SymbolChart(e.ctx, "SAP.DE", "1M"); !errors.Is(err, market.ErrSymbolNotFound) {
		t.Errorf("uncached + failing: err = %v", err)
	}
}

func TestIntradayAndSparklines(t *testing.T) {
	e := newEnv(t)
	c, err := e.svc.SymbolChart(e.ctx, "AAPL", "1D")
	if err != nil || c.PrevClose != 99 || len(c.Points) != 3 {
		t.Fatalf("1D = %+v, %v", c, err)
	}
	sp, _ := e.svc.Sparklines(e.ctx, []string{"AAPL", "NOPE"})
	if !reflect.DeepEqual(sp, map[string][]float64{"AAPL": {99, 100, 101, 102}}) {
		t.Errorf("sparklines = %v", sp)
	}
	if e.f.calls["intraday:AAPL"] != 1 {
		t.Errorf("intraday should be cached: %d calls", e.f.calls["intraday:AAPL"])
	}
}

func TestDownsample(t *testing.T) {
	v := make([]float64, 200)
	for i := range v {
		v[i] = float64(i)
	}
	d := downsample(v, 60)
	if len(d) != 60 || d[0] != 0 || d[59] != 199 {
		t.Errorf("downsample: len=%d first=%v last=%v", len(d), d[0], d[len(d)-1])
	}
}
