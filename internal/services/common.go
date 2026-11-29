package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
)

// Errors returned to the UI. Wails rejects the JS promise with err.Error(),
// so messages are written for end users.
var (
	ErrNotFound   = errors.New("not found")
	ErrNameTaken  = errors.New("name already in use")
	ErrValidation = errors.New("invalid input")
)

func notFound(what string, id any) error { return fmt.Errorf("%s %v %w", what, id, ErrNotFound) }

// validationError carries a user-facing message and matches ErrValidation.
type validationError struct{ msg string }

func (e *validationError) Error() string        { return e.msg }
func (e *validationError) Is(target error) bool { return target == ErrValidation }

func invalid(format string, args ...any) error {
	return &validationError{msg: fmt.Sprintf(format, args...)}
}

// Change identifies what kind of data changed, so listeners (the quote engine,
// the UI via events) can react. See Notifier.
type Change string

const (
	ChangeWatchlists Change = "watchlists" // watchlists or their symbols
	ChangePortfolios Change = "portfolios" // portfolios or their lots
	ChangeSettings   Change = "settings"
)

// Notifier is called after a successful mutation. Must not block.
type Notifier func(Change)

func (n Notifier) notify(c Change) {
	if n != nil {
		n(c)
	}
}

// inTx runs fn in a transaction, committing on success.
func inTx(ctx context.Context, d *db.DB, fn func(q *gen.Queries) error) error {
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

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

const maxNameLen = 64

func cleanName(name, what string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", invalid("%s name is required", what)
	}
	if len([]rune(name)) > maxNameLen {
		return "", invalid("%s name must be at most %d characters", what, maxNameLen)
	}
	return name, nil
}

var decimalRe = regexp.MustCompile(`^\d+(\.\d+)?$`)

const maxFractionDigits = 12

// parseDecimal validates a non-negative decimal entered by the user (commas
// allowed as thousands separators) and returns its canonical string form,
// e.g. "1,234.5000" → "1234.5", "007" → "7".
func parseDecimal(raw, field string, allowZero bool) (string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if s == "" {
		return "", invalid("%s is required", field)
	}
	if strings.HasPrefix(s, ".") {
		s = "0" + s
	}
	if !decimalRe.MatchString(s) {
		return "", invalid("%s must be a non-negative number, got %q", field, raw)
	}
	if i := strings.IndexByte(s, '.'); i >= 0 && len(s)-i-1 > maxFractionDigits {
		return "", invalid("%s has more than %d decimal places", field, maxFractionDigits)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", invalid("%s must be a number, got %q", field, raw)
	}
	if !allowZero && r.Sign() == 0 {
		return "", invalid("%s must be greater than zero", field)
	}
	out := r.FloatString(maxFractionDigits)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	return out, nil
}

// parseDate validates an optional YYYY-MM-DD date (not in the future).
func parseDate(raw string, now time.Time) (sql.NullString, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sql.NullString{}, nil
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return sql.NullString{}, invalid("date must be YYYY-MM-DD, got %q", raw)
	}
	if d.After(now) {
		return sql.NullString{}, invalid("date %s is in the future", raw)
	}
	return sql.NullString{String: d.Format(time.DateOnly), Valid: true}, nil
}

// checkPermutation verifies got contains exactly the elements of existing.
func checkPermutation[T comparable](got, existing []T, what string) error {
	if len(got) != len(existing) {
		return invalid("%s order must list all %d items, got %d", what, len(existing), len(got))
	}
	want := make(map[T]bool, len(existing))
	for _, e := range existing {
		want[e] = true
	}
	seen := make(map[T]bool, len(got))
	for _, g := range got {
		if !want[g] || seen[g] {
			return invalid("%s order contains unknown or duplicate item %v", what, g)
		}
		seen[g] = true
	}
	return nil
}
