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

// SegmentHandler handles saved contact segment requests.
type SegmentHandler struct {
	handler
	logger    telemetry.Logger
	tracer    telemetry.Tracer
	validator *validators.SegmentHandlerValidator
	service   *services.SegmentService
}

// NewSegmentHandler creates a new SegmentHandler.
func NewSegmentHandler(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	validator *validators.SegmentHandlerValidator,
	service *services.SegmentService,
) (h *SegmentHandler) {
	return &SegmentHandler{
		logger:    logger.WithService(fmt.Sprintf("%T", h)),
		tracer:    tracer,
		validator: validator,
		service:   service,
	}
}

// RegisterRoutes registers the routes for the SegmentHandler.
func (h *SegmentHandler) RegisterRoutes(router fiber.Router, middlewares ...fiber.Handler) {
	h.register(router, fiber.MethodGet, "/v1/segments", middlewares, h.Index)
	h.register(router, fiber.MethodPost, "/v1/segments", middlewares, h.Store)
	h.register(router, fiber.MethodPost, "/v1/segments/preview", middlewares, h.Preview)
	h.register(router, fiber.MethodGet, "/v1/segments/:segmentID", middlewares, h.Get)
	h.register(router, fiber.MethodPut, "/v1/segments/:segmentID", middlewares, h.Update)
	h.register(router, fiber.MethodDelete, "/v1/segments/:segmentID", middlewares, h.Delete)
}

// Index lists the saved segments.
// @Summary      List segments
// @Description  Returns the user's saved contact segments with the number of contacts in each right now.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Produce      json
// @Success      200 	{object}	responses.SegmentsResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments [get]
func (h *SegmentHandler) Index(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	userID := h.userIDFomContext(c)
	segments, err := h.service.Index(ctx, userID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot list segments for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, fmt.Sprintf("fetched %d %s", len(segments), h.pluralize("segment", len(segments))), segments)
}

// Get returns one saved segment.
// @Summary      Get a segment
// @Description  Returns a saved contact segment with the number of contacts in it right now.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Produce      json
// @Param 		 segmentID	path		string 	true 	"ID of the segment"
// @Success      200 	{object}	responses.SegmentResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments/{segmentID} [get]
func (h *SegmentHandler) Get(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	segmentID, ok, response := h.segmentID(c)
	if !ok {
		return response
	}
	userID := h.userIDFomContext(c)
	segment, err := h.service.Get(ctx, userID, segmentID)
	if err != nil {
		return h.segmentError(c, ctxLogger, err, segmentID)
	}
	return h.responseOK(c, "fetched segment", segment)
}

// Preview counts the contacts an unsaved filter matches.
// @Summary      Preview a segment
// @Description  Counts the contacts that match a filter without saving it, so the count can update while the filter is edited.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Accept       json
// @Produce      json
// @Param        payload   	body 		requests.SegmentPreview  	true 	"Filter to count"
// @Success      200 	{object}	responses.SegmentResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments/preview [post]
func (h *SegmentHandler) Preview(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.SegmentPreview
	if err := c.Bind().Body(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall [%s] into %T", c.Body(), request))
		return h.responseBadRequest(c, err)
	}
	sanitized := request.Sanitize()
	if errors := h.validator.ValidatePreview(ctx, sanitized); len(errors) != 0 {
		return h.responseUnprocessableEntity(c, errors, "validation errors while previewing segment")
	}

	userID := h.userIDFomContext(c)
	segment, err := h.service.Preview(ctx, userID, sanitized.Filter)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot preview segment for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	return h.responseOK(c, "counted segment contacts", segment)
}

// Store saves a new segment.
// @Summary      Create a segment
// @Description  Saves a named contact filter. Its contacts are worked out each time it is used, so new contacts join automatically.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Accept       json
// @Produce      json
// @Param        payload   	body 		requests.SegmentStore  	true 	"Segment to create"
// @Success      201 	{object}	responses.SegmentResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments [post]
func (h *SegmentHandler) Store(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	request, ok, response := h.bindStore(c)
	if !ok {
		return response
	}
	userID := h.userIDFomContext(c)
	segment, err := h.service.Create(ctx, userID, request.ToParams())
	if err != nil {
		return h.segmentError(c, ctxLogger, err, uuid.Nil)
	}
	return h.responseCreated(c, "segment created", segment)
}

