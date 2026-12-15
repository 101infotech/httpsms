package requests

import (
	"strings"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/lib/pq"
)

// ContactUpdateRequest updates an existing contact.
type ContactUpdateRequest struct {
	request
	Name         string   `json:"name" example:"Alice Smith"`
	BusinessName string   `json:"business_name" example:"Everest Boys Hostel"`
	Emails       []string `json:"emails,omitempty"`
	PhoneNumbers []string `json:"phone_numbers"`
	Groups       []string `json:"groups,omitempty" example:"Students,Staff"`
	Brands       []string `json:"brands,omitempty" example:"Saubhagya Construction"`
	Interests    []string `json:"interests,omitempty" example:"Naksa Pass,3D Design"`
	Stage        string   `json:"stage,omitempty" example:"new"`
	Area         string   `json:"area,omitempty" example:"valley"`
	// OptedOut opts the contact out of (true) or back into (false) marketing SMS; omit to keep it unchanged.
	OptedOut     *bool             `json:"opted_out,omitempty" example:"false"`
	OptOutReason string            `json:"opt_out_reason,omitempty" example:"replied STOP"`
	Properties   map[string]string `json:"properties,omitempty"`
}

// ToItem returns the update as a ContactItem for shared validation.
func (input *ContactUpdateRequest) ToItem() ContactItem {
	return ContactItem{
		Name:         input.Name,
		BusinessName: input.BusinessName,
		Emails:       input.Emails,
		PhoneNumbers: input.PhoneNumbers,
		Groups:       input.Groups,
		Brands:       input.Brands,
		Interests:    input.Interests,
		Stage:        input.Stage,
		Area:         input.Area,
		OptedOut:     input.OptedOut,
		OptOutReason: input.OptOutReason,
		Properties:   input.Properties,
	}
}

// Sanitize trims and normalizes the update request.
func (input ContactUpdateRequest) Sanitize() ContactUpdateRequest {
	input.Name = strings.TrimSpace(input.Name)
	input.BusinessName = strings.TrimSpace(input.BusinessName)
	input.Emails = sanitizeUniqueStrings(input.Emails, func(value string) string {
		return strings.ToLower(strings.TrimSpace(value))
	})
	input.PhoneNumbers = sanitizeUniqueStrings(input.PhoneNumbers, func(value string) string {
		var base request
		return base.sanitizeAddress(value)
	})
	item := SanitizeContactItem(input.ToItem())
	input.Groups = item.Groups
	input.Brands = item.Brands
	input.Interests = item.Interests
	input.Stage = item.Stage
	input.Area = item.Area
	input.OptOutReason = item.OptOutReason
	input.Properties = item.Properties
	return input
}

// ApplyTo mutates an existing contact with the update values.
func (input *ContactUpdateRequest) ApplyTo(contact *entities.Contact) {
	contact.Name = input.Name
	contact.BusinessName = input.BusinessName
	contact.Emails = pq.StringArray(input.Emails)
	contact.PhoneNumbers = pq.StringArray(input.PhoneNumbers)
	contact.Groups = entities.SanitizeContactGroups(input.Groups)
	contact.Brands = entities.SanitizeContactLabels(input.Brands)
	contact.Interests = entities.SanitizeContactLabels(input.Interests)
	if stage, ok := entities.ParseContactStage(input.Stage); ok {
		contact.Stage = stage
	}
	if area, ok := entities.ParseContactArea(input.Area); ok {
		contact.Area = area
	}
	contact.Properties = entities.ContactProperties(input.Properties)
	now := time.Now().UTC()
	if input.OptedOut != nil {
		switch {
		case *input.OptedOut && contact.OptedOutAt == nil:
			contact.OptedOutAt = &now
			contact.OptOutReason = input.OptOutReason
		case *input.OptedOut:
			contact.OptOutReason = input.OptOutReason
		default:
			contact.OptedOutAt = nil
			contact.OptOutReason = ""
		}
	}
	contact.UpdatedAt = now
}
