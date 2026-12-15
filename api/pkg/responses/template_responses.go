package responses

import "github.com/NdoleStudio/httpsms/pkg/entities"

// TemplateResponse is the payload containing an entities.Template.
type TemplateResponse struct {
	response
	Data entities.Template `json:"data"`
}

// TemplatesResponse is the payload containing []entities.Template.
type TemplatesResponse struct {
	response
	Data []entities.Template `json:"data"`
}

// BrandSignaturesResponse is the payload containing []entities.BrandSignature.
type BrandSignaturesResponse struct {
	response
	Data []entities.BrandSignature `json:"data"`
}

// AudienceCheckResponse is the payload containing an entities.AudienceCheck.
type AudienceCheckResponse struct {
	response
	Data entities.AudienceCheck `json:"data"`
}
