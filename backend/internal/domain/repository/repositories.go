// Package repository defines the storage contracts consumed by handlers
// and middleware. Implementations live in internal/infrastructure; the
// rest of the application depends only on these interfaces.
package repository

import (
	"context"
	"errors"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
)

// Page selects a window of a list. Limit must be positive.
type Page struct {
	Limit  int
	Offset int
}

// Sentinel errors returned by repository implementations so callers can
// map storage failures to HTTP responses without knowing the backend.
var (
	// ErrNotFound is returned when a lookup matched no document.
	ErrNotFound = errors.New("not found")
	// ErrInvalidID is returned when an identifier cannot be parsed
	// (e.g. a string that is not a 24-character hex ObjectID).
	ErrInvalidID = errors.New("invalid id")
	// ErrConflict is returned when a conditional write found the document
	// in a different state than the caller expected (e.g. a concurrent
	// status change).
	ErrConflict = errors.New("conflict")
)

type CourtRepository interface {
	FindAll(ctx context.Context, page Page) ([]*entity.Court, error)
	FindByID(ctx context.Context, id string) (*entity.Court, error)
	Create(ctx context.Context, court *entity.Court) error
	Update(ctx context.Context, court *entity.Court) error
	// Delete returns ErrConflict while the court has bookings from today on
	// that are not cancelled.
	Delete(ctx context.Context, id string) error
}

type BookingRepository interface {
	FindAll(ctx context.Context, page Page) ([]*entity.Booking, error)
	FindByID(ctx context.Context, id string) (*entity.Booking, error)
	FindByUserID(ctx context.Context, userID string, page Page) ([]*entity.Booking, error)
	// FindByCourtID returns every booking for a court, any status.
	// FindByCourtID returns a court's bookings. An empty date means all dates.
	FindByCourtID(ctx context.Context, courtID, date string, page Page) ([]*entity.Booking, error)
	// FindActiveByCourtAndDate returns non-cancelled bookings for a
	// court on a given date; used for the double-booking overlap check.
	FindActiveByCourtAndDate(ctx context.Context, courtID, date string) ([]*entity.Booking, error)
	Create(ctx context.Context, booking *entity.Booking) error
	Update(ctx context.Context, booking *entity.Booking) error
	// UpdateStatus changes only the status field, and only while the stored
	// status still equals from. Returns ErrConflict if it has changed, which
	// prevents a stale read from overwriting a concurrent transition.
	UpdateStatus(ctx context.Context, id string, from, to entity.BookingStatus) error
}

type UserRepository interface {
	// FindAll lists users, newest first.
	FindAll(ctx context.Context, page Page) ([]*entity.User, error)
	FindByID(ctx context.Context, id string) (*entity.User, error)
	FindByEmail(ctx context.Context, email string) (*entity.User, error)
	FindByGoogleID(ctx context.Context, googleID string) (*entity.User, error)
	// UpsertGoogleUser inserts a user for the Google account or refreshes
	// the profile fields of the existing one (role is set only on insert). A
	// user added by email who has not signed in yet is claimed instead, keeping
	// the assigned role. Callers must pass only Google-verified emails.
	UpsertGoogleUser(ctx context.Context, user *entity.User) error
	Create(ctx context.Context, user *entity.User) error
	Update(ctx context.Context, user *entity.User) error
}

// RefreshTokenRepository stores refresh-token hashes. Implementations
// never see the raw token; FindByHash returns ErrNotFound for tokens
// that are unknown, expired, or revoked.
type RefreshTokenRepository interface {
	Create(ctx context.Context, record *entity.RefreshToken) error
	FindByHash(ctx context.Context, hash string) (*entity.RefreshToken, error)
	// FindAndDeleteByHash atomically removes and returns the record for
	// a valid (unrevoked, unexpired) token hash, so rotation cannot be
	// raced by a concurrent refresh. Unknown, expired, or revoked
	// hashes return ErrNotFound.
	FindAndDeleteByHash(ctx context.Context, hash string) (*entity.RefreshToken, error)
	DeleteByHash(ctx context.Context, hash string) error
	DeleteByUserID(ctx context.Context, userID string) error
}

// RevokedTokenRepository is the JWT jti blacklist used to invalidate
// access tokens on logout before they expire naturally.
type RevokedTokenRepository interface {
	Create(ctx context.Context, record *entity.RevokedToken) error
	Exists(ctx context.Context, jti string) (bool, error)
}
