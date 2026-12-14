package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/dgraph-io/ristretto/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// gormPhoneRepository is responsible for persisting entities.Phone
type gormPhoneRepository struct {
	logger telemetry.Logger
	tracer telemetry.Tracer
	cache  *ristretto.Cache[string, *entities.Phone]
	db     *gorm.DB
}

// NewGormPhoneRepository creates the GORM version of the PhoneRepository
func NewGormPhoneRepository(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	db *gorm.DB,
	cache *ristretto.Cache[string, *entities.Phone],
) PhoneRepository {
	return &gormPhoneRepository{
		logger: logger.WithService(fmt.Sprintf("%T", &gormPhoneRepository{})),
		tracer: tracer,
		db:     db,
		cache:  cache,
	}
}

func (repository *gormPhoneRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&entities.Phone{}).Error; err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all [%T] for user with ID [%s]", &entities.Phone{}, userID))
	}

	repository.cache.Clear()
	return nil
}

// ReservePushSlot atomically records a push to the phone if the previous push was at least spacing ago,
// using the database clock so every API instance agrees. It returns how long to wait otherwise.
func (repository *gormPhoneRepository) ReservePushSlot(ctx context.Context, phoneID uuid.UUID, spacing time.Duration) (time.Duration, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	reserved := repository.db.WithContext(ctx).Exec(
		`UPDATE phones SET last_push_at = now() WHERE id = ? AND (last_push_at IS NULL OR last_push_at <= now() - CAST(? AS double precision) * interval '1 second')`,
		phoneID, spacing.Seconds(),
	)
	if reserved.Error != nil {
		return 0, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(reserved.Error, "cannot reserve push slot for phone [%s]", phoneID))
	}
	if reserved.RowsAffected == 1 {
		return 0, nil
	}

	var waitSeconds float64
	err := repository.db.WithContext(ctx).Raw(
		`SELECT COALESCE(EXTRACT(EPOCH FROM (last_push_at + CAST(? AS double precision) * interval '1 second' - now())), 0) FROM phones WHERE id = ?`,
		spacing.Seconds(), phoneID,
	).Row().Scan(&waitSeconds)
	if err != nil {
		return 0, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load last push time for phone [%s]", phoneID))
	}

	wait := time.Duration(waitSeconds * float64(time.Second))
	if wait < 100*time.Millisecond {
		// The slot freed up between the two queries; retry almost immediately.
		wait = 100 * time.Millisecond
	}
	return wait, nil
}

// NullifyScheduleID sets MessageSendScheduleID to NULL for all phones referencing the given schedule
func (repository *gormPhoneRepository) NullifyScheduleID(ctx context.Context, userID entities.UserID, scheduleID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).
		Model(&entities.Phone{}).
		Where("user_id = ?", userID).
		Where("message_send_schedule_id = ?", scheduleID).
		Update("message_send_schedule_id", nil).Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot nullify message_send_schedule_id [%s] for user [%s]", scheduleID, userID))
	}

	repository.cache.Clear()
	return nil
}

// LoadByID loads a phone by ID
func (repository *gormPhoneRepository) LoadByID(ctx context.Context, userID entities.UserID, phoneID uuid.UUID) (*entities.Phone, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	phone := new(entities.Phone)
	err := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Where("id = ?", phoneID).
		First(&phone).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "phone with ID [%s] does not exist", phoneID))
	}

	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phone with ID [%s]", phoneID))
	}

	return phone, nil
}

// LoadByIDs loads phones by their IDs
func (repository *gormPhoneRepository) LoadByIDs(ctx context.Context, userID entities.UserID, phoneIDs []string) (*[]entities.Phone, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ids := make([]uuid.UUID, 0, len(phoneIDs))
	for _, phoneID := range phoneIDs {
		parsed, err := uuid.Parse(phoneID)
		if err != nil {
			continue
		}
		ids = append(ids, parsed)
	}

	phones := new([]entities.Phone)
	if len(ids) == 0 {
		return phones, nil
	}

	err := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Where("id IN ?", ids).
		Order("created_at DESC").
		Find(phones).Error
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phones with IDs [%v] for user [%s]", ids, userID))
	}

	return phones, nil
}

const (
	// mergeMessageThreadsForRenameSQL copies the last message fields from an old-number
	// thread onto the existing new-number thread when the old thread is more recent.
	mergeMessageThreadsForRenameSQL = `UPDATE message_threads AS target
SET last_message_id = source.last_message_id,
	last_message_content = source.last_message_content,
	order_timestamp = source.order_timestamp,
	status = source.status,
	updated_at = source.updated_at
FROM message_threads AS source
WHERE target.user_id = ?
	AND source.user_id = ?
	AND target.owner = ?
	AND source.owner = ?
	AND target.contact = source.contact
	AND source.order_timestamp > target.order_timestamp`

	// deleteMergedMessageThreadsForRenameSQL removes old-number threads that have a
	// matching new-number thread. Their last message fields were merged above.
	deleteMergedMessageThreadsForRenameSQL = `DELETE FROM message_threads AS target
USING message_threads AS source
WHERE target.user_id = ?
	AND source.user_id = ?
	AND target.owner = ?
	AND source.owner = ?
	AND target.contact = source.contact`
)

