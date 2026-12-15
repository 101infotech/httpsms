package handlers

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/middlewares"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/services"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/httpsms/pkg/validators"
	"github.com/NdoleStudio/stacktrace"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type templateHandlerFakeRepo struct {
	mu         sync.Mutex
	templates  map[uuid.UUID]*entities.Template
	signatures []*entities.BrandSignature
}

func newTemplateHandlerFakeRepo() *templateHandlerFakeRepo {
	return &templateHandlerFakeRepo{templates: map[uuid.UUID]*entities.Template{}}
}

func (r *templateHandlerFakeRepo) Store(_ context.Context, template *entities.Template) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *template
	r.templates[template.ID] = &clone
	return nil
}

func (r *templateHandlerFakeRepo) Update(ctx context.Context, template *entities.Template) error {
	return r.Store(ctx, template)
}

func (r *templateHandlerFakeRepo) Load(_ context.Context, userID entities.UserID, id uuid.UUID) (*entities.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if template, ok := r.templates[id]; ok && template.UserID == userID {
		clone := *template
		return &clone, nil
	}
	return nil, stacktrace.NewErrorWithCodef(repositories.ErrCodeNotFound, "template [%s] not found", id)
}

func (r *templateHandlerFakeRepo) Index(_ context.Context, userID entities.UserID) ([]*entities.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]*entities.Template, 0)
	for _, template := range r.templates {
		if template.UserID == userID {
			clone := *template
			result = append(result, &clone)
		}
	}
	return result, nil
}

func (r *templateHandlerFakeRepo) Delete(_ context.Context, _ entities.UserID, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.templates, id)
	return nil
}

func (r *templateHandlerFakeRepo) Signatures(_ context.Context, _ entities.UserID) ([]*entities.BrandSignature, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := append([]*entities.BrandSignature{}, r.signatures...)
	sort.Slice(result, func(i, j int) bool { return result[i].Brand < result[j].Brand })
	return result, nil
}

func (r *templateHandlerFakeRepo) ReplaceSignatures(_ context.Context, _ entities.UserID, signatures []*entities.BrandSignature) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signatures = signatures
	return nil
}

func (r *templateHandlerFakeRepo) DeleteAllForUser(context.Context, entities.UserID) error {
	return nil
}

type templateFakeContacts map[string]*entities.Contact

func (f templateFakeContacts) GetContactMap(_ context.Context, _ entities.UserID, phoneNumbers []string) (map[string]*entities.Contact, error) {
	result := map[string]*entities.Contact{}
	for _, number := range phoneNumbers {
		if contact, ok := f[number]; ok {
			result[number] = contact
		}
	}
	return result, nil
}

type audienceFakeRepo struct {
	recent    []string
	received  []string
	since     time.Time
	exclude   string
	campaigns []*entities.CampaignTemplate
}

func (r *audienceFakeRepo) StoreCampaignTemplate(_ context.Context, campaign *entities.CampaignTemplate) error {
	r.campaigns = append(r.campaigns, campaign)
	return nil
}

func (r *audienceFakeRepo) RecentBulkRecipients(_ context.Context, _ entities.UserID, _ []string, since time.Time, exclude string) ([]string, error) {
	r.since, r.exclude = since, exclude
	return r.recent, nil
}

func (r *audienceFakeRepo) TemplateRecipients(_ context.Context, _ entities.UserID, _ uuid.UUID, _ []string, _ string) ([]string, error) {
	return r.received, nil
}

func (r *audienceFakeRepo) DeleteAllForUser(context.Context, entities.UserID) error { return nil }

func newTemplateTestApp(t *testing.T) (*fiber.App, *services.TemplateService) {
	app, service, _ := newTemplateTestAppWithAudience(t)
	return app, service
}

