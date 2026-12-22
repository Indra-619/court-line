package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/middleware"
	"github.com/Indra-619/court-line/backend/internal/testutil"
	"github.com/Indra-619/court-line/backend/pkg/config"
)

// Reports must be admin-only.
func TestAdminOnlyEndpoints(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("s", 40))
	config.MustLoad()

	const adminID, userID = "64b7f1a2c3d4e5f607182901", "64b7f1a2c3d4e5f607182902"
	users := testutil.NewFakeUserRepository()
	users.Users[adminID] = &entity.User{ID: adminID, GoogleID: "a", Email: "admin@example.test", Role: "admin"}
	users.Users[userID] = &entity.User{ID: userID, GoogleID: "u", Email: "user@example.test", Role: "user"}
	middleware.SetUserRoleLookup(users)

	courts := testutil.NewFakeCourtRepository()
	r := SetupRouter(Deps{
		Courts:   handlers.NewCourtHandler(courts),
		Bookings: handlers.NewBookingHandler(testutil.NewFakeBookingRepository(), courts),
	})

	token := func(id string) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"userId": id, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(config.JWTSecret()))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	call := func(method, path, who, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if who != "" {
			req.Header.Set("Authorization", "Bearer "+token(who))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	for _, ep := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/reports/bookings.xlsx", ""},
	} {
		if got := call(ep.method, ep.path, "", ep.body); got != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s: expected 401, got %d", ep.method, ep.path, got)
		}
		if got := call(ep.method, ep.path, userID, ep.body); got != http.StatusForbidden {
			t.Errorf("regular user %s %s: expected 403, got %d", ep.method, ep.path, got)
		}
	}

	if got := call(http.MethodGet, "/api/admin/reports/bookings.xlsx?from=2030-02-01&to=2030-01-01", adminID, ""); got != http.StatusBadRequest {
		t.Errorf("reversed range: expected 400, got %d", got)
	}
	if got := call(http.MethodGet, "/api/admin/reports/bookings.xlsx", adminID, ""); got != http.StatusOK {
		t.Errorf("admin export: expected 200, got %d", got)
	}
}
