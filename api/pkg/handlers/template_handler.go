package handlers

import (
	"fmt"

	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/services"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/httpsms/pkg/validators"
	"github.com/NdoleStudio/stacktrace"
	"github.com/davecgh/go-spew/spew"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// TemplateHandler handles message template and brand signature requests.
type TemplateHandler struct {
	handler
	logger    telemetry.Logger
	tracer    telemetry.Tracer
	validator *validators.TemplateHandlerValidator
	service   *services.TemplateService
	audience  *services.AudienceService
}

// NewTemplateHandler creates a new TemplateHandler.
func NewTemplateHandler(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	validator *validators.TemplateHandlerValidator,
	service *services.TemplateService,
	audience *services.AudienceService,
) (h *TemplateHandler) {
	return &TemplateHandler{
		logger:    logger.WithService(fmt.Sprintf("%T", h)),
		tracer:    tracer,
		validator: validator,
		service:   service,
		audience:  audience,
	}
}

// RegisterRoutes registers the routes for the TemplateHandler.
func (h *TemplateHandler) RegisterRoutes(router fiber.Router, middlewares ...fiber.Handler) {
	h.register(router, fiber.MethodGet, "/v1/templates", middlewares, h.Index)
	h.register(router, fiber.MethodPost, "/v1/templates", middlewares, h.Store)
	h.register(router, fiber.MethodGet, "/v1/templates/signatures", middlewares, h.Signatures)
	h.register(router, fiber.MethodPut, "/v1/templates/signatures", middlewares, h.StoreSignatures)
	h.register(router, fiber.MethodGet, "/v1/templates/:templateID", middlewares, h.Get)
	h.register(router, fiber.MethodPut, "/v1/templates/:templateID", middlewares, h.Update)
	h.register(router, fiber.MethodDelete, "/v1/templates/:templateID", middlewares, h.Delete)
	h.register(router, fiber.MethodPost, "/v1/audience/check", middlewares, h.CheckAudience)
}

// CheckAudience applies the bulk send guardrails to a list of recipients.
// @Summary      Check bulk recipients
// @Description  Returns the recipients a bulk send may reach and how many are left out: opted out, wrong stage for the template type, already got the template, or got a bulk SMS in the last 7 days.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Accept       json
// @Produce      json
// @Param        payload   	body 		requests.AudienceCheck  	true 	"Recipients to check"
// @Success      200 	{object}	responses.AudienceCheckResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /audience/check [post]
func (h *TemplateHandler) CheckAudience(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.AudienceCheck
	if err := c.Bind().Body(&request); err != nil {
		return h.responseBadRequest(c, err)
	}
	sanitized := request.Sanitize()
	if errors := h.validator.ValidateAudienceCheck(ctx, sanitized); len(errors) != 0 {
		return h.responseUnprocessableEntity(c, errors, "validation errors while checking recipients")
	}

	params := services.AudienceCheckParams{Recipients: sanitized.Recipients, IgnoreCap: sanitized.IgnoreCap}
	if sanitized.TemplateID != "" {
		id := uuid.MustParse(sanitized.TemplateID)
		params.TemplateID = &id
	}

	userID := h.userIDFomContext(c)
	result, err := h.audience.Check(ctx, userID, params)
	if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return h.responseUnprocessableEntity(c, map[string][]string{"template_id": {"The template does not exist."}}, "validation errors while checking recipients")
	}
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot check recipients for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, fmt.Sprintf("%d of %d recipients can be sent to", len(result.Recipients), result.Total), result)
}

// Index lists the message templates.
// @Summary      List templates
// @Description  Returns the user's message templates ordered by name.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Produce      json
// @Success      200 	{object}	responses.TemplatesResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates [get]
func (h *TemplateHandler) Index(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	userID := h.userIDFomContext(c)
	templates, err := h.service.Index(ctx, userID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot list templates for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, fmt.Sprintf("fetched %d %s", len(templates), h.pluralize("template", len(templates))), templates)
}

// Get returns one template.
// @Summary      Get a template
// @Description  Returns a message template.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Produce      json
// @Param 		 templateID	path		string 	true 	"ID of the template"
// @Success      200 	{object}	responses.TemplateResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates/{templateID} [get]
func (h *TemplateHandler) Get(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	templateID, ok, response := h.templateID(c)
	if !ok {
		return response
	}
	template, err := h.service.Get(ctx, h.userIDFomContext(c), templateID)
	if err != nil {
		return h.templateError(c, ctxLogger, err, templateID)
	}
	return h.responseOK(c, "fetched template", template)
}

// Store saves a new template.
// @Summary      Create a template
// @Description  Saves a message template. The text may use {name}, {first_name}, {business}, {brand}, {interest}, {city} and {area}, each with an optional fallback such as {name|Hajur}.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Accept       json
// @Produce      json
// @Param        payload   	body 		requests.TemplateStore  	true 	"Template to create"
// @Success      201 	{object}	responses.TemplateResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates [post]
func (h *TemplateHandler) Store(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	request, ok, response := h.bindStore(c)
	if !ok {
		return response
	}
	template, err := h.service.Create(ctx, h.userIDFomContext(c), request.ToParams())
	if err != nil {
		return h.templateError(c, ctxLogger, err, uuid.Nil)
	}
	return h.responseCreated(c, "template created", template)
}

