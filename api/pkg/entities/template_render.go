package entities

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// TemplateVariables are the placeholders a template may use, written as
// {name} or with a fallback for contacts who lack the value: {name|Hajur}.
var TemplateVariables = []string{"name", "first_name", "business", "brand", "interest", "city", "area"}

var templateVariablePattern = regexp.MustCompile(`\{\s*([A-Za-z_]+)\s*(?:\|([^{}\n]*))?\}`)

// honorifics are skipped when picking a contact's first name.
var honorifics = map[string]bool{"mr": true, "mrs": true, "ms": true, "miss": true, "dr": true, "er": true, "ar": true, "sri": true, "shree": true}

// TemplateData holds the values a template's variables are replaced with.
type TemplateData struct {
	Name      string
	FirstName string
	Business  string
	Brand     string
	Interest  string
	City      string
	Area      string
}

func (data TemplateData) value(variable string) (string, bool) {
	switch variable {
	case "name":
		return data.Name, true
	case "first_name":
		return data.FirstName, true
	case "business":
		return data.Business, true
	case "brand":
		return data.Brand, true
	case "interest":
		return data.Interest, true
	case "city":
		return data.City, true
	case "area":
		return data.Area, true
	}
	return "", false
}

// TemplateHasVariables reports whether the text uses any known variable.
func TemplateHasVariables(content string) bool {
	for _, match := range templateVariablePattern.FindAllStringSubmatch(content, -1) {
		if _, ok := (TemplateData{}).value(strings.ToLower(match[1])); ok {
			return true
		}
	}
	return false
}

// TemplateUnknownVariables returns the sorted names inside {braces} that are
// not template variables, so a typo such as {nmae} is caught before sending.
func TemplateUnknownVariables(content string) []string {
	seen := map[string]bool{}
	for _, match := range templateVariablePattern.FindAllStringSubmatch(content, -1) {
		name := strings.ToLower(match[1])
		if _, ok := (TemplateData{}).value(name); !ok {
			seen[match[1]] = true
		}
	}
	unknown := make([]string, 0, len(seen))
	for name := range seen {
		unknown = append(unknown, name)
	}
	sort.Strings(unknown)
	return unknown
}

// RenderTemplate replaces each variable with the contact's value, or with its
// fallback when the value is empty. Unknown names are left as written.
func RenderTemplate(content string, data TemplateData) string {
	return templateVariablePattern.ReplaceAllStringFunc(content, func(placeholder string) string {
		match := templateVariablePattern.FindStringSubmatch(placeholder)
		value, ok := data.value(strings.ToLower(match[1]))
		if !ok {
			return placeholder
		}
		if strings.TrimSpace(value) == "" {
			return strings.TrimSpace(match[2])
		}
		return strings.TrimSpace(value)
	})
}

// NewTemplateData builds the variable values for a contact. The contact may be
// nil for a number that is not saved as a contact; every variable then uses
// its fallback, except {brand}, which comes from the template.
func NewTemplateData(contact *Contact, brand string, language TemplateLanguage) TemplateData {
	data := TemplateData{Brand: strings.TrimSpace(brand)}
	if contact == nil {
		return data
	}

	data.Name = contactDisplayName(contact.Name)
	data.FirstName = firstName(data.Name)
	data.Business = strings.TrimSpace(contact.BusinessName)
	if data.Brand == "" && len(contact.Brands) > 0 {
		data.Brand = contact.Brands[0]
	}
	if len(contact.Interests) > 0 {
		data.Interest = contact.Interests[0]
	}
	for key, value := range contact.Properties {
		if strings.EqualFold(strings.TrimSpace(key), "city") {
			data.City = strings.TrimSpace(value)
		}
	}
	if contact.Area == ContactAreaValley {
		data.Area = "Kathmandu Valley"
		if language == TemplateLanguageNepali {
			data.Area = "काठमाडौं उपत्यका"
		}
	}
	return data
}

// contactDisplayName drops names that are really phone numbers or codes, so
// "Namaste {name|Hajur}" never greets someone as "+9779841000000".
func contactDisplayName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	for _, character := range name {
		if unicode.IsLetter(character) {
			return name
		}
	}
	return ""
}

func firstName(name string) string {
	for _, word := range strings.Fields(name) {
		if honorifics[strings.ToLower(strings.TrimSuffix(word, "."))] {
			continue
		}
		return word
	}
	return ""
}
