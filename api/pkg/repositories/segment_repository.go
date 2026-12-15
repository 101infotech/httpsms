package repositories

import (
	"context"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
)

// SegmentRepository loads and persists an entities.Segment.
type SegmentRepository interface {
	// Store a new entities.Segment.
	Store(ctx context.Context, segment *entities.Segment) error

	// Update an existing entities.Segment.
	Update(ctx context.Context, segment *entities.Segment) error

	// Load a segment by ID for a user.
	Load(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) (*entities.Segment, error)

	// Index returns all the user's segments ordered by name.
	Index(ctx context.Context, userID entities.UserID) ([]*entities.Segment, error)

	// Delete a segment by ID for a user.
	Delete(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) error

	// DeleteAllForUser deletes all segments for a user.
	DeleteAllForUser(ctx context.Context, userID entities.UserID) error
}
