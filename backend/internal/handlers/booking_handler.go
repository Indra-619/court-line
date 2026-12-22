package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
	"github.com/Indra-619/court-line/backend/internal/models"
	"github.com/Indra-619/court-line/backend/pkg/pricing"
	"github.com/Indra-619/court-line/backend/pkg/validate"
)

// Booking rules. Opening hours match the slots the frontend offers.
const (
	openMinute        = 6 * 60
	closeMinute       = 23 * 60
	minBookingMinutes = 60
	maxNameLength     = 100
	// Limits that stop one account from holding the whole schedule.
	maxDaysAhead      = 90
	maxActiveBookings = 10
)

var phonePattern = regexp.MustCompile(`^\+?[0-9][0-9 -]{6,18}$`)

// nowFn is injectable for tests.
var nowFn = time.Now

// BookingHandler serves the booking endpoints on top of injected
// repositories; it never touches the database driver directly.
type BookingHandler struct {
	bookings repository.BookingRepository
	courts   repository.CourtRepository
}

// NewBookingHandler builds a BookingHandler. The court repository is
// needed to resolve the price and existence of the booked court.
func NewBookingHandler(bookings repository.BookingRepository, courts repository.CourtRepository) *BookingHandler {
	return &BookingHandler{bookings: bookings, courts: courts}
}

// userIDHex extracts the authenticated user's ID (set by the auth
// middleware as a primitive.ObjectID) in hex form.
func userIDHex(c *gin.Context) (string, bool) {
	userID, exists := c.Get("userID")
	if !exists {
		return "", false
	}
	userObjID, ok := userID.(primitive.ObjectID)
	if !ok {
		return "", false
	}
	return userObjID.Hex(), true
}

// CreateBooking creates a new booking (requires authentication)
func (h *BookingHandler) CreateBooking(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	// Get user ID from context (set by auth middleware)
	userID, ok := userIDHex(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var input models.CreateBookingInput
	if err := c.ShouldBindJSON(&input); err != nil {
		// The decoder's message names internal types; keep it out of responses.
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid booking details"})
		return
	}

	// Validate date/time input format and business rules
	if !validate.ValidateDate(input.Date) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid date format, expected YYYY-MM-DD"})
		return
	}
	if validate.IsPastDate(input.Date, nowFn()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Booking date cannot be in the past"})
		return
	}
	if input.Date > nowFn().AddDate(0, 0, maxDaysAhead).Format("2006-01-02") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bookings open at most 90 days ahead"})
		return
	}
	if !validate.ValidateClock(input.StartTime) || !validate.ValidateClock(input.EndTime) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid time format, expected HH:MM"})
		return
	}
	startMinutes, err := validate.ToMinutes(input.StartTime)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	endMinutes, err := validate.ToMinutes(input.EndTime)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if endMinutes <= startMinutes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "End time must be after start time"})
		return
	}

	if startMinutes < openMinute || endMinutes > closeMinute {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Courts are open from 06:00 to 23:00"})
		return
	}
	if endMinutes-startMinutes < minBookingMinutes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Minimum booking length is 1 hour"})
		return
	}
	if now := nowFn(); input.Date == now.Format("2006-01-02") && input.StartTime <= now.Format("15:04") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That start time has already passed"})
		return
	}
	input.CustomerName = strings.TrimSpace(input.CustomerName)
	input.CustomerPhone = strings.TrimSpace(input.CustomerPhone)
	if n := utf8.RuneCountInString(input.CustomerName); n == 0 || n > maxNameLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name must be 1 to 100 characters"})
		return
	}
	if !phonePattern.MatchString(input.CustomerPhone) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid phone number"})
		return
	}

	// Check if court exists (invalid IDs are rejected up front)
	if _, err := parseHexID(input.CourtID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid court ID"})
		return
	}
	court, err := h.courts.FindByID(ctx, input.CourtID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Court not found"})
		return
	}
	if !court.IsAvailable {
		c.JSON(http.StatusConflict, gin.H{"error": "Court is currently unavailable for booking"})
		return
	}

	// Calculate total price from exact minute-based duration
	hours, err := pricing.CalculateHours(input.StartTime, input.EndTime)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	totalPrice := hours * court.PricePerHour

	// Prevent double-booking: check existing active bookings for the same
	// court and date. NOTE: this is a check-then-insert with a race window
	// on a standalone Mongo (no transactions available); accepted for this
	// project's scale.
	existing, err := h.bookings.FindActiveByCourtAndDate(ctx, input.CourtID, input.Date)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check existing bookings"})
		return
	}

	for _, b := range existing {
		conflicts, err := pricing.Overlaps(input.StartTime, input.EndTime, b.StartTime, b.EndTime)
		if err != nil {
			// Skip bookings with malformed stored times rather than failing.
			continue
		}
		if conflicts {
			c.JSON(http.StatusConflict, gin.H{
				"error": fmt.Sprintf("Time slot conflicts with an existing booking (%s-%s)", b.StartTime, b.EndTime),
				"conflict": gin.H{
					"startTime": b.StartTime,
					"endTime":   b.EndTime,
				},
			})
			return
		}
	}

	now := nowFn()
	// The newest page is enough: older bookings cannot push an account over.
	mine, err := h.bookings.FindByUserID(ctx, userID, repository.Page{Limit: maxListLimit})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check existing bookings"})
		return
	}
	upcoming := 0
	for _, b := range mine {
		if (b.Status == entity.BookingStatusPending || b.Status == entity.BookingStatusConfirmed) &&
			b.Date >= now.Format("2006-01-02") {
			upcoming++
		}
	}
	if upcoming >= maxActiveBookings {
		c.JSON(http.StatusConflict, gin.H{"error": "You already have 10 upcoming bookings"})
		return
	}

	booking := &entity.Booking{
		CourtID:       input.CourtID,
		UserID:        userID,
		CustomerName:  input.CustomerName,
		CustomerPhone: input.CustomerPhone,
		Date:          input.Date,
		StartTime:     input.StartTime,
		EndTime:       input.EndTime,
		TotalPrice:    totalPrice,
		Status:        entity.BookingStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := h.bookings.Create(ctx, booking); err != nil {
		// The database rejected the minutes: another request won the slot.
		if errors.Is(err, repository.ErrConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "Time slot was just booked by someone else"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create booking"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": booking})
}

