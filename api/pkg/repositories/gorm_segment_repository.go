package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// gormSegmentRepository is responsible for persisting entities.Segment.
type gormSegmentRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	db     *gorm.DB
}

// NewGormSegmentRepository creates the GORM version of the SegmentRepository.
func NewGormSegmentRepository(logger telemetry.Logger, tracer telemetry.Tracer, db *gorm.DB) SegmentRepository {
	return &gormSegmentRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormSegmentRepository{})),
		tracer: tracer,
		db:     db,
	}
}

func (repository *gormSegmentRepository) Store(ctx context.Context, segment *entities.Segment) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Create(segment).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store segment [%s]", segment.ID))
	}
	return nil
}

func (repository *gormSegmentRepository) Update(ctx context.Context, segment *entities.Segment) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Save(segment).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update segment [%s]", segment.ID))
	}
	return nil
}

func (repository *gormSegmentRepository) Load(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) (*entities.Segment, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	segment := new(entities.Segment)
	err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", segmentID).First(segment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "segment [%s] for user [%s] does not exist", segmentID, userID))
	}
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load segment [%s] for user [%s]", segmentID, userID))
	}
	return segment, nil
}

func (repository *gormSegmentRepository) Index(ctx context.Context, userID entities.UserID) ([]*entities.Segment, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	segments := make([]*entities.Segment, 0)
	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Order("lower(name) ASC").Find(&segments).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list segments for user [%s]", userID))
	}
	return segments, nil
}

func (repository *gormSegmentRepository) Delete(ctx context.Context, userID entities.UserID, segmentID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", segmentID).Delete(&entities.Segment{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete segment [%s] for user [%s]", segmentID, userID))
	}
	return nil
}

func (repository *gormSegmentRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&entities.Segment{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all segments for user [%s]", userID))
	}
	return nil
}
