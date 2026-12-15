package requests

import (
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/services"
)

// SegmentStore creates or updates a saved segment.
type SegmentStore struct {
	request
	Name        string                 `json:"name" example:"Construction · Naksa Pass · Valley"`
	Description string                 `json:"description" example:"New and contacted leads in the valley who asked about Naksa Pass" validate:"optional"`
	Filter      entities.ContactFilter `json:"filter"`
}

// Sanitize trims the segment fields.
func (input *SegmentStore) Sanitize() SegmentStore {
	input.Name = strings.Join(strings.Fields(input.Name), " ")
	input.Description = strings.TrimSpace(input.Description)
	input.Filter = input.Filter.Sanitize()
	return *input
}

// ToParams converts the request into services.SegmentParams.
func (input *SegmentStore) ToParams() services.SegmentParams {
	return services.SegmentParams{Name: input.Name, Description: input.Description, Filter: input.Filter}
}

// SegmentPreview counts the contacts an unsaved filter matches.
type SegmentPreview struct {
	request
	Filter entities.ContactFilter `json:"filter"`
}

// Sanitize cleans the filter.
func (input *SegmentPreview) Sanitize() SegmentPreview {
	input.Filter = input.Filter.Sanitize()
	return *input
}
