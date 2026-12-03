package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	c "trackpf/internal/ticker/common"
	coinbaseUnary "trackpf/internal/ticker/monitor/coinbase/unary"
	yahooUnary "trackpf/internal/ticker/monitor/yahoo/unary"
)

// ErrSymbolNotFound is returned when a quote source has no such instrument.
var ErrSymbolNotFound = errors.New("symbol not found")

// SymbolInfo describes a verified instrument.
type SymbolInfo struct {
	Symbol     string `json:"symbol"` // normalized trackpf symbol, e.g. "AAPL", "BTC.CB"
	Source     string `json:"source"` // "yahoo" | "coinbase"
	Name       string `json:"name"`
	Exchange   string `json:"exchange"`
	Currency   string `json:"currency"`   // trading currency
	AssetClass string `json:"assetClass"` // "stock", "etf", "fund", "crypto", "future", "index", "currency", ""
}

// SearchResult is an autocomplete match.
type SearchResult struct {
	Symbol     string `json:"symbol"`
	Name       string `json:"name"`
	Exchange   string `json:"exchange"`
	AssetClass string `json:"assetClass"`
}

// Lookup verifies symbols and searches for instruments using the same APIs
// the quote monitor uses.
type Lookup struct {
	// UnaryAPI keeps session state (cookies/crumb) without locking; serialize.
	yahooMu   sync.Mutex
	yahoo     *yahooUnary.UnaryAPI
	coinbase  *coinbaseUnary.UnaryAPI
	searchURL string
	chartURL  string
	// coinbaseExchangeURL serves public candles (history); quotes use CoinbaseBaseURL.
	coinbaseExchangeURL string
	http                *http.Client
	cache               c.Cache // may be nil
}

// NewLookup builds a Lookup. cache may be nil; ep zero value → defaults.
func NewLookup(cache c.Cache, ep Endpoints) *Lookup {
	if ep == (Endpoints{}) {
		ep = DefaultEndpoints()
	}
	return &Lookup{
		yahoo: yahooUnary.NewUnaryAPI(yahooUnary.Config{
			BaseURL:           ep.YahooBaseURL,
			SessionRootURL:    ep.YahooSessionRootURL,
			SessionCrumbURL:   ep.YahooSessionCrumbURL,
			SessionConsentURL: ep.YahooSessionConsentURL,
			Cache:             cache,
		}),
		coinbase:            coinbaseUnary.NewUnaryAPI(ep.CoinbaseBaseURL),
		searchURL:           ep.YahooSearchURL,
		chartURL:            ep.YahooChartURL,
		coinbaseExchangeURL: ep.CoinbaseExchangeURL,
		http:                &http.Client{Timeout: 15 * time.Second},
		cache:               cache,
	}
}

