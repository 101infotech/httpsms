package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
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

// ContactHandler handles contact http requests.
type ContactHandler struct {
	handler
	logger             telemetry.Logger
	tracer             telemetry.Tracer
	validator          *validators.ContactHandlerValidator
	service            *services.ContactService
	segmentService     *services.SegmentService
	entitlementService *services.EntitlementService
}

// NewContactHandler creates a new ContactHandler.
func NewContactHandler(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	validator *validators.ContactHandlerValidator,
	service *services.ContactService,
	segmentService *services.SegmentService,
	entitlementService *services.EntitlementService,
) (h *ContactHandler) {
	return &ContactHandler{
		logger:             logger.WithService(fmt.Sprintf("%T", h)),
		tracer:             tracer,
		validator:          validator,
		service:            service,
		segmentService:     segmentService,
		entitlementService: entitlementService,
	}
}

// RegisterRoutes registers the routes for the ContactHandler.
func (h *ContactHandler) RegisterRoutes(router fiber.Router, middlewares ...fiber.Handler) {
	h.register(router, fiber.MethodGet, "/v1/contacts", middlewares, h.Index)
	h.register(router, fiber.MethodPost, "/v1/contacts", middlewares, h.Store)
	h.register(router, fiber.MethodPost, "/v1/contacts/upload", middlewares, h.Upload)
	h.register(router, fiber.MethodGet, "/v1/contacts/groups", middlewares, h.Groups)
	h.register(router, fiber.MethodGet, "/v1/contacts/facets", middlewares, h.Facets)
	h.register(router, fiber.MethodPut, "/v1/contacts/groups/:name", middlewares, h.RenameGroup)
	h.register(router, fiber.MethodDelete, "/v1/contacts/groups/:name", middlewares, h.DeleteGroup)
	// Keep the parameterised contact routes last so /contacts/groups is not
	// captured as a contact ID.
	h.register(router, fiber.MethodPut, "/v1/contacts/:contactID", middlewares, h.Update)
	h.register(router, fiber.MethodDelete, "/v1/contacts/:contactID", middlewares, h.Delete)
}

// Index lists contacts for the authenticated user.
// @Summary      List contacts
// @Description  Returns the paginated list of contacts for the authenticated user. The top-level "total" field is the number of contacts matching the query filter, independent of skip/limit, so clients can drive server-side pagination.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param        skip	query  int  	false	"number of contacts to skip"	minimum(0)
// @Param        query	query  string  	false 	"filter contacts containing query"
// @Param        group	query  string  	false 	"filter contacts belonging to the exact group"
// @Param        brand	query  string  	false 	"filter contacts with this brand"
// @Param        interest	query  string  	false 	"filter contacts with this interest"
// @Param        stage	query  string  	false 	"filter contacts in this stage" Enums(new, contacted, booked, customer, not_interested, stopped, lost)
// @Param        area	query  string  	false 	"filter contacts in this area" Enums(valley, outside, unknown)
// @Param        consent	query  string  	false 	"filter by marketing SMS consent" Enums(subscribed, opted_out)
// @Param        segment	query  string  	false 	"only contacts in this saved segment (ID)"
// @Param        sort_by	query  string  	false 	"field to sort contacts by" Enums(name, updated_at)
// @Param        sort_descending	query  bool  	false 	"sort contacts in descending order"
// @Param        limit	query  int  	false	"number of contacts to return"	minimum(1)	maximum(100)
// @Success      200 	{object}	responses.ContactsResponse
// @Failure      400	{object}	responses.BadRequest
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /contacts [get]
func (h *ContactHandler) Index(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.ContactIndex
	if err := c.Bind().Query(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall params [%s] into %T", c.OriginalURL(), request))
		return h.responseBadRequest(c, err)
	}

	sanitized := request.Sanitize()
	if errors := h.validator.ValidateIndex(ctx, sanitized); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while listing contacts [%+#v]", spew.Sdump(errors), sanitized))
		return h.responseUnprocessableEntity(c, errors, "validation errors while listing contacts")
	}

	userID := h.userIDFomContext(c)
	params := sanitized.ToIndexParams()
	if sanitized.Segment != "" {
		filter, err := h.segmentService.Filter(ctx, userID, uuid.MustParse(sanitized.Segment))
		if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
			return h.responseNotFound(c, fmt.Sprintf("cannot find segment with ID [%s]", sanitized.Segment))
		}
		if err != nil {
			ctxLogger.Error(stacktrace.Propagatef(err, "cannot load segment [%s] for user [%s]", sanitized.Segment, userID))
			return h.responseInternalServerError(c)
		}
		params.Segment = filter
	}
	contacts, err := h.service.Index(ctx, userID, params)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot list contacts for user [%s]", userID))
		return h.responseInternalServerError(c)
	}

	total, err := h.service.Count(ctx, userID, params)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot count contacts for user [%s]", userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOKWithTotal(c, fmt.Sprintf("fetched %d %s", len(*contacts), h.pluralize("contact", len(*contacts))), contacts, total)
}

