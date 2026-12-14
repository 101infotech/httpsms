package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/cockroachdb/cockroach-go/v2/crdb/crdbgorm"
	"github.com/google/uuid"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"gorm.io/gorm"
)

// gormPhoneNotificationRepository persists entities.PhoneNotification records.
type gormPhoneNotificationRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	db     *gorm.DB
}

// NewGormPhoneNotificationRepository creates a GORM-backed PhoneNotificationRepository.
func NewGormPhoneNotificationRepository(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	db *gorm.DB,
) PhoneNotificationRepository {
	return &gormPhoneNotificationRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormPhoneNotificationRepository{})),
		tracer: tracer,
		db:     db,
	}
}

// ClaimStalePending returns pending notifications that were due in the window but never sent, for messages still waiting.
// Each claimed notification gets a new ScheduledAt after the phone's current queue, spaced at the phone's send rate,
// so recovering many lost notifications never sends a burst to one phone.
func (repository *gormPhoneNotificationRepository) ClaimStalePending(
	ctx context.Context,
	notBefore time.Time,
	dueBefore time.Time,
	limit int,
) ([]*entities.PhoneNotification, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	claimed := make([]*entities.PhoneNotification, 0, limit)
	err := crdbgorm.ExecuteTx(ctx, repository.db, nil, func(tx *gorm.DB) error {
		claimed = claimed[:0]
		stale := make([]*entities.PhoneNotification, 0, limit)
		// message_id is stored as text while messages.id is a uuid, so compare as text.
		err := tx.WithContext(ctx).Raw(`
			SELECT n.* FROM phone_notifications n
			JOIN messages m ON m.id::text = n.message_id::text
			WHERE n.status = ?
				AND n.scheduled_at >= ?
				AND n.scheduled_at < ?
				AND m.status = ?
			ORDER BY n.phone_id, n.scheduled_at ASC
			LIMIT ?
			FOR UPDATE OF n SKIP LOCKED
		`, entities.PhoneNotificationStatusPending, notBefore, dueBefore, entities.MessageStatusScheduled, limit).Scan(&stale).Error
		if err != nil {
			return stacktrace.Propagatef(err, "cannot load stale pending notifications")
		}

		byPhone := map[uuid.UUID][]*entities.PhoneNotification{}
		phoneIDs := make([]uuid.UUID, 0)
		for _, notification := range stale {
			if _, ok := byPhone[notification.PhoneID]; !ok {
				phoneIDs = append(phoneIDs, notification.PhoneID)
			}
			byPhone[notification.PhoneID] = append(byPhone[notification.PhoneID], notification)
		}

		now := time.Now().UTC()
		for _, phoneID := range phoneIDs {
			// Same lock the scheduler takes, so recovered and new notifications never share a slot.
			var messagesPerMinute uint
			if err = tx.WithContext(ctx).
				Raw("SELECT messages_per_minute FROM phones WHERE id = ? FOR UPDATE", phoneID).
				Row().Scan(&messagesPerMinute); err != nil {
				return stacktrace.Propagatef(err, "cannot lock phone [%s] for recovery", phoneID)
			}

			spacing := time.Duration(0)
			if messagesPerMinute > 0 {
				spacing = time.Duration(60/messagesPerMinute) * time.Second
			}

			ids := make([]uuid.UUID, 0, len(byPhone[phoneID]))
			for _, notification := range byPhone[phoneID] {
				ids = append(ids, notification.ID)
			}

			var last sql.NullTime
			if err = tx.WithContext(ctx).
				Raw("SELECT MAX(scheduled_at) FROM phone_notifications WHERE phone_id = ? AND id NOT IN ?", phoneID, ids).
				Row().Scan(&last); err != nil {
				return stacktrace.Propagatef(err, "cannot load last notification for phone [%s]", phoneID)
			}

			next := now
			if last.Valid && last.Time.UTC().Add(spacing).After(next) {
				next = last.Time.UTC().Add(spacing)
			}

			for _, notification := range byPhone[phoneID] {
				notification.ScheduledAt = next
				notification.UpdatedAt = now
				if err = tx.WithContext(ctx).
					Exec("UPDATE phone_notifications SET scheduled_at = ?, updated_at = ? WHERE id = ?", next, now, notification.ID).
					Error; err != nil {
					return stacktrace.Propagatef(err, "cannot reschedule notification [%s]", notification.ID)
				}
				claimed = append(claimed, notification)
				next = next.Add(spacing)
			}
		}
		return nil
	})
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot claim stale pending phone notifications"))
	}

	return claimed, nil
}

// DeleteAllForUser deletes all phone notifications that belong to a user.
func (repository *gormPhoneNotificationRepository) DeleteAllForUser(
	ctx context.Context,
	userID entities.UserID,
) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&entities.PhoneNotification{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(
				err,
				"cannot delete all [%T] for user with ID [%s]",
				&entities.PhoneNotification{},
				userID,
			),
		)
	}

	return nil
}

