package requests

import (
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/services"
)

// TemplateStore creates or updates a message template.
type TemplateStore struct {
	request
	Name     string `json:"name" example:"Naksa Pass offer"`
	Brand    string `json:"brand" example:"Saubhagya Construction" validate:"optional"`
	Kind     string `json:"kind" example:"sales"`
	Language string `json:"language" example:"ne"`
	Content  string `json:"content" example:"Namaste {name|Hajur}, naksa pass ko lagi free consultation."`
	// AddSignature appends the brand's signature. It defaults to true when left out.
	AddSignature *bool `json:"add_signature" example:"true" validate:"optional"`
}

// Sanitize trims the template fields and fills in defaults.
func (input *TemplateStore) Sanitize() TemplateStore {
	input.Name = strings.Join(strings.Fields(input.Name), " ")
	input.Brand = strings.Join(strings.Fields(input.Brand), " ")
	input.Kind = strings.ToLower(strings.TrimSpace(input.Kind))
	if input.Kind == "" {
		input.Kind = string(entities.TemplateKindSales)
	}
	input.Language = strings.ToLower(strings.TrimSpace(input.Language))
	if input.Language == "" {
		input.Language = string(entities.TemplateLanguageNepali)
	}
	input.Content = strings.TrimSpace(strings.ReplaceAll(input.Content, "\r\n", "\n"))
	if input.AddSignature == nil {
		value := true
		input.AddSignature = &value
	}
	return *input
}

// ToParams converts the request into services.TemplateParams. Call it after validation.
func (input *TemplateStore) ToParams() services.TemplateParams {
	kind, _ := entities.ParseTemplateKind(input.Kind)
	language, _ := entities.ParseTemplateLanguage(input.Language)
	return services.TemplateParams{
		Name:         input.Name,
		Brand:        input.Brand,
		Kind:         kind,
		Language:     language,
		Content:      input.Content,
		AddSignature: input.AddSignature == nil || *input.AddSignature,
	}
}

// BrandSignatureItem is one brand and the line added to its templates.
type BrandSignatureItem struct {
	Brand     string `json:"brand" example:"Saubhagya Construction"`
	Signature string `json:"signature" example:"- Saubhagya Construction, 01-5555555"`
}

// BrandSignaturesStore replaces all of the user's brand signatures.
type BrandSignaturesStore struct {
	request
	Signatures []BrandSignatureItem `json:"signatures"`
}

// Sanitize trims each brand and signature.
func (input *BrandSignaturesStore) Sanitize() BrandSignaturesStore {
	for index, item := range input.Signatures {
		input.Signatures[index] = BrandSignatureItem{
			Brand:     strings.Join(strings.Fields(item.Brand), " "),
			Signature: strings.TrimSpace(strings.ReplaceAll(item.Signature, "\r\n", "\n")),
		}
	}
	return *input
}

// ToMap returns the signatures keyed by brand.
func (input *BrandSignaturesStore) ToMap() map[string]string {
	result := make(map[string]string, len(input.Signatures))
	for _, item := range input.Signatures {
		result[item.Brand] = item.Signature
	}
	return result
}
