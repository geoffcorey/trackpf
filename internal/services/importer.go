package services

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
)

// ImportPlan is a preview of what an import will create. The UI shows it,
// then passes it back to Apply.
type ImportPlan struct {
	Source     string          `json:"source"` // "ticker-yaml" | "csv"
	Watchlists []PlanWatchlist `json:"watchlists"`
	Portfolios []PlanPortfolio `json:"portfolios"`
	Symbols    []PlanSymbol    `json:"symbols"` // every distinct symbol, verified
	Settings   *PlanSettings   `json:"settings"`
	Warnings   []string        `json:"warnings"`
}

type PlanWatchlist struct {
	Name    string   `json:"name"`
	Exists  bool     `json:"exists"` // symbols will be added to an existing watchlist
	Symbols []string `json:"symbols"`
}

type PlanPortfolio struct {
	Name   string     `json:"name"`
	Exists bool       `json:"exists"` // lots will be added to an existing portfolio
	Lots   []LotInput `json:"lots"`
}

// PlanSymbol reports how an input symbol resolved.
type PlanSymbol struct {
	Input    string `json:"input"`  // as written in the file
	Symbol   string `json:"symbol"` // resolved trackpf symbol ("" if failed)
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Error    string `json:"error"`
}

// PlanSettings are settings found in a ticker config, applied only if Apply is told to.
type PlanSettings struct {
	BaseCurrency           string `json:"baseCurrency"`
	RefreshIntervalSeconds int    `json:"refreshIntervalSeconds"`
}

// ImportResult summarizes what Apply did.
type ImportResult struct {
	WatchlistsCreated int      `json:"watchlistsCreated"`
	PortfoliosCreated int      `json:"portfoliosCreated"`
	SymbolsAdded      int      `json:"symbolsAdded"`
	LotsAdded         int      `json:"lotsAdded"`
	Skipped           []string `json:"skipped"`
}

// ImportService imports ticker configs and CSV lot files.
type ImportService struct {
	db         *db.DB
	lookup     SymbolLookup
	notify     Notifier
	portfolios *PortfolioService // for lot validation
}

func NewImportService(d *db.DB, l SymbolLookup, n Notifier) *ImportService {
	return &ImportService{db: d, lookup: l, notify: n, portfolios: NewPortfolioService(d, l, nil)}
}

const maxImportBytes = 1 << 20

// tickerConfig mirrors the parts of ticker's ~/.ticker.yaml that matter here.
type tickerConfig struct {
	Interval  int           `yaml:"interval"`
	Currency  string        `yaml:"currency"`
	Watchlist []string      `yaml:"watchlist"`
	Lots      []tickerLot   `yaml:"lots"`
	Holdings  []tickerLot   `yaml:"holdings"` // deprecated alias of lots
	Groups    []tickerGroup `yaml:"groups"`
}

type tickerGroup struct {
	Name      string      `yaml:"name"`
	Watchlist []string    `yaml:"watchlist"`
	Lots      []tickerLot `yaml:"lots"`
	Holdings  []tickerLot `yaml:"holdings"`
}

type tickerLot struct {
	Symbol    string  `yaml:"symbol"`
	Quantity  float64 `yaml:"quantity"`
	UnitCost  float64 `yaml:"unit_cost"`
	FixedCost float64 `yaml:"fixed_cost"`
}