// GetBookings returns bookings for the authenticated user
func (h *BookingHandler) GetBookings(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	userID, ok := userIDHex(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	limit, offset := listPagination(c)
	bookings, err := h.bookings.FindByUserID(ctx, userID, repository.Page{Limit: limit, Offset: offset})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch bookings"})
		return
	}

	if bookings == nil {
		bookings = []*entity.Booking{}
	}
	c.JSON(http.StatusOK, gin.H{"data": bookings})
}

// BookingPublicView exposes only non-sensitive booking fields to
// unauthenticated users browsing a court's schedule.
type BookingPublicView struct {
	Date      string `json:"date"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Status    string `json:"status"`
	ID        string `json:"id"`
}

// toBookingsPublicView strips customer PII from bookings.
func toBookingsPublicView(bookings []*entity.Booking) []BookingPublicView {
	views := make([]BookingPublicView, 0, len(bookings))
	for _, b := range bookings {
		views = append(views, BookingPublicView{
			Date:      b.Date,
			StartTime: b.StartTime,
			EndTime:   b.EndTime,
			Status:    string(b.Status),
			ID:        b.ID,
		})
	}
	return views
}

// GetBookingsByCourtID returns all bookings for a specific court
func (h *BookingHandler) GetBookingsByCourtID(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	courtIDParam := c.Param("id")
	if _, err := parseHexID(courtIDParam); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid court ID"})
		return
	}

	// Optional ?date=YYYY-MM-DD narrows the list to one day, so the
	// availability calendar sees that day's bookings even on busy courts.
	date := c.Query("date")
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "date must be YYYY-MM-DD"})
			return
		}
	}

	limit, offset := listPagination(c)
	bookings, err := h.bookings.FindByCourtID(ctx, courtIDParam, date, repository.Page{Limit: limit, Offset: offset})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch bookings"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": toBookingsPublicView(bookings)})
}
