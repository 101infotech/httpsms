package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm/clause"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/cockroachdb/cockroach-go/v2/crdb/crdbgorm"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// gormMessageRepository is responsible for persisting entities.Message
type gormMessageRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	db     *gorm.DB
}

// NewGormMessageRepository creates the GORM version of the MessageRepository
func NewGormMessageRepository(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	db *gorm.DB,
) MessageRepository {
	return &gormMessageRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormMessageRepository{})),
		tracer: tracer,
		db:     db,
	}
}

// GetBulkMessages fetches a page of bulk message summaries for a user
func (repository *gormMessageRepository) GetBulkMessages(ctx context.Context, userID entities.UserID, skip int, limit int) ([]*entities.BulkMessage, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	orders := make([]*entities.BulkMessage, 0)
	err := repository.db.WithContext(ctx).Raw(`
		SELECT
			request_id,
			COUNT(*) as total,
			COUNT(*) FILTER (WHERE status = 'scheduled') as scheduled_count,
			COUNT(*) FILTER (WHERE status = 'pending') as pending_count,
			COUNT(*) FILTER (WHERE status = 'failed') as failed_count,
			COUNT(*) FILTER (WHERE status = 'expired') as expired_count,
			COUNT(*) FILTER (WHERE status = 'sent') as sent_count,
			COUNT(*) FILTER (WHERE status = 'delivered') as delivered_count,
			COUNT(*) FILTER (WHERE status = 'deleted') as cancelled_count,
			MIN(dispatch_at) FILTER (WHERE status = 'pending' AND batch_released_at IS NULL) as next_batch_at,
			MAX(dispatch_at) FILTER (WHERE status = 'pending' AND batch_released_at IS NULL) as last_batch_at,
			MIN(created_at) as created_at
		FROM messages
		WHERE user_id = ? AND request_id LIKE 'bulk-%'
		GROUP BY request_id
		ORDER BY MIN(created_at) DESC
		LIMIT ? OFFSET ?
	`, userID, limit, skip).Scan(&orders).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch bulk message orders for user [%s]", userID))
	}

	return orders, nil
}

// GetBulkMessage fetches a single bulk message summary for a user
func (repository *gormMessageRepository) GetBulkMessage(ctx context.Context, userID entities.UserID, requestID string) (*entities.BulkMessage, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	bulkMessage := new(entities.BulkMessage)
	result := repository.db.WithContext(ctx).Raw(`
		SELECT
			request_id,
			COUNT(*) as total,
			COUNT(*) FILTER (WHERE status = 'scheduled') as scheduled_count,
			COUNT(*) FILTER (WHERE status = 'pending') as pending_count,
			COUNT(*) FILTER (WHERE status = 'failed') as failed_count,
			COUNT(*) FILTER (WHERE status = 'expired') as expired_count,
			COUNT(*) FILTER (WHERE status = 'sent') as sent_count,
			COUNT(*) FILTER (WHERE status = 'delivered') as delivered_count,
			COUNT(*) FILTER (WHERE status = 'deleted') as cancelled_count,
			MIN(dispatch_at) FILTER (WHERE status = 'pending' AND batch_released_at IS NULL) as next_batch_at,
			MAX(dispatch_at) FILTER (WHERE status = 'pending' AND batch_released_at IS NULL) as last_batch_at,
			MIN(created_at) as created_at
		FROM messages
		WHERE user_id = ? AND request_id = ? AND request_id LIKE 'bulk-%'
		GROUP BY request_id
	`, userID, requestID).Scan(bulkMessage)
	if result.Error != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(result.Error, "cannot fetch bulk message order [%s] for user [%s]", requestID, userID))
	}

	if result.RowsAffected == 0 || bulkMessage.RequestID == "" {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.NewErrorWithCodef(ErrCodeNotFound, "bulk message order [%s] for user [%s] does not exist", requestID, userID))
	}

	return bulkMessage, nil
}

// GetBulkMessageMessages fetches the messages of a bulk message campaign for a user
func (repository *gormMessageRepository) GetBulkMessageMessages(ctx context.Context, userID entities.UserID, requestID string, statuses []entities.MessageStatus, skip int, limit int) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	query := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Where("request_id = ?", requestID).
		Where("request_id LIKE 'bulk-%'")

	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}

	messages := make([]*entities.Message, 0, limit)
	if err := query.Order("created_at DESC").Limit(limit).Offset(skip).Find(&messages).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch messages of bulk message order [%s] for user [%s]", requestID, userID))
	}

	return messages, nil
}

