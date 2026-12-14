package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/NdoleStudio/httpsms/pkg/entities"
)

// PhoneRepository loads and persists an entities.Phone
type PhoneRepository interface {
	// Save Upsert a new entities.Phone
	Save(ctx context.Context, phone *entities.Phone) error

	// ReservePushSlot atomically records a push to the phone if the previous push was at least spacing ago.
	// It returns 0 when the push may go now, or how long to wait before trying again.
	ReservePushSlot(ctx context.Context, phoneID uuid.UUID, spacing time.Duration) (time.Duration, error)

	// Index entities.Phone of a user
	Index(ctx context.Context, userID entities.UserID, params IndexParams) (*[]entities.Phone, error)

	// Load a phone by user and phone number
	Load(ctx context.Context, userID entities.UserID, phoneNumber string) (*entities.Phone, error)

	// LoadByID a phone by ID
	LoadByID(ctx context.Context, userID entities.UserID, phoneID uuid.UUID) (*entities.Phone, error)

	// LoadByIDs loads phones by their IDs
	LoadByIDs(ctx context.Context, userID entities.UserID, phoneIDs []string) (*[]entities.Phone, error)

	// Rename updates the phone number and all references to it in a single transaction
	Rename(ctx context.Context, userID entities.UserID, phoneID uuid.UUID, oldNumber string, newNumber string) error

	// Delete an entities.Phone
	Delete(ctx context.Context, userID entities.UserID, phoneID uuid.UUID) error

	// NullifyScheduleID sets MessageSendScheduleID to NULL for all phones referencing the given schedule
	NullifyScheduleID(ctx context.Context, userID entities.UserID, scheduleID uuid.UUID) error

	// DeleteAllForUser deletes all entities.Phone for a user
	DeleteAllForUser(ctx context.Context, userID entities.UserID) error
}
