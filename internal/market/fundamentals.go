package market

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	c "trackpf/internal/ticker/common"
)

// Fundamentals are valuation and dividend figures for a symbol. Nil means
// Yahoo doesn't report the figure (e.g. no earnings, no dividend, crypto).
type Fundamentals struct {
	Currency       string   `json:"currency"`       // of EPS and dividend amount
	PE             *float64 `json:"pe"`             // trailing twelve months
	PEG            *float64 `json:"peg"`            // trailing P/E ÷ expected earnings growth
	Beta           *float64 `json:"beta"`           // 5-year monthly vs. the market
	EPS            *float64 `json:"eps"`            // trailing twelve months, per share
	PS             *float64 `json:"ps"`             // price ÷ trailing twelve-month sales
	DividendYield  *float64 `json:"dividendYield"`  // percent, e.g. 2.95
	DividendRate   *float64 `json:"dividendRate"`   // annual amount per share
	ExDividendDate string   `json:"exDividendDate"` // YYYY-MM-DD, "" if unknown
}

// fundamentalsTTL bounds reuse of fetched fundamentals; they change at most
// daily (price-based ratios) or quarterly (earnings, dividends).
const fundamentalsTTL = 6 * time.Hour

// Fundamentals returns valuation and dividend figures for symbol. Coinbase
// symbols have none. Results are cached for a few hours.
func (l *Lookup) Fundamentals(ctx context.Context, symbol string) (Fundamentals, error) {
	symbol = NormalizeSymbol(symbol)
	source, sourceSymbol := ResolveSymbol(symbol)
	if source != c.QuoteSourceYahoo {
		return Fundamentals{}, nil
	}
	key := "fundamentals:" + symbol
	var f Fundamentals
	if l.cache != nil && l.cache.Get(key, &f) {
		return f, nil
	}

	var resp yahooQuoteSummary
	err := l.yahooGet(ctx, "/v10/finance/quoteSummary/"+url.PathEscape(sourceSymbol),
		url.Values{"modules": {"summaryDetail,defaultKeyStatistics,calendarEvents"}}, &resp)
	if err != nil {
		return Fundamentals{}, fmt.Errorf("fundamentals for %s: %w", symbol, err)
	}
	if len(resp.QuoteSummary.Result) == 0 {
		return Fundamentals{}, fmt.Errorf("fundamentals for %s: %w", symbol, ErrSymbolNotFound)
	}
	f = resp.QuoteSummary.Result[0].fundamentals()

	// Yahoo's defaultKeyStatistics.pegRatio is usually empty; its statistics
	// page reads the trailing PEG from the fundamentals timeseries. Best effort.
	if f.PEG == nil {
		f.PEG = l.trailingPEG(ctx, sourceSymbol)
	}

	if l.cache != nil {
		l.cache.Set(key, f, fundamentalsTTL)
	}
	return f, nil
}

func (l *Lookup) trailingPEG(ctx context.Context, sourceSymbol string) *float64 {
	now := time.Now()
	var resp yahooTimeseries
	err := l.yahooGet(ctx, "/ws/fundamentals-timeseries/v1/finance/timeseries/"+url.PathEscape(sourceSymbol), url.Values{
		"symbol":  {sourceSymbol},
		"type":    {"trailingPegRatio"},
		"period1": {strconv.FormatInt(now.AddDate(0, -3, 0).Unix(), 10)},
		"period2": {strconv.FormatInt(now.Unix(), 10)},
	}, &resp)
	if err != nil {
		return nil
	}
	var latest *float64
	latestDate := ""
	for _, r := range resp.Timeseries.Result {
		for _, p := range r.TrailingPegRatio {
			if p != nil && p.ReportedValue.Raw != nil && p.AsOfDate >= latestDate {
				latest, latestDate = p.ReportedValue.Raw, p.AsOfDate
			}
		}
	}
	return latest
}

