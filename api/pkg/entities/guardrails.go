package entities

import (
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// MarketingCapDays is how long a contact rests after any bulk SMS, across all
// brands, before the next one may reach them.
const MarketingCapDays = 7

// BulkRequestIDPrefix starts the request ID of every bulk campaign (compose and
// CSV upload). Messages with it count toward the marketing cap.
const BulkRequestIDPrefix = "bulk-"

// CampaignTemplate records which template a bulk campaign was sent with, so a
// later send can skip contacts who already got that template.
type CampaignTemplate struct {
	RequestID    string       `json:"request_id" gorm:"primaryKey" example:"bulk-compose-1765800000000"`
	UserID       UserID       `json:"user_id" gorm:"index" example:"WB7DRDWrJZRGbYrv2CKGkqbzvqdC"`
	TemplateID   uuid.UUID    `json:"template_id" gorm:"type:uuid;index" example:"32343a19-da5e-4b1b-a767-3298a73703cb"`
	TemplateKind TemplateKind `json:"template_kind" example:"sales"`
	CreatedAt    time.Time    `json:"created_at" example:"2022-06-05T14:26:02.302718+03:00"`
}

// TableName overrides the table name used by CampaignTemplate.
func (CampaignTemplate) TableName() string {
	return "campaign_templates"
}

// AudienceExclusion is why a recipient is left out of a bulk send.
type AudienceExclusion string

const (
	// AudienceExcludedOptedOut means the contact opted out of SMS.
	AudienceExcludedOptedOut AudienceExclusion = "opted_out"
	// AudienceExcludedStage means the contact's stage does not fit the template type.
	AudienceExcludedStage AudienceExclusion = "stage"
	// AudienceExcludedAlreadyReceived means the contact already got this template.
	AudienceExcludedAlreadyReceived AudienceExclusion = "already_received"
	// AudienceExcludedRecent means the contact got a bulk SMS within the cap window.
	AudienceExcludedRecent AudienceExclusion = "recent"
)

// AudienceCheck is the result of applying the send guardrails to a list of recipients.
type AudienceCheck struct {
	// Total is the number of distinct recipients checked.
	Total int `json:"total" example:"1240"`
	// Recipients are the numbers that may be sent to, in the order given.
	Recipients []string `json:"recipients" example:"+9779841000001"`
	// OptedOut, Stage, AlreadyReceived and Recent count the numbers left out for each reason. Each number counts once, under the first reason that applies.
	OptedOut        int `json:"opted_out" example:"41"`
	Stage           int `json:"stage" example:"7"`
	AlreadyReceived int `json:"already_received" example:"12"`
	Recent          int `json:"recent" example:"180"`
	// CapDays is the marketing cap window that was applied, or 0 when it was skipped.
	CapDays int `json:"cap_days" example:"7"`
	// StageRule explains the stage rule of the template type, or is empty when none applies.
	StageRule string `json:"stage_rule" example:"Sales templates skip booked, customer and not interested contacts."`
}

// StageAllowed reports whether a contact at this stage may get a template of this kind.
// Sales skips booked, customer and not interested contacts; customer templates
// reach only booked contacts and customers; news reaches everyone.
func StageAllowed(kind TemplateKind, stage ContactStage) bool {
	switch kind {
	case TemplateKindSales:
		return stage != ContactStageBooked && stage != ContactStageCustomer && stage != ContactStageNotInterested
	case TemplateKindCustomers:
		return stage == ContactStageBooked || stage == ContactStageCustomer
	}
	return true
}

// StageRule describes the stage rule for a template kind.
func StageRule(kind TemplateKind) string {
	switch kind {
	case TemplateKindSales:
		return "Sales templates skip booked, customer and not interested contacts."
	case TemplateKindCustomers:
		return "Customer templates reach only booked contacts and customers."
	}
	return ""
}

// optOutReplies are whole-message replies that mean "stop sending me SMS",
// in English, romanized Nepali and Devanagari.
var optOutReplies = map[string]bool{
	"stop": true, "stop all": true, "stopall": true, "unsubscribe": true, "opt out": true, "optout": true,
	"band": true, "bandh": true, "banda": true, "band garnus": true, "banda garnus": true, "band garnuhos": true,
	"sms band": true, "sms banda": true, "sms nagarne": true, "sms napathaunu": true, "sms napathaunus": true,
	"nagarne": true, "na garne": true, "nagarnu": true, "nagarnus": true, "nagarnuhos": true,
	"napathaunu": true, "napathaunus": true, "na pathaunu": true, "na pathaunus": true,
	"बन्द": true, "बन्द गर्नुहोस्": true, "बन्द गर्नुस्": true, "बन्द गर": true, "एसएमएस बन्द": true, "sms बन्द": true,
	"नगर्ने": true, "नगर्नु": true, "नगर्नुस्": true, "नपठाउनु": true, "नपठाउनुस्": true, "नपठाउनुहोस्": true,
}

// IsOptOutReply reports whether an incoming SMS asks to stop marketing messages.
// Only a whole-message keyword counts, so "stop by the site tomorrow" does not.
func IsOptOutReply(content string) bool {
	normalized := strings.Join(strings.FieldsFunc(strings.ToLower(content), func(r rune) bool {
		return unicode.IsSpace(r) || (unicode.IsPunct(r) && r != '्') || r == '।'
	}), " ")
	return optOutReplies[normalized]
}