// PreviewTickerYAML parses a ticker config and verifies its symbols.
func (s *ImportService) PreviewTickerYAML(ctx context.Context, content string) (ImportPlan, error) {
	if len(content) > maxImportBytes {
		return ImportPlan{}, invalid("file is too large (max 1 MB)")
	}
	var cfg tickerConfig
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return ImportPlan{}, invalid("not a valid ticker config: %v", err)
	}
	plan := ImportPlan{Source: "ticker-yaml"}

	addGroup := func(name string, watch []string, lots []tickerLot) {
		if len(watch) > 0 {
			plan.Watchlists = append(plan.Watchlists, PlanWatchlist{Name: name, Symbols: watch})
		}
		if len(lots) > 0 {
			p := PlanPortfolio{Name: name}
			for _, l := range lots {
				p.Lots = append(p.Lots, LotInput{
					Symbol:    l.Symbol,
					Quantity:  formatFloat(l.Quantity),
					UnitCost:  formatFloat(l.UnitCost),
					FixedCost: formatFloat(l.FixedCost),
				})
			}
			plan.Portfolios = append(plan.Portfolios, p)
		}
	}
	lots := cfg.Lots
	if len(lots) == 0 {
		lots = cfg.Holdings
	}
	addGroup("Ticker", cfg.Watchlist, lots)
	for i, g := range cfg.Groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			name = fmt.Sprintf("Group %d", i+1)
		}
		gl := g.Lots
		if len(gl) == 0 {
			gl = g.Holdings
		}
		addGroup(name, g.Watchlist, gl)
	}
	if len(plan.Watchlists) == 0 && len(plan.Portfolios) == 0 {
		return ImportPlan{}, invalid("the config has no watchlist or lots")
	}

	if cfg.Currency != "" || cfg.Interval > 0 {
		ps := &PlanSettings{BaseCurrency: strings.ToUpper(cfg.Currency), RefreshIntervalSeconds: cfg.Interval}
		if ps.RefreshIntervalSeconds != 0 {
			ps.RefreshIntervalSeconds = min(max(ps.RefreshIntervalSeconds, MinRefreshIntervalSeconds), MaxRefreshIntervalSeconds)
		}
		plan.Settings = ps
	}
	return s.finish(ctx, plan)
}

// PreviewCSV parses lots from CSV into the named portfolio (created if new).
//
// Columns are matched by header name when the first row has one (symbol,
// quantity, unit cost/price, fees, date, notes); otherwise they are read in
// that order. Dates may be YYYY-MM-DD or M/D/YYYY.
func (s *ImportService) PreviewCSV(ctx context.Context, content, portfolioName string) (ImportPlan, error) {
	if len(content) > maxImportBytes {
		return ImportPlan{}, invalid("file is too large (max 1 MB)")
	}
	name, err := cleanName(portfolioName, "portfolio")
	if err != nil {
		return ImportPlan{}, err
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\uFEFF")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return ImportPlan{}, invalid("couldn't read CSV: %v", err)
	}
	if len(rows) == 0 {
		return ImportPlan{}, invalid("the file is empty")
	}

	col := map[string]int{"symbol": 0, "quantity": 1, "unit": 2, "fees": 3, "date": 4, "notes": 5}
	start := 0
	if hdr, ok := csvHeader(rows[0]); ok {
		col, start = hdr, 1
	} else if len(rows[0]) > 1 && !looksNumeric(rows[0][1]) {
		// A header row we don't understand; don't import it as data.
		return ImportPlan{}, invalid("couldn't find a symbol column; use headers like symbol, quantity, price, fees, date, notes")
	}
	if _, ok := col["symbol"]; !ok {
		return ImportPlan{}, invalid("no symbol column found")
	}
	if _, ok := col["quantity"]; !ok {
		return ImportPlan{}, invalid("no quantity column found")
	}
	if _, ok := col["unit"]; !ok {
		return ImportPlan{}, invalid("no unit cost / price column found")
	}

	plan := ImportPlan{Source: "csv"}
	p := PlanPortfolio{Name: name}
	for i, row := range rows[start:] {
		get := func(k string) string {
			if j, ok := col[k]; ok && j < len(row) {
				return strings.TrimSpace(row[j])
			}
			return ""
		}
		if strings.Join(row, "") == "" {
			continue
		}
		date, err := normalizeDate(get("date"))
		if err != nil {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("row %d: %v; date left blank", i+start+1, err))
		}
		p.Lots = append(p.Lots, LotInput{
			Symbol: get("symbol"), Quantity: get("quantity"), UnitCost: strings.TrimLeft(get("unit"), "$€£¥"),
			FixedCost: strings.TrimLeft(get("fees"), "$€£¥"), AcquiredOn: date, Notes: get("notes"),
		})
	}
	if len(p.Lots) == 0 {
		return ImportPlan{}, invalid("no lots found in the file")
	}
	plan.Portfolios = []PlanPortfolio{p}
	return s.finish(ctx, plan)
}

