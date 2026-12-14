package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/events"
	cloudevents "github.com/cloudevents/sdk-go/v2"

	"github.com/google/uuid"
	"github.com/nyaruka/phonenumbers"

	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/stacktrace"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
)

// ErrPhoneNumberAlreadyExists is returned when a user already has another phone with the requested number.
var ErrPhoneNumberAlreadyExists = errors.New("phone number already exists")

// PhoneService is handles phone requests
type PhoneService struct {
	service
	logger                     telemetry.Logger
	tracer                     telemetry.Tracer
	repository                 repositories.PhoneRepository
	heartbeatRepository        repositories.HeartbeatRepository
	heartbeatMonitorRepository repositories.HeartbeatMonitorRepository
	dispatcher                 *EventDispatcher
}

// NewPhoneService creates a new PhoneService
func NewPhoneService(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	repository repositories.PhoneRepository,
	heartbeatRepository repositories.HeartbeatRepository,
	heartbeatMonitorRepository repositories.HeartbeatMonitorRepository,
	dispatcher *EventDispatcher,
) (s *PhoneService) {
	return &PhoneService{
		logger:                     logger.WithService(fmt.Sprintf("%T", s)),
		tracer:                     tracer,
		dispatcher:                 dispatcher,
		repository:                 repository,
		heartbeatRepository:        heartbeatRepository,
		heartbeatMonitorRepository: heartbeatMonitorRepository,
	}
}

// DeleteAllForUser deletes all entities.Phone for an entities.UserID.
func (service *PhoneService) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	if err := service.repository.DeleteAllForUser(ctx, userID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "could not delete all [entities.Phone] for user with ID [%s]", userID))
	}

	ctxLogger.Info(fmt.Sprintf("deleted all [entities.Phone] for user with ID [%s]", userID))
	return nil
}

// NullifyScheduleID sets MessageSendScheduleID to NULL for all phones referencing the given schedule.
func (service *PhoneService) NullifyScheduleID(ctx context.Context, userID entities.UserID, scheduleID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if err := service.repository.NullifyScheduleID(ctx, userID, scheduleID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot nullify schedule ID [%s] for user [%s]", scheduleID, userID))
	}

	service.tracer.CtxLogger(service.logger, span).Info(fmt.Sprintf("nullified schedule ID [%s] on phones for user [%s]", scheduleID, userID))
	return nil
}

// Index fetches the heartbeats for a phone number
func (service *PhoneService) Index(ctx context.Context, authUser entities.AuthContext, params repositories.IndexParams) (*[]entities.Phone, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	ctxLogger := service.tracer.CtxLogger(service.logger, span)

	phones, err := service.repository.Index(ctx, authUser.ID, params)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "could not fetch phones with parms [%+#v]", params))
	}

	ctxLogger.Info(fmt.Sprintf("fetched [%d] phones with prams [%+#v]", len(*phones), params))
	return phones, nil
}

// IndexByPhoneAPIKey fetches the phones linked to the phone API key in the auth context.
func (service *PhoneService) IndexByPhoneAPIKey(ctx context.Context, authUser entities.AuthContext) (*[]entities.Phone, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if authUser.PhoneAPIKeyID == nil || len(authUser.PhoneIDs) == 0 {
		phones := make([]entities.Phone, 0)
		return &phones, nil
	}

	phones, err := service.repository.LoadByIDs(ctx, authUser.ID, authUser.PhoneIDs)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "could not fetch phones for phone API key [%s]", authUser.PhoneAPIKeyID))
	}

	service.tracer.CtxLogger(service.logger, span).Info(fmt.Sprintf("fetched [%d] phones for phone API key [%s]", len(*phones), authUser.PhoneAPIKeyID))
	return phones, nil
}

// Load a phone by userID and owner
func (service *PhoneService) Load(ctx context.Context, userID entities.UserID, owner string) (*entities.Phone, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	return service.repository.Load(ctx, userID, owner)
}

