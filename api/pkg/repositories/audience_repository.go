package repositories

import (
	"context"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
)

// AudienceRepository answers who already got bulk SMS, for the send guardrails.
type AudienceRepository interface {
	// StoreCampaignTemplate records the template a campaign used. Storing the same request again is a no-op.
	StoreCampaignTemplate(ctx context.Context, campaign *entities.CampaignTemplate) error

	// RecentBulkRecipients returns which of the contacts got a bulk SMS created at or after since,
	// ignoring messages of excludeRequestID (the campaign being sent).
	RecentBulkRecipients(ctx context.Context, userID entities.UserID, contacts []string, since time.Time, excludeRequestID string) ([]string, error)

	// TemplateRecipients returns which of the contacts got a campaign sent with the template,
	// ignoring messages of excludeRequestID.
	TemplateRecipients(ctx context.Context, userID entities.UserID, templateID uuid.UUID, contacts []string, excludeRequestID string) ([]string, error)

	// DeleteAllForUser deletes the user's campaign template records.
	DeleteAllForUser(ctx context.Context, userID entities.UserID) error
}

// audienceCountedStatuses are message statuses that mean the SMS went out or
// still will; failed, expired and cancelled (deleted) messages do not count.
var audienceCountedStatuses = []entities.MessageStatus{
	entities.MessageStatusPending,
	entities.MessageStatusScheduled,
	entities.MessageStatusSending,
	entities.MessageStatusSent,
	entities.MessageStatusDelivered,
}
