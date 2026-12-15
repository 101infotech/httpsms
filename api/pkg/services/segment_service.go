package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
)

// ErrCodeSegmentConflict is returned when a segment name is taken or the limit is reached.
const ErrCodeSegmentConflict = stacktrace.ErrorCode(4001)

// SegmentService manages saved contact segments and counts their members.
type SegmentService struct {
	service
	logger   telemetry.Logger
	tracer   telemetry.Tracer
	segments repositories.SegmentRepository
	contacts repositories.ContactRepository
}

// NewSegmentService creates a new SegmentService.
func NewSegmentService(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	segments repositories.SegmentRepository,
	contacts repositories.ContactRepository,
) (s *SegmentService) {
	return &SegmentService{
		logger:   logger.WithService(fmt.Sprintf("%T", s)),
		tracer:   tracer,
		segments: segments,
		contacts: contacts,
	}
}

// SegmentParams are the editable fields of a segment.
type SegmentParams struct {
	Name        string
	Description string
	Filter      entities.ContactFilter
}

// Index lists the user's segments with live member counts.
func (service *SegmentService) Index(ctx context.Context, userID entities.UserID) ([]*entities.Segment, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	segments, err := service.segments.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list segments for user [%s]", userID))
	}
	for _, segment := range segments {
		if err = service.fillCounts(ctx, userID, segment); err != nil {
			return nil, service.tracer.WrapErrorSpan(span, err)
		}
	}
	return segments, nil
}

// Get loads one segment with live member counts.
func (service *SegmentService) Get(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) (*entities.Segment, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	segment, err := service.segments.Load(ctx, userID, segmentID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load segment"))
	}
	if err = service.fillCounts(ctx, userID, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, err)
	}
	return segment, nil
}

// Filter returns a saved segment's filter without counting its members.
func (service *SegmentService) Filter(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) (*entities.ContactFilter, error) {
	segment, err := service.segments.Load(ctx, userID, segmentID)
	if err != nil {
		return nil, stacktrace.Propagate(err, "cannot load segment")
	}
	return &segment.Filter, nil
}

// Preview counts the contacts an unsaved filter would match.
func (service *SegmentService) Preview(ctx context.Context, userID entities.UserID, filter entities.ContactFilter) (*entities.Segment, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	segment := &entities.Segment{UserID: userID, Filter: filter}
	if err := service.fillCounts(ctx, userID, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, err)
	}
	return segment, nil
}

// Create saves a new segment.
func (service *SegmentService) Create(ctx context.Context, userID entities.UserID, params SegmentParams) (*entities.Segment, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	existing, err := service.segments.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list segments for user [%s]", userID))
	}
	if len(existing) >= entities.MaxSegments {
		return nil, stacktrace.NewErrorWithCodef(ErrCodeSegmentConflict, "You can save at most %d segments.", entities.MaxSegments)
	}
	if err = checkSegmentName(existing, params.Name, uuid.Nil); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	segment := &entities.Segment{
		ID:          uuid.New(),
		UserID:      userID,
		Name:        params.Name,
		Description: params.Description,
		Filter:      params.Filter,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err = service.segments.Store(ctx, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store segment for user [%s]", userID))
	}
	if err = service.fillCounts(ctx, userID, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, err)
	}
	return segment, nil
}

// Update changes a segment's name, description and filter.
func (service *SegmentService) Update(ctx context.Context, userID entities.UserID, segmentID uuid.UUID, params SegmentParams) (*entities.Segment, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	segment, err := service.segments.Load(ctx, userID, segmentID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load segment"))
	}
	existing, err := service.segments.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list segments for user [%s]", userID))
	}
	if err = checkSegmentName(existing, params.Name, segmentID); err != nil {
		return nil, err
	}

	segment.Name = params.Name
	segment.Description = params.Description
	segment.Filter = params.Filter
	segment.UpdatedAt = time.Now().UTC()
	if err = service.segments.Update(ctx, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update segment [%s]", segmentID))
	}
	if err = service.fillCounts(ctx, userID, segment); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, err)
	}
	return segment, nil
}

// Delete removes a segment. Its contacts are not touched.
func (service *SegmentService) Delete(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if _, err := service.segments.Load(ctx, userID, segmentID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load segment"))
	}
	if err := service.segments.Delete(ctx, userID, segmentID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete segment [%s]", segmentID))
	}
	return nil
}

// DeleteAllForUser removes every segment owned by a user.
func (service *SegmentService) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	return service.segments.DeleteAllForUser(ctx, userID)
}

func (service *SegmentService) fillCounts(ctx context.Context, userID entities.UserID, segment *entities.Segment) error {
	filter := segment.Filter
	count, err := service.contacts.Count(ctx, userID, repositories.IndexParams{Segment: &filter})
	if err != nil {
		return stacktrace.Propagatef(err, "cannot count contacts in segment [%s]", segment.ID)
	}
	sendable, err := service.contacts.Count(ctx, userID, repositories.IndexParams{
		Segment: &filter,
		Contact: entities.ContactFilter{Consent: entities.ContactConsentSubscribed},
	})
	if err != nil {
		return stacktrace.Propagatef(err, "cannot count sendable contacts in segment [%s]", segment.ID)
	}
	segment.Count, segment.SendableCount = count, sendable
	return nil
}

func checkSegmentName(existing []*entities.Segment, name string, self uuid.UUID) error {
	for _, segment := range existing {
		if segment.ID != self && strings.EqualFold(segment.Name, name) {
			return stacktrace.NewErrorWithCodef(ErrCodeSegmentConflict, "A segment named [%s] already exists.", segment.Name)
		}
	}
	return nil
}
