package infrastructure

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/Indra-619/court-line/backend/internal/domain/repository"
)

// pageOptions applies limit and offset in the database, sorted by _id so
// consecutive pages never skip or repeat a document.
func pageOptions(page repository.Page) *options.FindOptions {
	return options.Find().
		SetSort(bson.D{{Key: "_id", Value: 1}}).
		SetSkip(int64(page.Offset)).
		SetLimit(int64(page.Limit))
}
