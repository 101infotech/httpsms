package validators

import (
	"context"
	"strings"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/stretchr/testify/assert"
)

func TestBulkMessageHandlerValidatorValidateIndex(t *testing.T) {
	validator := &BulkMessageHandlerValidator{}

	assert.Empty(t, validator.ValidateIndex(context.Background(), requests.BulkMessageIndex{Skip: "0", Limit: "20"}))
	assert.NotEmpty(t, validator.ValidateIndex(context.Background(), requests.BulkMessageIndex{Skip: "-1", Limit: "20"})["skip"])
	assert.NotEmpty(t, validator.ValidateIndex(context.Background(), requests.BulkMessageIndex{Skip: "0", Limit: "101"})["limit"])
	assert.NotEmpty(t, validator.ValidateIndex(context.Background(), requests.BulkMessageIndex{Skip: "0", Limit: "0"})["limit"])
}

func TestBulkMessageHandlerValidatorValidateMessagesIndex(t *testing.T) {
	validator := &BulkMessageHandlerValidator{}

	assert.Empty(t, validator.ValidateMessagesIndex(context.Background(), requests.BulkMessageMessagesIndex{
		Status: "failed",
		Skip:   "0",
		Limit:  "50",
	}))
	assert.Empty(t, validator.ValidateMessagesIndex(context.Background(), requests.BulkMessageMessagesIndex{
		Skip:  "0",
		Limit: "50",
	}))

	errors := validator.ValidateMessagesIndex(context.Background(), requests.BulkMessageMessagesIndex{
		Status: "bogus",
		Skip:   "0",
		Limit:  "50",
	})
	assert.NotEmpty(t, errors["status"])
}

func TestBulkMessageHandlerValidatorValidateResend(t *testing.T) {
	validator := &BulkMessageHandlerValidator{}

	assert.Empty(t, validator.ValidateResend(context.Background(), requests.BulkMessageResend{
		Statuses: []string{"failed", "expired"},
	}))

	errors := validator.ValidateResend(context.Background(), requests.BulkMessageResend{
		Statuses: []string{"sent"},
	})
	assert.NotEmpty(t, errors["statuses"])
}

func TestBulkMessageHandlerValidatorValidateRequestID(t *testing.T) {
	validator := &BulkMessageHandlerValidator{}

	assert.Empty(t, validator.ValidateRequestID(context.Background(), "bulk-compose-1700000000000"))
	assert.NotEmpty(t, validator.ValidateRequestID(context.Background(), "")["request_id"])
	assert.NotEmpty(t, validator.ValidateRequestID(context.Background(), "compose-1700000000000")["request_id"])

	longID := "bulk-" + strings.Repeat("a", 251)
	assert.NotEmpty(t, validator.ValidateRequestID(context.Background(), longID)["request_id"])
}
