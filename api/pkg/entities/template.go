package entities

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// MaxTemplates is the maximum number of message templates per user.
	MaxTemplates = 200
	// MaxTemplateNameLength is the maximum length of a template name in runes.
	MaxTemplateNameLength = 60
	// MaxTemplateContentLength is the maximum length of a template's text in runes.
	// It leaves room for the brand signature inside the 1024 character bulk limit.
	MaxTemplateContentLength = 900
	// MaxBrandSignatureLength is the maximum length of a brand signature in runes.
	MaxBrandSignatureLength = 120
	// MaxBrandSignatures is the maximum number of brand signatures per user.
	MaxBrandSignatures = 20
)

// TemplateKind says who a template is written for. Send guardrails use it to
// decide which contacts a message may reach.
type TemplateKind string

const (
	// TemplateKindSales is a marketing message for leads who have not booked yet.
	TemplateKindSales TemplateKind = "sales"
	// TemplateKindNews is news or an event invitation that any subscribed contact may get.
	TemplateKindNews TemplateKind = "news"
	// TemplateKindCustomers is written for booked contacts and customers.
	TemplateKindCustomers TemplateKind = "customers"
)

// TemplateKinds lists the valid template kinds in display order.
var TemplateKinds = []TemplateKind{TemplateKindSales, TemplateKindNews, TemplateKindCustomers}

// ParseTemplateKind returns the kind for a value, and whether it is valid.
func ParseTemplateKind(value string) (TemplateKind, bool) {
	for _, kind := range TemplateKinds {
		if string(kind) == strings.ToLower(strings.TrimSpace(value)) {
			return kind, true
		}
	}
	return "", false
}

// TemplateLanguage is the language a template is written in.
type TemplateLanguage string

const (
	// TemplateLanguageNepali is Nepali, in Devanagari or romanized.
	TemplateLanguageNepali TemplateLanguage = "ne"
	// TemplateLanguageEnglish is English.
	TemplateLanguageEnglish TemplateLanguage = "en"
)

// ParseTemplateLanguage returns the language for a value, and whether it is valid.
func ParseTemplateLanguage(value string) (TemplateLanguage, bool) {
	switch TemplateLanguage(strings.ToLower(strings.TrimSpace(value))) {
	case TemplateLanguageNepali:
		return TemplateLanguageNepali, true
	case TemplateLanguageEnglish:
		return TemplateLanguageEnglish, true
	}
	return "", false
}

// Template is a reusable SMS text with variables such as {name|Hajur}.
type Template struct {
	ID       uuid.UUID        `json:"id" gorm:"primaryKey;type:uuid" example:"32343a19-da5e-4b1b-a767-3298a73703cb"`
	UserID   UserID           `json:"user_id" gorm:"index" example:"WB7DRDWrJZRGbYrv2CKGkqbzvqdC"`
	Name     string           `json:"name" example:"Naksa Pass offer"`
	Brand    string           `json:"brand" gorm:"not null;default:''" example:"Saubhagya Construction"`
	Kind     TemplateKind     `json:"kind" gorm:"not null;default:sales" example:"sales"`
	Language TemplateLanguage `json:"language" gorm:"not null;default:ne" example:"ne"`
	Content  string           `json:"content" example:"Namaste {name|Hajur}, naksa pass ko lagi free consultation."`
	// AddSignature appends the brand's signature on its own line when the template is used.
	AddSignature bool      `json:"add_signature" gorm:"not null" example:"true"`
	CreatedAt    time.Time `json:"created_at" example:"2022-06-05T14:26:02.302718+03:00"`
	UpdatedAt    time.Time `json:"updated_at" example:"2022-06-05T14:26:02.302718+03:00"`
}

// TableName overrides the table name used by Template.
func (Template) TableName() string {
	return "templates"
}

// Compose returns the template text with the brand signature appended when the
// template asks for it and the brand has one.
func (template Template) Compose(signature string) string {
	signature = strings.TrimSpace(signature)
	if !template.AddSignature || signature == "" {
		return template.Content
	}
	return strings.TrimRight(template.Content, " \n") + "\n" + signature
}

// BrandSignature is the line added at the end of a brand's templates, such as
// "- Saubhagya Construction, 01-5555555".
type BrandSignature struct {
	UserID    UserID    `json:"user_id" gorm:"primaryKey" example:"WB7DRDWrJZRGbYrv2CKGkqbzvqdC"`
	Brand     string    `json:"brand" gorm:"primaryKey" example:"Saubhagya Construction"`
	Signature string    `json:"signature" example:"- Saubhagya Construction, 01-5555555"`
	UpdatedAt time.Time `json:"updated_at" example:"2022-06-05T14:26:02.302718+03:00"`
}

// TableName overrides the table name used by BrandSignature.
func (BrandSignature) TableName() string {
	return "brand_signatures"
}