// Update changes a template.
// @Summary      Update a template
// @Description  Changes a message template.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Accept       json
// @Produce      json
// @Param 		 templateID	path		string 	true 	"ID of the template"
// @Param        payload   	body 		requests.TemplateStore  	true 	"New template values"
// @Success      200 	{object}	responses.TemplateResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates/{templateID} [put]
func (h *TemplateHandler) Update(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	templateID, ok, response := h.templateID(c)
	if !ok {
		return response
	}
	request, ok, response := h.bindStore(c)
	if !ok {
		return response
	}
	template, err := h.service.Update(ctx, h.userIDFomContext(c), templateID, request.ToParams())
	if err != nil {
		return h.templateError(c, ctxLogger, err, templateID)
	}
	return h.responseOK(c, "template updated", template)
}

// Delete removes a template.
// @Summary      Delete a template
// @Description  Deletes a message template. Messages already sent are kept.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Produce      json
// @Param 		 templateID	path		string 	true 	"ID of the template"
// @Success      204 	{object}	responses.NoContent
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates/{templateID} [delete]
func (h *TemplateHandler) Delete(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	templateID, ok, response := h.templateID(c)
	if !ok {
		return response
	}
	if err := h.service.Delete(ctx, h.userIDFomContext(c), templateID); err != nil {
		return h.templateError(c, ctxLogger, err, templateID)
	}
	return h.responseNoContent(c, "template deleted")
}

// Signatures lists the brand signatures.
// @Summary      List brand signatures
// @Description  Returns the line added at the end of each brand's templates.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Produce      json
// @Success      200 	{object}	responses.BrandSignaturesResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates/signatures [get]
func (h *TemplateHandler) Signatures(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	userID := h.userIDFomContext(c)
	signatures, err := h.service.Signatures(ctx, userID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot list brand signatures for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, fmt.Sprintf("fetched %d brand %s", len(signatures), h.pluralize("signature", len(signatures))), signatures)
}

// StoreSignatures replaces the brand signatures.
// @Summary      Save brand signatures
// @Description  Replaces all brand signatures. A brand left out, or with an empty signature, no longer has one.
// @Security	 ApiKeyAuth
// @Tags         Templates
// @Accept       json
// @Produce      json
// @Param        payload   	body 		requests.BrandSignaturesStore  	true 	"All brand signatures"
// @Success      200 	{object}	responses.BrandSignaturesResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /templates/signatures [put]
func (h *TemplateHandler) StoreSignatures(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.BrandSignaturesStore
	if err := c.Bind().Body(&request); err != nil {
		return h.responseBadRequest(c, err)
	}
	sanitized := request.Sanitize()
	if errors := h.validator.ValidateSignatures(ctx, sanitized); len(errors) != 0 {
		return h.responseUnprocessableEntity(c, errors, "validation errors while saving brand signatures")
	}

	userID := h.userIDFomContext(c)
	signatures, err := h.service.SaveSignatures(ctx, userID, sanitized.ToMap())
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot save brand signatures for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, "brand signatures saved", signatures)
}

// templateID reads the path ID. When ok is false the error response has been
// written and response is what the handler must return.
func (h *TemplateHandler) templateID(c fiber.Ctx) (id uuid.UUID, ok bool, response error) {
	raw := c.Params("templateID")
	if errors := h.validator.ValidateUUID(raw, "templateID"); len(errors) != 0 {
		return uuid.Nil, false, h.responseUnprocessableEntity(c, errors, "validation errors with the template ID")
	}
	return uuid.MustParse(raw), true, nil
}

// bindStore parses and validates a template body. When ok is false the error
// response has been written and response is what the handler must return.
func (h *TemplateHandler) bindStore(c fiber.Ctx) (request requests.TemplateStore, ok bool, response error) {
	if err := c.Bind().Body(&request); err != nil {
		return request, false, h.responseBadRequest(c, err)
	}
	sanitized := request.Sanitize()
	if errors := h.validator.ValidateStore(c.Context(), sanitized); len(errors) != 0 {
		h.logger.Warn(stacktrace.NewErrorf("validation errors [%s] while saving template", spew.Sdump(errors)))
		return sanitized, false, h.responseUnprocessableEntity(c, errors, "validation errors while saving template")
	}
	return sanitized, true, nil
}

func (h *TemplateHandler) templateError(c fiber.Ctx, ctxLogger telemetry.Logger, err error, templateID uuid.UUID) error {
	switch stacktrace.GetCode(err) {
	case repositories.ErrCodeNotFound:
		return h.responseNotFound(c, fmt.Sprintf("cannot find template with ID [%s]", templateID))
	case services.ErrCodeTemplateConflict:
		return h.responseUnprocessableEntity(c, map[string][]string{"name": {stacktrace.RootCause(err).Error()}}, "cannot save template")
	}
	ctxLogger.Error(stacktrace.Propagatef(err, "cannot handle template [%s]", templateID))
	return h.responseInternalServerError(c)
}
