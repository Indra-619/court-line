package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/testutil"
)

// The availability calendar asks for one date. A busy court must still show
// that date's bookings, not just the first page across all dates.
func TestCourtBookingsFilterByDate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const courtID = "64b7f1a2c3d4e5f607182930"
	bookings := testutil.NewFakeBookingRepository()
	for i := 0; i < 120; i++ {
		bookings.Bookings = append(bookings.Bookings, &entity.Booking{
			ID: testutil.NewID(i + 1), CourtID: courtID, Date: "2030-01-01",
			StartTime: "08:00", EndTime: "09:00", Status: entity.BookingStatusPending,
		})
	}
	bookings.Bookings = append(bookings.Bookings, &entity.Booking{
		ID: testutil.NewID(999), CourtID: courtID, Date: "2030-02-02",
		StartTime: "18:00", EndTime: "19:00", Status: entity.BookingStatusConfirmed,
	})
	h := NewBookingHandler(bookings, testutil.NewFakeCourtRepository())
	r := gin.New()
	r.GET("/api/courts/:id/bookings", h.GetBookingsByCourtID)

	get := func(query string) (int, []map[string]interface{}) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/courts/"+courtID+"/bookings"+query, nil))
		var body struct {
			Data []map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Data
	}

	code, data := get("?date=2030-02-02&limit=100")
	if code != http.StatusOK || len(data) != 1 || data[0]["startTime"] != "18:00" {
		t.Fatalf("date filter: expected the one 2030-02-02 booking, got %d items (status %d)", len(data), code)
	}

	if code, _ := get("?date=02-02-2030"); code != http.StatusBadRequest {
		t.Fatalf("malformed date: expected 400, got %d", code)
	}
}
