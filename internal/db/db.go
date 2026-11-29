// Package db owns the SQLite database file and schema migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no cgo)

	"trackpf/internal/db/gen"
)

//go:embed migrations/*.sql
var migrations embed.FS

// DB wraps the connection and the sqlc-generated queries.
type DB struct {
	*gen.Queries
	SQL  *sql.DB
	Path string
}

// DefaultPath returns where the database lives unless TRACKPF_DB overrides it:
// $XDG_CONFIG_HOME/trackpf/trackpf.db on Linux, the equivalent elsewhere.
func DefaultPath() (string, error) {
	if p := os.Getenv("TRACKPF_DB"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}
	return filepath.Join(dir, "trackpf", "trackpf.db"), nil
}

// Open opens (creating if needed) the database at path and applies migrations.
func Open(ctx context.Context, path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	// WAL lets the UI read while the quote poller writes; foreign keys are off
	// by default in SQLite and must be enabled per connection.
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One writer at a time is how SQLite works; a single connection avoids
	// SQLITE_BUSY churn and is plenty for a single-user desktop app.
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("ping %s: %w", path, err)
	}
	if err := Migrate(ctx, sqlDB, "up"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &DB{Queries: gen.New(sqlDB), SQL: sqlDB, Path: path}, nil
}

// Close closes the underlying connection.
func (d *DB) Close() error { return d.SQL.Close() }

// Migrate runs a goose command ("up", "down", "status", ...).
func Migrate(ctx context.Context, sqlDB *sql.DB, command string) error {
	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.RunContext(ctx, command, sqlDB, "migrations")
}

// SchemaVersion reports the latest applied migration.
func (d *DB) SchemaVersion(ctx context.Context) (int64, error) {
	return goose.GetDBVersionContext(ctx, d.SQL)
}

// InTx runs fn in a transaction, committing on success and rolling back on error.
func InTx(ctx context.Context, d *DB, fn func(q *gen.Queries) error) error {
	tx, err := d.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(d.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}
