package services

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/events"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

type notificationMessageRepository struct {
	repositories.MessageRepository
	stored entities.Message
}

func (repository *notificationMessageRepository) Load(context.Context, entities.UserID, uuid.UUID) (*entities.Message, error) {
	stale := repository.stored
	stale.Status = entities.MessageStatusPending
	return &stale, nil
}

func (repository *notificationMessageRepository) Update(_ context.Context, message *entities.Message) error {
	repository.stored = *message
	return nil
}

func (repository *notificationMessageRepository) IncreaseSendAttemptCount(context.Context, entities.UserID, uuid.UUID) error {
	repository.stored.SendAttemptCount++
	return nil
}

func TestNotificationSentDoesNotRestoreStalePendingStatus(t *testing.T) {
	repository := &notificationMessageRepository{stored: entities.Message{
		ID:     uuid.New(),
		UserID: entities.UserID("user-id"),
		Status: entities.MessageStatusScheduled,
	}}
	logger := &noopLogger{}
	service := &MessageService{
		logger:     logger,
		tracer:     telemetry.NewOtelLogger("test", logger),
		repository: repository,
	}

	err := service.HandleMessageNotificationSent(context.Background(), HandleMessageParams{
		ID:        repository.stored.ID,
		UserID:    repository.stored.UserID,
		Timestamp: time.Now().UTC(),
	})

	require.NoError(t, err)
	assert.Equal(t, entities.MessageStatus(entities.MessageStatusScheduled), repository.stored.Status)
	assert.EqualValues(t, 1, repository.stored.SendAttemptCount)
}

type failedMessageRepository struct {
	repositories.MessageRepository
	message *entities.Message
}

func (repository *failedMessageRepository) Load(context.Context, entities.UserID, uuid.UUID) (*entities.Message, error) {
	message := *repository.message
	return &message, nil
}

func (repository *failedMessageRepository) Update(_ context.Context, message *entities.Message) error {
	repository.message = message
	return nil
}

func TestShouldRetryFailedMessage(t *testing.T) {
	tests := []struct {
		name     string
		reason   string
		attempts uint
		max      uint
		expected bool
	}{
		{name: "modem error", reason: "MODEM_ERROR (111): the SIM modem rejected the SMS.", attempts: 0, max: 2, expected: true},
		{name: "legacy modem error", reason: "UNKNOWN:111", attempts: 0, max: 2, expected: true},
		{name: "legacy retry error", reason: "UNKNOWN:101", attempts: 0, max: 2, expected: true},
		{name: "network error with radio detail", reason: "NETWORK_ERROR (17): network unavailable [radio 111]", attempts: 1, max: 2, expected: true},
		{name: "non transient", reason: "NULL_PDU (3): the SMS PDU was empty.", attempts: 0, max: 2, expected: false},
		{name: "attempt limit reached", reason: "MODEM_ERROR (111): the SIM modem rejected the SMS.", attempts: 2, max: 2, expected: false},
		{name: "no attempts allowed", reason: "MODEM_ERROR (111): the SIM modem rejected the SMS.", attempts: 0, max: 0, expected: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			message := &entities.Message{SendAttemptCount: test.attempts, MaxSendAttempts: test.max}
			assert.Equal(t, test.expected, shouldRetryFailedMessage(message, test.reason))
		})
	}
}

func TestFailedMessageRetryDelay(t *testing.T) {
	assert.Equal(t, 30*time.Second, failedMessageRetryDelay(0))
	assert.Equal(t, 60*time.Second, failedMessageRetryDelay(1))
	assert.Equal(t, 240*time.Second, failedMessageRetryDelay(3))
	assert.Equal(t, 10*time.Minute, failedMessageRetryDelay(5))
	assert.Equal(t, 10*time.Minute, failedMessageRetryDelay(20))
}

func TestHandleMessageFailedRetriesTransientFailure(t *testing.T) {
	message := &entities.Message{
		ID:               uuid.New(),
		UserID:           entities.UserID("user-id"),
		Owner:            "+18005550199",
		Contact:          "+18005550100",
		Content:          "hello",
		Status:           entities.MessageStatusSending,
		SendAttemptCount: 1,
		MaxSendAttempts:  2,
	}
	repository := &failedMessageRepository{message: message}
	logger := &phoneNotificationLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	queue := &phoneNotificationEventQueue{}
	service := &MessageService{
		logger:          logger,
		tracer:          tracer,
		repository:      repository,
		eventDispatcher: NewEventDispatcher(logger, tracer, nil, queue, PushQueueConfig{}),
	}

	err := service.HandleMessageFailed(context.Background(), HandleMessageFailedParams{
		ID:           message.ID,
		UserID:       message.UserID,
		ErrorMessage: "MODEM_ERROR (111): the SIM modem rejected the SMS.",
		Timestamp:    time.Now().UTC(),
		Source:       "https://example.com/v1/messages/events",
	})

	require.NoError(t, err)
	assert.Equal(t, entities.MessageStatus(entities.MessageStatusPending), repository.message.Status)
	assert.Nil(t, repository.message.FailureReason)
	require.Len(t, queue.events, 1)
	assert.Equal(t, events.EventTypeMessageSendRetry, queue.events[0].Type())
}