// Rename updates the phone number and all references to it in a single transaction
func (repository *gormPhoneRepository) Rename(ctx context.Context, userID entities.UserID, phoneID uuid.UUID, oldNumber string, newNumber string) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		phone := tx.WithContext(ctx).
			Model(&entities.Phone{}).
			Where("user_id = ?", userID).
			Where("id = ?", phoneID).
			Updates(map[string]any{
				"phone_number":          newNumber,
				"previous_phone_number": oldNumber,
				"updated_at":            time.Now().UTC(),
			})
		if phone.Error != nil {
			return phone.Error
		}
		if phone.RowsAffected == 0 {
			return stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, ErrCodeNotFound, "phone with ID [%s] for user [%s] does not exist", phoneID, userID)
		}

		if err := tx.WithContext(ctx).
			Model(&entities.PhoneAPIKey{}).
			Where("user_id = ?", userID).
			Where("array_position(phone_ids, ?) IS NOT NULL", phoneID.String()).
			UpdateColumn("phone_numbers", gorm.Expr("array_replace(phone_numbers, ?, ?)", oldNumber, newNumber)).
			Error; err != nil {
			return err
		}

		if err := tx.WithContext(ctx).
			Model(&entities.Message{}).
			Where("user_id = ?", userID).
			Where("owner = ?", oldNumber).
			UpdateColumn("owner", newNumber).
			Error; err != nil {
			return err
		}

		if err := tx.WithContext(ctx).Exec(
			mergeMessageThreadsForRenameSQL,
			userID,
			userID,
			newNumber,
			oldNumber,
		).Error; err != nil {
			return err
		}

		if err := tx.WithContext(ctx).Exec(
			deleteMergedMessageThreadsForRenameSQL,
			userID,
			userID,
			oldNumber,
			newNumber,
		).Error; err != nil {
			return err
		}

		if err := tx.WithContext(ctx).
			Model(&entities.MessageThread{}).
			Where("user_id = ?", userID).
			Where("owner = ?", oldNumber).
			UpdateColumn("owner", newNumber).
			Error; err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot rename phone with ID [%s] from [%s] to [%s] for user [%s]", phoneID, oldNumber, newNumber, userID))
	}

	repository.cache.Clear()
	return nil
}

// Delete an entities.Phone
func (repository *gormPhoneRepository) Delete(ctx context.Context, userID entities.UserID, phoneID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	err := repository.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Where("id = ?", phoneID).
		Delete(&entities.Phone{}).Error
	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete phone with ID [%s] and userID [%s]", phoneID, userID))
	}

	repository.cache.Clear()
	return nil
}

// Save a new entities.Phone
func (repository *gormPhoneRepository) Save(ctx context.Context, phone *entities.Phone) error {
	ctx, span, ctxLogger := repository.tracer.StartWithLogger(ctx, repository.logger)
	defer span.End()

	err := repository.db.WithContext(ctx).Save(phone).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		ctxLogger.Info(fmt.Sprintf("phone with user [%s] and number[%s] already exists", phone.UserID, phone.PhoneNumber))
		loadedPhone, err := repository.Load(ctx, phone.UserID, phone.PhoneNumber)
		if err != nil {
			return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phone for user [%s] and number [%s]", phone.UserID, phone.PhoneNumber))
		}
		*phone = *loadedPhone
		return nil
	}

	if err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot save phone with ID [%s]", phone.ID))
	}

	repository.cache.Del(repository.getCacheKey(phone.UserID, phone.PhoneNumber))
	return nil
}

// Load a phone based on entities.UserID and phoneNumber
func (repository *gormPhoneRepository) Load(ctx context.Context, userID entities.UserID, phoneNumber string) (*entities.Phone, error) {
	ctx, span, ctxLogger := repository.tracer.StartWithLogger(ctx, repository.logger)
	defer span.End()

	if phone, found := repository.cache.Get(repository.getCacheKey(userID, phoneNumber)); found {
		return phone, nil
	}

	phone := new(entities.Phone)
	err := repository.db.WithContext(ctx).Where("user_id = ?", userID).Where("phone_number = ?", phoneNumber).First(phone).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "phone with userID [%s] and phoneNumber [%s] does not exist", userID, phoneNumber))
	}

	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load phone phone with userID [%s] and phoneNumber [%s]", userID, phoneNumber))
	}

	if result := repository.cache.SetWithTTL(repository.getCacheKey(userID, phoneNumber), phone, 1, 30*time.Minute); !result {
		ctxLogger.Error(repository.tracer.WrapErrorSpan(span, stacktrace.NewErrorf("cannot cache [%T] with ID [%s] and result [%t]", phone, phone.ID, result)))
	}

	return phone, nil
}

func (repository *gormPhoneRepository) Index(ctx context.Context, userID entities.UserID, params IndexParams) (*[]entities.Phone, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	query := repository.db.WithContext(ctx).Where("user_id = ?", userID)
	if len(params.Query) > 0 {
		queryPattern := "%" + params.Query + "%"
		query.Where("phone_number ILIKE ?", queryPattern)
	}

	phones := new([]entities.Phone)
	if err := query.Order("created_at DESC").Limit(params.Limit).Offset(params.Skip).Find(&phones).Error; err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch phones with userID [%s] and params [%+#v]", userID, params))
	}

	return phones, nil
}

func (repository *gormPhoneRepository) getCacheKey(userID entities.UserID, phoneNumber string) string {
	return fmt.Sprintf("user:%s:phone:%s", userID, phoneNumber)
}
