package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/testutil"
)

func TestSecurityHeadersOnAPIResponses(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	r := SetupRouter(Deps{
		Courts:   handlers.NewCourtHandler(testutil.NewFakeCourtRepository()),
		Bookings: handlers.NewBookingHandler(testutil.NewFakeBookingRepository(), testutil.NewFakeCourtRepository()),
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/courts", nil))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s: expected %q, got %q", k, v, got)
		}
	}
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Error("expected a Content-Security-Policy header")
	}
}
