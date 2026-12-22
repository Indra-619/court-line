package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/Indra-619/court-line/backend/internal/database"
	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
)

// These tests need a real MongoDB because the guarantee lives in the unique
// index. They run only when MONGODB_TEST_URI is set, e.g.
//
//	MONGODB_TEST_URI=mongodb://localhost:27017 go test ./internal/infrastructure/
func setupSlotTest(t *testing.T) (*MongoBookingRepository, func()) {
	t.Helper()
	uri := os.Getenv("MONGODB_TEST_URI")
	if uri == "" {
		t.Skip("MONGODB_TEST_URI not set; skipping MongoDB integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	dbName := "court_line_slots_test_" + hex.EncodeToString(buf)

	if err := database.EnsureBookingSlotIndex(ctx, client, dbName); err != nil {
		t.Fatalf("slot index: %v", err)
	}
	cleanup := func() {
		_ = client.Database(dbName).Drop(context.Background())
		_ = client.Disconnect(context.Background())
	}
	return NewMongoBookingRepository(client, dbName), cleanup
}

func newBooking(courtID, start, end string) *entity.Booking {
	now := time.Now()
	return &entity.Booking{
		CourtID:       courtID,
		UserID:        primitive.NewObjectID().Hex(),
		CustomerName:  "Budi",
		CustomerPhone: "081234567890",
		Date:          "2030-01-15",
		StartTime:     start,
		EndTime:       end,
		TotalPrice:    200000,
		Status:        entity.BookingStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

// Many requests race for the same slot. Exactly one may be stored.
func TestConcurrentBookingsSameSlotOnlyOneWins(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()

	const racers = 25
	var wg sync.WaitGroup
	var mu sync.Mutex
	var wins, conflicts int
	var unexpected []error

	start := make(chan struct{})
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := repo.Create(ctx, newBooking(court, "18:00", "20:00"))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, repository.ErrConflict):
				conflicts++
			default:
				unexpected = append(unexpected, err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if len(unexpected) > 0 {
		t.Fatalf("unexpected errors: %v", unexpected)
	}
	if wins != 1 || conflicts != racers-1 {
		t.Fatalf("expected 1 winner and %d conflicts, got %d winners and %d conflicts", racers-1, wins, conflicts)
	}
}

// Partial overlaps are rejected, adjacent slots are allowed, and a cancelled
// booking frees its minutes for a new one.
func TestSlotOverlapRulesAndRelease(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()

	first := newBooking(court, "18:00", "20:00")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("first booking: %v", err)
	}

	if err := repo.Create(ctx, newBooking(court, "19:00", "21:00")); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("partial overlap: expected ErrConflict, got %v", err)
	}
	if err := repo.Create(ctx, newBooking(court, "20:00", "21:00")); err != nil {
		t.Fatalf("adjacent slot should be allowed, got %v", err)
	}

	if err := repo.UpdateStatus(ctx, first.ID, entity.BookingStatusPending, entity.BookingStatusCancelled); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := repo.Create(ctx, newBooking(court, "18:30", "19:30")); err != nil {
		t.Fatalf("slot should be free after cancel, got %v", err)
	}
}

// A booking whose insert fails (duplicate _id) must not touch the slots of
// the booking that already owns that _id.
func TestDuplicateIDInsertLeavesExistingSlotsIntact(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()

	first := newBooking(court, "10:00", "11:00")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("first booking: %v", err)
	}
	dup := newBooking(court, "12:00", "13:00")
	dup.ID = first.ID
	if err := repo.Create(ctx, dup); err == nil {
		t.Fatal("expected duplicate _id insert to fail")
	}
	// The original booking still holds 10:00-11:00.
	if err := repo.Create(ctx, newBooking(court, "10:00", "11:00")); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("original slot was released by a failed insert: %v", err)
	}
	// The failed insert did not reserve 12:00-13:00.
	if err := repo.Create(ctx, newBooking(court, "12:00", "13:00")); err != nil {
		t.Fatalf("failed insert leaked a reservation: %v", err)
	}
}

