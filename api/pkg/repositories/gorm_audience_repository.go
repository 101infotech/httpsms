package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// audienceQueryChunk caps the phone numbers in one query.
const audienceQueryChunk = 1000

// gormAudienceRepository queries message history for the send guardrails.
type gormAudienceRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	db     *gorm.DB
}

// NewGormAudienceRepository creates the GORM version of the AudienceRepository.
func NewGormAudienceRepository(logger telemetry.Logger, tracer telemetry.Tracer, db *gorm.DB) AudienceRepository {
	return &gormAudienceRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormAudienceRepository{})),
		tracer: tracer,
		db:     db,
	}
}

func (repository *gormAudienceRepository) StoreCampaignTemplate(ctx context.Context, campaign *entities.CampaignTemplate) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(campaign).Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store campaign template for request [%s]", campaign.RequestID))
	}
	return nil
}

func (repository *gormAudienceRepository) RecentBulkRecipients(ctx context.Context, userID entities.UserID, contacts []string, since time.Time, excludeRequestID string) ([]string, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	result := make([]string, 0)
	for start := 0; start < len(contacts); start += audienceQueryChunk {
		chunk := contacts[start:min(start+audienceQueryChunk, len(contacts))]
		found := make([]string, 0)
		err := repository.db.WithContext(ctx).Raw(`
			SELECT DISTINCT contact FROM messages
			WHERE user_id = ? AND contact IN ? AND request_id LIKE ? AND request_id <> ?
				AND status IN ? AND created_at >= ?
		`, userID, chunk, entities.BulkRequestIDPrefix+"%", excludeRequestID, audienceCountedStatuses, since).
			Scan(&found).Error
		if err != nil {
			return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot find recent bulk recipients for user [%s]", userID))
		}
		result = append(result, found...)
	}
	return result, nil
}

func (repository *gormAudienceRepository) TemplateRecipients(ctx context.Context, userID entities.UserID, templateID uuid.UUID, contacts []string, excludeRequestID string) ([]string, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	result := make([]string, 0)
	for start := 0; start < len(contacts); start += audienceQueryChunk {
		chunk := contacts[start:min(start+audienceQueryChunk, len(contacts))]
		found := make([]string, 0)
		err := repository.db.WithContext(ctx).Raw(`
			SELECT DISTINCT m.contact FROM messages m
			JOIN campaign_templates c ON c.request_id = m.request_id AND c.user_id = m.user_id
			WHERE m.user_id = ? AND c.template_id = ? AND m.contact IN ? AND m.request_id <> ?
				AND m.status IN ?
		`, userID, templateID, chunk, excludeRequestID, audienceCountedStatuses).
			Scan(&found).Error
		if err != nil {
			return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot find recipients of template [%s] for user [%s]", templateID, userID))
		}
		result = append(result, found...)
	}
	return result, nil
}

func (repository *gormAudienceRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&entities.CampaignTemplate{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete campaign templates for user [%s]", userID))
	}
	return nil
}
