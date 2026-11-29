-- +goose Up
-- Cached daily closes for held/watched symbols and FX pairs (e.g. EURUSD=X).
-- Portfolio value history is computed from these and the lots on demand,
-- so editing a lot corrects past values automatically.
CREATE TABLE quote_daily (
  symbol TEXT NOT NULL,
  day    TEXT NOT NULL,   -- YYYY-MM-DD, exchange-local trading date
  close  REAL NOT NULL,
  PRIMARY KEY (symbol, day)
) WITHOUT ROWID;

-- What range has been fetched for a symbol, and when.
CREATE TABLE history_meta (
  symbol     TEXT PRIMARY KEY,
  currency   TEXT NOT NULL,
  from_day   TEXT NOT NULL,     -- earliest day requested (data may start later if listed later)
  fetched_at INTEGER NOT NULL   -- unix seconds
);

-- +goose Down
DROP TABLE history_meta;
DROP TABLE quote_daily;