// finish verifies symbols, rewrites them to resolved form, validates lots, and
// marks which watchlists/portfolios already exist.
func (s *ImportService) finish(ctx context.Context, plan ImportPlan) (ImportPlan, error) {
	resolved := map[string]PlanSymbol{}
	resolve := func(input string) PlanSymbol {
		key := market.NormalizeSymbol(input)
		if ps, ok := resolved[key]; ok {
			return ps
		}
		ps := PlanSymbol{Input: input}
		var lastErr error
		for _, candidate := range importCandidates(key) {
			info, err := ensureSymbol(ctx, s.db.Queries, s.lookup, candidate)
			if err == nil {
				ps.Symbol, ps.Name, ps.Currency = info.Symbol, info.Name, info.Currency
				lastErr = nil
				break
			}
			lastErr = err
		}
		if lastErr != nil {
			ps.Error = lastErr.Error()
		}
		resolved[key] = ps
		plan.Symbols = append(plan.Symbols, ps)
		return ps
	}

	for i := range plan.Watchlists {
		w := &plan.Watchlists[i]
		var out []string
		seen := map[string]bool{}
		for _, sym := range w.Symbols {
			if ps := resolve(sym); ps.Symbol != "" && !seen[ps.Symbol] {
				seen[ps.Symbol] = true
				out = append(out, ps.Symbol)
			}
		}
		w.Symbols = out
		w.Exists = s.watchlistExists(ctx, w.Name)
	}
	for i := range plan.Portfolios {
		p := &plan.Portfolios[i]
		var out []LotInput
		for j, l := range p.Lots {
			ps := resolve(l.Symbol)
			if ps.Symbol == "" {
				continue
			}
			l.Symbol = ps.Symbol
			if _, err := s.portfolios.validateLot(l); err != nil {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s lot %d (%s): %v", p.Name, j+1, l.Symbol, err))
				continue
			}
			out = append(out, l)
		}
		p.Lots = out
		p.Exists = s.portfolioExists(ctx, p.Name)
	}
	plan.Watchlists = nonNil(plan.Watchlists)
	plan.Portfolios = nonNil(plan.Portfolios)
	plan.Symbols = nonNil(plan.Symbols)
	plan.Warnings = nonNil(plan.Warnings)
	return plan, nil
}

