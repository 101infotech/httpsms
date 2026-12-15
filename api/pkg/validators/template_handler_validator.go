package validators

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/google/uuid"
)

const maxTemplateBrandLength = 60

// TemplateHandlerValidator validates models used in handlers.TemplateHandler.
type TemplateHandlerValidator struct {
	validator
	logger telemetry.Logger
	tracer telemetry.Tracer
}

// NewTemplateHandlerValidator creates a new TemplateHandlerValidator.
func NewTemplateHandlerValidator(logger telemetry.Logger, tracer telemetry.Tracer) (v *TemplateHandlerValidator) {
	return &TemplateHandlerValidator{
		logger: logger.WithService(fmt.Sprintf("%T", v)),
		tracer: tracer,
	}
}

// ValidateStore validates a template create or update request.
func (validator *TemplateHandlerValidator) ValidateStore(_ context.Context, request requests.TemplateStore) url.Values {
	result := url.Values{}
	if request.Name == "" {
		result.Add("name", "The template name is required.")
	} else if utf8.RuneCountInString(request.Name) > entities.MaxTemplateNameLength {
		result.Add("name", fmt.Sprintf("The template name must not be longer than %d characters.", entities.MaxTemplateNameLength))
	}
	if utf8.RuneCountInString(request.Brand) > maxTemplateBrandLength {
		result.Add("brand", fmt.Sprintf("The brand must not be longer than %d characters.", maxTemplateBrandLength))
	}
	if _, ok := entities.ParseTemplateKind(request.Kind); !ok {
		result.Add("kind", "The type must be one of [sales, news, customers].")
	}
	if _, ok := entities.ParseTemplateLanguage(request.Language); !ok {
		result.Add("language", "The language must be [ne] or [en].")
	}
	validateTemplateContent(result, "content", request.Content, entities.MaxTemplateContentLength)
	return result
}

// ValidateSignatures validates a brand signatures request.
func (validator *TemplateHandlerValidator) ValidateSignatures(_ context.Context, request requests.BrandSignaturesStore) url.Values {
	result := url.Values{}
	if len(request.Signatures) > entities.MaxBrandSignatures {
		result.Add("signatures", fmt.Sprintf("You can save at most %d brand signatures.", entities.MaxBrandSignatures))
	}
	for index, item := range request.Signatures {
		if item.Brand == "" {
			result.Add("signatures", fmt.Sprintf("Signature %d needs a brand.", index+1))
		}
		if utf8.RuneCountInString(item.Signature) > entities.MaxBrandSignatureLength {
			result.Add("signatures", fmt.Sprintf("The signature for [%s] must not be longer than %d characters.", item.Brand, entities.MaxBrandSignatureLength))
		}
	}
	return result
}

// validateTemplateContent checks the text is present, short enough and uses
// only known variables.
func validateTemplateContent(result url.Values, field string, content string, maxLength int) {
	if strings.TrimSpace(content) == "" {
		result.Add(field, "The message text is required.")
		return
	}
	if utf8.RuneCountInString(content) > maxLength {
		result.Add(field, fmt.Sprintf("The message text must not be longer than %d characters.", maxLength))
	}
	if unknown := entities.TemplateUnknownVariables(content); len(unknown) > 0 {
		result.Add(field, fmt.Sprintf(
			"Unknown variable {%s}. Use one of {%s}, with an optional fallback like {name|Hajur}.",
			strings.Join(unknown, "}, {"),
			strings.Join(entities.TemplateVariables, "}, {"),
		))
	}
}

// maxAudienceCheckRecipients caps the numbers checked in one request.
const maxAudienceCheckRecipients = 20000

// ValidateAudienceCheck validates a guardrail check request.
func (validator *TemplateHandlerValidator) ValidateAudienceCheck(_ context.Context, request requests.AudienceCheck) url.Values {
	result := url.Values{}
	if len(request.Recipients) == 0 {
		result.Add("recipients", "Add at least one recipient.")
	}
	if len(request.Recipients) > maxAudienceCheckRecipients {
		result.Add("recipients", fmt.Sprintf("Check at most %d recipients at a time.", maxAudienceCheckRecipients))
	}
	if request.TemplateID != "" {
		if _, err := uuid.Parse(request.TemplateID); err != nil {
			result.Add("template_id", "The template_id must be a valid UUID.")
		}
	}
	return result
}
