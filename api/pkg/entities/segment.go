package entities

import (
	"time"

	"github.com/google/uuid"
)

const (
	// MaxSegments is the maximum number of saved segments per user.
	MaxSegments = 100
	// MaxSegmentNameLength is the maximum length of a segment name in runes.
	MaxSegmentNameLength = 60
)

// Segment is a saved, named contact filter. Its members are worked out each
// time it is used, so newly imported contacts join it automatically.
type Segment struct {
	ID          uuid.UUID     `json:"id" gorm:"primaryKey;type:uuid" example:"32343a19-da5e-4b1b-a767-3298a73703cb"`
	UserID      UserID        `json:"user_id" gorm:"index" example:"WB7DRDWrJZRGbYrv2CKGkqbzvqdC"`
	Name        string        `json:"name" example:"Construction · Naksa Pass · Valley"`
	Description string        `json:"description" example:"New and contacted leads in the valley who asked about Naksa Pass"`
	Filter      ContactFilter `json:"filter" gorm:"type:jsonb"`
	// Count is the number of contacts in the segment right now.
	Count int64 `json:"count" gorm:"-" example:"1240"`
	// SendableCount is the number of those contacts who have not opted out of SMS.
	SendableCount int64     `json:"sendable_count" gorm:"-" example:"1212"`
	CreatedAt     time.Time `json:"created_at" example:"2022-06-05T14:26:02.302718+03:00"`
	UpdatedAt     time.Time `json:"updated_at" example:"2022-06-05T14:26:02.302718+03:00"`
}

// TableName overrides the table name used by Segment.
func (Segment) TableName() string {
	return "segments"
}