// Apply creates everything in plan in one transaction. Symbols in the plan
// must already be verified (as Preview does). applySettings adopts the
// config's base currency / refresh interval.
func (s *ImportService) Apply(ctx context.Context, plan ImportPlan, applySettings bool) (ImportResult, error) {
	res := ImportResult{Skipped: []string{}}
	err := db.InTx(ctx, s.db, func(q *gen.Queries) error {
		for _, w := range plan.Watchlists {
			if len(w.Symbols) == 0 {
				continue
			}
			name, err := cleanName(w.Name, "watchlist")
			if err != nil {
				return err
			}
			id, created, err := s.watchlistID(ctx, q, name)
			if err != nil {
				return err
			}
			if created {
				res.WatchlistsCreated++
			}
			for _, sym := range w.Symbols {
				if _, err := q.GetSymbol(ctx, sym); err != nil {
					res.Skipped = append(res.Skipped, sym)
					continue
				}
				if err := q.AddWatchlistItem(ctx, gen.AddWatchlistItemParams{WatchlistID: id, Symbol: sym}); err != nil {
					return err
				}
				res.SymbolsAdded++
			}
		}
		for _, p := range plan.Portfolios {
			if len(p.Lots) == 0 {
				continue
			}
			name, err := cleanName(p.Name, "portfolio")
			if err != nil {
				return err
			}
			id, created, err := s.portfolioID(ctx, q, name)
			if err != nil {
				return err
			}
			if created {
				res.PortfoliosCreated++
			}
			for _, l := range p.Lots {
				v, err := s.portfolios.validateLot(l)
				if err != nil {
					return fmt.Errorf("%s: %w", p.Name, err)
				}
				sym := market.NormalizeSymbol(l.Symbol)
				if _, err := q.GetSymbol(ctx, sym); err != nil {
					res.Skipped = append(res.Skipped, sym)
					continue
				}
				v.PortfolioID, v.Symbol = id, sym
				if _, err := q.CreateLot(ctx, v); err != nil {
					return err
				}
				res.LotsAdded++
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	if applySettings && plan.Settings != nil {
		svc := NewSettingsService(s.db, s.notify)
		cur, err := svc.Get(ctx)
		if err != nil {
			return res, err
		}
		if plan.Settings.BaseCurrency != "" {
			cur.BaseCurrency = plan.Settings.BaseCurrency
		}
		if plan.Settings.RefreshIntervalSeconds != 0 {
			cur.RefreshIntervalSeconds = plan.Settings.RefreshIntervalSeconds
		}
		if _, err := svc.Update(ctx, cur); err != nil {
			return res, err
		}
	}
	s.notify.notify(ChangeWatchlists)
	s.notify.notify(ChangePortfolios)
	return res, nil
}

func (s *ImportService) watchlistID(ctx context.Context, q *gen.Queries, name string) (int64, bool, error) {
	lists, err := q.ListWatchlists(ctx)
	if err != nil {
		return 0, false, err
	}
	for _, l := range lists {
		if strings.EqualFold(l.Name, name) {
			return l.ID, false, nil
		}
	}
	w, err := q.CreateWatchlist(ctx, name)
	return w.ID, err == nil, err
}

func (s *ImportService) portfolioID(ctx context.Context, q *gen.Queries, name string) (int64, bool, error) {
	rows, err := q.ListPortfolios(ctx)
	if err != nil {
		return 0, false, err
	}
	for _, r := range rows {
		if strings.EqualFold(r.Name, name) {
			return r.ID, false, nil
		}
	}
	p, err := q.CreatePortfolio(ctx, name)
	return p.ID, err == nil, err
}

// watchlistExists / portfolioExists report whether a name is taken (case-insensitive).
func (s *ImportService) watchlistExists(ctx context.Context, name string) bool {
	lists, err := s.db.ListWatchlists(ctx)
	if err != nil {
		return false
	}
	for _, l := range lists {
		if strings.EqualFold(l.Name, name) {
			return true
		}
	}
	return false
}

func (s *ImportService) portfolioExists(ctx context.Context, name string) bool {
	rows, err := s.db.ListPortfolios(ctx)
	if err != nil {
		return false
	}
	for _, r := range rows {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

// importCandidates maps ticker-specific symbols to trackpf candidates.
// ticker's ".X" suffix referred to a crypto via a remote lookup table; try the
// Coinbase product, then Yahoo's "-USD" pair.
func importCandidates(sym string) []string {
	if base, ok := strings.CutSuffix(sym, ".X"); ok && base != "" {
		return []string{base + ".CB", base + "-USD"}
	}
	return []string{sym}
}

func csvHeader(row []string) (map[string]int, bool) {
	aliases := map[string]string{
		"symbol": "symbol", "ticker": "symbol", "instrument": "symbol",
		"quantity": "quantity", "qty": "quantity", "shares": "quantity", "units": "quantity", "amount": "quantity",
		"unit_cost": "unit", "unit cost": "unit", "unitcost": "unit", "price": "unit", "cost": "unit",
		"cost_per_share": "unit", "cost per share": "unit", "avg_cost": "unit", "average cost": "unit", "purchase price": "unit",
		"fixed_cost": "fees", "fees": "fees", "fee": "fees", "commission": "fees",
		"date": "date", "acquired": "date", "acquired_on": "date", "purchase date": "date", "trade date": "date",
		"notes": "notes", "note": "notes", "comment": "notes",
	}
	out := map[string]int{}
	for i, h := range row {
		if k, ok := aliases[strings.ToLower(strings.TrimSpace(h))]; ok {
			if _, dup := out[k]; !dup {
				out[k] = i
			}
		}
	}
	_, hasSymbol := out["symbol"]
	return out, hasSymbol
}

func looksNumeric(s string) bool {
	_, err := parseDecimal(s, "", true)
	return err == nil
}

func normalizeDate(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	for _, layout := range []string{time.DateOnly, "1/2/2006", "01/02/2006", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format(time.DateOnly), nil
		}
	}
	return "", fmt.Errorf("unrecognized date %q (use YYYY-MM-DD)", s)
}

func formatFloat(f float64) string {
	if f == 0 {
		return ""
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.10f", f), "0"), ".")
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