// Update changes a saved segment.
// @Summary      Update a segment
// @Description  Changes a saved segment's name, description and filter.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Accept       json
// @Produce      json
// @Param 		 segmentID	path		string 	true 	"ID of the segment"
// @Param        payload   	body 		requests.SegmentStore  	true 	"New segment values"
// @Success      200 	{object}	responses.SegmentResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments/{segmentID} [put]
func (h *SegmentHandler) Update(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	segmentID, ok, response := h.segmentID(c)
	if !ok {
		return response
	}
	request, ok, response := h.bindStore(c)
	if !ok {
		return response
	}
	userID := h.userIDFomContext(c)
	segment, err := h.service.Update(ctx, userID, segmentID, request.ToParams())
	if err != nil {
		return h.segmentError(c, ctxLogger, err, segmentID)
	}
	return h.responseOK(c, "segment updated", segment)
}

// Delete removes a saved segment.
// @Summary      Delete a segment
// @Description  Deletes a saved segment. The contacts in it are kept.
// @Security	 ApiKeyAuth
// @Tags         Segments
// @Produce      json
// @Param 		 segmentID	path		string 	true 	"ID of the segment"
// @Success      204 	{object}	responses.NoContent
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      404	{object}	responses.NotFound
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /segments/{segmentID} [delete]
func (h *SegmentHandler) Delete(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	segmentID, ok, response := h.segmentID(c)
	if !ok {
		return response
	}
	userID := h.userIDFomContext(c)
	if err := h.service.Delete(ctx, userID, segmentID); err != nil {
		return h.segmentError(c, ctxLogger, err, segmentID)
	}
	return h.responseNoContent(c, "segment deleted")
}

// segmentID reads the path ID. When ok is false the error response has been
// written and response is what the handler must return.
func (h *SegmentHandler) segmentID(c fiber.Ctx) (id uuid.UUID, ok bool, response error) {
	raw := c.Params("segmentID")
	if errors := h.validator.ValidateUUID(raw, "segmentID"); len(errors) != 0 {
		return uuid.Nil, false, h.responseUnprocessableEntity(c, errors, "validation errors with the segment ID")
	}
	return uuid.MustParse(raw), true, nil
}

// bindStore parses and validates a segment body. When ok is false the error
// response has been written and response is what the handler must return.
func (h *SegmentHandler) bindStore(c fiber.Ctx) (request requests.SegmentStore, ok bool, response error) {
	if err := c.Bind().Body(&request); err != nil {
		return request, false, h.responseBadRequest(c, err)
	}
	sanitized := request.Sanitize()
	if errors := h.validator.ValidateStore(c.Context(), sanitized); len(errors) != 0 {
		h.logger.Warn(stacktrace.NewErrorf("validation errors [%s] while saving segment", spew.Sdump(errors)))
		return sanitized, false, h.responseUnprocessableEntity(c, errors, "validation errors while saving segment")
	}
	return sanitized, true, nil
}

func (h *SegmentHandler) segmentError(c fiber.Ctx, ctxLogger telemetry.Logger, err error, segmentID uuid.UUID) error {
	switch stacktrace.GetCode(err) {
	case repositories.ErrCodeNotFound:
		return h.responseNotFound(c, fmt.Sprintf("cannot find segment with ID [%s]", segmentID))
	case services.ErrCodeSegmentConflict:
		return h.responseUnprocessableEntity(c, map[string][]string{"name": {stacktrace.RootCause(err).Error()}}, "cannot save segment")
	}
	ctxLogger.Error(stacktrace.Propagatef(err, "cannot handle segment [%s]", segmentID))
	return h.responseInternalServerError(c)
}
