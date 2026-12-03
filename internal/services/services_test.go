package services

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/market"
)

// fakeLookup knows a fixed set of symbols and counts Verify calls.
type fakeLookup struct {
	known       map[string]market.SymbolInfo
	verifyCalls int
	offline     bool
}

func newFakeLookup() *fakeLookup {
	return &fakeLookup{known: map[string]market.SymbolInfo{
		"AAPL":   {Symbol: "AAPL", Source: "yahoo", Name: "Apple Inc.", Exchange: "NASDAQ", Currency: "USD", AssetClass: "stock"},
		"MSFT":   {Symbol: "MSFT", Source: "yahoo", Name: "Microsoft", Exchange: "NASDAQ", Currency: "USD", AssetClass: "stock"},
		"SAP.DE": {Symbol: "SAP.DE", Source: "yahoo", Name: "SAP SE", Exchange: "XETRA", Currency: "EUR", AssetClass: "stock"},
		"BTC.CB": {Symbol: "BTC.CB", Source: "coinbase", Name: "Bitcoin", Exchange: "CBE", Currency: "USD", AssetClass: "crypto"},
	}}
}

func (f *fakeLookup) Verify(_ context.Context, symbol string) (market.SymbolInfo, error) {
	f.verifyCalls++
	if f.offline {
		return market.SymbolInfo{}, errors.New("dial tcp: network is unreachable")
	}
	if info, ok := f.known[market.NormalizeSymbol(symbol)]; ok {
		return info, nil
	}
	return market.SymbolInfo{}, market.ErrSymbolNotFound
}

func (f *fakeLookup) Fundamentals(context.Context, string) (market.Fundamentals, error) {
	return market.Fundamentals{}, nil
}

func (f *fakeLookup) Search(_ context.Context, q string, _ int) ([]market.SearchResult, error) {
	var out []market.SearchResult
	for _, info := range f.known {
		if strings.Contains(strings.ToLower(info.Name), strings.ToLower(q)) {
			out = append(out, market.SearchResult{Symbol: info.Symbol, Name: info.Name})
		}
	}
	return out, nil
}

type env struct {
	db         *db.DB
	lookup     *fakeLookup
	changes    []Change
	settings   *SettingsService
	symbols    *SymbolService
	watchlists *WatchlistService
	portfolios *PortfolioService
}

func newEnv(t *testing.T) *env {
	t.Helper()
	store, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e := &env{db: store, lookup: newFakeLookup()}
	notify := func(c Change) { e.changes = append(e.changes, c) }
	e.settings = NewSettingsService(store, notify)
	e.symbols = NewSymbolService(store, e.lookup)
	e.watchlists = NewWatchlistService(store, e.lookup, notify)
	e.portfolios = NewPortfolioService(store, e.lookup, notify)
	e.portfolios.now = func() time.Time { return time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) }
	return e
}

func mustErrIs(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("err = %v, want %v", err, target)
	}
}

