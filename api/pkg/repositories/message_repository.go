package repositories

import (
	"context"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
)

// BulkBatch describes one planned bulk batch slot for a phone
type BulkBatch struct {
	DispatchAt time.Time
	Size       int
	Released   bool
}

// MessageRepository loads and persists an entities.Message
type MessageRepository interface {
	// Store a new entities.Message
	Store(ctx context.Context, message *entities.Message) error

	// Update a new entities.Message
	Update(ctx context.Context, message *entities.Message) error

	// IncreaseSendAttemptCount atomically increments attempts without changing message status.
	IncreaseSendAttemptCount(ctx context.Context, userID entities.UserID, messageID uuid.UUID) error

	// Load an entities.Message by ID
	Load(ctx context.Context, userID entities.UserID, messageID uuid.UUID) (*entities.Message, error)

	// Index entities.Message between 2 phone numbers
	Index(ctx context.Context, userID entities.UserID, owner string, contact string, params IndexParams) (*[]entities.Message, error)

	// LastMessage fetches the last message between an owner and a contact
	LastMessage(ctx context.Context, userID entities.UserID, owner string, contact string) (*entities.Message, error)

	// Search entities.Message for a user
	Search(ctx context.Context, userID entities.UserID, owners []string, types []entities.MessageType, statuses []entities.MessageStatus, params IndexParams) ([]*entities.Message, error)

	// GetBulkMessages fetches a page of bulk message summaries for a user
	GetBulkMessages(ctx context.Context, userID entities.UserID, skip int, limit int) ([]*entities.BulkMessage, error)

	// GetBulkMessage fetches a single bulk message summary for a user
	GetBulkMessage(ctx context.Context, userID entities.UserID, requestID string) (*entities.BulkMessage, error)

	// GetBulkMessageMessages fetches the messages of a bulk message campaign for a user
	GetBulkMessageMessages(ctx context.Context, userID entities.UserID, requestID string, statuses []entities.MessageStatus, skip int, limit int) ([]*entities.Message, error)

	// ResendBulkMessages re-queues the failed or expired messages of a bulk message campaign for a user
	ResendBulkMessages(ctx context.Context, userID entities.UserID, requestID string, statuses []entities.MessageStatus, limit int) ([]*entities.Message, error)

	// BatchesFrom returns the bulk batch slots planned for a phone at or after from, oldest first.
	// Cancelled batches that never left are not returned, so their slots can be reused.
	BatchesFrom(ctx context.Context, userID entities.UserID, owner string, from time.Time) ([]BulkBatch, error)

	// CancelBulkMessages cancels the messages of a bulk campaign that have not been released to a phone yet
	CancelBulkMessages(ctx context.Context, userID entities.UserID, requestID string) (int64, error)

	// ClaimDueBatchMessages marks due, unreleased pending bulk messages as released and returns them, so each is released once
	ClaimDueBatchMessages(ctx context.Context, now time.Time, limit int) ([]*entities.Message, error)

	// ReclaimStuckBatchMessages returns bulk messages released between notBefore and releasedBefore that are still
	// pending (their release event was lost), marking them released again now so they are not reclaimed at once
	ReclaimStuckBatchMessages(ctx context.Context, notBefore time.Time, releasedBefore time.Time, limit int) ([]*entities.Message, error)

	// ClaimLostExpiryChecks returns scheduled or sending messages whose last push was sent longer ago than the phone's
	// expiry (plus grace) with no push still queued, i.e. their expiry check was lost. It touches updated_at so a
	// message is claimed at most once per expiry period.
	ClaimLostExpiryChecks(ctx context.Context, grace time.Duration, notBefore time.Time, limit int) ([]*entities.Message, error)

	// GetOutstanding fetches an entities.Message which is outstanding
	GetOutstanding(ctx context.Context, userID entities.UserID, messageID uuid.UUID, phoneNumbers []string) (*entities.Message, error)

	// Delete an entities.Message by ID
	Delete(ctx context.Context, userID entities.UserID, messageID uuid.UUID) error

	// DeleteByOwnerAndContact deletes messages between an owner and a contact
	DeleteByOwnerAndContact(ctx context.Context, userID entities.UserID, owner string, contact string) error

	// DeleteAllForUser deletes all entities.Message for a user
	DeleteAllForUser(ctx context.Context, userID entities.UserID) error
}
