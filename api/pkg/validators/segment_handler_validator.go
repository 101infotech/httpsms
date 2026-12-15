package validators

import (
	"context"
	"fmt"
	"net/url"
	"unicode/utf8"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
)

const maxSegmentFilterValues = 50

// SegmentHandlerValidator validates models used in handlers.SegmentHandler.
type SegmentHandlerValidator struct {
	validator
	logger telemetry.Logger
	tracer telemetry.Tracer
}

// NewSegmentHandlerValidator creates a new SegmentHandlerValidator.
func NewSegmentHandlerValidator(logger telemetry.Logger, tracer telemetry.Tracer) (v *SegmentHandlerValidator) {
	return &SegmentHandlerValidator{
		logger: logger.WithService(fmt.Sprintf("%T", v)),
		tracer: tracer,
	}
}

// ValidateStore validates a segment create or update request.
func (validator *SegmentHandlerValidator) ValidateStore(_ context.Context, request requests.SegmentStore) url.Values {
	result := url.Values{}
	if request.Name == "" {
		result.Add("name", "The segment name is required.")
	} else if utf8.RuneCountInString(request.Name) > entities.MaxSegmentNameLength {
		result.Add("name", fmt.Sprintf("The segment name must not be longer than %d characters.", entities.MaxSegmentNameLength))
	}
	if utf8.RuneCountInString(request.Description) > 255 {
		result.Add("description", "The description must not be longer than 255 characters.")
	}
	validateContactFilter(result, request.Filter)
	return result
}

// ValidatePreview validates a segment preview request.
func (validator *SegmentHandlerValidator) ValidatePreview(_ context.Context, request requests.SegmentPreview) url.Values {
	result := url.Values{}
	validateContactFilter(result, request.Filter)
	return result
}

func validateContactFilter(result url.Values, filter entities.ContactFilter) {
	for name, values := range map[string][]string{
		"brands": filter.Brands, "interests": filter.Interests, "stages": filter.Stages,
		"areas": filter.Areas, "groups": filter.Groups,
	} {
		if len(values) > maxSegmentFilterValues {
			result.Add("filter", fmt.Sprintf("The filter can have at most %d %s.", maxSegmentFilterValues, name))
		}
	}
	for _, stage := range filter.Stages {
		if _, ok := entities.ParseContactStage(stage); !ok {
			result.Add("filter", fmt.Sprintf("The stage [%s] must be one of [%s].", stage, contactStageList()))
		}
	}
	for _, area := range filter.Areas {
		if area != "valley" && area != "outside" && area != "unknown" {
			result.Add("filter", fmt.Sprintf("The area [%s] must be one of [valley, outside, unknown].", area))
		}
	}
	if filter.Consent != "" && filter.Consent != entities.ContactConsentSubscribed && filter.Consent != entities.ContactConsentOptedOut {
		result.Add("filter", "The consent must be [subscribed] or [opted_out].")
	}
}
