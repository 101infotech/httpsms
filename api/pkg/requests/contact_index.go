package requests

import (
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
)

// ContactIndex lists contacts for a user.
type ContactIndex struct {
	request
	Skip           string `json:"skip" query:"skip"`
	Query          string `json:"query" query:"query"`
	Group          string `json:"group" query:"group"`
	Brand          string `json:"brand" query:"brand"`
	Interest       string `json:"interest" query:"interest"`
	Stage          string `json:"stage" query:"stage"`
	Area           string `json:"area" query:"area"`
	Consent        string `json:"consent" query:"consent"`
	Segment        string `json:"segment" query:"segment"`
	SortBy         string `json:"sort_by" query:"sort_by"`
	SortDescending bool   `json:"sort_descending" query:"sort_descending"`
	Limit          string `json:"limit" query:"limit"`
}

// Sanitize sets defaults for the list request.
func (input *ContactIndex) Sanitize() ContactIndex {
	input.Query = strings.TrimSpace(input.Query)
	input.Group = strings.TrimSpace(input.Group)
	input.Brand = strings.TrimSpace(input.Brand)
	input.Interest = strings.TrimSpace(input.Interest)
	input.Stage = strings.TrimSpace(input.Stage)
	input.Area = strings.TrimSpace(input.Area)
	input.Consent = strings.TrimSpace(input.Consent)
	input.Segment = strings.TrimSpace(input.Segment)
	input.SortBy = strings.TrimSpace(input.SortBy)
	input.Skip = strings.TrimSpace(input.Skip)
	input.Limit = strings.TrimSpace(input.Limit)

	if input.Skip == "" {
		input.Skip = "0"
	}
	if input.Limit == "" {
		input.Limit = "20"
	}
	return *input
}

// ToIndexParams converts the request into repositories.IndexParams.
func (input *ContactIndex) ToIndexParams() repositories.IndexParams {
	return repositories.IndexParams{
		Skip:           input.getInt(input.Skip),
		Query:          input.Query,
		Group:          input.Group,
		SortBy:         input.SortBy,
		SortDescending: input.SortDescending,
		Limit:          input.getInt(input.Limit),
		Contact: entities.ContactFilter{
			Brands:    single(input.Brand),
			Interests: single(input.Interest),
			Stages:    single(input.Stage),
			Areas:     single(input.Area),
			Consent:   input.Consent,
		},
	}
}

func single(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
