-- +goose Up
-- Key/value app settings (base currency, refresh interval, UI preferences).
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- +goose Down
DROP TABLE settings;
