package responses

import "github.com/NdoleStudio/httpsms/pkg/entities"

// ContactResponse is the payload containing entities.Contact.
type ContactResponse struct {
	response
	Data entities.Contact `json:"data"`
}

// ContactsCreatedResponse is the payload returned after creating contacts.
type ContactsCreatedResponse struct {
	response
	Data []entities.Contact `json:"data"`
}

// ContactsResponse is the payload containing []entities.Contact.
type ContactsResponse struct {
	response
	Data []entities.Contact `json:"data"`
	// Total is the number of contacts matching the request filter for the
	// user, independent of the pagination skip/limit applied to Data.
	Total int64 `json:"total" example:"57"`
}

// ContactGroupResponse is the payload containing a single entities.ContactGroup.
type ContactGroupResponse struct {
	response
	Data entities.ContactGroup `json:"data"`
}

// ContactGroupsResponse is the payload containing []entities.ContactGroup.
type ContactGroupsResponse struct {
	response
	Data []entities.ContactGroup `json:"data"`
}

// ContactFacetsResponse is the payload containing entities.ContactFacets.
type ContactFacetsResponse struct {
	response
	Data entities.ContactFacets `json:"data"`
}

// SegmentResponse is the payload containing an entities.Segment.
type SegmentResponse struct {
	response
	Data entities.Segment `json:"data"`
}

// SegmentsResponse is the payload containing []entities.Segment.
type SegmentsResponse struct {
	response
	Data []entities.Segment `json:"data"`
}
