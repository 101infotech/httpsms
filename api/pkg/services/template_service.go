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

// ErrCodeTemplateConflict is returned when a template name is taken or the limit is reached.
const ErrCodeTemplateConflict = stacktrace.ErrorCode(4002)

// TemplateContactLookup finds the saved contacts for phone numbers.
type TemplateContactLookup interface {
	GetContactMap(ctx context.Context, userID entities.UserID, phoneNumbers []string) (map[string]*entities.Contact, error)
}

// TemplateService manages message templates and brand signatures, and fills
// in template variables for each recipient.
type TemplateService struct {
	service
	logger    telemetry.Logger
	tracer    telemetry.Tracer
	templates repositories.TemplateRepository
	contacts  TemplateContactLookup
}

// NewTemplateService creates a new TemplateService.
func NewTemplateService(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	templates repositories.TemplateRepository,
	contacts TemplateContactLookup,
) (s *TemplateService) {
	return &TemplateService{
		logger:    logger.WithService(fmt.Sprintf("%T", s)),
		tracer:    tracer,
		templates: templates,
		contacts:  contacts,
	}
}

// TemplateParams are the editable fields of a template.
type TemplateParams struct {
	Name         string
	Brand        string
	Kind         entities.TemplateKind
	Language     entities.TemplateLanguage
	Content      string
	AddSignature bool
}

// Index lists the user's templates ordered by name.
func (service *TemplateService) Index(ctx context.Context, userID entities.UserID) ([]*entities.Template, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	templates, err := service.templates.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list templates for user [%s]", userID))
	}
	return templates, nil
}

// Get loads one template.
func (service *TemplateService) Get(ctx context.Context, userID entities.UserID, templateID uuid.UUID) (*entities.Template, error) {
	return service.templates.Load(ctx, userID, templateID)
}

// Create saves a new template.
func (service *TemplateService) Create(ctx context.Context, userID entities.UserID, params TemplateParams) (*entities.Template, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	existing, err := service.templates.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list templates for user [%s]", userID))
	}
	if len(existing) >= entities.MaxTemplates {
		return nil, stacktrace.NewErrorWithCodef(ErrCodeTemplateConflict, "You can save at most %d templates.", entities.MaxTemplates)
	}
	if err = checkTemplateName(existing, params.Name, uuid.Nil); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	template := &entities.Template{ID: uuid.New(), UserID: userID, CreatedAt: now}
	applyTemplateParams(template, params, now)
	if err = service.templates.Store(ctx, template); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store template for user [%s]", userID))
	}
	return template, nil
}

// Update changes a template.
func (service *TemplateService) Update(ctx context.Context, userID entities.UserID, templateID uuid.UUID, params TemplateParams) (*entities.Template, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	template, err := service.templates.Load(ctx, userID, templateID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load template"))
	}
	existing, err := service.templates.Index(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list templates for user [%s]", userID))
	}
	if err = checkTemplateName(existing, params.Name, templateID); err != nil {
		return nil, err
	}

	applyTemplateParams(template, params, time.Now().UTC())
	if err = service.templates.Update(ctx, template); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update template [%s]", templateID))
	}
	return template, nil
}

// Delete removes a template. Messages already sent with it are not touched.
func (service *TemplateService) Delete(ctx context.Context, userID entities.UserID, templateID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if _, err := service.templates.Load(ctx, userID, templateID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load template"))
	}
	if err := service.templates.Delete(ctx, userID, templateID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete template [%s]", templateID))
	}
	return nil
}

// Signatures lists the user's brand signatures.
func (service *TemplateService) Signatures(ctx context.Context, userID entities.UserID) ([]*entities.BrandSignature, error) {
	return service.templates.Signatures(ctx, userID)
}

// SaveSignatures replaces the user's brand signatures. Brands with an empty
// signature are dropped; a brand listed twice keeps its last signature.
func (service *TemplateService) SaveSignatures(ctx context.Context, userID entities.UserID, values map[string]string) ([]*entities.BrandSignature, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	now := time.Now().UTC()
	signatures := make([]*entities.BrandSignature, 0, len(values))
	for brand, signature := range values {
		if strings.TrimSpace(signature) == "" {
			continue
		}
		signatures = append(signatures, &entities.BrandSignature{UserID: userID, Brand: brand, Signature: signature, UpdatedAt: now})
	}
	if err := service.templates.ReplaceSignatures(ctx, userID, signatures); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot save brand signatures for user [%s]", userID))
	}
	return service.templates.Signatures(ctx, userID)
}

// Personalize fills in the variables of content for each recipient, in the
// same order as recipients. When templateID is set, its brand and language
// are used for {brand} and {area}; otherwise each contact's first brand is.
func (service *TemplateService) Personalize(ctx context.Context, userID entities.UserID, content string, templateID *uuid.UUID, recipients []string) ([]string, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	brand, language := "", entities.TemplateLanguageNepali
	if templateID != nil {
		template, err := service.templates.Load(ctx, userID, *templateID)
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagate(err, "cannot load template"))
		}
		brand, language = template.Brand, template.Language
	}

	contacts, err := service.contacts.GetContactMap(ctx, userID, recipients)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load contacts for user [%s]", userID))
	}

	result := make([]string, len(recipients))
	for index, recipient := range recipients {
		result[index] = entities.RenderTemplate(content, entities.NewTemplateData(contacts[recipient], brand, language))
	}
	return result, nil
}

// DeleteAllForUser removes every template and signature owned by a user.
func (service *TemplateService) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	return service.templates.DeleteAllForUser(ctx, userID)
}

func applyTemplateParams(template *entities.Template, params TemplateParams, now time.Time) {
	template.Name = params.Name
	template.Brand = params.Brand
	template.Kind = params.Kind
	template.Language = params.Language
	template.Content = params.Content
	template.AddSignature = params.AddSignature
	template.UpdatedAt = now
}

func checkTemplateName(existing []*entities.Template, name string, self uuid.UUID) error {
	for _, template := range existing {
		if template.ID != self && strings.EqualFold(template.Name, name) {
			return stacktrace.NewErrorWithCodef(ErrCodeTemplateConflict, "A template named [%s] already exists.", template.Name)
		}
	}
	return nil
}
