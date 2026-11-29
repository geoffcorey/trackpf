package services

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"trackpf/internal/market"
)

const tickerYAML = `
show-summary: true
interval: 10
currency: EUR
watchlist:
  - NET
  - aapl
  - SOL.X        # ticker's Coinbase lookup symbol
  - NOTREAL
lots:
  - symbol: "AAPL"
    quantity: 35.0
    unit_cost: 146.00
  - symbol: "ARKW"
    quantity: 20.0
    unit_cost: 145.35
    fixed_cost: 7.00
groups:
  - name: crypto
    watchlist:
      - BTC-USD
    holdings:            # deprecated alias
      - symbol: SOL.X
        quantity: 17
        unit_cost: 159.10
  - name: ""
    watchlist: [MSFT]
`

func importEnv(t *testing.T) (*env, *ImportService) {
	e := newEnv(t)
	for _, info := range []market.SymbolInfo{
		{Symbol: "NET", Source: "yahoo", Name: "Cloudflare", Currency: "USD"},
		{Symbol: "ARKW", Source: "yahoo", Name: "ARK Next Gen", Currency: "USD"},
		{Symbol: "SOL.CB", Source: "coinbase", Name: "Solana", Currency: "USD"},
		{Symbol: "BTC-USD", Source: "yahoo", Name: "Bitcoin USD", Currency: "USD"},
	} {
		e.lookup.known[info.Symbol] = info
	}
	notify := func(c Change) { e.changes = append(e.changes, c) }
	return e, NewImportService(e.db, e.lookup, notify)
}

func TestImportTickerYAML(t *testing.T) {
	e, imp := importEnv(t)
	ctx := context.Background()
	// Pre-existing watchlist named like a group: should merge, not duplicate.
	e.watchlists.Create(ctx, "Crypto")

	plan, err := imp.PreviewTickerYAML(ctx, tickerYAML)
	if err != nil {
		t.Fatal(err)
	}
	names := func() (w, p []string) {
		for _, x := range plan.Watchlists {
			w = append(w, x.Name)
		}
		for _, x := range plan.Portfolios {
			p = append(p, x.Name)
		}
		return
	}
	w, p := names()
	if !reflect.DeepEqual(w, []string{"Ticker", "crypto", "Group 2"}) || !reflect.DeepEqual(p, []string{"Ticker", "crypto"}) {
		t.Fatalf("watchlists=%v portfolios=%v", w, p)
	}
	if got := plan.Watchlists[0].Symbols; !reflect.DeepEqual(got, []string{"NET", "AAPL", "SOL.CB"}) {
		t.Errorf("ticker watchlist = %v (SOL.X→SOL.CB, NOTREAL dropped)", got)
	}
	if !plan.Watchlists[1].Exists || plan.Watchlists[0].Exists {
		t.Errorf("exists flags: %+v", plan.Watchlists)
	}
	if lots := plan.Portfolios[0].Lots; len(lots) != 2 || lots[1].FixedCost != "7" || lots[0].Quantity != "35" {
		t.Errorf("ticker lots = %+v", lots)
	}
	if plan.Portfolios[1].Lots[0].Symbol != "SOL.CB" {
		t.Errorf("holdings alias / .X mapping: %+v", plan.Portfolios[1].Lots)
	}
	var failed []string
	for _, s := range plan.Symbols {
		if s.Error != "" {
			failed = append(failed, s.Input)
		}
	}
	if !reflect.DeepEqual(failed, []string{"NOTREAL"}) {
		t.Errorf("failed symbols = %v", failed)
	}
	if plan.Settings == nil || plan.Settings.BaseCurrency != "EUR" || plan.Settings.RefreshIntervalSeconds != 10 {
		t.Errorf("settings = %+v", plan.Settings)
	}

	e.changes = nil
	res, err := imp.Apply(ctx, plan, true)
	if err != nil {
		t.Fatal(err)
	}
	want := ImportResult{WatchlistsCreated: 2, PortfoliosCreated: 2, SymbolsAdded: 5, LotsAdded: 3, Skipped: []string{}}
	if !reflect.DeepEqual(res, want) {
		t.Errorf("result = %+v, want %+v", res, want)
	}
	lists, _ := e.watchlists.List(ctx)
	if len(lists) != 3 {
		t.Errorf("watchlists after import = %d (Crypto merged)", len(lists))
	}
	s, _ := e.settings.Get(ctx)
	if s.BaseCurrency != "EUR" || s.RefreshIntervalSeconds != 10 {
		t.Errorf("settings not applied: %+v", s)
	}
	if !reflect.DeepEqual(e.changes, []Change{ChangeSettings, ChangeWatchlists, ChangePortfolios}) {
		t.Errorf("changes = %v", e.changes)
	}
}