func newTemplateTestAppWithAudience(t *testing.T) (*fiber.App, *services.TemplateService, *audienceFakeRepo) {
	t.Helper()
	logger := &messageThreadHandlerNoopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	optedOut := time.Now()
	contacts := templateFakeContacts{
		"+9779841000001": {Name: "Ram Thapa", Area: entities.ContactAreaValley, Brands: []string{"Saubhagya Ghar"}, Stage: entities.ContactStageNew},
		"+9779841000002": {Name: "+9779841000002", Stage: entities.ContactStageNew},
		"+9779841000003": {Name: "Opted", Stage: entities.ContactStageNew, OptedOutAt: &optedOut},
		"+9779841000004": {Name: "Booked", Stage: entities.ContactStageBooked},
		"+9779841000005": {Name: "Recent", Stage: entities.ContactStageContacted},
		"+9779841000006": {Name: "Received", Stage: entities.ContactStageNew},
	}
	templates := newTemplateHandlerFakeRepo()
	audience := &audienceFakeRepo{recent: []string{"+9779841000005", "+9779841000006"}, received: []string{"+9779841000006"}}
	service := services.NewTemplateService(logger, tracer, templates, contacts)
	audienceService := services.NewAudienceService(logger, tracer, audience, templates, contacts)
	handler := NewTemplateHandler(logger, tracer, validators.NewTemplateHandlerValidator(logger, tracer), service, audienceService)

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Locals(middlewares.ContextKeyAuthUserID, entities.AuthContext{ID: contactHandlerTestUserID, Email: "user@example.com"})
		return c.Next()
	})
	handler.RegisterRoutes(app)
	return app, service, audience
}

func TestTemplateHandler_CreateListUpdateDelete(t *testing.T) {
	app, _ := newTemplateTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{
		"name":    "  Naksa   offer ",
		"brand":   "Saubhagya Construction",
		"content": "Namaste {name|Hajur}, free naksa consultation.\r\n",
	})
	require.Equal(t, http.StatusCreated, status, payload)
	data := payload["data"].(map[string]any)
	assert.Equal(t, "Naksa offer", data["name"])
	assert.Equal(t, "sales", data["kind"])
	assert.Equal(t, "ne", data["language"])
	assert.Equal(t, true, data["add_signature"])
	assert.Equal(t, "Namaste {name|Hajur}, free naksa consultation.", data["content"])
	id := data["id"].(string)

	status, payload = segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{"name": "NAKSA offer", "content": "Hi"})
	assert.Equal(t, http.StatusUnprocessableEntity, status, payload)

	status, payload = segmentRequest(t, app, http.MethodGet, "/v1/templates", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Len(t, payload["data"], 1)

	status, payload = segmentRequest(t, app, http.MethodPut, "/v1/templates/"+id, map[string]any{
		"name": "Event invite", "kind": "news", "language": "en", "content": "Open house on Saturday", "add_signature": false,
	})
	require.Equal(t, http.StatusOK, status, payload)
	data = payload["data"].(map[string]any)
	assert.Equal(t, "news", data["kind"])
	assert.Equal(t, false, data["add_signature"])

	status, _ = segmentRequest(t, app, http.MethodDelete, "/v1/templates/"+id, nil)
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = segmentRequest(t, app, http.MethodGet, "/v1/templates/"+id, nil)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestTemplateHandler_RejectsBadValues(t *testing.T) {
	app, _ := newTemplateTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{
		"name": "", "kind": "promo", "language": "hi", "content": "Hi {nmae}",
	})
	require.Equal(t, http.StatusUnprocessableEntity, status)
	errors := payload["data"].(map[string]any)
	for _, field := range []string{"name", "kind", "language", "content"} {
		assert.Contains(t, errors, field)
	}
	assert.Contains(t, errors["content"].([]any)[0], "{nmae}")

	status, _ = segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{"name": "Long", "content": strings.Repeat("क", 901)})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