// ResendBulkMessages re-queues the failed or expired messages of a bulk message campaign for a user
func (repository *gormMessageRepository) ResendBulkMessages(ctx context.Context, userID entities.UserID, requestID string, statuses []entities.MessageStatus, limit int) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	statusValues := make([]string, len(statuses))
	for index, status := range statuses {
		statusValues[index] = string(status)
	}

	now := time.Now().UTC()
	messages := make([]*entities.Message, 0, limit)
	err := repository.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET send_attempt_count = 0,
			failure_reason = NULL,
			status = ?,
			updated_at = ?
		WHERE id IN (
			SELECT id FROM messages
			WHERE user_id = ? AND request_id = ? AND status = ANY(?)
			ORDER BY created_at ASC
			LIMIT ?
		)
		RETURNING *
	`, entities.MessageStatusPending, now, userID, requestID, pq.Array(statusValues), limit).Scan(&messages).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot requeue messages of bulk message order [%s] for user [%s]", requestID, userID))
	}

	return messages, nil
}

// BatchesFrom returns the bulk batch slots planned for a phone at or after from, oldest first
func (repository *gormMessageRepository) BatchesFrom(ctx context.Context, userID entities.UserID, owner string, from time.Time) ([]BulkBatch, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	rows, err := repository.db.WithContext(ctx).Raw(`
		SELECT dispatch_at, COUNT(*), BOOL_OR(batch_released_at IS NOT NULL)
		FROM messages
		WHERE user_id = ? AND owner = ? AND dispatch_at >= ?
			AND NOT (status = ? AND batch_released_at IS NULL)
		GROUP BY dispatch_at
		ORDER BY dispatch_at ASC
	`, userID, owner, from, entities.MessageStatusDeleted).Rows()
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load bulk batches for owner [%s] and user [%s]", owner, userID))
	}
	defer rows.Close()

	batches := make([]BulkBatch, 0)
	for rows.Next() {
		var batch BulkBatch
		if err = rows.Scan(&batch.DispatchAt, &batch.Size, &batch.Released); err != nil {
			return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot scan bulk batch for owner [%s]", owner))
		}
		batch.DispatchAt = batch.DispatchAt.UTC()
		batches = append(batches, batch)
	}
	if err = rows.Err(); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot read bulk batches for owner [%s]", owner))
	}

	return batches, nil
}

// CancelBulkMessages cancels the messages of a bulk campaign that have not been released to a phone yet
func (repository *gormMessageRepository) CancelBulkMessages(ctx context.Context, userID entities.UserID, requestID string) (int64, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	result := repository.db.WithContext(ctx).Exec(`
		UPDATE messages
		SET status = ?, failure_reason = ?, updated_at = ?
		WHERE user_id = ? AND request_id = ? AND status = ?
			AND dispatch_at IS NOT NULL AND batch_released_at IS NULL
	`, entities.MessageStatusDeleted, "CANCELLED: campaign cancelled before it was sent", time.Now().UTC(),
		userID, requestID, entities.MessageStatusPending)
	if result.Error != nil {
		return 0, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(result.Error, "cannot cancel bulk messages of [%s] for user [%s]", requestID, userID))
	}

	return result.RowsAffected, nil
}

// ClaimDueBatchMessages marks due, unreleased pending bulk messages as released and returns them
func (repository *gormMessageRepository) ClaimDueBatchMessages(ctx context.Context, now time.Time, limit int) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	messages := make([]*entities.Message, 0, limit)
	err := repository.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET batch_released_at = ?,
			updated_at = ?
		WHERE id IN (
			SELECT id FROM messages
			WHERE dispatch_at IS NOT NULL AND batch_released_at IS NULL AND dispatch_at <= ? AND status = ?
			ORDER BY dispatch_at ASC
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)
		RETURNING *
	`, now, now, now, entities.MessageStatusPending, limit).Scan(&messages).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot claim due batch messages"))
	}

	return messages, nil
}

