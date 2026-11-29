-- +goose Up
-- Instruments the user has added anywhere. Rows are created when a symbol is
-- verified against its quote source, so every referenced symbol is known-good.
CREATE TABLE symbols (
  symbol      TEXT PRIMARY KEY,           -- normalized (upper-case), e.g. 'AAPL', 'BTC.CB'
  source      TEXT NOT NULL CHECK (source IN ('yahoo', 'coinbase')),
  name        TEXT NOT NULL DEFAULT '',
  exchange    TEXT NOT NULL DEFAULT '',
  currency    TEXT NOT NULL DEFAULT '',   -- trading currency; lot unit costs are in this currency
  asset_class TEXT NOT NULL DEFAULT '',   -- 'stock', 'crypto', 'etf', 'future', 'currency', ...
  updated_at  TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE watchlists (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(trim(name)) > 0),
  position   INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE watchlist_items (
  watchlist_id INTEGER NOT NULL REFERENCES watchlists (id) ON DELETE CASCADE,
  symbol       TEXT NOT NULL REFERENCES symbols (symbol),
  position     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (watchlist_id, symbol)
);

CREATE TABLE portfolios (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(trim(name)) > 0),
  position   INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Open lots only (no sells / realized gains). Decimal amounts are stored as
-- canonical decimal strings to avoid float rounding in storage.
CREATE TABLE lots (
  id           INTEGER PRIMARY KEY,
  portfolio_id INTEGER NOT NULL REFERENCES portfolios (id) ON DELETE CASCADE,
  symbol       TEXT NOT NULL REFERENCES symbols (symbol),
  quantity     TEXT NOT NULL,
  unit_cost    TEXT NOT NULL,
  fixed_cost   TEXT NOT NULL DEFAULT '0',
  acquired_on  TEXT,                       -- YYYY-MM-DD, optional
  notes        TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX lots_portfolio ON lots (portfolio_id);
CREATE INDEX lots_symbol ON lots (symbol);

-- +goose Down
DROP TABLE lots;
DROP TABLE portfolios;
DROP TABLE watchlist_items;
DROP TABLE watchlists;
DROP TABLE symbols;
