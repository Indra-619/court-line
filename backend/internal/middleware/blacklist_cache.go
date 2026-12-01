package middleware

import (
	"context"
	"sync"
	"time"
)

// Lookup results are cached so most authenticated requests skip the database.
// Revocations are kept for the longest JWT lifetime, since a revoked jti stays
// revoked. "Not revoked" expires quickly, so a logout performed on another
// instance is honoured within that window.
const (
	revokedCacheTTL = 24 * time.Hour
	liveCacheTTL    = 30 * time.Second
	maxCacheEntries = 10000
)

type cacheEntry struct {
	revoked bool
	expires time.Time
}

// jtiCache is a bounded, concurrency-safe map of jti -> lookup result.
type jtiCache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
}

func newJTICache() *jtiCache {
	return &jtiCache{entries: make(map[string]cacheEntry)}
}

func (c *jtiCache) get(jti string, now time.Time) (revoked, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, found := c.entries[jti]
	if !found || now.After(e.expires) {
		delete(c.entries, jti)
		return false, false
	}
	return e.revoked, true
}

func (c *jtiCache) put(jti string, revoked bool, now time.Time) {
	ttl := liveCacheTTL
	if revoked {
		ttl = revokedCacheTTL
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxCacheEntries {
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		// Still full of live entries: drop everything rather than grow.
		if len(c.entries) >= maxCacheEntries {
			c.entries = make(map[string]cacheEntry)
		}
	}
	c.entries[jti] = cacheEntry{revoked: revoked, expires: now.Add(ttl)}
}

var blacklistCache = newJTICache()

// withBlacklistCache wraps a repository lookup with the cache. Errors are never
// cached, so a database outage fails closed on the next request instead of
// being remembered.
func withBlacklistCache(lookup func(context.Context, string) (bool, error)) func(context.Context, string) (bool, error) {
	return func(ctx context.Context, jti string) (bool, error) {
		now := time.Now()
		if revoked, ok := blacklistCache.get(jti, now); ok {
			return revoked, nil
		}
		revoked, err := lookup(ctx, jti)
		if err != nil {
			return false, err
		}
		blacklistCache.put(jti, revoked, now)
		return revoked, nil
	}
}

// MarkTokenRevoked records a revocation immediately on this instance, so a
// logout takes effect at once instead of after the cache entry expires.
func MarkTokenRevoked(jti string) {
	blacklistCache.put(jti, true, time.Now())
}
