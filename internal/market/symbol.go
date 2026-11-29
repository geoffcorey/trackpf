package market

import (
	"strings"

	c "trackpf/internal/ticker/common"
)

// coinbaseSuffix marks a symbol to be quoted from Coinbase (ticker convention),
// e.g. "BTC.CB" → product "BTC-USD", "BIT-28FEB25-CDE.CB" → futures product.
const coinbaseSuffix = ".CB"

// NormalizeSymbol canonicalizes user input. Quotes come back upper-cased and
// lots are matched to quotes by exact symbol, so stored symbols must be too.
func NormalizeSymbol(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// ResolveSymbol maps a trackpf/ticker symbol to its quote source and the
// symbol that source's API expects. Ported from ticker's cli.getSymbolAndSource,
// minus the ".X" lookup (which needs a remote CSV; Yahoo "BTC-USD" style or
// ".CB" symbols cover the same assets).
func ResolveSymbol(symbol string) (c.QuoteSource, string) {
	s := NormalizeSymbol(symbol)
	if base, ok := strings.CutSuffix(s, coinbaseSuffix); ok && base != "" {
		// Coinbase Derivatives Exchange futures are implicitly USD-denominated.
		if strings.HasSuffix(base, "-CDE") {
			return c.QuoteSourceCoinbase, base
		}
		return c.QuoteSourceCoinbase, base + "-USD"
	}
	return c.QuoteSourceYahoo, s
}

// BuildAssetGroup produces the monitor input for a set of watched symbols and
// lots: de-duplicated, normalized, and split by quote source.
func BuildAssetGroup(name string, watchlist []string, lots []c.Lot) c.AssetGroup {
	seen := make(map[string]bool)
	bySource := make(map[c.QuoteSource]*c.AssetGroupSymbolsBySource)
	var order []c.QuoteSource // deterministic output order

	add := func(symbol string) {
		symbol = NormalizeSymbol(symbol)
		if symbol == "" || seen[symbol] {
			return
		}
		seen[symbol] = true
		source, sourceSymbol := ResolveSymbol(symbol)
		group, ok := bySource[source]
		if !ok {
			group = &c.AssetGroupSymbolsBySource{Source: source}
			bySource[source] = group
			order = append(order, source)
		}
		group.Symbols = append(group.Symbols, sourceSymbol)
	}

	normWatchlist := make([]string, 0, len(watchlist))
	for _, s := range watchlist {
		add(s)
		normWatchlist = append(normWatchlist, NormalizeSymbol(s))
	}
	normLots := make([]c.Lot, 0, len(lots))
	for _, l := range lots {
		add(l.Symbol)
		l.Symbol = NormalizeSymbol(l.Symbol)
		normLots = append(normLots, l)
	}

	group := c.AssetGroup{
		ConfigAssetGroup: c.ConfigAssetGroup{Name: name, Watchlist: normWatchlist, Lots: normLots},
	}
	for _, source := range order {
		group.SymbolsBySource = append(group.SymbolsBySource, *bySource[source])
	}
	return group
}
