package entities

import (
	"database/sql/driver"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// EntityNameContact is the entitlement entity name for contacts.
const EntityNameContact = "Contact"

const (
	// MaxContactGroups is the maximum number of groups a contact can belong to.
	MaxContactGroups = 20
	// MaxContactGroupNameLength is the maximum length of a contact group name in runes.
	MaxContactGroupNameLength = 50
)

// ContactGroup is a group label with the number of contacts that carry it.
type ContactGroup struct {
	Name  string `json:"name" example:"Students"`
	Count int64  `json:"count" example:"42"`
}

// SanitizeContactGroups trims, drops empty values, removes case-insensitive
// duplicates and enforces the group count/length limits.
func SanitizeContactGroups(values []string) pq.StringArray {
	result := make(pq.StringArray, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if utf8.RuneCountInString(value) > MaxContactGroupNameLength {
			value = strings.TrimSpace(string([]rune(value)[:MaxContactGroupNameLength]))
			if value == "" {
				continue
			}
		}
		key := strings.ToLower(value)
		if _, found := seen[key]; found {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
		if len(result) == MaxContactGroups {
			break
		}
	}
	return result
}

// ContactStage is where a contact is in the sales pipeline.
type ContactStage string

// Contact stages, from first touch to outcome.
const (
	ContactStageNew           = ContactStage("new")
	ContactStageContacted     = ContactStage("contacted")
	ContactStageBooked        = ContactStage("booked")
	ContactStageCustomer      = ContactStage("customer")
	ContactStageNotInterested = ContactStage("not_interested")
	ContactStageStopped       = ContactStage("stopped")
	ContactStageLost          = ContactStage("lost")
)

// ContactStages lists every valid stage in pipeline order.
var ContactStages = []ContactStage{
	ContactStageNew, ContactStageContacted, ContactStageBooked, ContactStageCustomer,
	ContactStageNotInterested, ContactStageStopped, ContactStageLost,
}

// ParseContactStage normalizes a stage value; an unknown or empty value returns ("", false).
func ParseContactStage(value string) (ContactStage, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer(" ", "_", "-", "_").Replace(value)
	for _, stage := range ContactStages {
		if string(stage) == value {
			return stage, true
		}
	}
	return "", false
}

// ContactArea is a coarse location used for targeting.
type ContactArea string

// Contact areas. An empty area means unknown.
const (
	ContactAreaUnknown = ContactArea("")
	ContactAreaValley  = ContactArea("valley")
	ContactAreaOutside = ContactArea("outside")
)

// ParseContactArea normalizes an area value; unknown text maps to ContactAreaUnknown with ok=false.
func ParseContactArea(value string) (ContactArea, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "valley", "kathmandu valley", "inside valley":
		return ContactAreaValley, true
	case "outside", "outside valley", "out of valley":
		return ContactAreaOutside, true
	case "", "unknown":
		return ContactAreaUnknown, true
	}
	return ContactAreaUnknown, false
}

const (
	// MaxContactLabels is the maximum number of brands or interests on a contact.
	MaxContactLabels = 20
	// MaxContactProperties is the maximum number of properties on a contact.
	MaxContactProperties = 30
	// MaxContactPropertyLength is the maximum length of a property key or value in runes.
	MaxContactPropertyLength = 500
)

// SanitizeContactLabels cleans brand or interest labels with the same rules as groups.
func SanitizeContactLabels(values []string) pq.StringArray {
	return SanitizeContactGroups(values)
}

// ContactFacet is a filter value with the number of contacts that have it.
type ContactFacet struct {
	Value string `json:"value" example:"Saubhagya Construction"`
	Count int64  `json:"count" example:"42"`
}

// ContactFacets are the values contacts can be filtered by, with counts.
type ContactFacets struct {
	Brands    []ContactFacet `json:"brands"`
	Interests []ContactFacet `json:"interests"`
	Stages    []ContactFacet `json:"stages"`
	Areas     []ContactFacet `json:"areas"`
	Total     int64          `json:"total" example:"11831"`
	OptedOut  int64          `json:"opted_out" example:"267"`
}

// ContactProperties is a free-form key/value map persisted as a jsonb column.
type ContactProperties map[string]string

var _ driver.Valuer = ContactProperties{}

// Value implements driver.Valuer, serializing the map to JSON bytes.
func (p ContactProperties) Value() (driver.Value, error) {
	if p == nil {
		return []byte("{}"), nil
	}

	data, err := json.Marshal(p)
	if err != nil {
		return nil, stacktrace.Propagatef(err, "cannot marshal ContactProperties")
	}

	return data, nil
}

// Scan implements sql.Scanner, deserializing jsonb bytes/string into the map.
func (p *ContactProperties) Scan(src any) error {
	if src == nil {
		*p = ContactProperties{}
		return nil
	}

	var data []byte
	switch value := src.(type) {
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return stacktrace.NewErrorf("unsupported type [%T] for ContactProperties", src)
	}

	if len(data) == 0 {
		*p = ContactProperties{}
		return nil
	}

	result := ContactProperties{}
	if err := json.Unmarshal(data, &result); err != nil {
		return stacktrace.Propagatef(err, "cannot unmarshal ContactProperties")
	}

	*p = result
	return nil
}

// Contact represents a saved contact belonging to a user.
type Contact struct {
	ID           uuid.UUID      `json:"id" gorm:"primaryKey;type:uuid" bson:"_id" example:"32343a19-da5e-4b1b-a767-3298a73703cb"`
	UserID       UserID         `json:"user_id" gorm:"index" bson:"user_id" example:"WB7DRDWrJZRGbYrv2CKGkqbzvqdC"`
	Name         string         `json:"name" bson:"name" example:"Alice Smith"`
	BusinessName string         `json:"business_name" bson:"business_name" example:"Everest Boys Hostel"`
	Emails       pq.StringArray `json:"emails" gorm:"type:text[]" bson:"emails" swaggertype:"array,string" example:"alice@example.com"`
	PhoneNumbers pq.StringArray `json:"phone_numbers" gorm:"type:text[]" bson:"phone_numbers" swaggertype:"array,string" example:"+18005550199,+18005550100"`
	Groups       pq.StringArray `json:"groups" gorm:"type:text[]" bson:"groups" swaggertype:"array,string" example:"Students,Staff"`
	// Brands are the businesses this contact is a lead or customer of.
	Brands pq.StringArray `json:"brands" gorm:"type:text[]" bson:"brands" swaggertype:"array,string" example:"Saubhagya Construction"`
	// Interests are the services or products the contact asked about.
	Interests pq.StringArray `json:"interests" gorm:"type:text[]" bson:"interests" swaggertype:"array,string" example:"Naksa Pass,3D Design"`
	// Stage is where the contact is in the sales pipeline, see ContactStages.
	Stage ContactStage `json:"stage" gorm:"index;not null;default:new" bson:"stage" example:"new"`
	// Area is "valley", "outside" or empty when unknown.
	Area ContactArea `json:"area" gorm:"not null;default:''" bson:"area" example:"valley"`
	// OptedOutAt is set when the contact must not receive marketing SMS.
	OptedOutAt *time.Time `json:"opted_out_at" bson:"opted_out_at" example:"2022-06-05T14:26:02.302718+03:00" validate:"optional"`
	// OptOutReason says why the contact was opted out, e.g. "replied STOP" or "wrong number".
	OptOutReason string            `json:"opt_out_reason" gorm:"not null;default:''" bson:"opt_out_reason" example:"replied STOP"`
	Properties   ContactProperties `json:"properties" gorm:"type:jsonb" bson:"properties" swaggertype:"object,string"`
	CreatedAt    time.Time         `json:"created_at" bson:"created_at" example:"2022-06-05T14:26:02.302718+03:00"`
	UpdatedAt    time.Time         `json:"updated_at" bson:"updated_at" example:"2022-06-05T14:26:02.302718+03:00"`
}

// TableName overrides the table name used by Contact.
func (Contact) TableName() string {
	return "contacts"
}

// MergeImport folds an imported record into an existing contact that shares a
// phone number. Non-empty imported values replace name, business name, brands,
// interests, stage and area; phone numbers, emails and groups are unioned;
// properties are merged key by key. An opt-out is never undone by an import.
func (contact *Contact) MergeImport(imported *Contact) {
	if imported.Name != "" {
		contact.Name = imported.Name
	}
	if imported.BusinessName != "" {
		contact.BusinessName = imported.BusinessName
	}
	contact.PhoneNumbers = unionStrings(contact.PhoneNumbers, imported.PhoneNumbers, false)
	contact.Emails = unionStrings(contact.Emails, imported.Emails, true)
	contact.Groups = SanitizeContactGroups(append(append([]string{}, contact.Groups...), imported.Groups...))
	if len(imported.Brands) > 0 {
		contact.Brands = imported.Brands
	}
	if len(imported.Interests) > 0 {
		contact.Interests = imported.Interests
	}
	if imported.Stage != "" && (imported.Stage != ContactStageNew || contact.Stage == "") {
		contact.Stage = imported.Stage
	}
	if imported.Area != ContactAreaUnknown {
		contact.Area = imported.Area
	}
	if contact.OptedOutAt == nil && imported.OptedOutAt != nil {
		contact.OptedOutAt = imported.OptedOutAt
		contact.OptOutReason = imported.OptOutReason
	}
	if contact.Properties == nil {
		contact.Properties = ContactProperties{}
	}
	for key, value := range imported.Properties {
		contact.Properties[key] = value
	}
	contact.UpdatedAt = imported.UpdatedAt
}

func unionStrings(existing []string, extra []string, foldCase bool) pq.StringArray {
	result := make(pq.StringArray, 0, len(existing)+len(extra))
	seen := make(map[string]struct{}, len(existing)+len(extra))
	for _, value := range append(append([]string{}, existing...), extra...) {
		key := value
		if foldCase {
			key = strings.ToLower(value)
		}
		if _, found := seen[key]; found || value == "" {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
	}
	return result
}
