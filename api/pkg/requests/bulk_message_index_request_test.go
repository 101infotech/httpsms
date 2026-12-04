package requests

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBulkMessageIndexSanitizeDefaults(t *testing.T) {
	input := (&BulkMessageIndex{Skip: " ", Limit: ""}).Sanitize()

	assert.Equal(t, "0", input.Skip)
	assert.Equal(t, "20", input.Limit)

	skip, limit := input.ToPagination()
	assert.Equal(t, 0, skip)
	assert.Equal(t, 20, limit)
}

func TestBulkMessageIndexSanitizeValues(t *testing.T) {
	input := (&BulkMessageIndex{Skip: " 40 ", Limit: "100"}).Sanitize()

	skip, limit := input.ToPagination()
	assert.Equal(t, 40, skip)
	assert.Equal(t, 100, limit)
}

func TestBulkMessageMessagesIndexSanitize(t *testing.T) {
	input := (&BulkMessageMessagesIndex{
		Status: " FAILED ",
		Skip:   " 10 ",
		Limit:  " 25 ",
	}).Sanitize()

	assert.Equal(t, "failed", input.Status)
	skip, limit := input.ToPagination()
	assert.Equal(t, 10, skip)
	assert.Equal(t, 25, limit)

	defaults := (&BulkMessageMessagesIndex{}).Sanitize()
	assert.Equal(t, "0", defaults.Skip)
	assert.Equal(t, "50", defaults.Limit)
}

func TestBulkMessageResendSanitizeDefaults(t *testing.T) {
	input := (&BulkMessageResend{}).Sanitize()

	assert.Equal(t, []string{"failed", "expired"}, input.Statuses)
}

func TestBulkMessageResendSanitizeDeduplicatesAndNormalizes(t *testing.T) {
	input := (&BulkMessageResend{
		Statuses: []string{" FAILED ", "", "failed", "expired"},
	}).Sanitize()

	assert.Equal(t, []string{"failed", "expired"}, input.Statuses)
}
