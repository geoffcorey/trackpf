//go:build live

package engine

import (
	"log"
	"math"
	"os"
	"testing"
	"time"

	"trackpf/internal/market"
	"trackpf/internal/services"
)

// Runs the real engine (ticker monitor, Yahoo + Coinbase) end to end.
func TestLiveEngine(t *testing.T) {
	h := newHarness(t)
	ok(h.portfolios.AddLot(h.ctx, h.portfolio, services.LotInput{Symbol: "BTC.CB", Quantity: "0.01", UnitCost: "30000"}))

	h.eng = New(Config{
		DB:     h.db,
		Cache:  market.NewCache(h.db.Queries, nil),
		Logger: log.New(os.Stderr, "engine: ", 0),
		Emit:   h.rec.emit,
	})
	if err := h.eng.Start(h.ctx); err != nil {
		t.Fatal(err)
	}
	defer h.eng.Stop()

	deadline := time.Now().Add(30 * time.Second)
	for !h.eng.Snapshot().Valuations.Total.Complete {
		if time.Now().After(deadline) {
			t.Fatalf("valuation never completed: %+v", h.eng.Snapshot().Valuations.Total)
		}
		time.Sleep(200 * time.Millisecond)
	}
	s := h.eng.Snapshot()
	for _, q := range s.Quotes {
		t.Logf("quote %-7s %10.2f %s %+6.2f%% %s", q.Symbol, q.Price, q.Currency, q.ChangePercent, q.MarketState)
	}
	for _, p := range s.Valuations.Total.Positions {
		t.Logf("position %-7s value %10.2f %s weight %5.1f%%", p.Symbol, p.Value, p.Currency, p.Weight)
	}
	v := s.Valuations.Total
	t.Logf("total %.2f %s, day %+.2f (%+.2f%%), gain %+.2f (%+.2f%%)", v.Value, v.Currency, v.DayChange, v.DayChangePercent, v.TotalChange, v.TotalChangePercent)
	if len(s.Quotes) != 4 || len(v.Positions) != 3 {
		t.Errorf("quotes=%d positions=%d", len(s.Quotes), len(v.Positions))
	}
	if len(h.rec.take(EventValuations)) == 0 || len(h.rec.take(EventQuotes)) == 0 {
		t.Error("expected quotes and valuations events")
	}

	// Coinbase streams ticks over WebSocket; after a few, change amount and
	// percent must agree (regression: streamed percent was a fraction).
	time.Sleep(8 * time.Second)
	for _, q := range h.eng.Snapshot().Quotes {
		if q.Symbol != "BTC.CB" {
			continue
		}
		base := q.Price - q.Change
		implied := q.Change / base * 100
		t.Logf("BTC.CB price %.2f change %.2f (%.3f%%), implied %.3f%%", q.Price, q.Change, q.ChangePercent, implied)
		if base == 0 || math.Abs(implied-q.ChangePercent) > 0.05 {
			t.Errorf("BTC.CB change %% inconsistent: reported %.4f, implied %.4f", q.ChangePercent, implied)
		}
	}
}
