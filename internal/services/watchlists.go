package services

import (
	"context"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
)

// Watchlist is a named, ordered list of symbols.
type Watchlist struct {
	ID    int64               `json:"id"`
	Name  string              `json:"name"`
	Items []market.SymbolInfo `json:"items"`
}

// WatchlistService manages watchlists.
type WatchlistService struct {
	db     *db.DB
	lookup SymbolLookup
	notify Notifier
}

func NewWatchlistService(d *db.DB, l SymbolLookup, n Notifier) *WatchlistService {
	return &WatchlistService{db: d, lookup: l, notify: n}
}

// List returns all watchlists in display order, with their symbols.
func (s *WatchlistService) List(ctx context.Context) ([]Watchlist, error) {
	lists, err := s.db.ListWatchlists(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.db.ListAllWatchlistItems(ctx)
	if err != nil {
		return nil, err
	}
	symbols, err := symbolMap(ctx, s.db.Queries)
	if err != nil {
		return nil, err
	}
	byList := make(map[int64][]market.SymbolInfo)
	for _, it := range items {
		byList[it.WatchlistID] = append(byList[it.WatchlistID], symbols[it.Symbol])
	}
	out := make([]Watchlist, 0, len(lists))
	for _, l := range lists {
		w := Watchlist{ID: l.ID, Name: l.Name, Items: byList[l.ID]}
		if w.Items == nil {
			w.Items = []market.SymbolInfo{}
		}
		out = append(out, w)
	}
	return out, nil
}

// Get returns one watchlist.
func (s *WatchlistService) Get(ctx context.Context, id int64) (Watchlist, error) {
	l, err := s.db.GetWatchlist(ctx, id)
	if isNoRows(err) {
		return Watchlist{}, notFound("watchlist", id)
	} else if err != nil {
		return Watchlist{}, err
	}
	items, err := s.db.ListWatchlistItems(ctx, id)
	if err != nil {
		return Watchlist{}, err
	}
	symbols, err := symbolMap(ctx, s.db.Queries)
	if err != nil {
		return Watchlist{}, err
	}
	w := Watchlist{ID: l.ID, Name: l.Name, Items: make([]market.SymbolInfo, 0, len(items))}
	for _, it := range items {
		w.Items = append(w.Items, symbols[it.Symbol])
	}
	return w, nil
}

// Create adds an empty watchlist at the end.
func (s *WatchlistService) Create(ctx context.Context, name string) (Watchlist, error) {
	name, err := cleanName(name, "watchlist")
	if err != nil {
		return Watchlist{}, err
	}
	l, err := s.db.CreateWatchlist(ctx, name)
	if isUniqueViolation(err) {
		return Watchlist{}, invalid("a watchlist named %q already exists", name)
	} else if err != nil {
		return Watchlist{}, err
	}
	s.notify.notify(ChangeWatchlists)
	return Watchlist{ID: l.ID, Name: l.Name, Items: []market.SymbolInfo{}}, nil
}

// Rename changes a watchlist's name.
func (s *WatchlistService) Rename(ctx context.Context, id int64, name string) error {
	name, err := cleanName(name, "watchlist")
	if err != nil {
		return err
	}
	n, err := s.db.RenameWatchlist(ctx, gen.RenameWatchlistParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("a watchlist named %q already exists", name)
	} else if err != nil {
		return err
	}
	if n == 0 {
		return notFound("watchlist", id)
	}
	s.notify.notify(ChangeWatchlists)
	return nil
}

// Delete removes a watchlist and its items.
func (s *WatchlistService) Delete(ctx context.Context, id int64) error {
	n, err := s.db.DeleteWatchlist(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound("watchlist", id)
	}
	s.notify.notify(ChangeWatchlists)
	return nil
}

// Reorder sets the display order of all watchlists.
func (s *WatchlistService) Reorder(ctx context.Context, ids []int64) error {
	err := inTx(ctx, s.db, func(q *gen.Queries) error {
		lists, err := q.ListWatchlists(ctx)
		if err != nil {
			return err
		}
		existing := make([]int64, len(lists))
		for i, l := range lists {
			existing[i] = l.ID
		}
		if err := checkPermutation(ids, existing, "watchlist"); err != nil {
			return err
		}
		for pos, id := range ids {
			if _, err := q.SetWatchlistPosition(ctx, gen.SetWatchlistPositionParams{Position: int64(pos), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.notify.notify(ChangeWatchlists)
	return nil
}

// AddSymbol verifies symbol (if new) and appends it to the watchlist.
// Adding a symbol that is already present is a no-op.
func (s *WatchlistService) AddSymbol(ctx context.Context, id int64, symbol string) (market.SymbolInfo, error) {
	if _, err := s.db.GetWatchlist(ctx, id); isNoRows(err) {
		return market.SymbolInfo{}, notFound("watchlist", id)
	} else if err != nil {
		return market.SymbolInfo{}, err
	}
	// Verify outside the transaction: it may make a network request.
	info, err := ensureSymbol(ctx, s.db.Queries, s.lookup, symbol)
	if err != nil {
		return market.SymbolInfo{}, err
	}
	if err := s.db.AddWatchlistItem(ctx, gen.AddWatchlistItemParams{WatchlistID: id, Symbol: info.Symbol}); err != nil {
		return market.SymbolInfo{}, err
	}
	s.notify.notify(ChangeWatchlists)
	return info, nil
}

// RemoveSymbol removes symbol from the watchlist.
func (s *WatchlistService) RemoveSymbol(ctx context.Context, id int64, symbol string) error {
	symbol = market.NormalizeSymbol(symbol)
	n, err := s.db.RemoveWatchlistItem(ctx, gen.RemoveWatchlistItemParams{WatchlistID: id, Symbol: symbol})
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound("watchlist item", symbol)
	}
	s.notify.notify(ChangeWatchlists)
	return nil
}

// ReorderSymbols sets the display order of a watchlist's symbols.
func (s *WatchlistService) ReorderSymbols(ctx context.Context, id int64, symbols []string) error {
	norm := make([]string, len(symbols))
	for i, sym := range symbols {
		norm[i] = market.NormalizeSymbol(sym)
	}
	err := inTx(ctx, s.db, func(q *gen.Queries) error {
		items, err := q.ListWatchlistItems(ctx, id)
		if err != nil {
			return err
		}
		existing := make([]string, len(items))
		for i, it := range items {
			existing[i] = it.Symbol
		}
		if err := checkPermutation(norm, existing, "symbol"); err != nil {
			return err
		}
		for pos, sym := range norm {
			if _, err := q.SetWatchlistItemPosition(ctx, gen.SetWatchlistItemPositionParams{Position: int64(pos), WatchlistID: id, Symbol: sym}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.notify.notify(ChangeWatchlists)
	return nil
}
