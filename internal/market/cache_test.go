package market

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"trackpf/internal/db"
)

func newTestCache(t *testing.T) (*Cache, *db.DB) {
	t.Helper()
	store, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return NewCache(store.Queries, nil), store
}

func TestCacheRoundTripAndExpiry(t *testing.T) {
	ch, _ := newTestCache(t)
	now := time.Unix(1_800_000_000, 0)
	ch.now = func() time.Time { return now }

	type session struct {
		Crumb   string
		Cookies []string
	}
	in := session{Crumb: "abc", Cookies: []string{"A=1", "B=2"}}
	ch.Set("yahoo:session", in, time.Hour)

	var out session
	if !ch.Get("yahoo:session", &out) || out.Crumb != "abc" || len(out.Cookies) != 2 {
		t.Fatalf("Get after Set = %+v", out)
	}

	if ch.Get("missing", &out) {
		t.Error("Get(missing) reported a hit")
	}

	// Overwrite extends and replaces.
	ch.Set("yahoo:session", session{Crumb: "def"}, 2*time.Hour)
	now = now.Add(90 * time.Minute)
	if !ch.Get("yahoo:session", &out) || out.Crumb != "def" {
		t.Fatalf("overwrite: got %+v", out)
	}

	now = now.Add(31 * time.Minute)
	if ch.Get("yahoo:session", &out) {
		t.Error("expired entry reported a hit")
	}
}

func TestCacheDecodeMismatchIsMiss(t *testing.T) {
	ch, _ := newTestCache(t)
	ch.Set("k", "a string", time.Hour)
	var n int
	if ch.Get("k", &n) {
		t.Error("decoding a string into an int should be a miss")
	}
}

func TestCachePrune(t *testing.T) {
	ch, store := newTestCache(t)
	now := time.Unix(1_800_000_000, 0)
	ch.now = func() time.Time { return now }
	ch.Set("old", 1, time.Minute)
	ch.Set("new", 2, time.Hour)
	now = now.Add(2 * time.Minute)
	if err := ch.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.SQL.QueryRow("SELECT count(*) FROM kv_cache").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("rows after prune = %d, want 1", count)
	}
}
