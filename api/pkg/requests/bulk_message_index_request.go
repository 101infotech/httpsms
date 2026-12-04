package requests

import (
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
)

// BulkMessageIndex is the payload for fetching a page of bulk message campaigns
type BulkMessageIndex struct {
	request
	Skip  string `json:"skip" query:"skip"`
	Limit string `json:"limit" query:"limit"`
}

// Sanitize sets defaults to BulkMessageIndex
func (input *BulkMessageIndex) Sanitize() BulkMessageIndex {
	input.Skip = strings.TrimSpace(input.Skip)
	if input.Skip == "" {
		input.Skip = "0"
	}

	input.Limit = strings.TrimSpace(input.Limit)
	if input.Limit == "" {
		input.Limit = "20"
	}

	return *input
}

// ToPagination converts the request into page parameters
func (input *BulkMessageIndex) ToPagination() (skip int, limit int) {
	return input.getInt(input.Skip), input.getInt(input.Limit)
}

// BulkMessageMessagesIndex is the payload for fetching the messages of a campaign
type BulkMessageMessagesIndex struct {
	request
	Status string `json:"status" query:"status"`
	Skip   string `json:"skip" query:"skip"`
	Limit  string `json:"limit" query:"limit"`
}

// Sanitize sets defaults to BulkMessageMessagesIndex
func (input *BulkMessageMessagesIndex) Sanitize() BulkMessageMessagesIndex {
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))

	input.Skip = strings.TrimSpace(input.Skip)
	if input.Skip == "" {
		input.Skip = "0"
	}

	input.Limit = strings.TrimSpace(input.Limit)
	if input.Limit == "" {
		input.Limit = "50"
	}

	return *input
}

// ToPagination converts the request into page parameters
func (input *BulkMessageMessagesIndex) ToPagination() (skip int, limit int) {
	return input.getInt(input.Skip), input.getInt(input.Limit)
}

// ToStatuses converts the status filter into entities.MessageStatus values
func (input *BulkMessageMessagesIndex) ToStatuses() []entities.MessageStatus {
	if input.Status == "" {
		return nil
	}
	return []entities.MessageStatus{entities.MessageStatus(input.Status)}
}

// BulkMessageResend is the payload for re-queueing messages of a campaign
type BulkMessageResend struct {
	request
	Statuses []string `json:"statuses"`
}

// Sanitize sets defaults to BulkMessageResend
func (input *BulkMessageResend) Sanitize() BulkMessageResend {
	for index, status := range input.Statuses {
		input.Statuses[index] = strings.ToLower(strings.TrimSpace(status))
	}

	input.Statuses = sanitizeUniqueStrings(input.Statuses, func(value string) string {
		return value
	})

	if len(input.Statuses) == 0 {
		input.Statuses = []string{"failed", "expired"}
	}

	return *input
}

// ToStatuses converts the requested statuses into entities.MessageStatus values
func (input *BulkMessageResend) ToStatuses() []entities.MessageStatus {
	statuses := make([]entities.MessageStatus, len(input.Statuses))
	for index, status := range input.Statuses {
		statuses[index] = entities.MessageStatus(status)
	}
	return statuses
}
