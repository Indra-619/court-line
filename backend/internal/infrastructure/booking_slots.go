package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
)

// slotsCollection holds one document per occupied minute of a court on a
// date. A unique index on (courtId, date, minute) lets the database itself
// reject overlapping bookings, which a check-then-insert in the application
// cannot do under concurrent requests.
const slotsCollection = "booking_slots"

type slotDoc struct {
	CourtID   primitive.ObjectID `bson:"courtId"`
	Date      string             `bson:"date"`
	Minute    int                `bson:"minute"`
	BookingID primitive.ObjectID `bson:"bookingId"`
}

// minutesOfDay parses "HH:MM" into minutes since midnight.
func minutesOfDay(hhmm string) (int, error) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0, fmt.Errorf("invalid time %q: %w", hhmm, err)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// slotDocsFor expands [start, end) into one slot document per minute.
func slotDocsFor(courtID primitive.ObjectID, date, start, end string, bookingID primitive.ObjectID) ([]interface{}, error) {
	from, err := minutesOfDay(start)
	if err != nil {
		return nil, err
	}
	to, err := minutesOfDay(end)
	if err != nil {
		return nil, err
	}
	if to <= from {
		return nil, fmt.Errorf("end %s must be after start %s", end, start)
	}
	docs := make([]interface{}, 0, to-from)
	for m := from; m < to; m++ {
		docs = append(docs, slotDoc{CourtID: courtID, Date: date, Minute: m, BookingID: bookingID})
	}
	return docs, nil
}

// reserveSlots inserts the booking's slot documents. A duplicate key means
// another booking already holds one of those minutes: whatever this call
// inserted is removed and ErrConflict is returned.
func (r *MongoBookingRepository) reserveSlots(ctx context.Context, docs []interface{}, bookingID primitive.ObjectID) error {
	_, err := r.slots.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	if err == nil {
		return nil
	}
	if cleanupErr := r.releaseSlots(ctx, bookingID); cleanupErr != nil {
		return fmt.Errorf("reserve slots: %w (cleanup failed: %v)", err, cleanupErr)
	}
	if mongo.IsDuplicateKeyError(err) {
		return repository.ErrConflict
	}
	return err
}

// releaseSlots frees every minute held by a booking.
func (r *MongoBookingRepository) releaseSlots(ctx context.Context, bookingID primitive.ObjectID) error {
	_, err := r.slots.DeleteMany(ctx, bson.M{"bookingId": bookingID})
	return err
}

// ReconcileSlots frees minutes held by bookings that no longer occupy the
// court. A cancel can fail after its status change but before its slots are
// released; without this, those minutes stay blocked until someone clears
// them by hand. Runs at startup, so such leftovers are cleared on restart.
func (r *MongoBookingRepository) ReconcileSlots(ctx context.Context) (freed int, err error) {
	ids, err := r.slots.Distinct(ctx, "bookingId", bson.M{})
	if err != nil {
		return 0, err
	}
	for _, raw := range ids {
		id, ok := raw.(primitive.ObjectID)
		if !ok {
			continue
		}
		var b struct {
			Status string `bson:"status"`
		}
		err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&b)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return freed, err
		}
		if errors.Is(err, mongo.ErrNoDocuments) || !occupiesCourt(entity.BookingStatus(b.Status)) {
			res, err := r.slots.DeleteMany(ctx, bson.M{"bookingId": id})
			if err != nil {
				return freed, err
			}
			freed += int(res.DeletedCount)
		}
	}
	return freed, nil
}

// BackfillSlots reserves minutes for bookings that hold court time but have no
// slots: legacy rows, and completed bookings from today on, whose slots older
// versions released at startup. It is idempotent: minutes already held by the same
// booking are skipped. Minutes held by a different booking are left alone
// and reported, because those legacy overlaps predate the constraint.
func (r *MongoBookingRepository) BackfillSlots(ctx context.Context) (conflicts int, err error) {
	cursor, err := r.coll.Find(ctx, bson.M{"$or": []bson.M{
		{"status": bson.M{"$in": []string{"pending", "confirmed"}}},
		{"status": "completed", "date": bson.M{"$gte": time.Now().Format("2006-01-02")}},
	}})
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var b struct {
			ID        primitive.ObjectID `bson:"_id"`
			CourtID   primitive.ObjectID `bson:"courtId"`
			Date      string             `bson:"date"`
			StartTime string             `bson:"startTime"`
			EndTime   string             `bson:"endTime"`
		}
		if err := cursor.Decode(&b); err != nil {
			// A malformed legacy row must not stop the server from starting.
			conflicts++
			continue
		}
		docs, err := slotDocsFor(b.CourtID, b.Date, b.StartTime, b.EndTime, b.ID)
		if err != nil {
			conflicts++
			continue
		}
		_, err = r.slots.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
		if err == nil {
			continue
		}
		if !mongo.IsDuplicateKeyError(err) {
			return conflicts, err
		}
		// Some minutes were already ours (idempotent rerun) or belong to
		// another booking. Count the latter so operators can review them.
		owned, err := r.slots.CountDocuments(ctx, bson.M{"bookingId": b.ID})
		if err != nil {
			return conflicts, err
		}
		if owned < int64(len(docs)) {
			conflicts++
		}
	}
	return conflicts, cursor.Err()
}