func TestHandleMessageFailedFinalizesNonTransientFailure(t *testing.T) {
	message := &entities.Message{
		ID:               uuid.New(),
		UserID:           entities.UserID("user-id"),
		Owner:            "+18005550199",
		Contact:          "+18005550100",
		Content:          "hello",
		Status:           entities.MessageStatusSending,
		SendAttemptCount: 0,
		MaxSendAttempts:  2,
	}
	repository := &failedMessageRepository{message: message}
	logger := &phoneNotificationLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	queue := &phoneNotificationEventQueue{}
	service := &MessageService{
		logger:          logger,
		tracer:          tracer,
		repository:      repository,
		eventDispatcher: NewEventDispatcher(logger, tracer, nil, queue, PushQueueConfig{}),
	}

	err := service.HandleMessageFailed(context.Background(), HandleMessageFailedParams{
		ID:           message.ID,
		UserID:       message.UserID,
		ErrorMessage: "NULL_PDU (3): the SMS PDU was empty.",
		Timestamp:    time.Now().UTC(),
		Source:       "https://example.com/v1/messages/events",
	})

	require.NoError(t, err)
	assert.Equal(t, entities.MessageStatus(entities.MessageStatusFailed), repository.message.Status)
	require.NotNil(t, repository.message.FailureReason)
	assert.Empty(t, queue.events)
}

func TestHandleMessageFailedFinalizesWhenAttemptLimitReached(t *testing.T) {
	message := &entities.Message{
		ID:               uuid.New(),
		UserID:           entities.UserID("user-id"),
		Owner:            "+18005550199",
		Contact:          "+18005550100",
		Content:          "hello",
		Status:           entities.MessageStatusSending,
		SendAttemptCount: 2,
		MaxSendAttempts:  2,
	}
	repository := &failedMessageRepository{message: message}
	logger := &phoneNotificationLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	queue := &phoneNotificationEventQueue{}
	service := &MessageService{
		logger:          logger,
		tracer:          tracer,
		repository:      repository,
		eventDispatcher: NewEventDispatcher(logger, tracer, nil, queue, PushQueueConfig{}),
	}

	err := service.HandleMessageFailed(context.Background(), HandleMessageFailedParams{
		ID:           message.ID,
		UserID:       message.UserID,
		ErrorMessage: "MODEM_ERROR (111): the SIM modem rejected the SMS.",
		Timestamp:    time.Now().UTC(),
		Source:       "https://example.com/v1/messages/events",
	})

	require.NoError(t, err)
	assert.Equal(t, entities.MessageStatus(entities.MessageStatusFailed), repository.message.Status)
	assert.Empty(t, queue.events)
}

type bulkMessageServiceRepository struct {
	repositories.MessageRepository
	skip           int
	limit          int
	requestID      string
	statuses       []entities.MessageStatus
	resendMessages []*entities.Message
	resendCalls    int
}

func (repository *bulkMessageServiceRepository) GetBulkMessages(_ context.Context, _ entities.UserID, skip int, limit int) ([]*entities.BulkMessage, error) {
	repository.skip = skip
	repository.limit = limit
	return []*entities.BulkMessage{}, nil
}

func (repository *bulkMessageServiceRepository) ResendBulkMessages(_ context.Context, _ entities.UserID, requestID string, statuses []entities.MessageStatus, _ int) ([]*entities.Message, error) {
	repository.requestID = requestID
	repository.statuses = statuses
	repository.resendCalls++
	if repository.resendCalls == 1 {
		return repository.resendMessages, nil
	}
	return nil, nil
}

func TestGetBulkMessagesUsesPagination(t *testing.T) {
	repository := &bulkMessageServiceRepository{}
	logger := &phoneNotificationLogger{}
	service := &MessageService{
		logger:     logger,
		tracer:     telemetry.NewOtelLogger("test", logger),
		repository: repository,
	}

	_, err := service.GetBulkMessages(context.Background(), entities.UserID("user-id"), 40, 20)

	require.NoError(t, err)
	assert.Equal(t, 40, repository.skip)
	assert.Equal(t, 20, repository.limit)
}

