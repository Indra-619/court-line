package handlers

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
)

// An admin status change must leave a structured audit entry naming the
// action, the target booking, and the acting admin.
func TestAdminBookingStatusChangeIsAudited(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	bookings, id, adminID := seedLifecycleBooking(t, entity.BookingStatusPending)
	r := lifecycleRouter(bookings, adminID, true)
	w := doJSON(t, r, http.MethodPatch, "/api/admin/bookings/"+id+"/status", `{"status":"confirmed"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body %s)", w.Code, w.Body.String())
	}

	out := buf.String()
	for _, want := range []string{`"msg":"admin_action"`, `"action":"booking.status:confirmed"`, `"target":"` + id + `"`, `"actor":"` + adminID + `"`} {
		if !strings.Contains(out, want) {
			t.Errorf("audit entry missing %s; log was: %s", want, out)
		}
	}
}
