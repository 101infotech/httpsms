package handlers

import (
	"fmt"
	"path/filepath"
	"regexp"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/services"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/httpsms/pkg/validators"
	"github.com/NdoleStudio/stacktrace"
	"github.com/davecgh/go-spew/spew"
	"github.com/gofiber/fiber/v3"
)

// BulkMessageHandler handles bulk SMS http requests
type BulkMessageHandler struct {
	handler
	logger         telemetry.Logger
	tracer         telemetry.Tracer
	validator      *validators.BulkMessageHandlerValidator
	messageService *services.MessageService
	billingService *services.BillingService
}

// NewBulkMessageHandler creates a new BulkMessageHandler
func NewBulkMessageHandler(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	validator *validators.BulkMessageHandlerValidator,
	billingService *services.BillingService,
	messageService *services.MessageService,
) (h *BulkMessageHandler) {
	return &BulkMessageHandler{
		logger:         logger.WithService(fmt.Sprintf("%T", h)),
		tracer:         tracer,
		validator:      validator,
		messageService: messageService,
		billingService: billingService,
	}
}

// RegisterRoutes registers the routes for the MessageHandler
func (h *BulkMessageHandler) RegisterRoutes(router fiber.Router, middlewares ...fiber.Handler) {
	h.register(router, fiber.MethodGet, "/v1/bulk-messages", middlewares, h.Index)
	h.register(router, fiber.MethodPost, "/v1/bulk-messages", middlewares, h.Store)
	h.register(router, fiber.MethodGet, "/v1/bulk-messages/:requestID", middlewares, h.Get)
	h.register(router, fiber.MethodGet, "/v1/bulk-messages/:requestID/messages", middlewares, h.GetMessages)
	h.register(router, fiber.MethodPost, "/v1/bulk-messages/:requestID/resend", middlewares, h.Resend)
	h.register(router, fiber.MethodPost, "/v1/bulk-messages/:requestID/cancel", middlewares, h.Cancel)
}

// Index fetches the bulk message order history.
// @Summary      List bulk message orders
// @Description  Fetches a page of bulk message order summaries for the authenticated user showing counts per status.
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Accept       json
// @Produce      json
// @Param        skip		query  int  	false	"number of campaigns to skip"		minimum(0)	default(0)
// @Param        limit		query  int  	false	"number of campaigns to return"	minimum(1)	maximum(100)	default(20)
// @Success      200 		{object}	responses.BulkMessagesResponse
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages [get]
func (h *BulkMessageHandler) Index(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.BulkMessageIndex
	if err := c.Bind().Query(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall params [%s] into %T", c.OriginalURL(), request))
		return h.responseBadRequest(c, err)
	}

	request = request.Sanitize()
	if errors := h.validator.ValidateIndex(ctx, request); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while fetching bulk messages [%+#v]", spew.Sdump(errors), request))
		return h.responseUnprocessableEntity(c, errors, "validation errors while fetching bulk messages")
	}

	skip, limit := request.ToPagination()
	orders, err := h.messageService.GetBulkMessages(ctx, h.userIDFomContext(c), skip, limit)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot fetch bulk messages for user [%s]", h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, fmt.Sprintf("fetched %d bulk %s", len(orders), h.pluralize("message", len(orders))), orders)
}

// Get fetches a single bulk message campaign summary.
// @Summary      Get a bulk message campaign
// @Description  Fetches the summary of one bulk message campaign for the authenticated user.
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Accept       json
// @Produce      json
// @Param        requestID	path  string  true  "the request ID of the bulk message campaign"
// @Success      200 		{object}	responses.BulkMessageResponse
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      404		{object}	responses.NotFound
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages/{requestID} [get]
func (h *BulkMessageHandler) Get(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	requestID := c.Params("requestID")
	if errors := h.validator.ValidateRequestID(ctx, requestID); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while fetching bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while fetching bulk message")
	}

	bulkMessage, err := h.messageService.GetBulkMessage(ctx, h.userIDFomContext(c), requestID)
	if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return h.responseNotFound(c, fmt.Sprintf("cannot find bulk message with request ID [%s]", requestID))
	}

	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot fetch bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, "fetched bulk message successfully", bulkMessage)
}

