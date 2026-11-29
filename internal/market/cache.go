// Package market adapts the ported ticker engine (internal/ticker) to trackpf:
// SQLite-backed caching, symbol routing, monitor construction with production
// endpoints, and portfolio valuation in a single base currency.
//
// Keep trackpf-specific logic here rather than in internal/ticker so that the
// ported tree stays close to upstream and future syncs remain mechanical.
package market

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"trackpf/internal/db/gen"
	c "trackpf/internal/ticker/common"
)

// cacheKeyPrefix namespaces entries by the shape of cached values. Bump the
// version when a sync from upstream changes a cached struct, so stale entries
// are ignored (and expire) instead of being decoded into the new shape.
const cacheKeyPrefix = "ticker.v1:"

// cacheTimeout bounds each cache operation. The cache is an optimization:
// a slow or failing database must never stall quote fetching.
const cacheTimeout = 2 * time.Second

// Cache implements ticker's common.Cache on the kv_cache table.
type Cache struct {
	q   *gen.Queries
	log *log.Logger
	now func() time.Time
}

var _ c.Cache = (*Cache)(nil)

// NewCache returns a cache backed by q. logger may be nil.
func NewCache(q *gen.Queries, logger *log.Logger) *Cache {
	return &Cache{q: q, log: logger, now: time.Now}
}

// Get reports whether key has a fresh entry and decodes it into out.
func (ch *Cache) Get(key string, out any) bool {
	ctx, cancel := context.WithTimeout(context.Background(), cacheTimeout)
	defer cancel()
	raw, err := ch.q.GetCache(ctx, gen.GetCacheParams{Key: cacheKeyPrefix + key, ExpiresAt: ch.now().Unix()})
	if err != nil {
		return false // miss, expired, or DB error: all treated as a miss
	}
	return json.Unmarshal(raw, out) == nil
}

// Set stores value under key for ttl. Failures are logged and otherwise ignored.
func (ch *Cache) Set(key string, value any, ttl time.Duration) {
	raw, err := json.Marshal(value)
	if err != nil {
		ch.logf("cache: marshal %q: %v", key, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cacheTimeout)
	defer cancel()
	err = ch.q.SetCache(ctx, gen.SetCacheParams{
		Key:       cacheKeyPrefix + key,
		Value:     raw,
		ExpiresAt: ch.now().Add(ttl).Unix(),
	})
	if err != nil {
		ch.logf("cache: set %q: %v", key, err)
	}
}

// Prune deletes expired entries. Call occasionally (e.g. at startup).
func (ch *Cache) Prune(ctx context.Context) error {
	return ch.q.PruneCache(ctx, ch.now().Unix())
}

func (ch *Cache) logf(format string, args ...any) {
	if ch.log != nil {
		ch.log.Printf(format, args...)
	}
}
