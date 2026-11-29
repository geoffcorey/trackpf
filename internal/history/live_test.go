//go:build live

package history

import (
	"testing"
	"time"

	"trackpf/internal/market"
)

func TestLiveHistory(t *testing.T) {
	e := newEnv(t)
	e.svc = New(e.db, market.NewLookup(nil, market.Endpoints{}))

	for _, tc := range []struct{ sym, rng string }{{"AAPL", "1Y"}, {"BTC.CB", "1Y"}, {"SAP.DE", "1M"}, {"AAPL", "1D"}, {"BTC.CB", "1D"}} {
		c, err := e.svc.SymbolChart(e.ctx, tc.sym, tc.rng)
		if err != nil || len(c.Points) < 5 {
			t.Errorf("%s %s: %v (%d points)", tc.sym, tc.rng, err, len(c.Points))
			continue
		}
		first, last := c.Points[0], c.Points[len(c.Points)-1]
		t.Logf("%-7s %-3s %4d pts %s  %s %.2f → %s %.2f  prev %.2f", tc.sym, tc.rng, len(c.Points), c.Currency,
			time.UnixMilli(first.T).UTC().Format("2006-01-02 15:04"), first.V, time.UnixMilli(last.T).UTC().Format("2006-01-02 15:04"), last.V, c.PrevClose)
	}

	p, _ := e.portfolios.Create(e.ctx, "Live")
	e.lot(t, p.ID, "AAPL", "10", "150", "")
	e.lot(t, p.ID, "SAP.DE", "4", "100", time.Now().AddDate(0, -2, 0).Format(time.DateOnly))
	e.lot(t, p.ID, "BTC.CB", "0.01", "30000", "")
	ch, err := e.svc.PortfolioHistory(e.ctx, p.ID, "6M")
	if err != nil || len(ch.Points) < 100 || len(ch.Missing) != 0 {
		t.Fatalf("portfolio 6M: %v, %d points, missing %v", err, len(ch.Points), ch.Missing)
	}
	for _, i := range []int{0, len(ch.Points) / 2, len(ch.Points) - 1} {
		pt := ch.Points[i]
		t.Logf("portfolio %s value %9.2f cost %9.2f", time.UnixMilli(pt.T).UTC().Format(time.DateOnly), pt.Value, pt.Cost)
	}
}
