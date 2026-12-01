// Package database owns the MongoDB connection lifecycle. Handlers and
// middleware no longer reach into this package; main wires the returned
// client into the infrastructure repositories.
package database

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// DBName is the MongoDB database used by the application.
const DBName = "booklapangan"

// EnsureBookingSlotIndex creates the unique (courtId, date, minute) index on
// booking_slots. The database uses it to reject overlapping bookings, so
// callers must treat a failure as fatal.
func EnsureBookingSlotIndex(ctx context.Context, client *mongo.Client, dbName string) error {
	slotIndex := mongo.IndexModel{
		Keys: bson.D{
			{Key: "courtId", Value: 1},
			{Key: "date", Value: 1},
			{Key: "minute", Value: 1},
		},
		Options: options.Index().SetName("courtId_date_minute_unique").SetUnique(true),
	}
	if _, err := client.Database(dbName).Collection("booking_slots").Indexes().CreateOne(ctx, slotIndex); err != nil {
		return fmt.Errorf("create booking_slots unique index: %w", err)
	}
	return nil
}

// Connect dials MongoDB, verifies it with a ping, ensures the bookings
// compound index exists, and returns the ready client. Index creation
// is idempotent; failures are warned about but do not block startup
// (standalone dev Mongo).
func Connect() (*mongo.Client, error) {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		return nil, fmt.Errorf("MONGODB_URI environment variable not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clientOptions := options.Client().ApplyURI(uri)
	client, err := mongo.Connect(ctx, clientOptions)
	if err != nil {
		return nil, err
	}

	// Ping the database
	if err := client.Ping(ctx, nil); err != nil {
		return nil, err
	}

	// Ensure a compound index on bookings for the double-booking lookup
	// (courtId + date). CreateOne is idempotent; failures are logged but
	// do not block startup (standalone dev Mongo).
	indexModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "courtId", Value: 1}, {Key: "date", Value: 1}},
		Options: options.Index().SetName("courtId_date"),
	}
	_, err = client.Database(DBName).Collection("bookings").Indexes().CreateOne(ctx, indexModel)
	if err != nil {
		fmt.Printf("Warning: failed to create bookings index: %v\n", err)
	}

	// The unique slot index is what actually prevents double-booking under
	// concurrent requests. Without it, bookings would be accepted without
	// the guarantee, so this one is required and fails startup.
	if err := EnsureBookingSlotIndex(ctx, client, DBName); err != nil {
		client.Disconnect(ctx)
		return nil, err
	}

	// TTL indexes for session collections: refresh_tokens expire 30 days
	// after issue and revoked_tokens (jti blacklist) expire with the JWT
	// they belong to. CreateOne is idempotent; failures are warned about
	// but do not block startup.
	sessionIndexes := []struct {
		collection string
		model      mongo.IndexModel
	}{
		{
			collection: "refresh_tokens",
			model: mongo.IndexModel{
				Keys:    bson.D{{Key: "expiresAt", Value: 1}},
				Options: options.Index().SetName("refresh_tokens_expiresAt_ttl").SetExpireAfterSeconds(0),
			},
		},
		{
			collection: "revoked_tokens",
			model: mongo.IndexModel{
				Keys:    bson.D{{Key: "expiresAt", Value: 1}},
				Options: options.Index().SetName("revoked_tokens_expiresAt_ttl").SetExpireAfterSeconds(0),
			},
		},
	}
	for _, idx := range sessionIndexes {
		if _, err := client.Database(DBName).Collection(idx.collection).Indexes().CreateOne(ctx, idx.model); err != nil {
			fmt.Printf("Warning: failed to create %s TTL index: %v\n", idx.collection, err)
		}
	}

	fmt.Println("Connected to MongoDB!")
	return client, nil
}
