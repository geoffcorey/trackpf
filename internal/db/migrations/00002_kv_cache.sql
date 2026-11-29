-- +goose Up
-- Backs ticker's common.Cache interface: Yahoo session cookies/crumb,
-- per-symbol currency lookups, FX rates, Coinbase futures underlyings.
CREATE TABLE kv_cache (
  key        TEXT PRIMARY KEY,
  value      BLOB NOT NULL,     -- JSON
  expires_at INTEGER NOT NULL   -- unix seconds
);

-- +goose Down
DROP TABLE kv_cache;
