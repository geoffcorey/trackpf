package market

import (
	"math"
	"testing"

	c "trackpf/internal/ticker/common"
)

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestValuate(t *testing.T) {
	quotes := map[string]c.AssetQuote{
		// USD stock, base USD: rate 1.
		"AAPL": {
			Symbol:     "AAPL",
			Class:      c.AssetClassStock,
			Currency:   c.Currency{FromCurrencyCode: "USD", ToCurrencyCode: "USD", Rate: 1},
			QuotePrice: c.QuotePrice{Price: 200, Change: 2, ChangePercent: 1.0101},
		},
		// EUR-listed stock converted to USD at 1.10.
		"SAP.DE": {
			Symbol:     "SAP.DE",
			Class:      c.AssetClassStock,
			Currency:   c.Currency{FromCurrencyCode: "EUR", ToCurrencyCode: "USD", Rate: 1.10},
			QuotePrice: c.QuotePrice{Price: 100, Change: -1, ChangePercent: -0.99},
		},
		// Quoted but not held: must not appear.
		"MSFT": {Symbol: "MSFT", Currency: c.Currency{FromCurrencyCode: "USD", ToCurrencyCode: "USD", Rate: 1}, QuotePrice: c.QuotePrice{Price: 400}},
	}
	lots := []c.Lot{
		{Symbol: "aapl", Quantity: 10, UnitCost: 150, FixedCost: 5},
		{Symbol: "AAPL", Quantity: 5, UnitCost: 180, FixedCost: 5},
		{Symbol: "SAP.DE", Quantity: 4, UnitCost: 90},
		{Symbol: "NVDA", Quantity: 1, UnitCost: 100}, // no quote yet: omitted
	}

	v := Valuate("USD", lots, quotes)

	if len(v.Assets) != 2 {
		t.Fatalf("got %d assets, want 2 (AAPL, SAP.DE): %+v", len(v.Assets), v.Assets)
	}
	bySymbol := map[string]c.Asset{}
	for _, a := range v.Assets {
		bySymbol[a.Symbol] = a
	}

	aapl := bySymbol["AAPL"].Position
	approx(t, "AAPL quantity", aapl.Quantity, 15)
	approx(t, "AAPL value", aapl.Value, 3000)          // 15 * 200
	approx(t, "AAPL cost", aapl.Cost, 1500+5+900+5)    // fixed cost on both lots
	approx(t, "AAPL day change", aapl.DayChange.Amount, 30)

	sap := bySymbol["SAP.DE"]
	approx(t, "SAP price (USD)", sap.QuotePrice.Price, 110)
	approx(t, "SAP value (USD)", sap.Position.Value, 440)  // 4 * 100 * 1.10
	approx(t, "SAP cost (USD)", sap.Position.Cost, 396)    // 4 * 90 * 1.10
	if sap.Currency.ToCurrencyCode != "USD" {
		t.Errorf("SAP currency = %q, want USD", sap.Currency.ToCurrencyCode)
	}

	approx(t, "summary value", v.Summary.Value, 3440)
	approx(t, "summary cost", v.Summary.Cost, 2410+396)
	approx(t, "summary total change", v.Summary.TotalChange.Amount, 3440-2806)
	approx(t, "summary day change", v.Summary.DayChange.Amount, 30-4.4)
	approx(t, "weights sum", bySymbol["AAPL"].Position.Weight+sap.Position.Weight, 100)
}

func TestValuateEmpty(t *testing.T) {
	v := Valuate("USD", nil, nil)
	if len(v.Assets) != 0 || v.Summary.Value != 0 {
		t.Errorf("expected empty valuation, got %+v", v)
	}
}
