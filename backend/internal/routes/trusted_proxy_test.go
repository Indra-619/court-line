package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/testutil"
)

// A client that rotates X-Forwarded-For on every request must not escape
// the /auth rate limit when no proxy is configured as trusted.
func TestRateLimitNotBypassedByForwardedForRotation(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	r := SetupRouter(Deps{
		Courts:   handlers.NewCourtHandler(testutil.NewFakeCourtRepository()),
		Bookings: handlers.NewBookingHandler(testutil.NewFakeBookingRepository(), testutil.NewFakeCourtRepository()),
		Auth:     &handlers.AuthHandler{},
	})

	for i := 0; i < 20; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
		req.RemoteAddr = "203.0.113.7:4321"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		r.ServeHTTP(w, req)
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
	req.RemoteAddr = "203.0.113.7:4321"
	req.Header.Set("X-Forwarded-For", "198.51.100.250")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("21st request with fresh X-Forwarded-For: expected 429, got %d", w.Code)
	}
}

func TestTrustedProxiesParsing(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	if got := trustedProxies(); got != nil {
		t.Errorf("unset: expected nil, got %v", got)
	}
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.0/8 , ,127.0.0.1")
	got := trustedProxies()
	if len(got) != 2 || got[0] != "10.0.0.0/8" || got[1] != "127.0.0.1" {
		t.Errorf("expected two trimmed entries, got %v", got)
	}
}
