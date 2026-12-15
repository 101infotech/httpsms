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

// gormTemplateRepository is responsible for persisting entities.Template.
type gormTemplateRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	db     *gorm.DB
}

// NewGormTemplateRepository creates the GORM version of the TemplateRepository.
func NewGormTemplateRepository(logger telemetry.Logger, tracer telemetry.Tracer, db *gorm.DB) TemplateRepository {
	return &gormTemplateRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormTemplateRepository{})),
		tracer: tracer,
		db:     db,
	}
}

func (repository *gormTemplateRepository) Store(ctx context.Context, template *entities.Template) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Create(template).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store template [%s]", template.ID))
	}
	return nil
}

func (repository *gormTemplateRepository) Update(ctx context.Context, template *entities.Template) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Save(template).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update template [%s]", template.ID))
	}
	return nil
}

func (repository *gormTemplateRepository) Load(ctx context.Context, userID entities.UserID, templateID uuid.UUID) (*entities.Template, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	template := new(entities.Template)
	err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", templateID).First(template).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "template [%s] for user [%s] does not exist", templateID, userID))
	}
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load template [%s] for user [%s]", templateID, userID))
	}
	return template, nil
}

func (repository *gormTemplateRepository) Index(ctx context.Context, userID entities.UserID) ([]*entities.Template, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	templates := make([]*entities.Template, 0)
	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Order("lower(name) ASC").Find(&templates).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list templates for user [%s]", userID))
	}
	return templates, nil
}

func (repository *gormTemplateRepository) Delete(ctx context.Context, userID entities.UserID, templateID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", templateID).Delete(&entities.Template{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete template [%s] for user [%s]", templateID, userID))
	}
	return nil
}

func (repository *gormTemplateRepository) Signatures(ctx context.Context, userID entities.UserID) ([]*entities.BrandSignature, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	signatures := make([]*entities.BrandSignature, 0)
	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Order("lower(brand) ASC").Find(&signatures).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list brand signatures for user [%s]", userID))
	}
	return signatures, nil
}

func (repository *gormTemplateRepository) ReplaceSignatures(ctx context.Context, userID entities.UserID, signatures []*entities.BrandSignature) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&entities.BrandSignature{}).Error; err != nil {
			return err
		}
		if len(signatures) == 0 {
			return nil
		}
		return tx.Create(signatures).Error
	})
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot replace brand signatures for user [%s]", userID))
	}
	return nil
}

func (repository *gormTemplateRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&entities.Template{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", userID).Delete(&entities.BrandSignature{}).Error
	})
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all templates for user [%s]", userID))
	}
	return nil
}
