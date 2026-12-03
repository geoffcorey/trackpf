//go:build live

// Live end-to-end check against real Yahoo Finance and Coinbase APIs.
// Not part of `make test`; run with `make test-live`.
package market

import (
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"testing"
	"time"

	c "trackpf/internal/ticker/common"
	"trackpf/internal/ticker/monitor"
)

func TestLiveQuotesAndValuation(t *testing.T) {
	ch, store := newTestCache(t)

	m, err := NewMonitor(MonitorConfig{
		RefreshIntervalSeconds: 5,
		BaseCurrency:           "USD",
		Cache:                  ch,
		Logger:                 log.New(os.Stderr, "monitor: ", 0),
	})
	if err != nil {
		t.Fatal(err)
	}

	groupQuotes := make(chan c.AssetGroupQuote, 4)
	if err := m.SetOnUpdate(monitor.ConfigUpdateFns{
		OnUpdateAssetQuote: func(string, c.AssetQuote, int) {},
		OnUpdateAssetGroupQuote: func(q c.AssetGroupQuote, _ int) {
			groupQuotes <- q
		},
	}); err != nil {
		t.Fatal(err)
	}
	m.Start()
	defer m.Stop()

	lots := []c.Lot{
		{Symbol: "AAPL", Quantity: 10, UnitCost: 150},
		{Symbol: "SAP.DE", Quantity: 5, UnitCost: 100}, // EUR → USD conversion
		{Symbol: "BTC.CB", Quantity: 0.01, UnitCost: 30000},
	}
	if err := m.SetAssetGroup(BuildAssetGroup("live", []string{"MSFT"}, lots), 1); err != nil {
		t.Fatal(err)
	}

	// Wait until every symbol has a priced quote (FX rates arrive asynchronously
	// and trigger another group update).
	want := []string{"AAPL", "SAP.DE", "BTC.CB", "MSFT"}
	deadline := time.After(30 * time.Second)
	var quotes map[string]c.AssetQuote
	for {
		select {
		case gq := <-groupQuotes:
			quotes = map[string]c.AssetQuote{}
			for _, q := range gq.AssetQuotes {
				quotes[q.Symbol] = q
			}
			ready := true
			for _, s := range want {
				if quotes[s].QuotePrice.Price <= 0 {
					ready = false
				}
			}
			if ready && quotes["SAP.DE"].Currency.Rate > 0 {
				goto done
			}
		case <-deadline:
			t.Fatalf("timed out waiting for quotes; last: %+v", quotes)
		}
	}
done:
	for _, s := range want {
		q := quotes[s]
		t.Logf("%-7s %-28s %12.2f %s (→%s @ %.4f) %+.2f%%",
			s, q.Name, q.QuotePrice.Price, q.Currency.FromCurrencyCode, q.Currency.ToCurrencyCode, q.Currency.Rate, q.QuotePrice.ChangePercent)
	}

	v := Valuate("USD", lots, quotes)
	if len(v.Assets) != 3 {
		t.Fatalf("valued %d assets, want 3", len(v.Assets))
	}
	for _, a := range v.Assets {
		t.Logf("position %-7s qty %-6g value %10.2f %s cost %10.2f gain %+.2f%% weight %.1f%%",
			a.Symbol, a.Position.Quantity, a.Position.Value, a.Currency.ToCurrencyCode, a.Position.Cost, a.Position.TotalChange.Percent, a.Position.Weight)
		if a.Currency.ToCurrencyCode != "USD" {
			t.Errorf("%s not converted to USD: %s", a.Symbol, a.Currency.ToCurrencyCode)
		}
	}
	t.Logf("summary value %.2f cost %.2f day %+.2f (%+.2f%%) total %+.2f (%+.2f%%)",
		v.Summary.Value, v.Summary.Cost, v.Summary.DayChange.Amount, v.Summary.DayChange.Percent,
		v.Summary.TotalChange.Amount, v.Summary.TotalChange.Percent)

	var cached int
	if err := store.SQL.QueryRow("SELECT count(*) FROM kv_cache").Scan(&cached); err != nil {
		t.Fatal(err)
	}
	if cached == 0 {
		t.Error("expected the Yahoo session/currency lookups to be cached in kv_cache")
	}
	t.Logf("kv_cache entries: %d", cached)
}

func TestLiveLookup(t *testing.T) {
	ch, _ := newTestCache(t)
	l := NewLookup(ch, Endpoints{})
	ctx := t.Context()

	for _, s := range []string{"aapl", "SAP.DE", "VOO", "BTC-USD", "BTC.CB", "EURUSD=X"} {
		info, err := l.Verify(ctx, s)
		if err != nil {
			t.Errorf("Verify(%q): %v", s, err)
			continue
		}
		t.Logf("verify %-9s → %+v", s, info)
		if info.Currency == "" || info.Name == "" {
			t.Errorf("Verify(%q) missing name/currency: %+v", s, info)
		}
	}

	for _, s := range []string{"ZZZZNOTREAL", "NOPECOINXYZ.CB"} {
		if info, err := l.Verify(ctx, s); !errors.Is(err, ErrSymbolNotFound) {
			t.Errorf("Verify(%q) = %+v, %v; want ErrSymbolNotFound", s, info, err)
		} else {
			t.Logf("verify %-9s → %v", s, err)
		}
	}

	results, err := l.Search(ctx, "vanguard s&p", 5)
	if err != nil || len(results) == 0 {
		t.Fatalf("Search: %v, %d results", err, len(results))
	}
	for _, r := range results {
		t.Logf("search → %+v", r)
	}
}

func TestLiveFundamentals(t *testing.T) {
	l := NewLookup(nil, Endpoints{})
	f, err := l.Fundamentals(context.Background(), "KO") // dividend-paying large cap: every figure should be present
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("KO fundamentals: %s", fmtFundamentals(f))
	for name, v := range map[string]*float64{"P/E": f.PE, "Beta": f.Beta, "EPS": f.EPS, "P/S": f.PS, "dividend yield": f.DividendYield, "dividend": f.DividendRate} {
		if v == nil {
			t.Errorf("KO %s missing", name)
		}
	}
	if f.PEG == nil {
		t.Logf("KO PEG missing (Yahoo reports it only intermittently)")
	}
	if f.ExDividendDate == "" {
		t.Errorf("KO ex-dividend date missing")
	}
}

func fmtFundamentals(f Fundamentals) string {
	v := func(p *float64) string {
		if p == nil {
			return "—"
		}
		return strconv.FormatFloat(*p, 'f', 2, 64)
	}
	return "PE=" + v(f.PE) + " PEG=" + v(f.PEG) + " beta=" + v(f.Beta) + " EPS=" + v(f.EPS) + " PS=" + v(f.PS) +
		" yield=" + v(f.DividendYield) + "% div=" + v(f.DividendRate) + " " + f.Currency + " ex=" + f.ExDividendDate
}
