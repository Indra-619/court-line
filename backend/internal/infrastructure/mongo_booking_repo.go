package infrastructure

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
	"github.com/Indra-619/court-line/backend/internal/models"
)

// MongoBookingRepository implements repository.BookingRepository on MongoDB.
type MongoBookingRepository struct {
	coll  *mongo.Collection
	slots *mongo.Collection
}

// NewMongoBookingRepository builds a booking repository bound to the
// given client and database name.
func NewMongoBookingRepository(client *mongo.Client, dbName string) *MongoBookingRepository {
	db := client.Database(dbName)
	return &MongoBookingRepository{
		coll:  db.Collection("bookings"),
		slots: db.Collection(slotsCollection),
	}
}

// occupiesCourt reports whether a status holds court time. Every booking
// except a cancelled one does: completing a booking must not free its minutes
// for someone else.
func occupiesCourt(status entity.BookingStatus) bool {
	switch status {
	case entity.BookingStatusPending, entity.BookingStatusConfirmed, entity.BookingStatusCompleted:
		return true
	}
	return false
}

func (r *MongoBookingRepository) FindAll(ctx context.Context, page repository.Page) ([]*entity.Booking, error) {
	return r.findPage(ctx, bson.M{}, page)
}

func (r *MongoBookingRepository) FindByID(ctx context.Context, id string) (*entity.Booking, error) {
	objID, err := parseID(id)
	if err != nil {
		return nil, err
	}

	var booking models.Booking
	if err := r.coll.FindOne(ctx, bson.M{"_id": objID}).Decode(&booking); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, repository.ErrNotFound
		}
		return nil, err
	}
	return bookingToEntity(&booking), nil
}

func (r *MongoBookingRepository) FindByUserID(ctx context.Context, userID string, page repository.Page) ([]*entity.Booking, error) {
	objID, err := parseID(userID)
	if err != nil {
		return nil, err
	}
	return r.findPage(ctx, bson.M{"userId": objID}, page)
}

func (r *MongoBookingRepository) FindByCourtID(ctx context.Context, courtID, date string, page repository.Page) ([]*entity.Booking, error) {
	objID, err := parseID(courtID)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"courtId": objID}
	if date != "" {
		// A single day is a schedule lookup: cancelled bookings would only
		// crowd real ones out of the page.
		filter["date"] = date
		filter["status"] = bson.M{"$ne": string(models.BookingStatusCancelled)}
	}
	return r.findPage(ctx, filter, page)
}

func (r *MongoBookingRepository) FindActiveByCourtAndDate(ctx context.Context, courtID, date string) ([]*entity.Booking, error) {
	objID, err := parseID(courtID)
	if err != nil {
		return nil, err
	}
	filter := bson.M{
		"courtId": objID,
		"date":    date,
		"status": bson.M{"$in": []string{
			string(models.BookingStatusPending),
			string(models.BookingStatusConfirmed),
			string(models.BookingStatusCompleted),
		}},
	}
	return r.find(ctx, filter)
}

// findPage returns one window of a filtered list, ordered by _id so pages
// are stable across requests.
func (r *MongoBookingRepository) findPage(ctx context.Context, filter bson.M, page repository.Page) ([]*entity.Booking, error) {
	// Newest first, so a fresh booking is on the first page.
	cursor, err := r.coll.Find(ctx, filter, pageOptions(page).SetSort(bson.D{{Key: "_id", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var bookings []models.Booking
	if err := cursor.All(ctx, &bookings); err != nil {
		return nil, err
	}

	out := make([]*entity.Booking, 0, len(bookings))
	for i := range bookings {
		out = append(out, bookingToEntity(&bookings[i]))
	}
	return out, nil
}

func (r *MongoBookingRepository) find(ctx context.Context, filter bson.M) ([]*entity.Booking, error) {
	cursor, err := r.coll.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var bookings []models.Booking
	if err := cursor.All(ctx, &bookings); err != nil {
		return nil, err
	}

	out := make([]*entity.Booking, 0, len(bookings))
	for i := range bookings {
		out = append(out, bookingToEntity(&bookings[i]))
	}
	return out, nil
}

func (r *MongoBookingRepository) Create(ctx context.Context, booking *entity.Booking) error {
	objID := primitive.NewObjectID()
	if booking.ID != "" {
		parsed, err := parseID(booking.ID)
		if err != nil {
			return err
		}
		objID = parsed
	}
	courtObjID, err := parseID(booking.CourtID)
	if err != nil {
		return err
	}
	userObjID, err := parseID(booking.UserID)
	if err != nil {
		return err
	}
	booking.ID = objID.Hex()

	doc := models.Booking{
		ID:            objID,
		CourtID:       courtObjID,
		UserID:        userObjID,
		CustomerName:  booking.CustomerName,
		CustomerPhone: booking.CustomerPhone,
		Date:          booking.Date,
		StartTime:     booking.StartTime,
		EndTime:       booking.EndTime,
		TotalPrice:    booking.TotalPrice,
		Status:        models.BookingStatus(booking.Status),
		CreatedAt:     booking.CreatedAt,
		UpdatedAt:     booking.UpdatedAt,
	}
	// Insert the booking first so a duplicate _id fails before any slot is
	// touched. Then reserve the court minutes; the unique slot index is what
	// stops two concurrent requests from both holding the same time.
	if _, err := r.coll.InsertOne(ctx, doc); err != nil {
		return err
	}
	if occupiesCourt(booking.Status) {
		docs, err := slotDocsFor(courtObjID, booking.Date, booking.StartTime, booking.EndTime, objID)
		if err != nil {
			_, _ = r.coll.DeleteOne(ctx, bson.M{"_id": objID})
			return err
		}
		if err := r.reserveSlots(ctx, docs, objID); err != nil {
			// No minutes were kept (reserveSlots cleans up), so drop the booking too.
			_, _ = r.coll.DeleteOne(ctx, bson.M{"_id": objID})
			return err
		}
	}
	return nil
}

func (r *MongoBookingRepository) Update(ctx context.Context, booking *entity.Booking) error {
	objID, err := parseID(booking.ID)
	if err != nil {
		return err
	}
	courtObjID, err := parseID(booking.CourtID)
	if err != nil {
		return err
	}
	userObjID, err := parseID(booking.UserID)
	if err != nil {
		return err
	}

	update := bson.M{
		"$set": bson.M{
			"courtId":       courtObjID,
			"userId":        userObjID,
			"customerName":  booking.CustomerName,
			"customerPhone": booking.CustomerPhone,
			"date":          booking.Date,
			"startTime":     booking.StartTime,
			"endTime":       booking.EndTime,
			"totalPrice":    booking.TotalPrice,
			"status":        booking.Status,
			"updatedAt":     booking.UpdatedAt,
		},
	}

	res, err := r.coll.UpdateOne(ctx, bson.M{"_id": objID}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return repository.ErrNotFound
	}
	return nil
}

func (r *MongoBookingRepository) UpdateStatus(ctx context.Context, id string, from, to entity.BookingStatus) error {
	objID, err := parseID(id)
	if err != nil {
		return err
	}
	// Conditional write: only matches while the stored status is still `from`.
	filter := bson.M{"_id": objID, "status": models.BookingStatus(from)}
	update := bson.M{
		"$set": bson.M{
			"status":    models.BookingStatus(to),
			"updatedAt": time.Now(),
		},
	}
	res, err := r.coll.UpdateOne(ctx, filter, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return repository.ErrConflict
	}
	// A cancelled booking no longer holds its minutes.
	if to == entity.BookingStatusCancelled {
		return r.releaseSlots(ctx, objID)
	}
	return nil
}
