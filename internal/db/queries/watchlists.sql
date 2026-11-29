-- name: ListWatchlists :many
SELECT * FROM watchlists ORDER BY position, id;

-- name: GetWatchlist :one
SELECT * FROM watchlists WHERE id = ?;

-- name: CreateWatchlist :one
INSERT INTO watchlists (name, position)
VALUES (?, (SELECT coalesce(max(position), -1) + 1 FROM watchlists))
RETURNING *;

-- name: RenameWatchlist :execrows
UPDATE watchlists SET name = ? WHERE id = ?;

-- name: SetWatchlistPosition :execrows
UPDATE watchlists SET position = ? WHERE id = ?;

-- name: DeleteWatchlist :execrows
DELETE FROM watchlists WHERE id = ?;

-- name: ListWatchlistItems :many
SELECT * FROM watchlist_items WHERE watchlist_id = ? ORDER BY position, symbol;

-- name: ListAllWatchlistItems :many
SELECT * FROM watchlist_items ORDER BY watchlist_id, position, symbol;

-- name: AddWatchlistItem :exec
INSERT INTO watchlist_items (watchlist_id, symbol, position)
VALUES (
  sqlc.arg(watchlist_id), sqlc.arg(symbol),
  (SELECT coalesce(max(wi.position), -1) + 1 FROM watchlist_items wi WHERE wi.watchlist_id = sqlc.arg(watchlist_id))
)
ON CONFLICT (watchlist_id, symbol) DO NOTHING;

-- name: RemoveWatchlistItem :execrows
DELETE FROM watchlist_items WHERE watchlist_id = ? AND symbol = ?;

-- name: SetWatchlistItemPosition :execrows
UPDATE watchlist_items SET position = ? WHERE watchlist_id = ? AND symbol = ?;
