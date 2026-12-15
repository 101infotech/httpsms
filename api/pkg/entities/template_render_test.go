package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRenderTemplate_UsesValuesAndFallbacks(t *testing.T) {
	contact := &Contact{
		Name:       "Er. Ram Bahadur Thapa",
		Brands:     []string{"Saubhagya Ghar"},
		Interests:  []string{"Naksa Pass", "3D Design"},
		Area:       ContactAreaValley,
		Properties: ContactProperties{"City": "Lalitpur"},
	}
	data := NewTemplateData(contact, "Saubhagya Construction", TemplateLanguageEnglish)

	assert.Equal(t,
		"Hi Ram, Er. Ram Bahadur Thapa: Naksa Pass in Lalitpur (Kathmandu Valley) by Saubhagya Construction. Biz: friend",
		RenderTemplate("Hi {first_name}, {name}: {interest} in {city} ({area}) by {brand}. Biz: {business|friend}", data),
	)
}

func TestRenderTemplate_FallbacksForUnknownNumber(t *testing.T) {
	data := NewTemplateData(nil, "Kurakani Gharko", TemplateLanguageNepali)

	assert.Equal(t, "नमस्ते हजुर, Kurakani Gharko · ", RenderTemplate("नमस्ते { name | हजुर }, {brand} · {city}", data))
}

func TestRenderTemplate_KeepsUnknownAndCaseInsensitive(t *testing.T) {
	data := NewTemplateData(&Contact{Name: "Sita"}, "", TemplateLanguageNepali)

	assert.Equal(t, "Sita {nmae} {x|y} {}", RenderTemplate("{NAME} {nmae} {x|y} {}", data))
	assert.Equal(t, []string{"nmae", "x"}, TemplateUnknownVariables("{NAME} {nmae} {x|y} {nmae}"))
	assert.True(t, TemplateHasVariables("Hi {Name|there}"))
	assert.False(t, TemplateHasVariables("Price {50%} off"))
}

func TestNewTemplateData_IgnoresPhoneNumberNames(t *testing.T) {
	data := NewTemplateData(&Contact{Name: "+977 9841000000", Brands: []string{"Saubhagya Ghar"}, Area: ContactAreaValley}, "", TemplateLanguageNepali)

	assert.Equal(t, "", data.Name)
	assert.Equal(t, "", data.FirstName)
	assert.Equal(t, "Saubhagya Ghar", data.Brand)
	assert.Equal(t, "काठमाडौं उपत्यका", data.Area)
	assert.Equal(t, "Namaste Hajur", RenderTemplate("Namaste {first_name|Hajur}", data))
}

func TestTemplateCompose_AppendsSignature(t *testing.T) {
	template := Template{Content: "Free site visit this week.\n", AddSignature: true}

	assert.Equal(t, "Free site visit this week.\n- Saubhagya Construction", template.Compose(" - Saubhagya Construction "))
	assert.Equal(t, "Free site visit this week.\n", template.Compose(""))

	template.AddSignature = false
	assert.Equal(t, "Free site visit this week.\n", template.Compose("- Saubhagya Construction"))
}

func TestParseTemplateKindAndLanguage(t *testing.T) {
	kind, ok := ParseTemplateKind(" News ")
	assert.True(t, ok)
	assert.Equal(t, TemplateKindNews, kind)
	_, ok = ParseTemplateKind("promo")
	assert.False(t, ok)

	language, ok := ParseTemplateLanguage("EN")
	assert.True(t, ok)
	assert.Equal(t, TemplateLanguageEnglish, language)
	_, ok = ParseTemplateLanguage("hi")
	assert.False(t, ok)
}