// Groups lists the contact group labels for the authenticated user.
// @Summary      List contact groups
// @Description  Returns every group label used by the user's contacts together with the number of contacts carrying it.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Success      200 	{object}	responses.ContactGroupsResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      500	{object}	responses.InternalServerError
// @Router       /contacts/groups [get]
func (h *ContactHandler) Groups(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	userID := h.userIDFomContext(c)
	groups, err := h.service.Groups(ctx, userID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot list contact groups for user [%s]", userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, fmt.Sprintf("fetched %d contact %s", len(groups), h.pluralize("group", len(groups))), groups)
}

// RenameGroup renames a contact group label on all the user's contacts.
// @Summary      Rename a contact group
// @Description  Renames a group label on every contact of the authenticated user that carries it.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param 		 name	path		string 							true 	"Current name of the group"
// @Param        payload	body 		requests.ContactGroupRename 	true 	"New group name"
// @Success      200 		{object}	responses.ContactGroupResponse
// @Failure      400		{object}	responses.BadRequest
// @Failure 	 401    	{object}	responses.Unauthorized
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure      500		{object}	responses.InternalServerError
// @Router       /contacts/groups/{name} [put]
func (h *ContactHandler) RenameGroup(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	oldName := strings.TrimSpace(c.Params("name"))
	if errors := h.validator.ValidateGroupName(oldName); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while renaming contact group [%s]", spew.Sdump(errors), oldName))
		return h.responseUnprocessableEntity(c, errors, "validation errors while renaming contact group")
	}

	var request requests.ContactGroupRename
	if err := c.Bind().Body(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall body into %T", request))
		return h.responseBadRequest(c, err)
	}

	sanitized := request.Sanitize()
	if errors := h.validator.ValidateGroupRename(ctx, sanitized); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while renaming contact group [%s]", spew.Sdump(errors), oldName))
		return h.responseUnprocessableEntity(c, errors, "validation errors while renaming contact group")
	}

	userID := h.userIDFomContext(c)
	if err := h.service.RenameGroup(ctx, userID, oldName, sanitized.Name); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot rename contact group [%s] for user [%s]", oldName, userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, "contact group renamed successfully", entities.ContactGroup{Name: sanitized.Name})
}

// DeleteGroup removes a contact group label from all the user's contacts.
// @Summary      Delete a contact group
// @Description  Removes a group label from every contact of the authenticated user. The contacts themselves are kept.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param 		 name	path		string 	true 	"Name of the group"
// @Success      200  	{object} 	responses.ContactGroupResponse
// @Failure      400  	{object}  	responses.BadRequest
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      422  	{object} 	responses.UnprocessableEntity
// @Failure      500  	{object}  	responses.InternalServerError
// @Router       /contacts/groups/{name} [delete]
func (h *ContactHandler) DeleteGroup(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	name := strings.TrimSpace(c.Params("name"))
	if errors := h.validator.ValidateGroupName(name); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while deleting contact group [%s]", spew.Sdump(errors), name))
		return h.responseUnprocessableEntity(c, errors, "validation errors while deleting contact group")
	}

	userID := h.userIDFomContext(c)
	if err := h.service.DeleteGroup(ctx, userID, name); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot delete contact group [%s] for user [%s]", name, userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, "contact group deleted successfully", entities.ContactGroup{Name: name})
}

