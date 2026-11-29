package services

import (
	"context"
	"strings"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
)

// PortfolioSummary is a portfolio as listed in the sidebar.
type PortfolioSummary struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LotCount int64  `json:"lotCount"`
}

// Portfolio is a portfolio with its lots.
type Portfolio struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Lots []Lot  `json:"lots"`
}

// Lot is one purchase. Amounts are canonical decimal strings; UnitCost and
// FixedCost are in the symbol's trading currency (Currency).
type Lot struct {
	ID          int64  `json:"id"`
	PortfolioID int64  `json:"portfolioId"`
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Currency    string `json:"currency"`
	Quantity    string `json:"quantity"`
	UnitCost    string `json:"unitCost"`
	FixedCost   string `json:"fixedCost"`
	AcquiredOn  string `json:"acquiredOn"` // YYYY-MM-DD or ""
	Notes       string `json:"notes"`
}

// LotInput is what the add/edit lot form submits.
type LotInput struct {
	Symbol     string `json:"symbol"`
	Quantity   string `json:"quantity"`
	UnitCost   string `json:"unitCost"`
	FixedCost  string `json:"fixedCost"`  // optional, default 0
	AcquiredOn string `json:"acquiredOn"` // optional YYYY-MM-DD
	Notes      string `json:"notes"`
}

const maxNotesLen = 1000

// PortfolioService manages portfolios and lots.
type PortfolioService struct {
	db     *db.DB
	lookup SymbolLookup
	notify Notifier
	now    func() time.Time
}

func NewPortfolioService(d *db.DB, l SymbolLookup, n Notifier) *PortfolioService {
	return &PortfolioService{db: d, lookup: l, notify: n, now: time.Now}
}

// List returns all portfolios in display order.
func (s *PortfolioService) List(ctx context.Context) ([]PortfolioSummary, error) {
	rows, err := s.db.ListPortfolios(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PortfolioSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, PortfolioSummary{ID: r.ID, Name: r.Name, LotCount: r.LotCount})
	}
	return out, nil
}

// Get returns a portfolio with its lots.
func (s *PortfolioService) Get(ctx context.Context, id int64) (Portfolio, error) {
	p, err := s.db.GetPortfolio(ctx, id)
	if isNoRows(err) {
		return Portfolio{}, notFound("portfolio", id)
	} else if err != nil {
		return Portfolio{}, err
	}
	rows, err := s.db.ListLots(ctx, id)
	if err != nil {
		return Portfolio{}, err
	}
	symbols, err := symbolMap(ctx, s.db.Queries)
	if err != nil {
		return Portfolio{}, err
	}
	out := Portfolio{ID: p.ID, Name: p.Name, Lots: make([]Lot, 0, len(rows))}
	for _, r := range rows {
		out.Lots = append(out.Lots, toLot(r, symbols[r.Symbol]))
	}
	return out, nil
}

// Create adds an empty portfolio at the end.
func (s *PortfolioService) Create(ctx context.Context, name string) (PortfolioSummary, error) {
	name, err := cleanName(name, "portfolio")
	if err != nil {
		return PortfolioSummary{}, err
	}
	p, err := s.db.CreatePortfolio(ctx, name)
	if isUniqueViolation(err) {
		return PortfolioSummary{}, invalid("a portfolio named %q already exists", name)
	} else if err != nil {
		return PortfolioSummary{}, err
	}
	s.notify.notify(ChangePortfolios)
	return PortfolioSummary{ID: p.ID, Name: p.Name}, nil
}

// Rename changes a portfolio's name.
func (s *PortfolioService) Rename(ctx context.Context, id int64, name string) error {
	name, err := cleanName(name, "portfolio")
	if err != nil {
		return err
	}
	n, err := s.db.RenamePortfolio(ctx, gen.RenamePortfolioParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("a portfolio named %q already exists", name)
	} else if err != nil {
		return err
	}
	if n == 0 {
		return notFound("portfolio", id)
	}
	s.notify.notify(ChangePortfolios)
	return nil
}

// Delete removes a portfolio and all its lots.
func (s *PortfolioService) Delete(ctx context.Context, id int64) error {
	n, err := s.db.DeletePortfolio(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound("portfolio", id)
	}
	s.notify.notify(ChangePortfolios)
	return nil
}