// GetMessages fetches the messages of a bulk message campaign.
// @Summary      List the messages of a bulk message campaign
// @Description  Fetches the messages of one bulk message campaign for the authenticated user, newest first.
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Accept       json
// @Produce      json
// @Param        requestID	path  string  true  "the request ID of the bulk message campaign"
// @Param        status		query string  false	"filter by message status"	Enums(pending, scheduled, sending, sent, delivered, failed, expired)
// @Param        skip		query  int  	false	"number of messages to skip"	minimum(0)	default(0)
// @Param        limit		query  int  	false	"number of messages to return"	minimum(1)	maximum(100)	default(50)
// @Success      200 		{object}	responses.MessagesResponse
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages/{requestID}/messages [get]
func (h *BulkMessageHandler) GetMessages(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	requestID := c.Params("requestID")
	if errors := h.validator.ValidateRequestID(ctx, requestID); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while fetching messages of bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while fetching bulk message messages")
	}

	var request requests.BulkMessageMessagesIndex
	if err := c.Bind().Query(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall params [%s] into %T", c.OriginalURL(), request))
		return h.responseBadRequest(c, err)
	}

	request = request.Sanitize()
	if errors := h.validator.ValidateMessagesIndex(ctx, request); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while fetching messages of bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while fetching bulk message messages")
	}

	skip, limit := request.ToPagination()
	messages, err := h.messageService.GetBulkMessageMessages(
		ctx,
		h.userIDFomContext(c),
		requestID,
		request.ToStatuses(),
		skip,
		limit,
	)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot fetch messages of bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, fmt.Sprintf("fetched %d %s", len(messages), h.pluralize("message", len(messages))), messages)
}

// Resend re-queues failed or expired messages of a bulk message campaign.
// @Summary      Resend failed messages of a bulk message campaign
// @Description  Re-queues the failed or expired messages of one bulk message campaign through the normal retry pipeline.
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Accept       json
// @Produce      json
// @Param        requestID	path  string  true  "the request ID of the bulk message campaign"
// @Param        payload	body  requests.BulkMessageResend  false  "message statuses to requeue"
// @Success      200 		{object}	responses.BulkMessageResendResponse
// @Failure      400		{object}	responses.BadRequest
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      404		{object}	responses.NotFound
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages/{requestID}/resend [post]
func (h *BulkMessageHandler) Resend(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	requestID := c.Params("requestID")
	if errors := h.validator.ValidateRequestID(ctx, requestID); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while resending bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while resending bulk message")
	}

	var request requests.BulkMessageResend
	if len(c.Body()) > 0 {
		if err := c.Bind().Body(&request); err != nil {
			ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall [%s] into %T", c.Body(), request))
			return h.responseBadRequest(c, err)
		}
	}

	request = request.Sanitize()
	if errors := h.validator.ValidateResend(ctx, request); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while resending bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while resending bulk message")
	}

	if _, err := h.messageService.GetBulkMessage(ctx, h.userIDFomContext(c), requestID); stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return h.responseNotFound(c, fmt.Sprintf("cannot find bulk message with request ID [%s]", requestID))
	} else if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot fetch bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	requeued, err := h.messageService.ResendBulkMessages(ctx, c.OriginalURL(), h.userIDFomContext(c), requestID, request.ToStatuses())
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot resend bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, fmt.Sprintf("requeued %d %s", requeued, h.pluralize("message", requeued)), map[string]int{"requeued": requeued})
}

// Cancel cancels the batches of a bulk message campaign that have not gone out yet.
// @Summary      Cancel unsent bulk messages
// @Description  Cancels the messages of one bulk message campaign that are still waiting for their batch, for example a scheduled campaign. Messages already sent to the phone are not affected.
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Produce      json
// @Param        requestID	path  string  true  "the request ID of the bulk message campaign"
// @Success      200 		{object}	responses.BulkMessageResendResponse
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      404		{object}	responses.NotFound
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages/{requestID}/cancel [post]
func (h *BulkMessageHandler) Cancel(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	requestID := c.Params("requestID")
	if errors := h.validator.ValidateRequestID(ctx, requestID); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while cancelling bulk message [%s]", spew.Sdump(errors), requestID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while cancelling bulk message")
	}

	if _, err := h.messageService.GetBulkMessage(ctx, h.userIDFomContext(c), requestID); stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return h.responseNotFound(c, fmt.Sprintf("cannot find bulk message with request ID [%s]", requestID))
	} else if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot fetch bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	cancelled, err := h.messageService.CancelBulkMessages(ctx, h.userIDFomContext(c), requestID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot cancel bulk message [%s] for user [%s]", requestID, h.userIDFomContext(c)))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, fmt.Sprintf("cancelled %d unsent %s", cancelled, h.pluralize("message", int(cancelled))), map[string]int64{"cancelled": cancelled})
}