func TestTemplateHandler_Signatures(t *testing.T) {
	app, _ := newTemplateTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPut, "/v1/templates/signatures", map[string]any{
		"signatures": []map[string]any{
			{"brand": " Saubhagya  Ghar ", "signature": " - Saubhagya Ghar "},
			{"brand": "Kurakani Gharko", "signature": ""},
		},
	})
	require.Equal(t, http.StatusOK, status, payload)
	data := payload["data"].([]any)
	require.Len(t, data, 1)
	assert.Equal(t, "Saubhagya Ghar", data[0].(map[string]any)["brand"])
	assert.Equal(t, "- Saubhagya Ghar", data[0].(map[string]any)["signature"])

	status, _ = segmentRequest(t, app, http.MethodPut, "/v1/templates/signatures", map[string]any{
		"signatures": []map[string]any{{"brand": "", "signature": "x"}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}

func TestTemplateService_Personalize(t *testing.T) {
	app, service := newTemplateTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{
		"name": "Valley", "brand": "Saubhagya Construction", "language": "en", "content": "x",
	})
	require.Equal(t, http.StatusCreated, status, payload)
	id := uuid.MustParse(payload["data"].(map[string]any)["id"].(string))

	contents, err := service.Personalize(context.Background(), contactHandlerTestUserID, "Hi {first_name|Hajur} from {brand} in {area|Nepal}", &id,
		[]string{"+9779841000001", "+9779841000002", "+9779841000099"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Hi Ram from Saubhagya Construction in Kathmandu Valley",
		"Hi Hajur from Saubhagya Construction in Nepal",
		"Hi Hajur from Saubhagya Construction in Nepal",
	}, contents)

	// Without a template each contact's own first brand is used.
	contents, err = service.Personalize(context.Background(), contactHandlerTestUserID, "{brand|Saubhagya}", nil, []string{"+9779841000001", "+9779841000099"})
	require.NoError(t, err)
	assert.Equal(t, []string{"Saubhagya Ghar", "Saubhagya"}, contents)

	missing := uuid.New()
	_, err = service.Personalize(context.Background(), contactHandlerTestUserID, "x", &missing, nil)
	assert.Equal(t, repositories.ErrCodeNotFound, stacktrace.GetCode(err))
}

func TestTemplateHandler_CheckAudience(t *testing.T) {
	app, _, audience := newTemplateTestAppWithAudience(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/templates", map[string]any{"name": "Offer", "kind": "sales", "content": "x"})
	require.Equal(t, http.StatusCreated, status, payload)
	id := payload["data"].(map[string]any)["id"].(string)

	all := []string{"+9779841000001", "+9779841000002", "+9779841000003", "+9779841000004", "+9779841000005", "+9779841000006", "+9779841000007", "+9779841000001"}
	status, payload = segmentRequest(t, app, http.MethodPost, "/v1/audience/check", map[string]any{"recipients": all, "template_id": id})
	require.Equal(t, http.StatusOK, status, payload)
	data := payload["data"].(map[string]any)
	assert.Equal(t, float64(7), data["total"])
	assert.Equal(t, []any{"+9779841000001", "+9779841000002", "+9779841000007"}, data["recipients"])
	assert.Equal(t, float64(1), data["opted_out"])
	assert.Equal(t, float64(1), data["stage"])
	assert.Equal(t, float64(1), data["already_received"])
	assert.Equal(t, float64(1), data["recent"])
	assert.Equal(t, float64(7), data["cap_days"])
	assert.NotEmpty(t, data["stage_rule"])
	assert.WithinDuration(t, time.Now().Add(-7*24*time.Hour), audience.since, time.Minute)

	// Without a template there is no stage rule or already-received check; ignoring the cap keeps recent contacts.
	status, payload = segmentRequest(t, app, http.MethodPost, "/v1/audience/check", map[string]any{"recipients": all, "ignore_cap": true})
	require.Equal(t, http.StatusOK, status, payload)
	data = payload["data"].(map[string]any)
	assert.Len(t, data["recipients"], 6)
	assert.Equal(t, float64(1), data["opted_out"])
	assert.Equal(t, float64(0), data["cap_days"])

	status, _ = segmentRequest(t, app, http.MethodPost, "/v1/audience/check", map[string]any{"recipients": []string{}})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	status, _ = segmentRequest(t, app, http.MethodPost, "/v1/audience/check", map[string]any{"recipients": all, "template_id": uuid.NewString()})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}