func TestImportYAMLErrors(t *testing.T) {
	_, imp := importEnv(t)
	ctx := context.Background()
	for _, bad := range []string{"{{{", "show-summary: true\n", strings.Repeat("x", maxImportBytes+1)} {
		if _, err := imp.PreviewTickerYAML(ctx, bad); err == nil {
			t.Errorf("expected error for %.20q", bad)
		}
	}
}

func TestImportCSV(t *testing.T) {
	e, imp := importEnv(t)
	ctx := context.Background()

	withHeader := "\uFEFFTicker,Shares,Purchase Price,Commission,Trade Date,Notes\n" +
		"aapl,10,$150.00,4.95,3/15/2024,first\n" +
		"SAP.DE,4,\"1,100.50\",,2024-05-01,\n" +
		"MSFT,0,400,,,\n" + // invalid quantity → warning, skipped
		"NOPE,1,1,,,\n" + // unknown symbol → reported, skipped
		"BTC.CB,0.5,30000,,13/45/2024,\n" + // bad date → warning, kept without date
		",,,,,\n"
	plan, err := imp.PreviewCSV(ctx, withHeader, "Brokerage")
	if err != nil {
		t.Fatal(err)
	}
	lots := plan.Portfolios[0].Lots
	if len(lots) != 3 {
		t.Fatalf("lots = %+v", lots)
	}
	if lots[0] != (LotInput{Symbol: "AAPL", Quantity: "10", UnitCost: "150.00", FixedCost: "4.95", AcquiredOn: "2024-03-15", Notes: "first"}) {
		t.Errorf("lot 0 = %+v", lots[0])
	}
	if lots[2].Symbol != "BTC.CB" || lots[2].AcquiredOn != "" {
		t.Errorf("lot 2 = %+v", lots[2])
	}
	if len(plan.Warnings) != 2 {
		t.Errorf("warnings = %v", plan.Warnings)
	}

	res, err := imp.Apply(ctx, plan, false)
	if err != nil || res.LotsAdded != 3 || res.PortfoliosCreated != 1 {
		t.Fatalf("apply = %+v, %v", res, err)
	}
	// Positional (no header) into the same portfolio: merges.
	plan, err = imp.PreviewCSV(ctx, "MSFT,2,300\nAAPL,1,100,0,2025-01-02,top-up\n", "brokerage")
	if err != nil || !plan.Portfolios[0].Exists || len(plan.Portfolios[0].Lots) != 2 {
		t.Fatalf("positional plan = %+v, %v", plan, err)
	}
	res, _ = imp.Apply(ctx, plan, false)
	list, _ := e.portfolios.List(ctx)
	if res.PortfoliosCreated != 0 || len(list) != 1 || list[0].LotCount != 5 {
		t.Errorf("merge: res=%+v list=%+v", res, list)
	}

	if _, err := imp.PreviewCSV(ctx, "Name,Value\nx,1\n", "P"); err == nil {
		t.Error("header without symbol column should fail")
	}
	if _, err := imp.PreviewCSV(ctx, "", "P"); err == nil {
		t.Error("empty file should fail")
	}
	if _, err := imp.PreviewCSV(ctx, "AAPL,1,1\n", " "); err == nil {
		t.Error("blank portfolio name should fail")
	}
}