// yahooGet runs an authenticated Yahoo request. The UnaryAPI keeps session
// state without locking, so calls are serialized.
func (l *Lookup) yahooGet(ctx context.Context, path string, params url.Values, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.yahooMu.Lock()
	defer l.yahooMu.Unlock()
	return l.yahoo.GetJSON(path, params, out)
}

// yahooValue is Yahoo's {raw, fmt} number; an empty object means "not reported".
type yahooValue struct {
	Raw *float64 `json:"raw"`
}

type yahooQuoteSummary struct {
	QuoteSummary struct {
		Result []yahooSummaryResult `json:"result"`
	} `json:"quoteSummary"`
}

type yahooSummaryResult struct {
	SummaryDetail struct {
		Currency                    string     `json:"currency"`
		TrailingPE                  yahooValue `json:"trailingPE"`
		Beta                        yahooValue `json:"beta"`
		PriceToSales                yahooValue `json:"priceToSalesTrailing12Months"`
		DividendRate                yahooValue `json:"dividendRate"`
		DividendYield               yahooValue `json:"dividendYield"`
		Yield                       yahooValue `json:"yield"` // funds/ETFs report this instead of dividendYield
		TrailingAnnualDividendRate  yahooValue `json:"trailingAnnualDividendRate"`
		TrailingAnnualDividendYield yahooValue `json:"trailingAnnualDividendYield"`
		ExDividendDate              yahooValue `json:"exDividendDate"` // unix seconds
	} `json:"summaryDetail"`
	DefaultKeyStatistics struct {
		PegRatio    yahooValue `json:"pegRatio"`
		TrailingEps yahooValue `json:"trailingEps"`
		Beta        yahooValue `json:"beta"`
		Beta3Year   yahooValue `json:"beta3Year"` // funds
	} `json:"defaultKeyStatistics"`
	CalendarEvents struct {
		ExDividendDate yahooValue `json:"exDividendDate"`
	} `json:"calendarEvents"`
}

func (r yahooSummaryResult) fundamentals() Fundamentals {
	sd, ks := r.SummaryDetail, r.DefaultKeyStatistics
	f := Fundamentals{
		Currency:      sd.Currency,
		PE:            sd.TrailingPE.Raw,
		PEG:           ks.PegRatio.Raw,
		Beta:          firstValue(sd.Beta, ks.Beta, ks.Beta3Year),
		EPS:           ks.TrailingEps.Raw,
		PS:            sd.PriceToSales.Raw,
		DividendRate:  firstPositive(sd.DividendRate, sd.TrailingAnnualDividendRate),
		DividendYield: firstPositive(sd.DividendYield, sd.Yield, sd.TrailingAnnualDividendYield),
	}
	if f.DividendYield != nil {
		pct := *f.DividendYield * 100 // Yahoo reports a fraction
		f.DividendYield = &pct
	}
	// A stale ex-date lingers after a company stops paying; only show it with a dividend.
	if ex := firstValue(sd.ExDividendDate, r.CalendarEvents.ExDividendDate); ex != nil && *ex > 0 && f.DividendRate != nil {
		f.ExDividendDate = time.Unix(int64(*ex), 0).UTC().Format(time.DateOnly)
	}
	return f
}

type yahooTimeseries struct {
	Timeseries struct {
		Result []struct {
			TrailingPegRatio []*struct {
				AsOfDate      string     `json:"asOfDate"`
				ReportedValue yahooValue `json:"reportedValue"`
			} `json:"trailingPegRatio"`
		} `json:"result"`
	} `json:"timeseries"`
}

func firstValue(vs ...yahooValue) *float64 {
	for _, v := range vs {
		if v.Raw != nil {
			return v.Raw
		}
	}
	return nil
}

// firstPositive skips zero dividends, which Yahoo reports for non-payers
// (and sometimes for funds that report the trailing figure instead).
func firstPositive(vs ...yahooValue) *float64 {
	for _, v := range vs {
		if v.Raw != nil && *v.Raw > 0 {
			return v.Raw
		}
	}
	return nil
}
