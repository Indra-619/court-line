package handlers

import (
	"net/http"
	"testing"
	"time"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
)

// fixNow pins the clock at 10:30 on 2030-05-10 for one test.
func fixNow(t *testing.T) {
	t.Helper()
	old := nowFn
	nowFn = func() time.Time { return time.Date(2030, 5, 10, 10, 30, 0, 0, time.Local) }
	t.Cleanup(func() { nowFn = old })
}

func TestCreateBookingRules(t *testing.T) {
	fixNow(t)
	cases := []struct {
		name, date, start, end, customer, phone string
		expect                                  int
	}{
		{"valid", "2030-05-11", "06:00", "07:00", "Budi", "081234567890", http.StatusCreated},
		{"later today", "2030-05-10", "11:00", "12:00", "Budi", "081234567890", http.StatusCreated},
		{"already started today", "2030-05-10", "10:00", "11:00", "Budi", "081234567890", http.StatusBadRequest},
		{"before opening", "2030-05-11", "05:00", "07:00", "Budi", "081234567890", http.StatusBadRequest},
		{"after closing", "2030-05-11", "22:00", "23:30", "Budi", "081234567890", http.StatusBadRequest},
		{"too short", "2030-05-11", "08:00", "08:01", "Budi", "081234567890", http.StatusBadRequest},
		{"blank name", "2030-05-11", "08:00", "09:00", "   ", "081234567890", http.StatusBadRequest},
		{"too far ahead", "2030-09-01", "08:00", "09:00", "Budi", "081234567890", http.StatusBadRequest},
		{"bad phone", "2030-05-11", "08:00", "09:00", "Budi", "abc", http.StatusBadRequest},
	}
	for _, tc := range cases {
		courts, bookings, courtID, userID := newBookingFakes(t)
		r := bookingTestRouter(NewBookingHandler(bookings, courts), userID)
		body := `{"courtId":"` + courtID + `","customerName":"` + tc.customer + `","customerPhone":"` + tc.phone +
			`","date":"` + tc.date + `","startTime":"` + tc.start + `","endTime":"` + tc.end + `"}`
		if w := doJSON(t, r, http.MethodPost, "/api/bookings", body); w.Code != tc.expect {
			t.Errorf("%s: expected %d, got %d (%s)", tc.name, tc.expect, w.Code, w.Body.String())
		}
	}
}

func TestCancelFinishedBookingRefused(t *testing.T) {
	bookings, id, userID := seedLifecycleBooking(t, entity.BookingStatusConfirmed)
	bookings.Bookings[0].Date = "2020-01-01"
	r := lifecycleRouter(bookings, userID, false)
	if w := doJSON(t, r, http.MethodDelete, "/api/bookings/"+id, ""); w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d (%s)", w.Code, w.Body.String())
	}
}

func TestUpcomingBookingLimit(t *testing.T) {
	fixNow(t)
	courts, bookings, courtID, userID := newBookingFakes(t)
	for i := 0; i < maxActiveBookings; i++ {
		bookings.Bookings = append(bookings.Bookings, &entity.Booking{
			ID: string(rune('a' + i)), UserID: userID.Hex(), Date: "2030-05-20", Status: entity.BookingStatusPending,
		})
	}
	r := bookingTestRouter(NewBookingHandler(bookings, courts), userID)
	body := `{"courtId":"` + courtID + `","customerName":"Budi","customerPhone":"081234567890","date":"2030-05-11","startTime":"08:00","endTime":"09:00"}`
	if w := doJSON(t, r, http.MethodPost, "/api/bookings", body); w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d (%s)", w.Code, w.Body.String())
	}
}
