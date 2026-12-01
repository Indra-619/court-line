package middleware

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCachedLookupSkipsRepeatCalls(t *testing.T) {
	calls := 0
	lookup := withBlacklistCache(func(ctx context.Context, jti string) (bool, error) {
		calls++
		return false, nil
	})
	for i := 0; i < 5; i++ {
		if revoked, err := lookup(context.Background(), "cache-hit-jti"); err != nil || revoked {
			t.Fatalf("call %d: expected live token, got revoked=%v err=%v", i, revoked, err)
		}
	}
	if calls != 1 {
		t.Fatalf("expected one repository call, got %d", calls)
	}
}

// A failed lookup must not be remembered: the next request should ask again,
// so a recovered database is used right away.
func TestLookupErrorsAreNotCached(t *testing.T) {
	calls := 0
	lookup := withBlacklistCache(func(ctx context.Context, jti string) (bool, error) {
		calls++
		if calls == 1 {
			return false, errors.New("mongo down")
		}
		return false, nil
	})
	if _, err := lookup(context.Background(), "error-jti"); err == nil {
		t.Fatal("expected the first lookup to fail")
	}
	if _, err := lookup(context.Background(), "error-jti"); err != nil {
		t.Fatalf("expected the retry to reach the repository and succeed, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 repository calls, got %d", calls)
	}
}

// Logout must take effect on this instance immediately, without a repository round trip.
func TestMarkTokenRevokedIsImmediate(t *testing.T) {
	lookup := withBlacklistCache(func(ctx context.Context, jti string) (bool, error) {
		t.Fatal("repository must not be consulted after a local revocation")
		return false, nil
	})
	MarkTokenRevoked("logout-jti")
	revoked, err := lookup(context.Background(), "logout-jti")
	if err != nil || !revoked {
		t.Fatalf("expected revoked token right after logout, got revoked=%v err=%v", revoked, err)
	}
}

// "Not revoked" entries expire quickly, so logouts on other instances are seen
// within the live TTL. Revocations last longer.
func TestLiveEntriesExpireSooner(t *testing.T) {
	c := newJTICache()
	now := time.Now()
	c.put("live", false, now)
	c.put("gone", true, now)
	later := now.Add(liveCacheTTL + time.Second)
	if _, ok := c.get("live", later); ok {
		t.Error("live entry should have expired after the live TTL")
	}
	if revoked, ok := c.get("gone", later); !ok || !revoked {
		t.Error("revoked entry should still be cached after the live TTL")
	}
}
