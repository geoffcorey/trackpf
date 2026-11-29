-- name: UpsertSymbol :exec
INSERT INTO symbols (symbol, source, name, exchange, currency, asset_class, updated_at)
VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT (symbol) DO UPDATE SET
  source = excluded.source, name = excluded.name, exchange = excluded.exchange,
  currency = excluded.currency, asset_class = excluded.asset_class, updated_at = CURRENT_TIMESTAMP;

-- name: GetSymbol :one
SELECT * FROM symbols WHERE symbol = ?;

-- name: ListSymbols :many
SELECT * FROM symbols ORDER BY symbol;

-- name: ListTrackedSymbols :many
-- Every symbol the quote engine must follow: all watchlist items and all lots.
SELECT symbol FROM watchlist_items
UNION
SELECT symbol FROM lots
ORDER BY symbol;