// PhoneUpsertParams are parameters for creating a new entities.Phone
type PhoneUpsertParams struct {
	PhoneNumber                      *phonenumbers.PhoneNumber
	Name                             *string
	FcmToken                         *string
	MessagesPerMinute                *uint
	MaxSendAttempts                  *uint
	WebhookURL                       *string
	MessageExpirationDuration        *time.Duration
	MissedCallAutoReply              *string
	UnarchiveThread                  *bool
	ArchiveNewOutgoingMessageThreads *bool
	SIM                              entities.SIM
	MessageSendScheduleID            *uuid.UUID
	Source                           string
	UserID                           entities.UserID
}

// Upsert a new entities.Phone
func (service *PhoneService) Upsert(ctx context.Context, params *PhoneUpsertParams) (*entities.Phone, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	ctxLogger := service.tracer.CtxLogger(service.logger, span)

	phone, err := service.repository.Load(ctx, params.UserID, phonenumbers.Format(params.PhoneNumber, phonenumbers.E164))
	if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return service.createPhone(ctx, &PhoneFCMTokenParams{
			Source:                params.Source,
			PhoneNumber:           params.PhoneNumber,
			PhoneAPIKeyID:         nil,
			UserID:                params.UserID,
			FcmToken:              params.FcmToken,
			SIM:                   params.SIM,
			MessageSendScheduleID: params.MessageSendScheduleID,
		}, params.ArchiveNewOutgoingMessageThreads != nil && *params.ArchiveNewOutgoingMessageThreads)
	}

	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot upsert phone with id [%s] and number [%s]", phone.ID, phone.PhoneNumber))
	}

	if err = service.repository.Save(ctx, service.update(phone, params)); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update phone with id [%s] and number [%s]", phone.ID, phone.PhoneNumber))
	}

	ctxLogger.Info(fmt.Sprintf("phone updated with id [%s] in the phone repository for user [%s]", phone.ID, phone.UserID))
	return phone, service.dispatchPhoneUpdatedEvent(ctx, phone, &PhoneFCMTokenParams{
		Source:                params.Source,
		PhoneNumber:           params.PhoneNumber,
		PhoneAPIKeyID:         nil,
		UserID:                params.UserID,
		FcmToken:              params.FcmToken,
		SIM:                   params.SIM,
		MessageSendScheduleID: params.MessageSendScheduleID,
	})
}

// PhoneNumberUpdateParams are the parameters for renaming a phone number.
type PhoneNumberUpdateParams struct {
	Source      string
	UserID      entities.UserID
	PhoneID     uuid.UUID
	PhoneNumber *phonenumbers.PhoneNumber
}

// UpdatePhoneNumber updates the phone number and all data that references the old number.
func (service *PhoneService) UpdatePhoneNumber(ctx context.Context, params *PhoneNumberUpdateParams) (*entities.Phone, error) {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	phone, err := service.repository.LoadByID(ctx, params.UserID, params.PhoneID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phone with ID [%s] for user [%s]", params.PhoneID, params.UserID))
	}

	newNumber := phonenumbers.Format(params.PhoneNumber, phonenumbers.E164)
	oldNumber := phone.PhoneNumber
	if newNumber == oldNumber {
		return phone, nil
	}

	existing, err := service.repository.Load(ctx, params.UserID, newNumber)
	if err == nil && existing.ID != params.PhoneID {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(ErrPhoneNumberAlreadyExists, "phone number [%s] already exists for user [%s]", newNumber, params.UserID))
	}
	if err != nil && stacktrace.GetCode(err) != repositories.ErrCodeNotFound {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot check if phone number [%s] exists for user [%s]", newNumber, params.UserID))
	}

	if err = service.repository.Rename(ctx, params.UserID, params.PhoneID, oldNumber, newNumber); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot rename phone with ID [%s] from [%s] to [%s] for user [%s]", params.PhoneID, oldNumber, newNumber, params.UserID))
	}

	// Heartbeats live in a dedicated database, so they can only be updated after
	// the main transaction commits. A failure here must not fail the rename.
	if err = service.heartbeatRepository.UpdateOwner(ctx, params.UserID, oldNumber, newNumber); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot rename heartbeats from [%s] to [%s] for user [%s]", oldNumber, newNumber, params.UserID))
	}

	if err = service.heartbeatMonitorRepository.UpdateOwner(ctx, params.UserID, oldNumber, newNumber); err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot rename heartbeat monitors from [%s] to [%s] for user [%s]", oldNumber, newNumber, params.UserID))
	}

	phone.PhoneNumber = newNumber
	phone.PreviousPhoneNumber = &oldNumber
	phone.UpdatedAt = time.Now().UTC()
	ctxLogger.Info(fmt.Sprintf("renamed phone with ID [%s] from [%s] to [%s] for user [%s]", params.PhoneID, oldNumber, newNumber, params.UserID))

	return phone, service.dispatchPhoneUpdatedEvent(ctx, phone, &PhoneFCMTokenParams{
		Source:   params.Source,
		UserID:   params.UserID,
		SIM:      phone.SIM,
		FcmToken: phone.FcmToken,
	})
}

