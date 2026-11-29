package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
	"trackpf/internal/market"
)

// SymbolLookup verifies and searches instruments (market.Lookup in production).
type SymbolLookup interface {
	Verify(ctx context.Context, symbol string) (market.SymbolInfo, error)
	Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error)
}

// SymbolService finds instruments and records verified ones.
type SymbolService struct {
	db     *db.DB
	lookup SymbolLookup
}

func NewSymbolService(d *db.DB, l SymbolLookup) *SymbolService {
	return &SymbolService{db: d, lookup: l}
}

// Search returns autocomplete matches. A query that is itself a Coinbase
// symbol (e.g. "BTC.CB") is verified directly since Yahoo search doesn't know it.
func (s *SymbolService) Search(ctx context.Context, query string) ([]market.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []market.SearchResult{}, nil
	}
	if strings.HasSuffix(strings.ToUpper(query), ".CB") {
		info, err := s.lookup.Verify(ctx, query)
		if err != nil {
			return []market.SearchResult{}, nil
		}
		return []market.SearchResult{{Symbol: info.Symbol, Name: info.Name, Exchange: "Coinbase", AssetClass: info.AssetClass}}, nil
	}
	results, err := s.lookup.Search(ctx, query, 8)
	if err != nil {
		return nil, fmt.Errorf("symbol search is unavailable (%v)", err)
	}
	return results, nil
}

// Resolve returns a symbol's metadata, verifying and saving it if it isn't
// known yet. Known symbols resolve offline.
func (s *SymbolService) Resolve(ctx context.Context, symbol string) (market.SymbolInfo, error) {
	return ensureSymbol(ctx, s.db.Queries, s.lookup, symbol)
}

func ensureSymbol(ctx context.Context, q *gen.Queries, lookup SymbolLookup, symbol string) (market.SymbolInfo, error) {
	symbol = market.NormalizeSymbol(symbol)
	if symbol == "" {
		return market.SymbolInfo{}, invalid("symbol is required")
	}
	if row, err := q.GetSymbol(ctx, symbol); err == nil {
		return symbolInfo(row), nil
	} else if !isNoRows(err) {
		return market.SymbolInfo{}, err
	}

	info, err := lookup.Verify(ctx, symbol)
	if errors.Is(err, market.ErrSymbolNotFound) {
		return market.SymbolInfo{}, invalid("symbol %s was not found", symbol)
	}
	if err != nil {
		return market.SymbolInfo{}, fmt.Errorf("couldn't verify %s, check your connection (%v)", symbol, err)
	}
	if err := q.UpsertSymbol(ctx, gen.UpsertSymbolParams{
		Symbol: info.Symbol, Source: info.Source, Name: info.Name,
		Exchange: info.Exchange, Currency: info.Currency, AssetClass: info.AssetClass,
	}); err != nil {
		return market.SymbolInfo{}, err
	}
	return info, nil
}

func symbolInfo(r gen.Symbol) market.SymbolInfo {
	return market.SymbolInfo{
		Symbol: r.Symbol, Source: r.Source, Name: r.Name,
		Exchange: r.Exchange, Currency: r.Currency, AssetClass: r.AssetClass,
	}
}

func symbolMap(ctx context.Context, q *gen.Queries) (map[string]market.SymbolInfo, error) {
	rows, err := q.ListSymbols(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]market.SymbolInfo, len(rows))
	for _, r := range rows {
		m[r.Symbol] = symbolInfo(r)
	}
	return m, nil
}
