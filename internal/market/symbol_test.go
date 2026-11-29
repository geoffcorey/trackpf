package market

import (
	"reflect"
	"testing"

	c "trackpf/internal/ticker/common"
)

func TestResolveSymbol(t *testing.T) {
	tests := []struct {
		in         string
		wantSource c.QuoteSource
		wantSymbol string
	}{
		{"AAPL", c.QuoteSourceYahoo, "AAPL"},
		{" aapl ", c.QuoteSourceYahoo, "AAPL"},
		{"BTC-USD", c.QuoteSourceYahoo, "BTC-USD"},
		{"7203.T", c.QuoteSourceYahoo, "7203.T"},
		{"EURUSD=X", c.QuoteSourceYahoo, "EURUSD=X"},
		{"BTC.CB", c.QuoteSourceCoinbase, "BTC-USD"},
		{"eth.cb", c.QuoteSourceCoinbase, "ETH-USD"},
		{"BIT-28FEB25-CDE.CB", c.QuoteSourceCoinbase, "BIT-28FEB25-CDE"},
		{".CB", c.QuoteSourceYahoo, ".CB"}, // no base symbol: not a Coinbase symbol
	}
	for _, tt := range tests {
		source, symbol := ResolveSymbol(tt.in)
		if source != tt.wantSource || symbol != tt.wantSymbol {
			t.Errorf("ResolveSymbol(%q) = (%v, %q), want (%v, %q)", tt.in, source, symbol, tt.wantSource, tt.wantSymbol)
		}
	}
}

func TestBuildAssetGroup(t *testing.T) {
	g := BuildAssetGroup("all",
		[]string{"aapl", "BTC.CB", "MSFT", "AAPL"},
		[]c.Lot{{Symbol: "msft", Quantity: 1}, {Symbol: "eth.cb", Quantity: 2}, {Symbol: "NVDA", Quantity: 3}},
	)

	want := []c.AssetGroupSymbolsBySource{
		{Source: c.QuoteSourceYahoo, Symbols: []string{"AAPL", "MSFT", "NVDA"}},
		{Source: c.QuoteSourceCoinbase, Symbols: []string{"BTC-USD", "ETH-USD"}},
	}
	if !reflect.DeepEqual(g.SymbolsBySource, want) {
		t.Errorf("SymbolsBySource = %+v, want %+v", g.SymbolsBySource, want)
	}
	if g.Lots[0].Symbol != "MSFT" || g.Lots[1].Symbol != "ETH.CB" {
		t.Errorf("lot symbols not normalized: %+v", g.Lots)
	}
	if g.Watchlist[0] != "AAPL" {
		t.Errorf("watchlist not normalized: %v", g.Watchlist)
	}
}