// Store sends bulk SMS messages from a CSV or Excel file.
// @Summary      Store bulk SMS file
// @Description  Sends bulk SMS messages to multiple users based on our [CSV template](https://httpsms.com/templates/httpsms-bulk.csv) or our [Excel template](https://httpsms.com/templates/httpsms-bulk.xlsx).
// @Security	 ApiKeyAuth
// @Tags         BulkSMS
// @Accept       multipart/form-data
// @Produce      json
// @Param        document	formData  	file   							true	"The Excel or CSV file containing the messages to be sent."
// @Success      202 		{object}	responses.NoContent
// @Failure      400		{object}	responses.BadRequest
// @Failure 	 401	    {object}	responses.Unauthorized
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure      500		{object}	responses.InternalServerError
// @Router       /bulk-messages [post]
func (h *BulkMessageHandler) Store(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	file, err := c.FormFile("document")
	if err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot fetch file with name [%s] from request", "document"))
		return h.responseBadRequest(c, err)
	}

	messages, userLocation, validationErrors := h.validator.ValidateStore(ctx, h.userIDFomContext(c), file)
	if len(validationErrors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while sending bulk sms from CSV file [%s] for [%s]", spew.Sdump(validationErrors), file.Filename, h.userIDFomContext(c)))
		return h.responseUnprocessableEntity(c, validationErrors, "validation errors while sending bulk SMS")
	}

	if msg := h.billingService.IsEntitledWithCount(ctx, h.userIDFomContext(c), uint(len(messages))); msg != nil {
		ctxLogger.Warn(stacktrace.NewErrorf("user with ID [%s] is not entitled to send [%d] messages", h.userIDFomContext(c), len(messages)))
		return h.responsePaymentRequired(c, *msg)
	}

	requestID := h.generateRequestID(file.Filename)
	userID := h.userIDFomContext(c)

	// Rows without their own send time are held in batches of 15 per sender phone,
	// and the batch worker releases each batch when it is due.
	batchCounts := make(map[string]int)
	for _, message := range messages {
		if message.GetSendTime(userLocation) == nil {
			batchCounts[message.FromPhoneNumber]++
		}
	}
	owners := make([]string, 0, len(batchCounts))
	for owner := range batchCounts {
		owners = append(owners, owner)
	}
	unlock := services.LockBulkOwners(userID, owners)
	defer unlock()

	batchTimes := make(map[string][]time.Time, len(batchCounts))
	for owner, total := range batchCounts {
		times, err := h.messageService.PlanBulkDispatch(ctx, userID, owner, total, nil)
		if err != nil {
			ctxLogger.Error(stacktrace.Propagatef(err, "cannot plan bulk batches for [%s]", owner))
			return h.responseInternalServerError(c)
		}
		batchTimes[owner] = times
	}

	params := make([]services.MessageSendParams, len(messages))
	batchIndex := make(map[string]int, len(batchCounts))
	for index, message := range messages {
		params[index] = message.ToMessageSendParams(userID, requestID, c.OriginalURL(), 0, userLocation)
		if params[index].SendAt == nil {
			owner := message.FromPhoneNumber
			params[index].DispatchAt = &batchTimes[owner][batchIndex[owner]]
			batchIndex[owner]++
		}
	}

	_, count := h.messageService.SendBulkMessages(ctx, params)
	return h.responseAccepted(c, fmt.Sprintf("Added %d out of %d messages to the queue", count, len(messages)))
}

func (h *BulkMessageHandler) generateRequestID(filename string) string {
	return fmt.Sprintf("bulk-%s-%s", encodeBase62(time.Now().UnixMilli()), truncateFilename(sanitizeFilename(filename), 32))
}

func sanitizeFilename(filename string) string {
	return regexp.MustCompile(`[^a-zA-Z0-9.\-_: ]`).ReplaceAllString(filename, "")
}

func encodeBase62(n int64) string {
	const charset = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	if n == 0 {
		return "0"
	}
	result := make([]byte, 0, 8)
	for n > 0 {
		result = append(result, charset[n%62])
		n /= 62
	}
	// reverse
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return string(result)
}

func truncateFilename(filename string, maxLen int) string {
	if len(filename) <= maxLen {
		return filename
	}
	ext := filepath.Ext(filename)
	name := filename[:len(filename)-len(ext)]
	available := maxLen - len(ext)
	if available <= 0 {
		return filename[:maxLen]
	}
	half := available / 2
	return name[:half] + name[len(name)-(available-half):] + ext
}
