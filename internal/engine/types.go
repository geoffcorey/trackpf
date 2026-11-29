package engine

// Types sent to the UI (Wails generates TypeScript for them).

// MarketState summarizes a quote's trading session.
//   - "open":     regular session
//   - "extended": pre-market or after-hours, price reflects the extended session
//   - "closed":   no active session; price is the last close
type MarketState = string

const (
	MarketOpen     MarketState = "open"
	MarketExtended MarketState = "extended"
	MarketClosed   MarketState = "closed"
)

// Quote is a live price in the instrument's own trading currency.
type Quote struct {
	Symbol        string      `json:"symbol"`
	Name          string      `json:"name"`
	Currency      string      `json:"currency"`
	Price         float64     `json:"price"`
	Change        float64     `json:"change"`
	ChangePercent float64     `json:"changePercent"`
	PrevClose     float64     `json:"prevClose"`
	Open          float64     `json:"open"`
	DayHigh       float64     `json:"dayHigh"`
	DayLow        float64     `json:"dayLow"`
	High52        float64     `json:"high52"`
	Low52         float64     `json:"low52"`
	Volume        float64     `json:"volume"`
	MarketCap     float64     `json:"marketCap"`
	MarketState   MarketState `json:"marketState"`
	UpdatedAt     int64       `json:"updatedAt"` // unix ms when trackpf received it
}

// Position is a holding valued in the base currency.
type Position struct {
	Symbol             string      `json:"symbol"`
	Name               string      `json:"name"`
	Quantity           float64     `json:"quantity"`
	Price              float64     `json:"price"` // per unit, base currency
	Value              float64     `json:"value"`
	Cost               float64     `json:"cost"`
	UnitCost           float64     `json:"unitCost"`
	DayChange          float64     `json:"dayChange"`
	DayChangePercent   float64     `json:"dayChangePercent"`
	TotalChange        float64     `json:"totalChange"`
	TotalChangePercent float64     `json:"totalChangePercent"`
	Weight             float64     `json:"weight"`     // % of portfolio value
	AssetClass         string      `json:"assetClass"` // "stock", "etf", "crypto", ... from symbol metadata
	Currency           string      `json:"currency"`
	MarketState        MarketState `json:"marketState"`
}

// Valuation is a portfolio (or all portfolios combined, ID 0) in the base currency.
type Valuation struct {
	PortfolioID        int64      `json:"portfolioId"`
	Currency           string     `json:"currency"`
	Value              float64    `json:"value"`
	Cost               float64    `json:"cost"`
	DayChange          float64    `json:"dayChange"`
	DayChangePercent   float64    `json:"dayChangePercent"`
	TotalChange        float64    `json:"totalChange"`
	TotalChangePercent float64    `json:"totalChangePercent"`
	Positions          []Position `json:"positions"`
	// Complete is false until every held symbol has a quote and an FX rate to
	// the base currency; totals are not meaningful until then.
	Complete bool `json:"complete"`
	// Pending lists symbols still waiting for a quote or FX rate.
	Pending []string `json:"pending"`
}

// Valuations is the payload of the "valuations" event.
type Valuations struct {
	Total      Valuation   `json:"total"`
	Portfolios []Valuation `json:"portfolios"`
}

// Status describes the engine for the UI's status indicator.
type Status struct {
	Running      bool   `json:"running"`
	Symbols      int    `json:"symbols"`
	LastUpdateAt int64  `json:"lastUpdateAt"` // unix ms of the latest quote, 0 if none
	LastError    string `json:"lastError"`
	LastErrorAt  int64  `json:"lastErrorAt"`
}

// Snapshot is everything the UI needs for an initial render.
type Snapshot struct {
	Quotes     []Quote    `json:"quotes"`
	Valuations Valuations `json:"valuations"`
	Status     Status     `json:"status"`
}

// Event names and payloads emitted to the UI.
const (
	EventQuotes     = "quotes"     // []Quote: quotes that changed since the last event
	EventValuations = "valuations" // Valuations
	EventStatus     = "engine:status"
)