// A cancel can change the booking's status and then fail before its slots
// are released. ReconcileSlots must free those minutes.
func TestReconcileFreesSlotsOfInactiveBookings(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()

	b := newBooking(court, "18:00", "19:00")
	if err := repo.Create(ctx, b); err != nil {
		t.Fatalf("create: %v", err)
	}
	// Simulate the half-finished cancel: status changed, slots still held.
	objID, _ := primitive.ObjectIDFromHex(b.ID)
	if _, err := repo.coll.UpdateOne(ctx, bson.M{"_id": objID}, bson.M{"$set": bson.M{"status": "cancelled"}}); err != nil {
		t.Fatalf("simulate: %v", err)
	}
	if err := repo.Create(ctx, newBooking(court, "18:00", "19:00")); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("precondition: stale slots should block, got %v", err)
	}

	freed, err := repo.ReconcileSlots(ctx)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if freed != 60 {
		t.Fatalf("expected 60 minutes freed, got %d", freed)
	}
	if err := repo.Create(ctx, newBooking(court, "18:00", "19:00")); err != nil {
		t.Fatalf("slot should be free after reconcile: %v", err)
	}
}

// Pages come from the database in _id order, so consecutive windows never
// overlap or skip a booking.
func TestPagingIsStableAcrossWindows(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()
	const total = 5
	want := map[string]bool{}
	for i := 0; i < total; i++ {
		b := newBooking(court, "08:00", "09:00")
		b.Date = "2030-03-0" + string(rune('1'+i))
		if err := repo.Create(ctx, b); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		want[b.ID] = true
	}

	seen := map[string]bool{}
	for offset := 0; offset < total; offset += 2 {
		page, err := repo.FindAll(ctx, repository.Page{Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("page at offset %d: %v", offset, err)
		}
		for _, b := range page {
			if seen[b.ID] {
				t.Fatalf("booking %s appeared on two pages", b.ID)
			}
			seen[b.ID] = true
		}
	}
	if len(seen) != total {
		t.Fatalf("expected %d bookings across pages, got %d", total, len(seen))
	}

	byDate, err := repo.FindByCourtID(ctx, court, "2030-03-03", repository.Page{Limit: 10})
	if err != nil || len(byDate) != 1 {
		t.Fatalf("date filter in the database: expected 1, got %d (err %v)", len(byDate), err)
	}
}

// Completing a booking keeps its minutes, also across a restart's reconcile
// and backfill.
func TestCompletedBookingKeepsItsSlot(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	court := primitive.NewObjectID().Hex()

	b := newBooking(court, "19:00", "20:00")
	if err := repo.Create(ctx, b); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.UpdateStatus(ctx, b.ID, entity.BookingStatusPending, entity.BookingStatusCompleted); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if freed, err := repo.ReconcileSlots(ctx); err != nil || freed != 0 {
		t.Fatalf("reconcile freed %d, err %v", freed, err)
	}
	// Older versions released these slots; backfill must restore them.
	if _, err := repo.slots.DeleteMany(ctx, bson.M{}); err != nil {
		t.Fatalf("simulate: %v", err)
	}
	if conflicts, err := repo.BackfillSlots(ctx); err != nil || conflicts != 0 {
		t.Fatalf("backfill conflicts %d, err %v", conflicts, err)
	}
	if err := repo.Create(ctx, newBooking(court, "19:00", "20:00")); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("completed booking must still block, got %v", err)
	}
}

func TestDeleteCourtRefusedWhileBooked(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	courts := &MongoCourtRepository{coll: repo.coll.Database().Collection("courts")}

	court := &entity.Court{Name: "A"}
	if err := courts.Create(ctx, court); err != nil {
		t.Fatalf("create court: %v", err)
	}
	b := newBooking(court.ID, "10:00", "11:00")
	if err := repo.Create(ctx, b); err != nil {
		t.Fatalf("create booking: %v", err)
	}
	if err := courts.Delete(ctx, court.ID); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if err := repo.UpdateStatus(ctx, b.ID, entity.BookingStatusPending, entity.BookingStatusCancelled); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := courts.Delete(ctx, court.ID); err != nil {
		t.Fatalf("delete after cancel: %v", err)
	}
}

// An account added by email is claimed at first Google sign-in, keeping its role.
func TestUpsertClaimsAccountAddedByEmail(t *testing.T) {
	repo, cleanup := setupSlotTest(t)
	defer cleanup()
	ctx := context.Background()
	users := &MongoUserRepository{coll: repo.coll.Database().Collection("users")}

	if err := users.Create(ctx, &entity.User{Email: "new@example.test", Role: "admin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := users.UpsertGoogleUser(ctx, &entity.User{GoogleID: "g1", Email: "New@example.test", Name: "N", Role: "user"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	all, err := users.FindAll(ctx, repository.Page{Limit: 10})
	if err != nil || len(all) != 1 || all[0].Role != "admin" || all[0].GoogleID != "g1" {
		t.Fatalf("expected one claimed admin, got %+v (%v)", all, err)
	}
}
