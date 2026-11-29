package market

import (
	"trackpf/internal/ticker/asset"
	c "trackpf/internal/ticker/common"
)

// Valuation is a portfolio's positions and totals in the base currency.
type Valuation struct {
	Assets  []c.Asset
	Summary asset.PositionSummary
}

// Valuate computes positions for lots against the latest quotes, converting
// prices, values and cost basis into baseCurrency using the FX rate each
// quote carries (populated by the monitor for its target currency).
//
// quotes may contain symbols beyond the portfolio's; only symbols held in lots
// are valued. Symbols without a quote yet are omitted until one arrives.
func Valuate(baseCurrency string, lots []c.Lot, quotes map[string]c.AssetQuote) Valuation {
	group := BuildAssetGroup("", nil, lots)

	held := make([]c.AssetQuote, 0, len(group.Lots))
	seen := make(map[string]bool)
	for _, l := range group.Lots {
		if seen[l.Symbol] {
			continue
		}
		seen[l.Symbol] = true
		if q, ok := quotes[l.Symbol]; ok {
			held = append(held, q)
		}
	}

	// ticker reads currency behaviour from its config. trackpf always values
	// everything (prices, positions, summary) in one base currency.
	ctx := c.Context{Config: c.Config{Currency: baseCurrency}}
	assets, summary := asset.GetAssets(ctx, c.AssetGroupQuote{AssetGroup: group, AssetQuotes: held})
	return Valuation{Assets: assets, Summary: summary}
}
