package repositories

import (
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/stacktrace"
)

// IndexParams parameters for indexing a database table
type IndexParams struct {
	Skip           int    `json:"skip"`
	SortBy         string `json:"sort"`
	SortDescending bool   `json:"sort_descending"`
	Query          string `json:"query"`
	Group          string `json:"group"`
	Limit          int    `json:"take"`
	// Contact holds the contact-only filters; other repositories ignore it.
	Contact entities.ContactFilter `json:"contact"`
	// Segment, when set, is a saved segment's filter applied together with Contact.
	Segment *entities.ContactFilter `json:"segment"`
}

const (
	// ErrCodeNotFound is thrown when an entity does not exist in storage
	ErrCodeNotFound = stacktrace.ErrorCode(1000)

	dbOperationDuration = 5 * time.Second
)