func TestParseDecimal(t *testing.T) {
	ok := map[string]string{
		"10": "10", "007": "7", "1,234.5000": "1234.5", " 0.10 ": "0.1",
		".5": "0.5", "0.000000000001": "0.000000000001", "100.00": "100",
	}
	for in, want := range ok {
		got, err := parseDecimal(in, "x", false)
		if err != nil || got != want {
			t.Errorf("parseDecimal(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-1", "1e5", "abc", "1/3", "1.2.3", "0.0000000000001", "NaN"} {
		if got, err := parseDecimal(in, "x", false); !errors.Is(err, ErrValidation) {
			t.Errorf("parseDecimal(%q) = %q, %v; want validation error", in, got, err)
		}
	}
	if _, err := parseDecimal("0", "x", false); !errors.Is(err, ErrValidation) {
		t.Error("zero should be rejected when allowZero=false")
	}
	if got, err := parseDecimal("0.00", "x", true); err != nil || got != "0" {
		t.Errorf("zero with allowZero = %q, %v", got, err)
	}
}

func TestSettings(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	got, err := e.settings.Get(ctx)
	if err != nil || got != DefaultSettings {
		t.Fatalf("defaults = %+v, %v", got, err)
	}

	want := Settings{BaseCurrency: "EUR", RefreshIntervalSeconds: 15, Theme: "light"}
	if _, err := e.settings.Update(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.settings.Get(ctx); got != want {
		t.Errorf("after update = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(e.changes, []Change{ChangeSettings}) {
		t.Errorf("changes = %v", e.changes)
	}

	for _, bad := range []Settings{
		{BaseCurrency: "eur", RefreshIntervalSeconds: 5, Theme: "dark"},
		{BaseCurrency: "EURO", RefreshIntervalSeconds: 5, Theme: "dark"},
		{BaseCurrency: "USD", RefreshIntervalSeconds: 1, Theme: "dark"},
		{BaseCurrency: "USD", RefreshIntervalSeconds: 5, Theme: "neon"},
	} {
		if _, err := e.settings.Update(ctx, bad); !errors.Is(err, ErrValidation) {
			t.Errorf("Update(%+v) err = %v, want validation", bad, err)
		}
	}
	if got, _ := e.settings.Get(ctx); got != want {
		t.Errorf("invalid updates changed settings: %+v", got)
	}
}

func TestWatchlists(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	tech, err := e.watchlists.Create(ctx, "  Tech   stocks ")
	if err != nil || tech.Name != "Tech stocks" {
		t.Fatalf("Create = %+v, %v", tech, err)
	}
	crypto, _ := e.watchlists.Create(ctx, "Crypto")

	_, err = e.watchlists.Create(ctx, "tech STOCKS")
	mustErrIs(t, err, ErrValidation) // names are unique case-insensitively
	_, err = e.watchlists.Create(ctx, "   ")
	mustErrIs(t, err, ErrValidation)

	// Add symbols: verified once, then served from the symbols table.
	for _, s := range []string{"msft", "AAPL", "sap.de"} {
		if _, err := e.watchlists.AddSymbol(ctx, tech.ID, s); err != nil {
			t.Fatalf("AddSymbol(%s): %v", s, err)
		}
	}
	if _, err := e.watchlists.AddSymbol(ctx, tech.ID, "AAPL"); err != nil {
		t.Fatalf("re-adding is a no-op: %v", err)
	}
	if e.lookup.verifyCalls != 3 {
		t.Errorf("verify calls = %d, want 3 (cached after first add)", e.lookup.verifyCalls)
	}
	e.lookup.offline = true
	if _, err := e.watchlists.AddSymbol(ctx, crypto.ID, "AAPL"); err != nil {
		t.Errorf("known symbol should be addable offline: %v", err)
	}
	if _, err := e.watchlists.AddSymbol(ctx, crypto.ID, "BTC.CB"); err == nil || !strings.Contains(err.Error(), "check your connection") {
		t.Errorf("unknown symbol offline: err = %v", err)
	}
	e.lookup.offline = false
	_, err = e.watchlists.AddSymbol(ctx, crypto.ID, "NOPE")
	mustErrIs(t, err, ErrValidation)
	_, err = e.watchlists.AddSymbol(ctx, 999, "AAPL")
	mustErrIs(t, err, ErrNotFound)

	w, _ := e.watchlists.Get(ctx, tech.ID)
	if got := symbolsOf(w); !reflect.DeepEqual(got, []string{"MSFT", "AAPL", "SAP.DE"}) {
		t.Errorf("items = %v", got)
	}
	if w.Items[2].Currency != "EUR" || w.Items[2].Name != "SAP SE" {
		t.Errorf("item metadata missing: %+v", w.Items[2])
	}

	if err := e.watchlists.ReorderSymbols(ctx, tech.ID, []string{"sap.de", "MSFT", "AAPL"}); err != nil {
		t.Fatal(err)
	}
	w, _ = e.watchlists.Get(ctx, tech.ID)
	if got := symbolsOf(w); !reflect.DeepEqual(got, []string{"SAP.DE", "MSFT", "AAPL"}) {
		t.Errorf("after reorder = %v", got)
	}
	mustErrIs(t, e.watchlists.ReorderSymbols(ctx, tech.ID, []string{"MSFT", "AAPL"}), ErrValidation)
	mustErrIs(t, e.watchlists.ReorderSymbols(ctx, tech.ID, []string{"MSFT", "AAPL", "AAPL"}), ErrValidation)

	if err := e.watchlists.RemoveSymbol(ctx, tech.ID, "msft"); err != nil {
		t.Fatal(err)
	}
	mustErrIs(t, e.watchlists.RemoveSymbol(ctx, tech.ID, "MSFT"), ErrNotFound)

	// List order and reorder.
	if err := e.watchlists.Reorder(ctx, []int64{crypto.ID, tech.ID}); err != nil {
		t.Fatal(err)
	}
	lists, _ := e.watchlists.List(ctx)
	if len(lists) != 2 || lists[0].ID != crypto.ID || len(lists[1].Items) != 2 {
		t.Errorf("List = %+v", lists)
	}
	mustErrIs(t, e.watchlists.Reorder(ctx, []int64{tech.ID}), ErrValidation)

	if err := e.watchlists.Rename(ctx, crypto.ID, "Coins"); err != nil {
		t.Fatal(err)
	}
	mustErrIs(t, e.watchlists.Rename(ctx, crypto.ID, "TECH STOCKS"), ErrValidation)
	mustErrIs(t, e.watchlists.Rename(ctx, 999, "x"), ErrNotFound)

	if err := e.watchlists.Delete(ctx, tech.ID); err != nil {
		t.Fatal(err)
	}
	mustErrIs(t, e.watchlists.Delete(ctx, tech.ID), ErrNotFound)
	var items int
	e.db.SQL.QueryRow("SELECT count(*) FROM watchlist_items WHERE watchlist_id = ?", tech.ID).Scan(&items)
	if items != 0 {
		t.Errorf("items not cascaded on delete: %d", items)
	}

	for _, c := range e.changes {
		if c != ChangeWatchlists {
			t.Errorf("unexpected change %q", c)
		}
	}
	if len(e.changes) == 0 {
		t.Error("no change notifications")
	}
}

func TestPortfoliosAndLots(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	p, err := e.portfolios.Create(ctx, "Retirement")
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.portfolios.Create(ctx, "retirement")
	mustErrIs(t, err, ErrValidation)

	lot, err := e.portfolios.AddLot(ctx, p.ID, LotInput{
		Symbol: "sap.de", Quantity: "10.50", UnitCost: "1,100.00", FixedCost: "", AcquiredOn: "2024-03-15", Notes: "  first buy ",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Lot{ID: lot.ID, PortfolioID: p.ID, Symbol: "SAP.DE", Name: "SAP SE", Currency: "EUR",
		Quantity: "10.5", UnitCost: "1100", FixedCost: "0", AcquiredOn: "2024-03-15", Notes: "first buy"}
	if lot != want {
		t.Errorf("AddLot = %+v\nwant     %+v", lot, want)
	}

	if _, err := e.portfolios.AddLot(ctx, p.ID, LotInput{Symbol: "AAPL", Quantity: "5", UnitCost: "150", FixedCost: "4.95"}); err != nil {
		t.Fatal(err)
	}

	bad := []LotInput{
		{Symbol: "", Quantity: "1", UnitCost: "1"},
		{Symbol: "AAPL", Quantity: "0", UnitCost: "1"},
		{Symbol: "AAPL", Quantity: "-1", UnitCost: "1"},
		{Symbol: "AAPL", Quantity: "1", UnitCost: ""},
		{Symbol: "AAPL", Quantity: "1", UnitCost: "1", FixedCost: "x"},
		{Symbol: "AAPL", Quantity: "1", UnitCost: "1", AcquiredOn: "15/03/2024"},
		{Symbol: "AAPL", Quantity: "1", UnitCost: "1", AcquiredOn: "2027-01-01"}, // future
		{Symbol: "NOPE", Quantity: "1", UnitCost: "1"},
	}
	for _, in := range bad {
		if _, err := e.portfolios.AddLot(ctx, p.ID, in); !errors.Is(err, ErrValidation) {
			t.Errorf("AddLot(%+v) err = %v, want validation", in, err)
		}
	}
	_, err = e.portfolios.AddLot(ctx, 999, LotInput{Symbol: "AAPL", Quantity: "1", UnitCost: "1"})
	mustErrIs(t, err, ErrNotFound)

	updated, err := e.portfolios.UpdateLot(ctx, lot.ID, LotInput{Symbol: "SAP.DE", Quantity: "12", UnitCost: "1050", FixedCost: "9.90"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Quantity != "12" || updated.FixedCost != "9.9" || updated.AcquiredOn != "" || updated.Currency != "EUR" {
		t.Errorf("UpdateLot = %+v", updated)
	}
	_, err = e.portfolios.UpdateLot(ctx, 999, LotInput{Symbol: "AAPL", Quantity: "1", UnitCost: "1"})
	mustErrIs(t, err, ErrNotFound)

	got, err := e.portfolios.Get(ctx, p.ID)
	if err != nil || len(got.Lots) != 2 {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	list, _ := e.portfolios.List(ctx)
	if len(list) != 1 || list[0].LotCount != 2 {
		t.Errorf("List = %+v", list)
	}

	// Tracked symbols = watchlist items ∪ lots (what the quote engine follows).
	w, _ := e.watchlists.Create(ctx, "Watch")
	e.watchlists.AddSymbol(ctx, w.ID, "MSFT")
	e.watchlists.AddSymbol(ctx, w.ID, "AAPL")
	tracked, _ := e.db.ListTrackedSymbols(ctx)
	if !reflect.DeepEqual(tracked, []string{"AAPL", "MSFT", "SAP.DE"}) {
		t.Errorf("tracked = %v", tracked)
	}

	if err := e.portfolios.DeleteLot(ctx, lot.ID); err != nil {
		t.Fatal(err)
	}
	mustErrIs(t, e.portfolios.DeleteLot(ctx, lot.ID), ErrNotFound)

	if err := e.portfolios.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	var lots int
	e.db.SQL.QueryRow("SELECT count(*) FROM lots").Scan(&lots)
	if lots != 0 {
		t.Errorf("lots not cascaded on portfolio delete: %d", lots)
	}
	_, err = e.portfolios.Get(ctx, p.ID)
	mustErrIs(t, err, ErrNotFound)
}

func TestSymbolSearch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	res, err := e.symbols.Search(ctx, "apple")
	if err != nil || len(res) != 1 || res[0].Symbol != "AAPL" {
		t.Errorf("Search(apple) = %+v, %v", res, err)
	}
	res, _ = e.symbols.Search(ctx, "btc.cb")
	if len(res) != 1 || res[0].Symbol != "BTC.CB" || res[0].Exchange != "Coinbase" {
		t.Errorf("Search(btc.cb) = %+v", res)
	}
	res, _ = e.symbols.Search(ctx, "nope.cb")
	if len(res) != 0 {
		t.Errorf("Search(nope.cb) = %+v", res)
	}
	info, err := e.symbols.Resolve(ctx, "msft")
	if err != nil || info.Name != "Microsoft" {
		t.Errorf("Resolve = %+v, %v", info, err)
	}
}

func symbolsOf(w Watchlist) []string {
	out := make([]string, len(w.Items))
	for i, it := range w.Items {
		out[i] = it.Symbol
	}
	return out
}
