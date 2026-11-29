package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	c "trackpf/internal/ticker/common"
)

// Bar is one closing price. Day is the trading date (YYYY-MM-DD) in the
// exchange's timezone for daily bars; Time is unix seconds.
type Bar struct {
	Time  int64   `json:"t"`
	Day   string  `json:"-"`
	Close float64 `json:"c"`
}

// Series is a symbol's price history.
type Series struct {
	Currency  string
	PrevClose float64 // previous session close (intraday series only)
	Bars      []Bar   // oldest first
}

const (
	coinbaseExchangeURL = "https://api.exchange.coinbase.com"
	coinbaseMaxCandles  = 300
)

// Daily returns daily closes for symbol from `from` until today.
func (l *Lookup) Daily(ctx context.Context, symbol string, from time.Time) (Series, error) {
	source, sourceSymbol := ResolveSymbol(symbol)
	if source == c.QuoteSourceCoinbase {
		return l.coinbaseCandles(ctx, sourceSymbol, 86400, from, time.Now())
	}
	return l.yahooChart(ctx, sourceSymbol, url.Values{
		"period1":  {strconv.FormatInt(from.Unix(), 10)},
		"period2":  {strconv.FormatInt(time.Now().Add(24*time.Hour).Unix(), 10)},
		"interval": {"1d"},
	})
}

// Intraday returns 5-minute closes for the current/most recent session
// (crypto: the last 24 hours).
func (l *Lookup) Intraday(ctx context.Context, symbol string) (Series, error) {
	source, sourceSymbol := ResolveSymbol(symbol)
	if source == c.QuoteSourceCoinbase {
		now := time.Now()
		s, err := l.coinbaseCandles(ctx, sourceSymbol, 300, now.Add(-24*time.Hour), now)
		if err == nil && len(s.Bars) > 0 {
			s.PrevClose = s.Bars[0].Close
		}
		return s, err
	}
	return l.yahooChart(ctx, sourceSymbol, url.Values{"range": {"1d"}, "interval": {"5m"}})
}

type yahooChartResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Currency           string  `json:"currency"`
				GMTOffset          int64   `json:"gmtoffset"`
				ChartPreviousClose float64 `json:"chartPreviousClose"`
				PreviousClose      float64 `json:"previousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

func (l *Lookup) yahooChart(ctx context.Context, symbol string, params url.Values) (Series, error) {
	u := l.chartURL + "/" + url.PathEscape(symbol) + "?" + params.Encode()
	var body yahooChartResponse
	if err := l.getJSON(ctx, u, &body); err != nil {
		return Series{}, fmt.Errorf("chart %s: %w", symbol, err)
	}
	if body.Chart.Error != nil {
		if body.Chart.Error.Code == "Not Found" {
			return Series{}, fmt.Errorf("chart %s: %w", symbol, ErrSymbolNotFound)
		}
		return Series{}, fmt.Errorf("chart %s: %s", symbol, body.Chart.Error.Description)
	}
	if len(body.Chart.Result) == 0 {
		return Series{}, fmt.Errorf("chart %s: %w", symbol, ErrSymbolNotFound)
	}
	r := body.Chart.Result[0]
	s := Series{Currency: r.Meta.Currency, PrevClose: r.Meta.PreviousClose}
	if s.PrevClose == 0 {
		s.PrevClose = r.Meta.ChartPreviousClose
	}
	var closes []*float64
	if len(r.Indicators.Quote) > 0 {
		closes = r.Indicators.Quote[0].Close
	}
	for i, ts := range r.Timestamp {
		if i >= len(closes) || closes[i] == nil || *closes[i] == 0 {
			continue // Yahoo pads with nulls for missing intervals
		}
		day := time.Unix(ts+r.Meta.GMTOffset, 0).UTC().Format(time.DateOnly)
		// Daily data occasionally repeats the current day (live bar); keep the latest.
		if n := len(s.Bars); n > 0 && s.Bars[n-1].Day == day && params.Get("interval") == "1d" {
			s.Bars[n-1] = Bar{Time: ts, Day: day, Close: *closes[i]}
			continue
		}
		s.Bars = append(s.Bars, Bar{Time: ts, Day: day, Close: *closes[i]})
	}
	return s, nil
}

// coinbaseCandles pages through Coinbase Exchange candles (max 300 per call).
// Response rows: [time, low, high, open, close, volume], newest first.
func (l *Lookup) coinbaseCandles(ctx context.Context, product string, granularity int64, from, to time.Time) (Series, error) {
	step := time.Duration(granularity*coinbaseMaxCandles) * time.Second
	seen := map[int64]bool{}
	var bars []Bar
	for end := to; end.After(from); end = end.Add(-step) {
		start := end.Add(-step)
		if start.Before(from) {
			start = from
		}
		q := url.Values{
			"granularity": {strconv.FormatInt(granularity, 10)},
			"start":       {start.UTC().Format(time.RFC3339)},
			"end":         {end.UTC().Format(time.RFC3339)},
		}
		var rows [][]float64
		u := l.coinbaseExchangeURL + "/products/" + url.PathEscape(product) + "/candles?" + q.Encode()
		if err := l.getJSON(ctx, u, &rows); err != nil {
			return Series{}, fmt.Errorf("candles %s: %w", product, err)
		}
		if len(rows) == 0 {
			break // before the product was listed
		}
		for _, r := range rows {
			if len(r) < 5 || seen[int64(r[0])] {
				continue
			}
			ts := int64(r[0])
			seen[ts] = true
			bars = append(bars, Bar{Time: ts, Day: time.Unix(ts, 0).UTC().Format(time.DateOnly), Close: r[4]})
		}
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].Time < bars[j].Time })
	return Series{Currency: "USD", Bars: bars}, nil
}

func (l *Lookup) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")
	resp, err := l.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrSymbolNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