func (service *PhoneService) dispatchPhoneUpdatedEvent(ctx context.Context, phone *entities.Phone, input *PhoneFCMTokenParams) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	event, err := service.createPhoneUpdatedEvent(input.Source, events.PhoneUpdatedPayload{
		PhoneID:       phone.ID,
		UserID:        phone.UserID,
		Timestamp:     phone.UpdatedAt,
		PhoneAPIKeyID: input.PhoneAPIKeyID,
		Owner:         phone.PhoneNumber,
		SIM:           phone.SIM,
	})
	if err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot create event when phone [%s] is updated for user [%s]", phone.ID, phone.UserID))
	}

	if err = service.dispatcher.Dispatch(ctx, event); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot dispatch event [%s] for phone with id [%s]", event.Type(), phone.ID))
	}
	return nil
}

// Delete an entities.Phone
func (service *PhoneService) Delete(ctx context.Context, source string, userID entities.UserID, phoneID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	ctxLogger := service.tracer.CtxLogger(service.logger, span)

	phone, err := service.repository.LoadByID(ctx, userID, phoneID)
	if err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phone with userID [%s] and phoneID [%s]", userID, phoneID))
	}

	if err = service.repository.Delete(ctx, userID, phoneID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete phone with id [%s] and user id [%s]", phoneID, userID))
	}

	ctxLogger.Info(fmt.Sprintf("deleted phone with id [%s] and user id [%s]", phoneID, userID))

	event, err := service.createPhoneDeletedEvent(source, events.PhoneDeletedPayload{
		PhoneID:   phone.ID,
		UserID:    phone.UserID,
		Timestamp: phone.UpdatedAt,
		Owner:     phone.PhoneNumber,
		SIM:       phone.SIM,
	})
	if err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot create event when phone is deleted"))
	}

	if err = service.dispatcher.Dispatch(ctx, event); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot dispatch event [%s] for phone with id [%s]", event.Type(), phone.ID))
	}

	return nil
}

// PhoneFCMTokenParams are parameters for upserting an entities.Phone
type PhoneFCMTokenParams struct {
	Source                string
	PhoneNumber           *phonenumbers.PhoneNumber
	PhoneAPIKeyID         *uuid.UUID
	UserID                entities.UserID
	FcmToken              *string
	SIM                   entities.SIM
	MessageSendScheduleID *uuid.UUID
}

// UpsertFCMToken the FCM token for an entities.Phone
func (service *PhoneService) UpsertFCMToken(ctx context.Context, params *PhoneFCMTokenParams) (*entities.Phone, error) {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	phone, err := service.repository.Load(ctx, params.UserID, phonenumbers.Format(params.PhoneNumber, phonenumbers.E164))
	if stacktrace.GetCode(err) == repositories.ErrCodeNotFound {
		return service.createPhone(ctx, params, false)
	}

	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot upsert FCM token for user with id [%s] and number [%s]", params.UserID, params.PhoneNumber))
	}

	phone.FcmToken = params.FcmToken
	phone.SIM = params.SIM

	if err = service.repository.Save(ctx, phone); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update phone with id [%s] and number [%s]", phone.ID, phone.PhoneNumber))
	}

	ctxLogger.Info(fmt.Sprintf("phone updated with id [%s] in the phone repository for user [%s]", phone.ID, phone.UserID))
	return phone, service.dispatchPhoneUpdatedEvent(ctx, phone, params)
}