func TestResendBulkMessagesDispatchesRetryEvents(t *testing.T) {
	messages := []*entities.Message{
		{
			ID:        uuid.New(),
			UserID:    entities.UserID("user-id"),
			Owner:     "+18005550199",
			Contact:   "+18005550100",
			Content:   "hello",
			Status:    entities.MessageStatusFailed,
			RequestID: stringPointer("bulk-compose-1"),
		},
		{
			ID:        uuid.New(),
			UserID:    entities.UserID("user-id"),
			Owner:     "+18005550199",
			Contact:   "+18005550101",
			Content:   "hello",
			Status:    entities.MessageStatusExpired,
			RequestID: stringPointer("bulk-compose-1"),
		},
	}
	repository := &bulkMessageServiceRepository{resendMessages: messages}
	logger := &phoneNotificationLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	queue := &phoneNotificationEventQueue{}
	service := &MessageService{
		logger:          logger,
		tracer:          tracer,
		repository:      repository,
		eventDispatcher: NewEventDispatcher(logger, tracer, nil, queue, PushQueueConfig{}),
	}

	requeued, err := service.ResendBulkMessages(
		context.Background(),
		"https://example.com/v1/bulk-messages/bulk-compose-1/resend",
		entities.UserID("user-id"),
		"bulk-compose-1",
		[]entities.MessageStatus{entities.MessageStatusFailed, entities.MessageStatusExpired},
	)

	require.NoError(t, err)
	assert.Equal(t, 2, requeued)
	assert.Equal(t, "bulk-compose-1", repository.requestID)
	assert.Equal(t, []entities.MessageStatus{entities.MessageStatusFailed, entities.MessageStatusExpired}, repository.statuses)
	require.Len(t, queue.events, 2)
	assert.Equal(t, events.EventTypeMessageSendRetry, queue.events[0].Type())
	assert.Equal(t, events.EventTypeMessageSendRetry, queue.events[1].Type())
}

func stringPointer(value string) *string {
	return &value
}

func TestGetSendDelay_WithSendAt_ReturnsTimeUntil(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	sendAt := time.Now().UTC().Add(5 * time.Minute)
	params := MessageSendParams{SendAt: &sendAt}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	delay := service.getSendDelay(logger, payload, params, 10)

	// Should be approximately 5 minutes (within 2 seconds tolerance)
	assert.InDelta(t, float64(5*time.Minute), float64(delay), float64(2*time.Second))
}

func TestGetSendDelay_WithSendAtInPast_ReturnsZero(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	sendAt := time.Now().UTC().Add(-5 * time.Minute)
	params := MessageSendParams{SendAt: &sendAt}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	delay := service.getSendDelay(logger, payload, params, 10)

	assert.Equal(t, time.Duration(0), delay)
}

func TestGetSendDelay_BulkIndex_RateBasedDelay(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	params := MessageSendParams{Index: 3}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	// 10 messages per minute = 6 seconds interval
	delay := service.getSendDelay(logger, payload, params, 10)

	expected := time.Duration(3) * (time.Minute / time.Duration(10))
	assert.Equal(t, expected, delay)
}

func TestGetSendDelay_BulkIndex_ZeroRate_ReturnsZero(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	params := MessageSendParams{Index: 5}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	delay := service.getSendDelay(logger, payload, params, 0)

	assert.Equal(t, time.Duration(0), delay)
}

func TestGetSendDelay_IndexZero_ReturnsZero(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	params := MessageSendParams{Index: 0}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	delay := service.getSendDelay(logger, payload, params, 10)

	assert.Equal(t, time.Duration(0), delay)
}

func TestGetSendDelay_NoSendAtNoIndex_ReturnsZero(t *testing.T) {
	service := &MessageService{}
	logger := &noopLogger{}

	params := MessageSendParams{}
	payload := events.MessageAPISentPayload{MessageID: uuid.New()}

	delay := service.getSendDelay(logger, payload, params, 10)

	assert.Equal(t, time.Duration(0), delay)
}

// noopLogger implements telemetry.Logger for testing
type noopLogger struct{}

var _ telemetry.Logger = (*noopLogger)(nil)

func (l *noopLogger) Error(_ error)                           {}
func (l *noopLogger) WithService(_ string) telemetry.Logger   { return l }
func (l *noopLogger) WithString(_, _ string) telemetry.Logger { return l }
func (l *noopLogger) WithSpan(_ trace.Span) telemetry.Logger  { return l }
func (l *noopLogger) Trace(_ string)                          {}
func (l *noopLogger) Info(_ string)                           {}
func (l *noopLogger) Warn(_ error)                            {}
func (l *noopLogger) Debug(_ string)                          {}
func (l *noopLogger) Fatal(_ error)                           {}
func (l *noopLogger) Printf(_ string, _ ...interface{})       {}

