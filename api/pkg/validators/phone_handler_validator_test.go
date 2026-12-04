package validators

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/services"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestPhoneHandlerValidatorAcceptsHTTPSNotificationURL(t *testing.T) {
	validator := newPhoneHandlerValidator()

	errors := validator.ValidateFCMToken(context.Background(), requests.PhoneFCMToken{
		PhoneNumber: "+18005550199",
		FcmToken:    "https://adapter.example.com/notify",
		SIM:         entities.SIM1.String(),
	})

	assert.Empty(t, errors)
}

func TestPhoneHandlerValidatorAcceptsHTTPSNotificationURLOnUpsert(t *testing.T) {
	validator := newPhoneHandlerValidator()

	errors := validator.ValidateUpsert(context.Background(), "", requests.PhoneUpsert{
		PhoneNumber:              "+18005550199",
		FcmToken:                 "https://adapter.example.com/notify",
		SIM:                      entities.SIM1.String(),
		MessageExpirationSeconds: 60,
	})

	assert.Empty(t, errors)
}

func TestPhoneHandlerValidatorMessagesPerMinuteLimit(t *testing.T) {
	tests := []struct {
		name              string
		messagesPerMinute uint
		valid             bool
	}{
		{name: "zero", messagesPerMinute: 0, valid: true},
		{name: "maximum", messagesPerMinute: 30, valid: true},
		{name: "above maximum", messagesPerMinute: 31, valid: false},
		{name: "previous maximum", messagesPerMinute: 60, valid: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			validator := newPhoneHandlerValidator()
			errors := validator.ValidateUpsert(context.Background(), "", requests.PhoneUpsert{
				PhoneNumber:              "+18005550199",
				SIM:                      entities.SIM1.String(),
				MessageExpirationSeconds: 60,
				MessagesPerMinute:        test.messagesPerMinute,
			})

			if test.valid {
				assert.Empty(t, errors)
			} else {
				assert.NotEmpty(t, errors["messages_per_minute"])
			}
		})
	}
}

func TestPhoneHandlerValidatorAcceptsPrivateAndLoopbackNotificationHosts(t *testing.T) {
	validator := newPhoneHandlerValidator()

	for _, token := range []string{
		"https://localhost/notify",
		"https://127.0.0.1/notify",
		"https://10.0.0.5/notify",
	} {
		errors := validator.ValidateFCMToken(context.Background(), requests.PhoneFCMToken{
			PhoneNumber: "+18005550199",
			FcmToken:    token,
			SIM:         entities.SIM1.String(),
		})

		assert.Empty(t, errors, token)
	}
}

func TestPhoneHandlerValidatorRejectsInvalidNotificationURLs(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{name: "insecure HTTP", token: "http://adapter.example.com/notify"},
		{name: "missing host", token: "https:///notify"},
		{name: "malformed HTTPS", token: "https://%"},
	}

	validationPaths := []struct {
		name     string
		validate func(*PhoneHandlerValidator, string) map[string][]string
	}{
		{
			name: "FCM token upsert",
			validate: func(validator *PhoneHandlerValidator, token string) map[string][]string {
				return validator.ValidateFCMToken(context.Background(), requests.PhoneFCMToken{
					PhoneNumber: "+18005550199",
					FcmToken:    token,
					SIM:         entities.SIM1.String(),
				})
			},
		},
		{
			name: "phone upsert",
			validate: func(validator *PhoneHandlerValidator, token string) map[string][]string {
				return validator.ValidateUpsert(context.Background(), "", requests.PhoneUpsert{
					PhoneNumber:              "+18005550199",
					FcmToken:                 token,
					SIM:                      entities.SIM1.String(),
					MessageExpirationSeconds: 60,
				})
			},
		},
	}

	for _, validationPath := range validationPaths {
		t.Run(validationPath.name, func(t *testing.T) {
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					validationErrors := validationPath.validate(newPhoneHandlerValidator(), test.token)

					assert.NotEmpty(t, validationErrors["fcm_token"])
				})
			}
		})
	}
}