func (service *PhoneService) createPhone(ctx context.Context, params *PhoneFCMTokenParams, archiveNewOutgoingMessageThreads bool) (*entities.Phone, error) {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	phone := &entities.Phone{
		ID:       uuid.New(),
		UserID:   params.UserID,
		FcmToken: params.FcmToken,
		// Android has a limit of 30 SMS messages per minute per app across both SIMs, so use the safe per-SIM default
		// https://android.googlesource.com/platform/frameworks/opt/telephony/+/master/src/java/com/android/internal/telephony/SmsUsageMonitor.java#80
		MessagesPerMinute:                entities.DefaultMessagesPerMinute,
		MessageExpirationSeconds:         10 * 60, // 10 minutes
		MaxSendAttempts:                  2,
		SIM:                              params.SIM,
		MissedCallAutoReply:              nil,
		MessageSendScheduleID:            params.MessageSendScheduleID,
		ArchiveNewOutgoingMessageThreads: archiveNewOutgoingMessageThreads,
		PhoneNumber:                      phonenumbers.Format(params.PhoneNumber, phonenumbers.E164),
		CreatedAt:                        time.Now().UTC(),
		UpdatedAt:                        time.Now().UTC(),
	}

	if err := service.repository.Save(ctx, phone); err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot create phone with id [%s] and number [%s]", phone.ID, phone.PhoneNumber))
	}

	ctxLogger.Info(fmt.Sprintf("phone updated with id [%s] in the phone repository for user [%s]", phone.ID, phone.UserID))
	return phone, service.dispatchPhoneUpdatedEvent(ctx, phone, params)
}

func (service *PhoneService) createPhoneUpdatedEvent(source string, payload events.PhoneUpdatedPayload) (cloudevents.Event, error) {
	return service.createEvent(events.EventTypePhoneUpdated, source, payload)
}

func (service *PhoneService) createPhoneDeletedEvent(source string, payload events.PhoneDeletedPayload) (cloudevents.Event, error) {
	return service.createEvent(events.EventTypePhoneDeleted, source, payload)
}

func (service *PhoneService) update(phone *entities.Phone, params *PhoneUpsertParams) *entities.Phone {
	// Only replace the push token when the request sent one; omitting it must
	// not wipe the token, or the server can no longer wake the phone.
	if params.FcmToken != nil {
		phone.FcmToken = params.FcmToken
	}
	if params.MessagesPerMinute != nil && *params.MessagesPerMinute > 0 {
		phone.MessagesPerMinute = *params.MessagesPerMinute
	}

	if params.MaxSendAttempts != nil && *params.MaxSendAttempts > 0 {
		phone.MaxSendAttempts = *params.MaxSendAttempts
	}

	if params.MessageExpirationDuration != nil {
		phone.MessageExpirationSeconds = uint(params.MessageExpirationDuration.Seconds())
	}

	if params.MissedCallAutoReply != nil {
		phone.MissedCallAutoReply = params.MissedCallAutoReply
	}

	if params.Name != nil {
		if strings.TrimSpace(*params.Name) == "" {
			phone.Name = nil
		} else {
			phone.Name = params.Name
		}
	}

	if params.UnarchiveThread != nil {
		phone.UnarchiveThread = *params.UnarchiveThread
	}

	if params.ArchiveNewOutgoingMessageThreads != nil {
		phone.ArchiveNewOutgoingMessageThreads = *params.ArchiveNewOutgoingMessageThreads
	}

	phone.SIM = params.SIM
	phone.MessageSendScheduleID = params.MessageSendScheduleID

	return phone
}