// DeleteByMessageID deletes all entities.PhoneNotification for a user and message ID.
func (repository *gormPhoneNotificationRepository) DeleteByMessageID(ctx context.Context, userID entities.UserID, messageID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).
		Where("user_id = ? AND message_id = ?", userID, messageID).
		Delete(&entities.PhoneNotification{}).Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(err, "cannot delete [%T] for user [%s] and message with ID [%s]", &entities.PhoneNotification{}, userID, messageID),
		)
	}

	return nil
}

// UpdateStatus updates the status of a phone notification.
func (repository *gormPhoneNotificationRepository) UpdateStatus(ctx context.Context, notificationID uuid.UUID, status entities.PhoneNotificationStatus) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.
		WithContext(ctx).
		Model(&entities.PhoneNotification{ID: notificationID}).
		Update("status", status).
		Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(
				err,
				"cannot update notification [%s] with status [%s]",
				notificationID,
				status,
			),
		)
	}

	return nil
}

// Schedule stores a phone notification and calculates its final scheduled time.
// The final time is determined by combining:
// 1. the next allowed time from the message send schedule
// 2. the phone send-rate limit derived from the latest scheduled notification
func (repository *gormPhoneNotificationRepository) Schedule(
	ctx context.Context,
	messagesPerMinute uint,
	schedule *entities.MessageSendSchedule,
	notification *entities.PhoneNotification,
) error {
	ctx, span, _ := repository.tracer.StartWithLogger(ctx, repository.logger)
	defer span.End()

	now := time.Now().UTC()

	if messagesPerMinute == 0 {
		notification.ScheduledAt = repository.resolveScheduledAt(schedule, now)
		return repository.insert(ctx, notification)
	}

	err := crdbgorm.ExecuteTx(ctx, repository.db, nil, func(tx *gorm.DB) error {
		// Lock the phone row so notifications for one phone are scheduled one at a time.
		// Without it, concurrent schedulers read the same "last notification" and give two
		// messages the same slot, which breaks the phone's per-minute send limit.
		if err := tx.WithContext(ctx).
			Exec("SELECT id FROM phones WHERE id = ? FOR UPDATE", notification.PhoneID).
			Error; err != nil {
			return stacktrace.Propagatef(err, "cannot lock phone [%s] for scheduling", notification.PhoneID)
		}

		lastNotification := new(entities.PhoneNotification)

		err := tx.WithContext(ctx).
			Where("phone_id = ?", notification.PhoneID).
			Order("scheduled_at desc").
			First(lastNotification).
			Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return stacktrace.Propagatef(
				err,
				"cannot fetch last notification with phone ID [%s]",
				notification.PhoneID,
			)
		}

		notification.ScheduledAt = repository.resolveScheduledAt(schedule, now)

		if err == nil {
			rateLimitedAt := lastNotification.ScheduledAt.Add(
				time.Duration(60/messagesPerMinute) * time.Second,
			)

			nextCandidate := repository.maxTime(notification.ScheduledAt, rateLimitedAt)
			notification.ScheduledAt = repository.resolveScheduledAt(schedule, nextCandidate)
		}

		if err = tx.WithContext(ctx).Create(notification).Error; err != nil {
			return stacktrace.Propagatef(
				err,
				"cannot create new notification with id [%s] and schedule [%s]",
				notification.ID,
				notification.ScheduledAt.String(),
			)
		}

		return nil
	})
	if err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(
				err,
				"cannot schedule phone notification with ID [%s]",
				notification.ID,
			),
		)
	}

	return nil
}

// resolveScheduledAt returns the next time the notification is allowed to be sent.
// If no schedule is attached, the provided time is returned unchanged in UTC.
func (repository *gormPhoneNotificationRepository) resolveScheduledAt(
	schedule *entities.MessageSendSchedule,
	current time.Time,
) time.Time {
	if schedule == nil {
		return current.UTC()
	}

	return schedule.ResolveScheduledAt(current)
}

// maxTime returns the greater of the two time.Time.
func (repository *gormPhoneNotificationRepository) maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// insert stores a single phone notification.
func (repository *gormPhoneNotificationRepository) insert(
	ctx context.Context,
	notification *entities.PhoneNotification,
) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Create(notification).Error; err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(
				err,
				"cannot store notification with id [%s]",
				notification.ID,
			),
		)
	}

	return nil
}

// ScheduleExact stores a phone notification with an exact ScheduledAt time.
// It performs a dedupe check — if a pending notification for the same message already exists, it's a no-op.
func (repository *gormPhoneNotificationRepository) ScheduleExact(
	ctx context.Context,
	notification *entities.PhoneNotification,
) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	// Dedupe: check if a pending notification for this message already exists
	var count int64
	if err := repository.db.WithContext(ctx).
		Model(&entities.PhoneNotification{}).
		Where("message_id = ? AND status = ?", notification.MessageID, entities.PhoneNotificationStatusPending).
		Count(&count).Error; err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(err, "cannot check for existing notification for message [%s]", notification.MessageID),
		)
	}

	if count > 0 {
		return nil
	}

	if err := repository.db.WithContext(ctx).Create(notification).Error; err != nil {
		return repository.tracer.WrapErrorSpan(
			span,
			stacktrace.Propagatef(err, "cannot create exact-time notification with id [%s]", notification.ID),
		)
	}

	return nil
}