// ReclaimStuckBatchMessages returns released bulk messages still pending after their release event was lost
func (repository *gormMessageRepository) ReclaimStuckBatchMessages(ctx context.Context, notBefore time.Time, releasedBefore time.Time, limit int) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	now := time.Now().UTC()
	messages := make([]*entities.Message, 0, limit)
	err := repository.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET batch_released_at = ?,
			updated_at = ?
		WHERE id IN (
			SELECT id FROM messages
			WHERE status = ? AND batch_released_at IS NOT NULL AND batch_released_at >= ? AND batch_released_at < ?
			ORDER BY batch_released_at ASC
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)
		RETURNING *
	`, now, now, entities.MessageStatusPending, notBefore, releasedBefore, limit).Scan(&messages).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot reclaim stuck batch messages"))
	}

	return messages, nil
}

// ClaimLostExpiryChecks returns messages stuck in scheduled or sending because their expiry check was lost
func (repository *gormMessageRepository) ClaimLostExpiryChecks(ctx context.Context, grace time.Duration, notBefore time.Time, limit int) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	now := time.Now().UTC()
	messages := make([]*entities.Message, 0, limit)
	// The expiry deadline is the phone's message expiration (default 1 hour) plus grace after the last sent push.
	err := repository.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET updated_at = ?
		WHERE id IN (
			SELECT m.id FROM messages m
			JOIN phones p ON p.user_id = m.user_id AND p.phone_number = m.owner
			WHERE m.status IN (?, ?)
				AND m.updated_at >= ?
				AND m.updated_at < CAST(? AS timestamptz) - (COALESCE(NULLIF(p.message_expiration_seconds, 0), 3600) * interval '1 second') - CAST(? AS double precision) * interval '1 second'
				AND NOT EXISTS (
					SELECT 1 FROM phone_notifications n
					WHERE n.message_id::text = m.id::text AND n.status = ?
				)
				AND EXISTS (
					SELECT 1 FROM phone_notifications n
					WHERE n.message_id::text = m.id::text AND n.status = ?
				)
				AND (
					SELECT MAX(n.scheduled_at) FROM phone_notifications n
					WHERE n.message_id::text = m.id::text AND n.status = ?
				) < CAST(? AS timestamptz) - (COALESCE(NULLIF(p.message_expiration_seconds, 0), 3600) * interval '1 second') - CAST(? AS double precision) * interval '1 second'
			LIMIT ?
			FOR UPDATE OF m SKIP LOCKED
		)
		RETURNING *
	`,
		now,
		entities.MessageStatusScheduled, entities.MessageStatusSending,
		notBefore,
		now, grace.Seconds(),
		entities.PhoneNotificationStatusPending,
		entities.PhoneNotificationStatusSent,
		entities.PhoneNotificationStatusSent,
		now, grace.Seconds(),
		limit,
	).Scan(&messages).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot claim messages with lost expiry checks"))
	}

	return messages, nil
}

func (repository *gormMessageRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&entities.Message{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all [%T] for user with ID [%s]", &entities.Message{}, userID))
	}

	return nil
}

// DeleteByOwnerAndContact deletes all the messages between and owner and a contact
func (repository *gormMessageRepository) DeleteByOwnerAndContact(ctx context.Context, userID entities.UserID, owner string, contact string) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Where("owner = ?", owner).
		Where("contact = ?", contact).
		Delete(&entities.Message{}).
		Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete messages between owner [%s] and contact [%s] for user with ID [%s]", owner, contact, userID))
	}

	return nil
}

// Delete a message by the ID
func (repository *gormMessageRepository) Delete(ctx context.Context, userID entities.UserID, messageID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", messageID).Delete(&entities.Message{}).Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete message with ID [%s] for user with ID [%s]", messageID, userID))
	}

	return nil
}

// Index entities.Message between 2 parties
func (repository *gormMessageRepository) Index(ctx context.Context, userID entities.UserID, owner string, contact string, params IndexParams) (*[]entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	query := repository.db.
		WithContext(ctx).
		Where("user_id = ?", userID).
		Where("owner = ?", owner).
		Where("contact =  ?", contact)
	if len(params.Query) > 0 {
		queryPattern := "%" + params.Query + "%"
		query.Where("content ILIKE ?", queryPattern)
	}

	messages := new([]entities.Message)
	if err := query.Order("order_timestamp DESC").Limit(params.Limit).Offset(params.Skip).Find(&messages).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch messges with owner [%s] and contact [%s] and params [%+#v]", owner, contact, params))
	}

	return messages, nil
}

func (repository *gormMessageRepository) LastMessage(ctx context.Context, userID entities.UserID, owner string, contact string) (*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	query := repository.db.
		WithContext(ctx).
		Where("user_id = ?", userID).
		Where("owner = ?", owner).
		Where("contact =  ?", contact)

	message := new(entities.Message)

	err := query.Order("order_timestamp DESC").First(&message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "cannot get last message for [%s] with owner [%s] and contact [%s]", userID, owner, contact))
	}

	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot get last message for [%s] with owner [%s] and contact [%s]", userID, owner, contact))
	}

	return message, nil
}

