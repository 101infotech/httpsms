package responses

import "github.com/NdoleStudio/httpsms/pkg/entities"

// BulkMessagesResponse is the payload containing []*entities.BulkMessage
type BulkMessagesResponse struct {
	response
	Data []*entities.BulkMessage `json:"data"`
}

// BulkMessageResponse is the payload containing a single entities.BulkMessage
type BulkMessageResponse struct {
	response
	Data *entities.BulkMessage `json:"data"`
}

// BulkMessageResendResponse is the payload returned when a campaign is requeued
type BulkMessageResendResponse struct {
	response
	Data BulkMessageResendResult `json:"data"`
}

// BulkMessageResendResult is the result of re-queueing messages of a campaign
type BulkMessageResendResult struct {
	Requeued int `json:"requeued" example:"12"`
}
