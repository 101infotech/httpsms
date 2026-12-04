package requests

import (
	"github.com/google/uuid"
	"github.com/nyaruka/phonenumbers"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/services"
)

// PhoneNumberUpdate is the payload for updating the phone number of a phone
type PhoneNumberUpdate struct {
	request
	PhoneID string `json:"phoneID" swaggerignore:"true"` // used internally for validation

	// PhoneNumber is the new E.164 phone number of the phone.
	PhoneNumber string `json:"phone_number" example:"+18005550199"`
}

// Sanitize sets defaults to PhoneNumberUpdate
func (input *PhoneNumberUpdate) Sanitize() PhoneNumberUpdate {
	input.PhoneNumber = input.sanitizeAddress(input.PhoneNumber)
	return *input
}

// PhoneIDUuid returns the phoneID as uuid.UUID
func (input *PhoneNumberUpdate) PhoneIDUuid() uuid.UUID {
	return uuid.MustParse(input.PhoneID)
}

// ToPhoneNumberUpdateParams converts PhoneNumberUpdate to services.PhoneNumberUpdateParams
func (input *PhoneNumberUpdate) ToPhoneNumberUpdateParams(user entities.AuthContext, source string) *services.PhoneNumberUpdateParams {
	phone, _ := phonenumbers.Parse(input.PhoneNumber, phonenumbers.UNKNOWN_REGION)
	return &services.PhoneNumberUpdateParams{
		Source:      source,
		UserID:      user.ID,
		PhoneID:     input.PhoneIDUuid(),
		PhoneNumber: phone,
	}
}
