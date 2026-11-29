-- name: GetCache :one
SELECT value FROM kv_cache WHERE key = ? AND expires_at > ?;

-- name: SetCache :exec
INSERT INTO kv_cache (key, value, expires_at) VALUES (?, ?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value, expires_at = excluded.expires_at;

-- name: PruneCache :exec
DELETE FROM kv_cache WHERE expires_at <= ?;
