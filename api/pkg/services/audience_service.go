package services

import (
	"context"
	"fmt"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
)

// audienceLookupChunk caps how many numbers are looked up as contacts at once.
const audienceLookupChunk = 1000

// AudienceService applies the bulk send guardrails: opt-outs, the template
// type's stage rule, "already got this template" and the marketing cap.
type AudienceService struct {
	service
	logger    telemetry.Logger
	tracer    telemetry.Tracer
	audience  repositories.AudienceRepository
	templates repositories.TemplateRepository
	contacts  TemplateContactLookup
	now       func() time.Time
}

// NewAudienceService creates a new AudienceService.
func NewAudienceService(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	audience repositories.AudienceRepository,
	templates repositories.TemplateRepository,
	contacts TemplateContactLookup,
) (s *AudienceService) {
	return &AudienceService{
		logger:    logger.WithService(fmt.Sprintf("%T", s)),
		tracer:    tracer,
		audience:  audience,
		templates: templates,
		contacts:  contacts,
		now:       time.Now,
	}
}

// AudienceCheckParams are the inputs of a guardrail check.
type AudienceCheckParams struct {
	Recipients []string
	// TemplateID, when set, turns on the stage rule and the already-received check.
	TemplateID *uuid.UUID
	// IgnoreCap skips the marketing cap, e.g. for an urgent event change.
	IgnoreCap bool
	// RequestID is the campaign being sent; its own messages are not counted against it.
	RequestID string
}

// Check sorts the recipients into those who may get the message and those
// left out. Each number counts once, under the first reason in this order:
// opted out, stage, already received, recent.
func (service *AudienceService) Check(ctx context.Context, userID entities.UserID, params AudienceCheckParams) (*entities.AudienceCheck, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	recipients := uniqueStrings(params.Recipients)
	result := &entities.AudienceCheck{Total: len(recipients), Recipients: make([]string, 0, len(recipients))}

	var kind entities.TemplateKind
	if params.TemplateID != nil {
		template, err := service.templates.Load(ctx, userID, *params.TemplateID)
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load template"))
		}
		kind = template.Kind
		result.StageRule = entities.StageRule(kind)
	}

	contacts := make(map[string]*entities.Contact, len(recipients))
	for start := 0; start < len(recipients); start += audienceLookupChunk {
		found, err := service.contacts.GetContactMap(ctx, userID, recipients[start:min(start+audienceLookupChunk, len(recipients))])
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load contacts for user [%s]", userID))
		}
		for number, contact := range found {
			contacts[number] = contact
		}
	}

	received := map[string]bool{}
	if params.TemplateID != nil {
		numbers, err := service.audience.TemplateRecipients(ctx, userID, *params.TemplateID, recipients, params.RequestID)
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot find earlier recipients of the template"))
		}
		received = toSet(numbers)
	}

	recent := map[string]bool{}
	if !params.IgnoreCap {
		result.CapDays = entities.MarketingCapDays
		since := service.now().UTC().Add(-time.Duration(entities.MarketingCapDays) * 24 * time.Hour)
		numbers, err := service.audience.RecentBulkRecipients(ctx, userID, recipients, since, params.RequestID)
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot find recent bulk recipients"))
		}
		recent = toSet(numbers)
	}

	for _, number := range recipients {
		contact := contacts[number]
		switch {
		case contact != nil && contact.OptedOutAt != nil:
			result.OptedOut++
		case contact != nil && !entities.StageAllowed(kind, contact.Stage):
			result.Stage++
		case received[number]:
			result.AlreadyReceived++
		case recent[number]:
			result.Recent++
		default:
			result.Recipients = append(result.Recipients, number)
		}
	}
	return result, nil
}

// RecordCampaign remembers which template a campaign was sent with.
func (service *AudienceService) RecordCampaign(ctx context.Context, userID entities.UserID, requestID string, templateID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	template, err := service.templates.Load(ctx, userID, templateID)
	if err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load template"))
	}
	campaign := &entities.CampaignTemplate{
		RequestID:    requestID,
		UserID:       userID,
		TemplateID:   templateID,
		TemplateKind: template.Kind,
		CreatedAt:    service.now().UTC(),
	}
	if err = service.audience.StoreCampaignTemplate(ctx, campaign); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot record template of campaign [%s]", requestID))
	}
	return nil
}

// DeleteAllForUser removes the user's campaign template records.
func (service *AudienceService) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	return service.audience.DeleteAllForUser(ctx, userID)
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func toSet(values []string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}
