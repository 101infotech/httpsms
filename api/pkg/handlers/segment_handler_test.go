package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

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

type segmentHandlerFakeRepo struct {
	mu       sync.Mutex
	segments map[uuid.UUID]*entities.Segment
}

func newSegmentHandlerFakeRepo() *segmentHandlerFakeRepo {
	return &segmentHandlerFakeRepo{segments: map[uuid.UUID]*entities.Segment{}}
}

func (r *segmentHandlerFakeRepo) Store(_ context.Context, segment *entities.Segment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *segment
	r.segments[segment.ID] = &clone
	return nil
}

func (r *segmentHandlerFakeRepo) Update(ctx context.Context, segment *entities.Segment) error {
	return r.Store(ctx, segment)
}

func (r *segmentHandlerFakeRepo) Load(_ context.Context, userID entities.UserID, id uuid.UUID) (*entities.Segment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if segment, ok := r.segments[id]; ok && segment.UserID == userID {
		clone := *segment
		return &clone, nil
	}
	return nil, stacktrace.NewErrorWithCodef(repositories.ErrCodeNotFound, "segment [%s] not found", id)
}

func (r *segmentHandlerFakeRepo) Index(_ context.Context, userID entities.UserID) ([]*entities.Segment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]*entities.Segment, 0)
	for _, segment := range r.segments {
		if segment.UserID == userID {
			clone := *segment
			result = append(result, &clone)
		}
	}
	return result, nil
}

func (r *segmentHandlerFakeRepo) Delete(_ context.Context, _ entities.UserID, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.segments, id)
	return nil
}

func (r *segmentHandlerFakeRepo) DeleteAllForUser(context.Context, entities.UserID) error { return nil }

func newSegmentTestApp(t *testing.T) (*fiber.App, *contactHandlerFakeRepo) {
	t.Helper()
	logger := &messageThreadHandlerNoopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	contacts := &contactHandlerFakeRepo{countResult: 7}
	service := services.NewSegmentService(logger, tracer, newSegmentHandlerFakeRepo(), contacts)
	handler := NewSegmentHandler(logger, tracer, validators.NewSegmentHandlerValidator(logger, tracer), service)

	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Locals(middlewares.ContextKeyAuthUserID, entities.AuthContext{ID: contactHandlerTestUserID, Email: "user@example.com"})
		return c.Next()
	})
	handler.RegisterRoutes(app)
	return app, contacts
}

func segmentRequest(t *testing.T, app *fiber.App, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request)
	require.NoError(t, err)
	payload := map[string]any{}
	_ = json.NewDecoder(response.Body).Decode(&payload)
	return response.StatusCode, payload
}

func TestSegmentHandler_CreateListUpdateDelete(t *testing.T) {
	app, contacts := newSegmentTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/segments", map[string]any{
		"name":   "  Construction   valley ",
		"filter": map[string]any{"brands": []string{"Saubhagya Construction"}, "stages": []string{"New", "contacted"}, "areas": []string{"valley"}},
	})
	require.Equal(t, http.StatusCreated, status, payload)
	data := payload["data"].(map[string]any)
	assert.Equal(t, "Construction valley", data["name"])
	assert.Equal(t, float64(7), data["count"])
	assert.Equal(t, []any{"new", "contacted"}, data["filter"].(map[string]any)["stages"])
	id := data["id"].(string)

	// The segment filter reaches the contact count, and sendable adds the subscribed consent.
	require.NotEmpty(t, contacts.countParams)
	last := contacts.countParams[len(contacts.countParams)-1]
	require.NotNil(t, last.Segment)
	assert.Equal(t, []string{"Saubhagya Construction"}, last.Segment.Brands)
	assert.Equal(t, entities.ContactConsentSubscribed, last.Contact.Consent)

	status, payload = segmentRequest(t, app, http.MethodPost, "/v1/segments", map[string]any{"name": "construction VALLEY"})
	assert.Equal(t, http.StatusUnprocessableEntity, status, payload)

	status, payload = segmentRequest(t, app, http.MethodGet, "/v1/segments", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Len(t, payload["data"], 1)

	status, payload = segmentRequest(t, app, http.MethodPut, "/v1/segments/"+id, map[string]any{"name": "Renamed", "filter": map[string]any{}})
	require.Equal(t, http.StatusOK, status, payload)
	assert.Equal(t, "Renamed", payload["data"].(map[string]any)["name"])

	status, _ = segmentRequest(t, app, http.MethodDelete, "/v1/segments/"+id, nil)
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = segmentRequest(t, app, http.MethodGet, "/v1/segments/"+id, nil)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestSegmentHandler_RejectsBadFilterValues(t *testing.T) {
	app, _ := newSegmentTestApp(t)

	status, payload := segmentRequest(t, app, http.MethodPost, "/v1/segments/preview", map[string]any{
		"filter": map[string]any{"stages": []string{"hot"}, "areas": []string{"pokhara"}, "consent": "maybe"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Len(t, payload["data"].(map[string]any)["filter"], 3)

	status, _ = segmentRequest(t, app, http.MethodPost, "/v1/segments", map[string]any{"name": ""})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
}