func TestPhoneHandlerValidatorAcceptsOpaqueFirebaseNotificationToken(t *testing.T) {
	validator := newPhoneHandlerValidator()

	errors := validator.ValidateFCMToken(context.Background(), requests.PhoneFCMToken{
		PhoneNumber: "+18005550199",
		FcmToken:    "opaque-firebase-registration-token",
		SIM:         entities.SIM1.String(),
	})

	assert.Empty(t, errors)
}

func TestPhoneHandlerValidatorAcceptsNotificationURLWithUserInformation(t *testing.T) {
	validator := newPhoneHandlerValidator()
	endpoint := &url.URL{
		Scheme: "https",
		User:   url.UserPassword("adapter-user", "adapter-password"),
		Host:   "adapter.example.com",
		Path:   "/notify",
	}

	errors := validator.ValidateFCMToken(context.Background(), requests.PhoneFCMToken{
		PhoneNumber: "+18005550199",
		FcmToken:    endpoint.String(),
		SIM:         entities.SIM1.String(),
	})

	assert.Empty(t, errors)
}

func TestPhoneHandlerValidatorNameMaxLength(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "empty clears name", value: "", valid: true},
		{name: "maximum", value: strings.Repeat("a", 50), valid: true},
		{name: "above maximum", value: strings.Repeat("a", 51), valid: false},
		{
			name:  "devanagari thirty characters",
			value: strings.Repeat("क", 30),
			valid: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			validator := newPhoneHandlerValidator()
			errors := validator.ValidateUpsert(context.Background(), "", requests.PhoneUpsert{
				PhoneNumber:              "+18005550199",
				Name:                     &test.value,
				SIM:                      entities.SIM1.String(),
				MessageExpirationSeconds: 60,
			})

			if test.valid {
				assert.Empty(t, errors)
			} else {
				assert.NotEmpty(t, errors["name"])
			}
		})
	}
}

func TestPhoneHandlerValidatorRejectsInvalidPhoneNumber(t *testing.T) {
	errors := newPhoneHandlerValidator().ValidatePhoneNumber(context.Background(), "user-id", requests.PhoneNumberUpdate{
		PhoneID:     uuid.New().String(),
		PhoneNumber: "not-a-phone-number",
	})

	assert.NotEmpty(t, errors["phone_number"])
}

func TestPhoneHandlerValidatorRejectsDuplicatePhoneNumber(t *testing.T) {
	validator := newPhoneHandlerValidatorWithPhone(&entities.Phone{
		ID:          uuid.New(),
		UserID:      entities.UserID("user-id"),
		PhoneNumber: "+18005550199",
	})

	errors := validator.ValidatePhoneNumber(context.Background(), "user-id", requests.PhoneNumberUpdate{
		PhoneID:     uuid.New().String(),
		PhoneNumber: "+18005550199",
	})

	assert.NotEmpty(t, errors["phone_number"])
}

func TestPhoneHandlerValidatorAllowsTheSamePhone(t *testing.T) {
	phoneID := uuid.New()
	validator := newPhoneHandlerValidatorWithPhone(&entities.Phone{
		ID:          phoneID,
		UserID:      entities.UserID("user-id"),
		PhoneNumber: "+18005550199",
	})

	errors := validator.ValidatePhoneNumber(context.Background(), "user-id", requests.PhoneNumberUpdate{
		PhoneID:     phoneID.String(),
		PhoneNumber: "+18005550199",
	})

	assert.Empty(t, errors)
}

type phoneValidatorRepository struct {
	repositories.PhoneRepository
	phone *entities.Phone
}

func (repository *phoneValidatorRepository) Load(context.Context, entities.UserID, string) (*entities.Phone, error) {
	if repository.phone == nil {
		return nil, stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, repositories.ErrCodeNotFound, "phone not found")
	}
	return repository.phone, nil
}

func newPhoneHandlerValidatorWithPhone(phone *entities.Phone) *PhoneHandlerValidator {
	logger := &contactValidatorNoopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	service := services.NewPhoneService(logger, tracer, &phoneValidatorRepository{phone: phone}, nil, nil, nil)
	return NewPhoneHandlerValidator(logger, tracer, nil, service)
}

func newPhoneHandlerValidator() *PhoneHandlerValidator {
	logger := &contactValidatorNoopLogger{}
	return NewPhoneHandlerValidator(
		logger,
		telemetry.NewOtelLogger("test", logger),
		nil,
		nil,
	)
}
