package listeners

import (
	"context"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/events"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type optOutServiceStub struct {
	numbers []string
}

func (service *optOutServiceStub) OptOutByReply(_ context.Context, _ entities.UserID, phoneNumber string, _ string) (int, error) {
	service.numbers = append(service.numbers, phoneNumber)
	return 1, nil
}

func TestOptOutListenerOptsOutOnStopReplies(t *testing.T) {
	service := &optOutServiceStub{}
	logger := &noopListenerLogger{}
	_, routes := NewOptOutListener(logger, telemetry.NewOtelLogger("test", logger), service)
	handler := routes[events.EventTypeMessagePhoneReceived]
	require.NotNil(t, handler)

	for _, item := range []struct {
		content   string
		encrypted bool
		contact   string
	}{
		{"STOP", false, "+9779841000001"},
		{"बन्द।", false, "+9779841000002"},
		{"stop by the site tomorrow", false, "+9779841000003"},
		{"STOP", true, "+9779841000004"},
	} {
		event := cloudevents.NewEvent()
		event.SetID(uuid.NewString())
		event.SetSource("test")
		event.SetType(events.EventTypeMessagePhoneReceived)
		require.NoError(t, event.SetData(cloudevents.ApplicationJSON, events.MessagePhoneReceivedPayload{
			MessageID: uuid.New(), UserID: "u1", Contact: item.contact, Content: item.content, Encrypted: item.encrypted,
		}))
		require.NoError(t, handler(context.Background(), event))
	}

	assert.Equal(t, []string{"+9779841000001", "+9779841000002"}, service.numbers)
}
