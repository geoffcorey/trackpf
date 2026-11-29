package market

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestYahooDaily(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/NOPE"):
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found"}}}`))
		case strings.HasSuffix(r.URL.Path, "/SAP.DE"):
			if r.URL.Query().Get("interval") != "1d" || r.URL.Query().Get("period1") == "" {
				t.Errorf("unexpected query %s", r.URL.RawQuery)
			}
			// 3 days at 08:00 UTC (09:00 Berlin), one null close, and a repeated live bar for day 3.
			w.Write([]byte(`{"chart":{"result":[{"meta":{"currency":"EUR","gmtoffset":3600,"chartPreviousClose":180},
				"timestamp":[1795420800,1795507200,1795593600,1795600000],
				"indicators":{"quote":[{"close":[186.34,null,189.82,190.5]}]}}],"error":null}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	l := NewLookup(nil, Endpoints{YahooChartURL: srv.URL, YahooSearchURL: srv.URL})

	s, err := l.Daily(context.Background(), "sap.de", time.Now().AddDate(0, 0, -5))
	if err != nil {
		t.Fatal(err)
	}
	if s.Currency != "EUR" || len(s.Bars) != 2 {
		t.Fatalf("series = %+v", s)
	}
	if s.Bars[0].Day != "2026-11-23" || s.Bars[0].Close != 186.34 {
		t.Errorf("bar 0 = %+v", s.Bars[0])
	}
	if s.Bars[1].Day != "2026-11-25" || s.Bars[1].Close != 190.5 {
		t.Errorf("live bar should replace same-day bar: %+v", s.Bars[1])
	}

	if _, err := l.Daily(context.Background(), "NOPE", time.Now()); !errors.Is(err, ErrSymbolNotFound) {
		t.Errorf("NOPE: err = %v", err)
	}
}

func TestCoinbaseCandlesPaging(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.HasSuffix(r.URL.Path, "/products/BTC-USD/candles") || r.URL.Query().Get("granularity") != "86400" {
			t.Errorf("unexpected request %s", r.URL)
		}
		end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		start, _ := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
		// Newest first; one candle per day in [start, end); overlap one day with previous page.
		var rows []string
		for d := end.Truncate(24 * time.Hour); !d.Before(start.Add(-24 * time.Hour).Truncate(24 * time.Hour)); d = d.Add(-24 * time.Hour) {
			if d.Before(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)) {
				break // product listed 2025-01-01
			}
			rows = append(rows, `[`+itoa(d.Unix())+`,1,2,1.5,`+itoa(int64(d.YearDay()))+`,10]`)
		}
		w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
	}))
	defer srv.Close()
	l := NewLookup(nil, Endpoints{CoinbaseExchangeURL: srv.URL, YahooSearchURL: srv.URL})

	from := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	s, err := l.coinbaseCandles(context.Background(), "BTC-USD", 86400, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if calls < 2 {
		t.Errorf("expected paging, got %d call(s)", calls)
	}
	if s.Bars[0].Day != "2025-01-01" {
		t.Errorf("first bar = %+v (listing date)", s.Bars[0])
	}
	for i := 1; i < len(s.Bars); i++ {
		if s.Bars[i].Time <= s.Bars[i-1].Time {
			t.Fatalf("bars not strictly ascending/deduplicated at %d: %v %v", i, s.Bars[i-1], s.Bars[i])
		}
	}
	if last := s.Bars[len(s.Bars)-1]; last.Day != "2026-01-10" {
		t.Errorf("last bar = %+v", last)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