// Store creates one or many contacts.
// @Summary      Create one or many contacts
// @Description  Creates a single contact or a batch of contacts. Accepts a JSON array or an object with a "contacts" array.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param        payload   body 		requests.ContactStoreRequest 	true 	"Contact(s) to create"
// @Success      201 	{object}	responses.ContactsCreatedResponse
// @Failure      400	{object}	responses.BadRequest
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure 	 402	{object}	responses.PaymentRequired
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /contacts [post]
func (h *ContactHandler) Store(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	var request requests.ContactStoreRequest
	if err := c.Bind().Body(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall body [%s] into %T", c.Body(), request))
		return h.responseBadRequest(c, err)
	}

	sanitized := request.Sanitize()
	if errors := h.validator.ValidateStore(ctx, sanitized); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while creating contacts", spew.Sdump(errors)))
		return h.responseUnprocessableEntity(c, errors, "validation errors while creating contacts")
	}

	userID := h.userIDFomContext(c)
	contacts := sanitized.ToContacts(userID)
	result, err := h.checkCreateEntitlement(ctx, userID, len(contacts))
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot check contact entitlement for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	if !result.Allowed {
		return h.responsePaymentRequired(c, result.Message)
	}

	if err := h.service.CreateMany(ctx, userID, contacts); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot create [%d] contacts for user [%s]", len(contacts), userID))
		return h.responseInternalServerError(c)
	}

	return h.responseCreated(c, fmt.Sprintf("created %d %s", len(contacts), h.pluralize("contact", len(contacts))), contacts)
}

// Upload imports contacts from a CSV file.
// @Summary      Import contacts from CSV
// @Description  Uploads a CSV file (multipart field "document") of contacts. Required columns: Name, Emails, PhoneNumbers. Optional column: Groups. Multi-values are separated by ";" or ",".
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       multipart/form-data
// @Produce      json
// @Param        document	formData	file	true	"CSV file of contacts"
// @Success      201 	{object}	responses.ContactsCreatedResponse
// @Failure      400	{object}	responses.BadRequest
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure 	 402	{object}	responses.PaymentRequired
// @Failure      422	{object}	responses.UnprocessableEntity
// @Failure      500	{object}	responses.InternalServerError
// @Router       /contacts/upload [post]
func (h *ContactHandler) Upload(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	file, err := c.FormFile("document")
	if err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot fetch file with name [%s] from request", "document"))
		return h.responseBadRequest(c, err)
	}

	userID := h.userIDFomContext(c)
	items, errors := h.validator.ValidateUpload(ctx, userID, file)
	if len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while importing contacts from CSV [%s]", spew.Sdump(errors), file.Filename))
		return h.responseUnprocessableEntity(c, errors, "validation errors while importing contacts")
	}

	// items are already sanitized by ValidateUpload (SanitizeContactItem), so
	// build the persistable records directly without re-sanitizing. Rows whose
	// phone number already belongs to a contact update that contact.
	request := requests.ContactStoreRequest{Contacts: items}
	prepared, err := h.service.PrepareImport(ctx, userID, request.ToContacts(userID))
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot prepare import of [%d] contacts for user [%s]", len(items), userID))
		return h.responseInternalServerError(c)
	}

	result, err := h.checkCreateEntitlement(ctx, userID, len(prepared.Create))
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot check contact entitlement for user [%s]", userID))
		return h.responseInternalServerError(c)
	}
	if !result.Allowed {
		return h.responsePaymentRequired(c, result.Message)
	}

	if err = h.service.CommitImport(ctx, userID, prepared); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot import [%d] contacts for user [%s]", len(items), userID))
		return h.responseInternalServerError(c)
	}

	contacts := append(append([]*entities.Contact{}, prepared.Create...), prepared.Update...)
	return h.responseCreated(c, fmt.Sprintf(
		"imported %d new %s and updated %d existing",
		len(prepared.Create), h.pluralize("contact", len(prepared.Create)), len(prepared.Update),
	), contacts)
}

// Facets returns the values contacts can be filtered by.
// @Summary      Contact filter values
// @Description  Returns the brands, interests, stages and areas of the user's contacts with the number of contacts for each, plus the total and opted-out counts.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Produce      json
// @Success      200 	{object}	responses.ContactFacetsResponse
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure      500	{object}	responses.InternalServerError
// @Router       /contacts/facets [get]
func (h *ContactHandler) Facets(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	userID := h.userIDFomContext(c)
	facets, err := h.service.Facets(ctx, userID)
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot load contact facets for user [%s]", userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, "fetched contact filter values", facets)
}