func (repository *gormMessageRepository) Search(ctx context.Context, userID entities.UserID, owners []string, types []entities.MessageType, statuses []entities.MessageStatus, params IndexParams) ([]*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	query := repository.db.
		WithContext(ctx).
		Where("user_id = ?", userID)

	if len(owners) > 0 {
		query = query.Where("owner IN ?", owners)
	}
	if len(types) > 0 {
		query = query.Where("type IN ?", types)
	}
	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}

	if len(params.Query) > 0 {
		queryPattern := "%" + params.Query + "%"
		subQuery := repository.db.Where("content ILIKE ?", queryPattern).
			Or("contact ILIKE ?", queryPattern).
			Or("failure_reason ILIKE ?", queryPattern).
			Or("request_id ILIKE ?", queryPattern)

		if _, err := uuid.Parse(params.Query); err == nil {
			subQuery = subQuery.Or("id = ?", params.Query)
		}

		query = query.Where(subQuery)
	}

	messages := make([]*entities.Message, 0, params.Limit)
	err := query.Order(repository.order(params, "created_at")).
		Limit(params.Limit).
		Offset(params.Skip).
		Find(&messages).
		Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot search messages with for user [%s] params [%+#v]", userID, params))
	}

	return messages, nil
}

// Store a new entities.Message
func (repository *gormMessageRepository) Store(ctx context.Context, message *entities.Message) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Create(message).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot save message with ID [%s]", message.ID))
	}

	return nil
}

// Load an entities.Message by ID
func (repository *gormMessageRepository) Load(ctx context.Context, userID entities.UserID, messageID uuid.UUID) (*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	message := new(entities.Message)
	err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("id = ?", messageID).First(message).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "message with ID [%s] and userID [%s] does not exist", messageID, userID))
	}

	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load message with ID [%s]", messageID))
	}

	return message, nil
}

// Update an entities.Message
func (repository *gormMessageRepository) Update(ctx context.Context, message *entities.Message) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	// Send attempts are owned by the atomic increment, not a loaded status snapshot.
	if err := repository.db.WithContext(ctx).Omit("send_attempt_count").Save(message).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update message with ID [%s]", message.ID))
	}

	return nil
}

func (repository *gormMessageRepository) IncreaseSendAttemptCount(ctx context.Context, userID entities.UserID, messageID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	result := repository.db.WithContext(ctx).
		Model(&entities.Message{}).
		Where("user_id = ?", userID).
		Where("id = ?", messageID).
		Update("send_attempt_count", gorm.Expr("send_attempt_count + ?", 1))
	if result.Error != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(result.Error, "cannot increment send attempts for message [%s] for user [%s]", messageID, userID))
	}
	if result.RowsAffected == 0 {
		return repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, ErrCodeNotFound, "message [%s] for user [%s] does not exist", messageID, userID))
	}
	return nil
}

// GetOutstanding fetches messages that still to be sent to the phone
func (repository *gormMessageRepository) GetOutstanding(ctx context.Context, userID entities.UserID, messageID uuid.UUID, phoneNumbers []string) (*entities.Message, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	message := new(entities.Message)
	err := crdbgorm.ExecuteTx(
		ctx, repository.db, nil,
		func(tx *gorm.DB) error {
			query := tx.WithContext(ctx).Model(message).
				Clauses(clause.Returning{}).
				Where("user_id = ?", userID).
				Where("id = ?", messageID)

			if len(phoneNumbers) > 0 {
				query = query.Where("owner IN ?", phoneNumbers)
			}

			return query.Where(repository.db.Where("status = ?", entities.MessageStatusScheduled).Or("status = ?", entities.MessageStatusPending).Or("status = ?", entities.MessageStatusExpired)).
				Update("status", entities.MessageStatusSending).Error
		},
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "outstanding message with ID [%s] and userID [%s] does not exist", messageID, userID))
	}

	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch outstanding message with userID [%s] and messageID [%s]", userID, messageID))
	}

	if message == nil || message.ID == uuid.Nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.NewErrorWithCodef(ErrCodeNotFound, "outstanding message with ID [%s] and userID [%s] does not exist", messageID, userID))
	}

	return message, nil
}

func (repository *gormMessageRepository) order(params IndexParams, defaultSortBy string) string {
	sortBy := defaultSortBy
	if len(params.SortBy) > 0 {
		sortBy = params.SortBy
	}

	direction := "ASC"
	if params.SortDescending {
		direction = "DESC"
	}

	return fmt.Sprintf("%s %s", sortBy, direction)
}
