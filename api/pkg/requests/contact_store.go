package requests

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// ContactItem is a single contact in a create request.
type ContactItem struct {
	Name         string            `json:"name" example:"Alice Smith"`
	BusinessName string            `json:"business_name,omitempty" example:"Everest Boys Hostel"`
	Emails       []string          `json:"emails,omitempty"`
	PhoneNumbers []string          `json:"phone_numbers"`
	Groups       []string          `json:"groups,omitempty" example:"Students,Staff"`
	Brands       []string          `json:"brands,omitempty" example:"Saubhagya Construction"`
	Interests    []string          `json:"interests,omitempty" example:"Naksa Pass,3D Design"`
	Stage        string            `json:"stage,omitempty" example:"new"`
	Area         string            `json:"area,omitempty" example:"valley"`
	OptedOut     *bool             `json:"opted_out,omitempty" example:"false"`
	OptOutReason string            `json:"opt_out_reason,omitempty" example:"replied STOP"`
	Properties   map[string]string `json:"properties,omitempty"`
}

// ContactStoreRequest creates one or many contacts.
type ContactStoreRequest struct {
	request
	Contacts []ContactItem `json:"contacts"`
}

// UnmarshalJSON accepts either a JSON array of contacts or {"contacts":[...]}.
func (input *ContactStoreRequest) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "[") {
		var items []ContactItem
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		input.Contacts = items
		return nil
	}

	type alias ContactStoreRequest
	var wrapper alias
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return err
	}

	input.Contacts = wrapper.Contacts
	return nil
}

// Sanitize trims and normalizes each contact item.
func (input ContactStoreRequest) Sanitize() ContactStoreRequest {
	for index := range input.Contacts {
		input.Contacts[index] = SanitizeContactItem(input.Contacts[index])
	}
	return input
}

// ToContacts converts the request into persistable entities.Contact records.
func (input *ContactStoreRequest) ToContacts(userID entities.UserID) []*entities.Contact {
	now := time.Now().UTC()
	contacts := make([]*entities.Contact, 0, len(input.Contacts))
	for _, item := range input.Contacts {
		properties := item.Properties
		if properties == nil {
			properties = map[string]string{}
		}

		stage, ok := entities.ParseContactStage(item.Stage)
		if !ok {
			stage = entities.ContactStageNew
		}
		area, _ := entities.ParseContactArea(item.Area)
		contact := &entities.Contact{
			ID:           uuid.New(),
			UserID:       userID,
			Name:         item.Name,
			BusinessName: item.BusinessName,
			Emails:       pq.StringArray(item.Emails),
			PhoneNumbers: pq.StringArray(item.PhoneNumbers),
			Groups:       entities.SanitizeContactGroups(item.Groups),
			Brands:       entities.SanitizeContactLabels(item.Brands),
			Interests:    entities.SanitizeContactLabels(item.Interests),
			Stage:        stage,
			Area:         area,
			Properties:   entities.ContactProperties(properties),
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if item.OptedOut != nil && *item.OptedOut {
			contact.OptedOutAt = &now
			contact.OptOutReason = item.OptOutReason
		}
		contacts = append(contacts, contact)
	}
	return contacts
}

// SanitizeContactItem trims and normalizes a single contact item so the CSV
// upload and JSON create paths accept and normalize identical values (e.g. a
// phone number without a leading "+" or an email with mixed case/whitespace).
func SanitizeContactItem(item ContactItem) ContactItem {
	item.Name = strings.TrimSpace(item.Name)
	item.BusinessName = strings.TrimSpace(item.BusinessName)
	item.Emails = sanitizeUniqueStrings(item.Emails, func(value string) string {
		return strings.ToLower(strings.TrimSpace(value))
	})
	item.PhoneNumbers = sanitizeUniqueStrings(item.PhoneNumbers, func(value string) string {
		var base request
		return base.sanitizeAddress(value)
	})
	item.Groups = []string(entities.SanitizeContactGroups(item.Groups))
	item.Brands = []string(entities.SanitizeContactLabels(item.Brands))
	item.Interests = []string(entities.SanitizeContactLabels(item.Interests))
	item.Stage = strings.TrimSpace(item.Stage)
	if stage, ok := entities.ParseContactStage(item.Stage); ok {
		item.Stage = string(stage)
	}
	item.Area = strings.TrimSpace(item.Area)
	if area, ok := entities.ParseContactArea(item.Area); ok {
		item.Area = string(area)
	}
	item.OptOutReason = strings.TrimSpace(item.OptOutReason)
	item.Properties = sanitizeContactProperties(item.Properties)
	return item
}

// sanitizeContactProperties trims keys and values and drops empty ones.
func sanitizeContactProperties(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		result[key] = value
	}
	return result
}