// Update updates a single contact.
// @Summary      Update a contact
// @Description  Updates the details of a single contact.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param 		 contactID	path		string 							true 	"ID of the contact"
// @Param        payload   	body 		requests.ContactUpdateRequest 	true 	"Contact details to update"
// @Success      200 		{object}	responses.ContactResponse
// @Failure      400		{object}	responses.BadRequest
// @Failure 	 401    	{object}	responses.Unauthorized
// @Failure      404		{object}	responses.NotFound
// @Failure      422		{object}	responses.UnprocessableEntity
// @Failure      500		{object}	responses.InternalServerError
// @Router       /contacts/{contactID} [put]
func (h *ContactHandler) Update(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	contactID := c.Params("contactID")
	if errors := h.validator.ValidateUUID(contactID, "contactID"); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while updating contact [%s]", spew.Sdump(errors), contactID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while updating contact")
	}

	var request requests.ContactUpdateRequest
	if err := c.Bind().Body(&request); err != nil {
		ctxLogger.Warn(stacktrace.Propagatef(err, "cannot marshall body into %T", request))
		return h.responseBadRequest(c, err)
	}

	sanitized := request.Sanitize()
	if errors := h.validator.ValidateUpdate(ctx, sanitized); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while updating contact [%s]", spew.Sdump(errors), contactID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while updating contact")
	}

	userID := h.userIDFomContext(c)
	contact, err := h.service.Get(ctx, userID, uuid.MustParse(contactID))
	if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return h.responseNotFound(c, fmt.Sprintf("cannot find contact with ID [%s]", contactID))
	}
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot load contact [%s] for user [%s]", contactID, userID))
		return h.responseInternalServerError(c)
	}

	previousPhoneNumbers := append([]string{}, contact.PhoneNumbers...)
	sanitized.ApplyTo(contact)
	if err = h.service.Update(ctx, contact, previousPhoneNumbers); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot update contact [%s] for user [%s]", contactID, userID))
		return h.responseInternalServerError(c)
	}

	return h.responseOK(c, "contact updated successfully", contact)
}

// Delete removes a single contact.
// @Summary      Delete a contact
// @Description  Deletes a single contact from the database.
// @Security	 ApiKeyAuth
// @Tags         Contacts
// @Accept       json
// @Produce      json
// @Param 		 contactID	path		string 	true	"ID of the contact"
// @Success      204  	{object} 	responses.NoContent
// @Failure      400  	{object}  	responses.BadRequest
// @Failure 	 401    {object}	responses.Unauthorized
// @Failure 	 404	{object}	responses.NotFound
// @Failure      422  	{object} 	responses.UnprocessableEntity
// @Failure      500  	{object}  	responses.InternalServerError
// @Router       /contacts/{contactID} [delete]
func (h *ContactHandler) Delete(c fiber.Ctx) error {
	ctx, span, ctxLogger := h.tracer.StartFromFiberCtxWithLogger(c, h.logger)
	defer span.End()

	contactID := c.Params("contactID")
	if errors := h.validator.ValidateUUID(contactID, "contactID"); len(errors) != 0 {
		ctxLogger.Warn(stacktrace.NewErrorf("validation errors [%s], while deleting contact [%s]", spew.Sdump(errors), contactID))
		return h.responseUnprocessableEntity(c, errors, "validation errors while deleting contact")
	}

	userID := h.userIDFomContext(c)

	// Load first so a missing contact for the authenticated user returns 404
	// instead of silently succeeding via a 0-row DELETE. This also prevents
	// leaking whether another user's contact exists.
	if _, err := h.service.Get(ctx, userID, uuid.MustParse(contactID)); err != nil {
		if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
			return h.responseNotFound(c, fmt.Sprintf("cannot find contact with ID [%s]", contactID))
		}
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot load contact [%s] for user [%s]", contactID, userID))
		return h.responseInternalServerError(c)
	}

	if err := h.service.Delete(ctx, userID, uuid.MustParse(contactID)); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot delete contact [%s] for user [%s]", contactID, userID))
		return h.responseInternalServerError(c)
	}

	return h.responseNoContent(c, "contact deleted successfully")
}

func (h *ContactHandler) checkCreateEntitlement(
	ctx context.Context,
	userID entities.UserID,
	additionalCount int,
) (*services.EntitlementCheckResult, error) {
	return h.entitlementService.CheckAdditional(ctx, userID, entities.EntityNameContact, additionalCount, func() (int, error) {
		count, err := h.service.Count(ctx, userID, repositories.IndexParams{})
		return int(count), err
	})
}