// Verify confirms symbol exists at its quote source and returns its metadata.
func (l *Lookup) Verify(ctx context.Context, symbol string) (SymbolInfo, error) {
	symbol = NormalizeSymbol(symbol)
	if symbol == "" {
		return SymbolInfo{}, ErrSymbolNotFound
	}
	source, sourceSymbol := ResolveSymbol(symbol)

	var (
		quotes []c.AssetQuote
		err    error
	)
	switch source {
	case c.QuoteSourceCoinbase:
		quotes, _, err = l.coinbase.GetAssetQuotes([]string{sourceSymbol})
	default:
		l.yahooMu.Lock()
		quotes, _, err = l.yahoo.GetAssetQuotes([]string{sourceSymbol})
		l.yahooMu.Unlock()
	}
	if err != nil {
		return SymbolInfo{}, fmt.Errorf("look up %s: %w", symbol, err)
	}

	var q *c.AssetQuote
	for i := range quotes {
		if NormalizeSymbol(quotes[i].Symbol) == symbol {
			q = &quotes[i]
			break
		}
	}
	// Yahoo answers unknown symbols with an empty result or a zero-price stub.
	if q == nil || (source == c.QuoteSourceYahoo && q.QuotePrice.Price == 0 && q.Name == "") {
		return SymbolInfo{}, fmt.Errorf("%s: %w", symbol, ErrSymbolNotFound)
	}

	info := SymbolInfo{
		Symbol:     symbol,
		Source:     sourceName(source),
		Name:       cleanName(q.Name),
		Exchange:   q.Exchange.Name,
		Currency:   q.Currency.FromCurrencyCode,
		AssetClass: assetClassName(q.Class),
	}
	if source == c.QuoteSourceCoinbase {
		info.Exchange = "Coinbase" // the API reports an opaque code ("CBE")
	}

	// Yahoo's quote shortName is sometimes truncated/padded; the search API
	// has the long name and a finer asset type (ETF vs stock). Best effort.
	if source == c.QuoteSourceYahoo {
		if results, err := l.searchRaw(ctx, symbol, 5); err == nil {
			for _, r := range results {
				if NormalizeSymbol(r.Symbol) == symbol {
					if n := cleanName(firstNonEmpty(r.LongName, r.ShortName)); n != "" {
						info.Name = n
					}
					if r.ExchDisp != "" {
						info.Exchange = r.ExchDisp
					}
					if cls := yahooQuoteType(r.QuoteType); cls != "" {
						info.AssetClass = cls
					}
					break
				}
			}
		}
	}
	return info, nil
}

// Search returns instruments matching query, for autocomplete.
func (l *Lookup) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	raw, err := l.searchRaw(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(raw))
	for _, r := range raw {
		if r.Symbol == "" || !r.IsYahooFinance {
			continue
		}
		out = append(out, SearchResult{
			Symbol:     NormalizeSymbol(r.Symbol),
			Name:       cleanName(firstNonEmpty(r.LongName, r.ShortName)),
			Exchange:   firstNonEmpty(r.ExchDisp, r.Exchange),
			AssetClass: yahooQuoteType(r.QuoteType),
		})
	}
	return out, nil
}

type yahooSearchQuote struct {
	Symbol         string `json:"symbol"`
	ShortName      string `json:"shortname"`
	LongName       string `json:"longname"`
	Exchange       string `json:"exchange"`
	ExchDisp       string `json:"exchDisp"`
	QuoteType      string `json:"quoteType"`
	IsYahooFinance bool   `json:"isYahooFinance"`
}

func (l *Lookup) searchRaw(ctx context.Context, query string, limit int) ([]yahooSearchQuote, error) {
	if limit <= 0 {
		limit = 8
	}
	u, err := url.Parse(l.searchURL)
	if err != nil {
		return nil, err
	}
	v := url.Values{}
	v.Set("q", query)
	v.Set("quotesCount", fmt.Sprint(limit))
	v.Set("newsCount", "0")
	v.Set("listsCount", "0")
	u.RawQuery = v.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")
	resp, err := l.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search: unexpected status %d", resp.StatusCode)
	}
	var body struct {
		Quotes []yahooSearchQuote `json:"quotes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("search: decode: %w", err)
	}
	return body.Quotes, nil
}

func sourceName(s c.QuoteSource) string {
	if s == c.QuoteSourceCoinbase {
		return "coinbase"
	}
	return "yahoo"
}

func assetClassName(cls c.AssetClass) string {
	switch cls {
	case c.AssetClassStock:
		return "stock"
	case c.AssetClassCryptocurrency:
		return "crypto"
	case c.AssetClassFuturesContract:
		return "future"
	case c.AssetClassCurrency:
		return "currency"
	default:
		return ""
	}
}

func yahooQuoteType(t string) string {
	switch strings.ToUpper(t) {
	case "EQUITY":
		return "stock"
	case "ETF":
		return "etf"
	case "MUTUALFUND":
		return "fund"
	case "CRYPTOCURRENCY":
		return "crypto"
	case "FUTURE":
		return "future"
	case "INDEX":
		return "index"
	case "CURRENCY":
		return "currency"
	default:
		return ""
	}
}

// cleanName collapses the runs of padding spaces Yahoo sometimes returns.
func cleanName(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