func TestLockBulkOwnersSerialisesSamePhone(t *testing.T) {
	var inside, maxInside int32
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := LockBulkOwners("user", []string{"+15550001"})
			mu.Lock()
			inside++
			if inside > maxInside {
				maxInside = inside
			}
			mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			mu.Lock()
			inside--
			mu.Unlock()
			unlock()
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), maxInside)
}

func TestLockBulkOwnersDoesNotDeadlockAcrossOrders(t *testing.T) {
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := 0; i < 200; i++ {
			wg.Add(2)
			go func() {
				defer wg.Done()
				LockBulkOwners("user", []string{"+1A", "+1B", "+1A"})()
			}()
			go func() {
				defer wg.Done()
				LockBulkOwners("user", []string{"+1B", "+1A"})()
			}()
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("deadlock locking several phones in different orders")
	}
}

func planCounts(times []time.Time, base time.Time) map[int]int {
	counts := map[int]int{}
	for _, at := range times {
		counts[int(at.Sub(base).Seconds())]++
	}
	return counts
}

func TestPlanBulkBatchesFreshPhone(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	times := planBulkBatches(now, time.Minute, 31, nil, now)

	require.Len(t, times, 31)
	assert.Equal(t, map[int]int{0: 15, 60: 15, 120: 1}, planCounts(times, now))
}

func TestPlanBulkBatchesEmpty(t *testing.T) {
	now := time.Now()
	assert.Empty(t, planBulkBatches(now, time.Minute, 0, nil, now))
}

func TestPlanBulkBatchesStartsAfterARecentlyReleasedBatch(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	existing := []repositories.BulkBatch{{DispatchAt: now.Add(-20 * time.Second), Size: 15, Released: true}}

	times := planBulkBatches(now, time.Minute, 20, existing, now)

	assert.Equal(t, map[int]int{40: 15, 100: 5}, planCounts(times, now))
}

func TestPlanBulkBatchesTopsUpAPartFilledFutureBatch(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	existing := []repositories.BulkBatch{
		{DispatchAt: now, Size: 15, Released: true},
		{DispatchAt: now.Add(time.Minute), Size: 10},
	}

	times := planBulkBatches(now, time.Minute, 12, existing, now)

	// 5 fill the part-filled batch, the rest start one interval after it.
	assert.Equal(t, map[int]int{60: 5, 120: 7}, planCounts(times, now))
}

func TestPlanBulkBatchesDoesNotTopUpABatchAboutToBeReleased(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	existing := []repositories.BulkBatch{{DispatchAt: now.Add(5 * time.Second), Size: 10}}

	times := planBulkBatches(now, time.Minute, 3, existing, now)

	assert.Equal(t, map[int]int{65: 3}, planCounts(times, now))
}

func TestPlanBulkBatchesScheduledStartIgnoresEarlierWork(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	start := now.Add(24 * time.Hour)
	existing := []repositories.BulkBatch{{DispatchAt: now, Size: 15}, {DispatchAt: now.Add(time.Minute), Size: 15}}

	times := planBulkBatches(start, time.Minute, 30, existing, now)

	assert.Equal(t, map[int]int{0: 15, 60: 15}, planCounts(times, start))
}

func TestPlanBulkBatchesSendNowIsNotBlockedByAScheduledCampaign(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tomorrow := now.Add(24 * time.Hour)
	existing := []repositories.BulkBatch{{DispatchAt: tomorrow, Size: 15}, {DispatchAt: tomorrow.Add(time.Minute), Size: 15}}

	times := planBulkBatches(now, time.Minute, 30, existing, now)

	assert.Equal(t, map[int]int{0: 15, 60: 15}, planCounts(times, now))
}

func TestPlanBulkBatchesWeavesAroundAnotherCampaignsSlots(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	start := now.Add(time.Hour)
	// Another campaign already holds start+90s and start+150s.
	existing := []repositories.BulkBatch{{DispatchAt: start.Add(90 * time.Second), Size: 15}, {DispatchAt: start.Add(150 * time.Second), Size: 15}}

	times := planBulkBatches(start, time.Minute, 45, existing, now)

	counts := planCounts(times, start)
	assert.Equal(t, map[int]int{0: 15, 210: 15, 270: 15}, counts)
	// No new slot is closer than one interval to an existing one.
	for offset := range counts {
		for _, batch := range existing {
			gap := start.Add(time.Duration(offset) * time.Second).Sub(batch.DispatchAt)
			assert.False(t, gap > -time.Minute && gap < time.Minute, "slot %ds crowds an existing slot", offset)
		}
	}
}
