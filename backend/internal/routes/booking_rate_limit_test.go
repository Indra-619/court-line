package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/testutil"
)

// Booking writes are limited per IP even before a valid login, and reads are not.
func TestBookingWritesRateLimitedReadsAreNot(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	r := SetupRouter(Deps{
		Courts:   handlers.NewCourtHandler(testutil.NewFakeCourtRepository()),
		Bookings: handlers.NewBookingHandler(testutil.NewFakeBookingRepository(), testutil.NewFakeCourtRepository()),
	})
	do := func(method, path string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "203.0.113.9:1000"
		r.ServeHTTP(w, req)
		return w.Code
	}

	for i := 0; i < 30; i++ {
		if code := do(http.MethodPost, "/api/bookings"); code != http.StatusUnauthorized {
			t.Fatalf("write %d: expected 401 before the limit, got %d", i+1, code)
		}
	}
	if code := do(http.MethodPost, "/api/bookings"); code != http.StatusTooManyRequests {
		t.Fatalf("31st write: expected 429, got %d", code)
	}
	if code := do(http.MethodGet, "/api/bookings"); code == http.StatusTooManyRequests {
		t.Fatal("reads must not be rate limited")
	}
}
