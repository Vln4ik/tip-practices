package notes

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Note struct {
	ID        primitive.ObjectID `bson:"_id" json:"id"`
	Title     string             `bson:"title" json:"title"`
	Content   string             `bson:"content" json:"content"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time          `bson:"updatedAt" json:"updatedAt"`
	ExpiresAt *time.Time         `bson:"expiresAt,omitempty" json:"expiresAt,omitempty"`
}

type Changes struct {
	Title, Content *string
	SetExpiry      bool
	ExpiresAt      *time.Time
}

type ListOptions struct {
	Query       string
	Limit, Skip int64
	Cursor      bool
	After       *primitive.ObjectID
}

type Stats struct {
	Count            int64   `bson:"count" json:"count"`
	AvgContentLength float64 `bson:"avgContentLength" json:"avgContentLength"`
}
