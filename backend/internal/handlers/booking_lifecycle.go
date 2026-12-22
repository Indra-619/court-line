package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
)

// transitionInput is the admin status-change payload. Admins can confirm,
// complete or reject (cancel) a booking; users cancel through DELETE.
type transitionInput struct {
	Status string `json:"status" binding:"required"`
}

// findBookingByID parses the :id param and loads the booking, writing
// the appropriate error response itself. Returns ok=false when the
// caller should stop.
func (h *BookingHandler) findBookingByID(c *gin.Context) (*entity.Booking, string, bool) {
	idParam := c.Param("id")
	if _, err := parseHexID(idParam); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid booking ID"})
		return nil, "", false
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	booking, err := h.bookings.FindByID(ctx, idParam)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
			return nil, "", false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch booking"})
		return nil, "", false
	}
	return booking, idParam, true
}

// CancelBooking lets a booking's owner cancel it while it is still
// pending or confirmed. Completed bookings are immutable history.
// DELETE /api/bookings/:id
func (h *BookingHandler) CancelBooking(c *gin.Context) {
	userID, ok := userIDHex(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	booking, idParam, ok := h.findBookingByID(c)
	if !ok {
		return
	}
	if booking.UserID != userID {
		// Do not reveal that the booking exists for another user.
		c.JSON(http.StatusNotFound, gin.H{"error": "Booking not found"})
		return
	}

	switch booking.Status {
	case entity.BookingStatusPending, entity.BookingStatusConfirmed:
		// cancellable
	case entity.BookingStatusCancelled:
		c.JSON(http.StatusConflict, gin.H{"error": "Booking is already cancelled"})
		return
	default:
		c.JSON(http.StatusConflict, gin.H{"error": "Completed bookings cannot be cancelled"})
		return
	}

	// A booking that has already finished is history and stays as it is.
	if booking.Date+" "+booking.EndTime <= nowFn().Format("2006-01-02 15:04") {
		c.JSON(http.StatusConflict, gin.H{"error": "Finished bookings cannot be cancelled"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := h.bookings.UpdateStatus(ctx, idParam, booking.Status, entity.BookingStatusCancelled); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "Booking status changed, please refresh and retry"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to cancel booking"})
		return
	}
	booking.Status = entity.BookingStatusCancelled
	c.JSON(http.StatusOK, gin.H{"data": booking, "message": "Booking cancelled"})
}

// UpdateBookingStatus is the admin lifecycle transition:
// pending -> confirmed -> completed, with cancellation from pending or
// confirmed. Completed and cancelled bookings are terminal.
// PATCH /api/admin/bookings/:id/status
func (h *BookingHandler) UpdateBookingStatus(c *gin.Context) {
	booking, idParam, ok := h.findBookingByID(c)
	if !ok {
		return
	}

	var input transitionInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid status payload"})
		return
	}

	var target entity.BookingStatus
	switch input.Status {
	case string(entity.BookingStatusConfirmed):
		target = entity.BookingStatusConfirmed
	case string(entity.BookingStatusCompleted):
		target = entity.BookingStatusCompleted
	case string(entity.BookingStatusCancelled):
		target = entity.BookingStatusCancelled
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be confirmed, completed or cancelled"})
		return
	}

	allowed := false
	switch booking.Status {
	case entity.BookingStatusPending:
		allowed = true
	case entity.BookingStatusConfirmed:
		allowed = target == entity.BookingStatusCompleted || target == entity.BookingStatusCancelled
	}
	if !allowed {
		c.JSON(http.StatusConflict, gin.H{"error": "Invalid status transition from " + string(booking.Status)})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := h.bookings.UpdateStatus(ctx, idParam, booking.Status, target); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "Booking status changed, please refresh and retry"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update booking status"})
		return
	}
	booking.Status = target
	auditAdmin(c, "booking.status:"+string(target), idParam)
	c.JSON(http.StatusOK, gin.H{"data": booking})
}

// GetAllBookings lists every booking for the admin dashboard,
// paginated like the other list endpoints.
// GET /api/admin/bookings
func (h *BookingHandler) GetAllBookings(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	limit, offset := listPagination(c)
	bookings, err := h.bookings.FindAll(ctx, repository.Page{Limit: limit, Offset: offset})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch bookings"})
		return
	}
	if bookings == nil {
		bookings = []*entity.Booking{}
	}
	c.JSON(http.StatusOK, gin.H{"data": bookings})
}
