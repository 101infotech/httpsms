package listeners

import (
	"context"
	"fmt"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/events"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	cloudevents "github.com/cloudevents/sdk-go/v2"
)

// OptOutService opts out the contacts of a number that replied with a stop keyword.
type OptOutService interface {
	OptOutByReply(ctx context.Context, userID entities.UserID, phoneNumber string, reply string) (int, error)
}

// OptOutListener turns replies such as STOP, बन्द or nagarne into SMS opt-outs.
type OptOutListener struct {
	logger  telemetry.Logger
	tracer  telemetry.Tracer
	service OptOutService
}

// NewOptOutListener creates a new OptOutListener.
func NewOptOutListener(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	service OptOutService,
) (l *OptOutListener, routes map[string]events.EventListener) {
	l = &OptOutListener{
		logger:  logger.WithService(fmt.Sprintf("%T", l)),
		tracer:  tracer,
		service: service,
	}

	return l, map[string]events.EventListener{
		events.EventTypeMessagePhoneReceived: l.OnMessagePhoneReceived,
	}
}

// OnMessagePhoneReceived opts the sender out when the whole message is a stop keyword.
func (listener *OptOutListener) OnMessagePhoneReceived(ctx context.Context, event cloudevents.Event) error {
	ctx, span, ctxLogger := listener.tracer.StartWithLogger(ctx, listener.logger)
	defer span.End()

	var payload events.MessagePhoneReceivedPayload
	if err := event.DataAs(&payload); err != nil {
		return listener.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot decode [%s] into [%T]", event.Data(), payload))
	}

	if payload.Encrypted || !entities.IsOptOutReply(payload.Content) {
		return nil
	}

	changed, err := listener.service.OptOutByReply(ctx, payload.UserID, payload.Contact, payload.Content)
	if err != nil {
		return listener.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot opt out [%s] for user [%s] on event [%s]", payload.Contact, payload.UserID, event.ID()))
	}
	ctxLogger.Info(fmt.Sprintf("opted out [%d] contacts of a number that replied with a stop keyword for user [%s]", changed, payload.UserID))
	return nil
}
