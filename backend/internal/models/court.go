// Package models defines the MongoDB/BSON persistence structs (wire format)
// stored in the booklapangan database. Domain structs live in
// internal/domain/entity and are mapped by the repository implementations.
package models

import (
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Court represents a sports venue
type Court struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name         string             `bson:"name" json:"name"`
	Type         string             `bson:"type" json:"type"` // Futsal, Badminton, Basketball, etc.
	Location     string             `bson:"location" json:"location"`
	Description  string             `bson:"description" json:"description"`
	PricePerHour float64            `bson:"pricePerHour" json:"pricePerHour"`
	ImageURL     string             `bson:"imageUrl" json:"imageUrl"`
	Facilities   []string           `bson:"facilities" json:"facilities"`
	IsAvailable  bool               `bson:"isAvailable" json:"isAvailable"`
}

// CreateCourtInput represents input for creating a court
type CreateCourtInput struct {
	Name         string   `json:"name" binding:"required"`
	Type         string   `json:"type" binding:"required"`
	Location     string   `json:"location" binding:"required"`
	Description  string   `json:"description"`
	PricePerHour *float64 `json:"pricePerHour" binding:"required,gte=0"`
	ImageURL     string   `json:"imageUrl" binding:"omitempty,url,startswith=https://"`
	Facilities   []string `json:"facilities"`
}

// UpdateCourtInput represents input for updating a court. IsAvailable is
// a pointer so an omitted field keeps the stored value while an explicit
// false can disable the court.
type UpdateCourtInput struct {
	Name         string   `json:"name" binding:"required"`
	Type         string   `json:"type" binding:"required"`
	Location     string   `json:"location" binding:"required"`
	Description  string   `json:"description"`
	PricePerHour *float64 `json:"pricePerHour" binding:"required,gte=0"`
	ImageURL     string   `json:"imageUrl" binding:"omitempty,url,startswith=https://"`
	Facilities   []string `json:"facilities"`
	IsAvailable  *bool    `json:"isAvailable"`
}
