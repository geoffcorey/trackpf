package market

import (
	"log"

	c "trackpf/internal/ticker/common"
	"trackpf/internal/ticker/monitor"
)

// Endpoints are the upstream APIs. Production values match ticker's defaults;
// tests point them at httptest servers.
type Endpoints struct {
	YahooBaseURL           string
	YahooSessionRootURL    string
	YahooSessionCrumbURL   string
	YahooSessionConsentURL string
	YahooSearchURL         string
	YahooChartURL          string
	CoinbaseBaseURL        string
	CoinbaseStreamingURL   string
	CoinbaseExchangeURL    string // public candles API (history)
}

// DefaultEndpoints returns ticker's production endpoints.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		YahooBaseURL:           "https://query1.finance.yahoo.com",
		YahooSessionRootURL:    "https://finance.yahoo.com",
		YahooSessionCrumbURL:   "https://query2.finance.yahoo.com",
		YahooSessionConsentURL: "https://consent.yahoo.com",
		YahooSearchURL:         "https://query2.finance.yahoo.com/v1/finance/search",
		YahooChartURL:          "https://query2.finance.yahoo.com/v8/finance/chart",
		CoinbaseBaseURL:        "https://api.coinbase.com",
		CoinbaseStreamingURL:   "wss://ws-feed.exchange.coinbase.com",
		CoinbaseExchangeURL:    coinbaseExchangeURL,
	}
}

// MonitorConfig configures NewMonitor.
type MonitorConfig struct {
	RefreshIntervalSeconds int    // Yahoo/Coinbase polling interval; Coinbase spot also streams
	BaseCurrency           string // ISO code quotes carry FX rates into, e.g. "USD"
	Cache                  c.Cache
	Logger                 *log.Logger
	Endpoints              Endpoints // zero value → DefaultEndpoints()
}

// NewMonitor builds ticker's multi-source monitor. Call SetOnUpdate, Start,
// then SetAssetGroup; Stop on shutdown.
func NewMonitor(cfg MonitorConfig) (*monitor.Monitor, error) {
	ep := cfg.Endpoints
	if ep == (Endpoints{}) {
		ep = DefaultEndpoints()
	}
	if cfg.RefreshIntervalSeconds <= 0 {
		cfg.RefreshIntervalSeconds = 5
	}
	if cfg.BaseCurrency == "" {
		cfg.BaseCurrency = "USD"
	}
	return monitor.NewMonitor(monitor.ConfigMonitor{
		RefreshInterval: cfg.RefreshIntervalSeconds,
		TargetCurrency:  cfg.BaseCurrency,
		Logger:          cfg.Logger,
		Cache:           cfg.Cache,
		ConfigMonitorPriceCoinbase: monitor.ConfigMonitorPriceCoinbase{
			BaseURL:      ep.CoinbaseBaseURL,
			StreamingURL: ep.CoinbaseStreamingURL,
		},
		ConfigMonitorsYahoo: monitor.ConfigMonitorsYahoo{
			BaseURL:           ep.YahooBaseURL,
			SessionRootURL:    ep.YahooSessionRootURL,
			SessionCrumbURL:   ep.YahooSessionCrumbURL,
			SessionConsentURL: ep.YahooSessionConsentURL,
		},
	})
}
