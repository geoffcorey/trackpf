-- name: UpsertDaily :exec
INSERT INTO quote_daily (symbol, day, close) VALUES (?, ?, ?)
ON CONFLICT (symbol, day) DO UPDATE SET close = excluded.close;

-- name: ListDaily :many
SELECT day, close FROM quote_daily WHERE symbol = ? AND day >= ? ORDER BY day;

-- name: GetHistoryMeta :one
SELECT * FROM history_meta WHERE symbol = ?;

-- name: UpsertHistoryMeta :exec
INSERT INTO history_meta (symbol, currency, from_day, fetched_at) VALUES (?, ?, ?, ?)
ON CONFLICT (symbol) DO UPDATE SET
  currency = excluded.currency,
  from_day = min(history_meta.from_day, excluded.from_day),
  fetched_at = excluded.fetched_at;
