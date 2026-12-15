package entities

import (
	"database/sql/driver"
	"encoding/json"
	"strings"

	"github.com/NdoleStudio/stacktrace"
)

// Contact consent filter values.
const (
	ContactConsentSubscribed = "subscribed"
	ContactConsentOptedOut   = "opted_out"
)

// ContactFilter selects contacts. Each list matches any of its values; the
// lists are combined with AND. Empty lists and an empty consent do not filter.
type ContactFilter struct {
	Brands    []string `json:"brands" example:"Saubhagya Construction"`
	Interests []string `json:"interests" example:"Naksa Pass"`
	Stages    []string `json:"stages" example:"new,contacted"`
	// Areas holds "valley", "outside" and/or "unknown".
	Areas  []string `json:"areas" example:"valley"`
	Groups []string `json:"groups" example:"Griha Pravesh event"`
	// Consent is "subscribed", "opted_out" or empty for both.
	Consent string `json:"consent" example:"subscribed"`
}

// IsEmpty reports whether the filter matches every contact.
func (filter ContactFilter) IsEmpty() bool {
	return len(filter.Brands) == 0 && len(filter.Interests) == 0 && len(filter.Stages) == 0 &&
		len(filter.Areas) == 0 && len(filter.Groups) == 0 && filter.Consent == ""
}

// Sanitize trims values, drops empty and duplicate ones and normalizes stages and areas.
func (filter ContactFilter) Sanitize() ContactFilter {
	clean := func(values []string, normalize func(string) string) []string {
		result := make([]string, 0, len(values))
		seen := map[string]struct{}{}
		for _, value := range values {
			value = strings.TrimSpace(value)
			if normalize != nil {
				value = normalize(value)
			}
			if _, found := seen[value]; found || value == "" {
				continue
			}
			seen[value] = struct{}{}
			result = append(result, value)
		}
		return result
	}
	filter.Brands = clean(filter.Brands, nil)
	filter.Interests = clean(filter.Interests, nil)
	filter.Groups = clean(filter.Groups, nil)
	filter.Stages = clean(filter.Stages, func(value string) string {
		if stage, ok := ParseContactStage(value); ok {
			return string(stage)
		}
		return value
	})
	filter.Areas = clean(filter.Areas, func(value string) string {
		if area, ok := ParseContactArea(value); ok && value != "" {
			if area == ContactAreaUnknown {
				return "unknown"
			}
			return string(area)
		}
		return value
	})
	filter.Consent = strings.TrimSpace(filter.Consent)
	return filter
}

var _ driver.Valuer = ContactFilter{}

// Value implements driver.Valuer, serializing the filter to JSON.
func (filter ContactFilter) Value() (driver.Value, error) {
	data, err := json.Marshal(filter)
	if err != nil {
		return nil, stacktrace.Propagatef(err, "cannot marshal ContactFilter")
	}
	return data, nil
}

// Scan implements sql.Scanner, reading the filter from JSON.
func (filter *ContactFilter) Scan(src any) error {
	var data []byte
	switch value := src.(type) {
	case nil:
		*filter = ContactFilter{}
		return nil
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return stacktrace.NewErrorf("unsupported type [%T] for ContactFilter", src)
	}
	result := ContactFilter{}
	if err := json.Unmarshal(data, &result); err != nil {
		return stacktrace.Propagatef(err, "cannot unmarshal ContactFilter")
	}
	*filter = result
	return nil
}
