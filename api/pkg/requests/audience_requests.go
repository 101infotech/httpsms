package requests

import "strings"

// AudienceCheck asks which recipients the bulk send guardrails let through.
type AudienceCheck struct {
	request
	Recipients []string `json:"recipients" example:"+9779841000001"`
	// TemplateID turns on the template type's stage rule and the already-received check.
	TemplateID string `json:"template_id" example:"32343a19-da5e-4b1b-a767-3298a73703cb" validate:"optional"`
	// IgnoreCap includes contacts who got a bulk SMS in the last 7 days.
	IgnoreCap bool `json:"ignore_cap" example:"false" validate:"optional"`
}

// Sanitize normalizes the phone numbers and the template ID.
func (input *AudienceCheck) Sanitize() AudienceCheck {
	recipients := make([]string, 0, len(input.Recipients))
	for _, recipient := range input.Recipients {
		if strings.TrimSpace(recipient) != "" {
			recipients = append(recipients, input.sanitizeAddress(recipient))
		}
	}
	input.Recipients = recipients
	input.TemplateID = strings.TrimSpace(input.TemplateID)
	return *input
}
