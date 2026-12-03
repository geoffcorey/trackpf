package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFundamentals(t *testing.T) {
	var pegRequests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v10/finance/quoteSummary/KO":
			if m := r.URL.Query().Get("modules"); !strings.Contains(m, "summaryDetail") {
				t.Errorf("modules = %q", m)
			}
			// Ex-date 1795000000 = 2026-11-18 UTC; pegRatio empty, so the timeseries is consulted.
			w.Write([]byte(`{"quoteSummary":{"result":[{
				"summaryDetail":{"currency":"USD","trailingPE":{"raw":24.5,"fmt":"24.50"},"beta":{"raw":0.46},
					"priceToSalesTrailing12Months":{"raw":6.7},"dividendRate":{"raw":2.04},"dividendYield":{"raw":0.0295},
					"exDividendDate":{"raw":1795000000}},
				"defaultKeyStatistics":{"pegRatio":{},"trailingEps":{"raw":2.85}},
				"calendarEvents":{}}],"error":null}}`))
		case r.URL.Path == "/ws/fundamentals-timeseries/v1/finance/timeseries/KO":
			pegRequests++
			if r.URL.Query().Get("type") != "trailingPegRatio" {
				t.Errorf("type = %q", r.URL.Query().Get("type"))
			}
			w.Write([]byte(`{"timeseries":{"result":[{"trailingPegRatio":[
				{"asOfDate":"2026-11-01","reportedValue":{"raw":3.1}},null,
				{"asOfDate":"2026-12-01","reportedValue":{"raw":3.4}}]}]}}`))
		case r.URL.Path == "/v10/finance/quoteSummary/SPY":
			// A fund: yield instead of dividendYield, no P/E or EPS, zero dividendRate.
			w.Write([]byte(`{"quoteSummary":{"result":[{
				"summaryDetail":{"currency":"USD","yield":{"raw":0.012},"dividendRate":{"raw":0},
					"trailingAnnualDividendRate":{"raw":7.1},"exDividendDate":{}},
				"defaultKeyStatistics":{"pegRatio":{"raw":1.5},"beta3Year":{"raw":1.0}},
				"calendarEvents":{"exDividendDate":{"raw":1795000000}}}],"error":null}}`))
		case r.URL.Path == "/v10/finance/quoteSummary/NOPAY":
			// Non-payer with a stale ex-date left over from years ago.
			w.Write([]byte(`{"quoteSummary":{"result":[{
				"summaryDetail":{"currency":"USD","dividendRate":{"raw":0},"exDividendDate":{"raw":1500000000}},
				"defaultKeyStatistics":{"pegRatio":{"raw":2}},"calendarEvents":{}}],"error":null}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	l := NewLookup(nil, Endpoints{YahooBaseURL: srv.URL, YahooSearchURL: srv.URL})
	ctx := context.Background()

	f, err := l.Fundamentals(ctx, "ko")
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name string
		got  *float64
		want float64
	}{
		{"PE", f.PE, 24.5}, {"PEG", f.PEG, 3.4}, {"Beta", f.Beta, 0.46}, {"EPS", f.EPS, 2.85},
		{"PS", f.PS, 6.7}, {"DividendRate", f.DividendRate, 2.04}, {"DividendYield", f.DividendYield, 2.95},
	}
	for _, c := range checks {
		if c.got == nil || abs(*c.got-c.want) > 1e-9 {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if f.Currency != "USD" || f.ExDividendDate != "2026-11-18" {
		t.Errorf("currency/ex-date = %q/%q", f.Currency, f.ExDividendDate)
	}
	if pegRequests != 1 {
		t.Errorf("peg requests = %d", pegRequests)
	}

	f, err = l.Fundamentals(ctx, "SPY")
	if err != nil {
		t.Fatal(err)
	}
	if f.PE != nil || f.EPS != nil || f.PEG == nil || *f.PEG != 1.5 || f.Beta == nil || *f.Beta != 1.0 {
		t.Errorf("SPY ratios = %+v", f)
	}
	if f.DividendRate == nil || *f.DividendRate != 7.1 || f.DividendYield == nil || abs(*f.DividendYield-1.2) > 1e-9 {
		t.Errorf("SPY dividend = %v / %v", f.DividendRate, f.DividendYield)
	}
	if f.ExDividendDate != "2026-11-18" {
		t.Errorf("SPY ex-date = %q", f.ExDividendDate)
	}
	if pegRequests != 1 {
		t.Errorf("reported PEG should skip the timeseries; requests = %d", pegRequests)
	}

	f, err = l.Fundamentals(ctx, "NOPAY")
	if err != nil {
		t.Fatal(err)
	}
	if f.DividendRate != nil || f.DividendYield != nil || f.ExDividendDate != "" {
		t.Errorf("non-payer dividend = %+v", f)
	}

	// Coinbase symbols have no fundamentals and make no request.
	if f, err := l.Fundamentals(ctx, "BTC.CB"); err != nil || f != (Fundamentals{}) {
		t.Errorf("BTC.CB = %+v, %v", f, err)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