// Reorder sets the display order of all portfolios.
func (s *PortfolioService) Reorder(ctx context.Context, ids []int64) error {
	err := inTx(ctx, s.db, func(q *gen.Queries) error {
		rows, err := q.ListPortfolios(ctx)
		if err != nil {
			return err
		}
		existing := make([]int64, len(rows))
		for i, r := range rows {
			existing[i] = r.ID
		}
		if err := checkPermutation(ids, existing, "portfolio"); err != nil {
			return err
		}
		for pos, id := range ids {
			if _, err := q.SetPortfolioPosition(ctx, gen.SetPortfolioPositionParams{Position: int64(pos), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.notify.notify(ChangePortfolios)
	return nil
}

// AddLot records a purchase in a portfolio.
func (s *PortfolioService) AddLot(ctx context.Context, portfolioID int64, in LotInput) (Lot, error) {
	if _, err := s.db.GetPortfolio(ctx, portfolioID); isNoRows(err) {
		return Lot{}, notFound("portfolio", portfolioID)
	} else if err != nil {
		return Lot{}, err
	}
	v, err := s.validateLot(in)
	if err != nil {
		return Lot{}, err
	}
	info, err := ensureSymbol(ctx, s.db.Queries, s.lookup, in.Symbol)
	if err != nil {
		return Lot{}, err
	}
	row, err := s.db.CreateLot(ctx, gen.CreateLotParams{
		PortfolioID: portfolioID, Symbol: info.Symbol,
		Quantity: v.Quantity, UnitCost: v.UnitCost, FixedCost: v.FixedCost,
		AcquiredOn: v.AcquiredOn, Notes: v.Notes,
	})
	if err != nil {
		return Lot{}, err
	}
	s.notify.notify(ChangePortfolios)
	return toLot(row, info), nil
}

// UpdateLot replaces a lot's fields.
func (s *PortfolioService) UpdateLot(ctx context.Context, id int64, in LotInput) (Lot, error) {
	existing, err := s.db.GetLot(ctx, id)
	if isNoRows(err) {
		return Lot{}, notFound("lot", id)
	} else if err != nil {
		return Lot{}, err
	}
	v, err := s.validateLot(in)
	if err != nil {
		return Lot{}, err
	}
	info, err := ensureSymbol(ctx, s.db.Queries, s.lookup, in.Symbol)
	if err != nil {
		return Lot{}, err
	}
	n, err := s.db.UpdateLot(ctx, gen.UpdateLotParams{
		Symbol: info.Symbol, Quantity: v.Quantity, UnitCost: v.UnitCost, FixedCost: v.FixedCost,
		AcquiredOn: v.AcquiredOn, Notes: v.Notes, ID: id,
	})
	if err != nil {
		return Lot{}, err
	}
	if n == 0 {
		return Lot{}, notFound("lot", id)
	}
	s.notify.notify(ChangePortfolios)
	updated := existing
	updated.Symbol, updated.Quantity, updated.UnitCost, updated.FixedCost = info.Symbol, v.Quantity, v.UnitCost, v.FixedCost
	updated.AcquiredOn, updated.Notes = v.AcquiredOn, v.Notes
	return toLot(updated, info), nil
}

// DeleteLot removes a lot.
func (s *PortfolioService) DeleteLot(ctx context.Context, id int64) error {
	n, err := s.db.DeleteLot(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound("lot", id)
	}
	s.notify.notify(ChangePortfolios)
	return nil
}

func (s *PortfolioService) validateLot(in LotInput) (gen.CreateLotParams, error) {
	var (
		out gen.CreateLotParams
		err error
	)
	if market.NormalizeSymbol(in.Symbol) == "" {
		return out, invalid("symbol is required")
	}
	if out.Quantity, err = parseDecimal(in.Quantity, "quantity", false); err != nil {
		return out, err
	}
	if out.UnitCost, err = parseDecimal(in.UnitCost, "unit cost", true); err != nil {
		return out, err
	}
	fixed := in.FixedCost
	if strings.TrimSpace(fixed) == "" {
		fixed = "0"
	}
	if out.FixedCost, err = parseDecimal(fixed, "fees", true); err != nil {
		return out, err
	}
	if out.AcquiredOn, err = parseDate(in.AcquiredOn, s.now()); err != nil {
		return out, err
	}
	out.Notes = strings.TrimSpace(in.Notes)
	if len(out.Notes) > maxNotesLen {
		return out, invalid("notes must be at most %d characters", maxNotesLen)
	}
	return out, nil
}

func toLot(r gen.Lot, sym market.SymbolInfo) Lot {
	return Lot{
		ID: r.ID, PortfolioID: r.PortfolioID, Symbol: r.Symbol,
		Name: sym.Name, Currency: sym.Currency,
		Quantity: r.Quantity, UnitCost: r.UnitCost, FixedCost: r.FixedCost,
		AcquiredOn: r.AcquiredOn.String, Notes: r.Notes,
	}
}
