package services

import (
	"context"
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"github.com/nyaruka/phonenumbers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type phoneCreationRepository struct {
	repositories.PhoneRepository
	saved entities.Phone
}

func (*phoneCreationRepository) Load(context.Context, entities.UserID, string) (*entities.Phone, error) {
	return nil, stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, repositories.ErrCodeNotFound, "phone not found")
}

func (repository *phoneCreationRepository) Save(_ context.Context, phone *entities.Phone) error {
	repository.saved = *phone
	return nil
}

func TestPhoneUpsertAppliesArchiveSettingOnFirstRegistration(t *testing.T) {
	enabled := true
	disabled := false
	for _, test := range []struct {
		name    string
		setting *bool
		want    bool
	}{
		{name: "enabled", setting: &enabled, want: true},
		{name: "disabled", setting: &disabled},
		{name: "omitted defaults off"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &phoneCreationRepository{}
			logger := &noopLogger{}
			tracer := telemetry.NewOtelLogger("test", logger)
			dispatcher := NewEventDispatcher(logger, tracer, nil, &phoneNotificationEventQueue{}, PushQueueConfig{})
			service := NewPhoneService(logger, tracer, repository, &phoneRenameHeartbeatRepository{}, &phoneRenameHeartbeatMonitorRepository{}, dispatcher)
			number, err := phonenumbers.Parse("+18005550199", phonenumbers.UNKNOWN_REGION)
			require.NoError(t, err)

			phone, err := service.Upsert(context.Background(), &PhoneUpsertParams{
				Source:                           "https://httpsms.test",
				UserID:                           entities.UserID("user-id"),
				PhoneNumber:                      number,
				SIM:                              entities.SIM1,
				ArchiveNewOutgoingMessageThreads: test.setting,
			})

			require.NoError(t, err)
			require.NotNil(t, phone)
			assert.Equal(t, test.want, phone.ArchiveNewOutgoingMessageThreads)
			assert.Equal(t, test.want, repository.saved.ArchiveNewOutgoingMessageThreads)
			assert.Equal(t, "+18005550199", repository.saved.PhoneNumber)
		})
	}
}

type phoneRenameRepository struct {
	repositories.PhoneRepository
	phone          *entities.Phone
	existing       *entities.Phone
	renameErr      error
	renamedUserID  entities.UserID
	renamedPhoneID uuid.UUID
	renamedOld     string
	renamedNew     string
}

func (repository *phoneRenameRepository) LoadByID(context.Context, entities.UserID, uuid.UUID) (*entities.Phone, error) {
	if repository.phone == nil {
		return nil, stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, repositories.ErrCodeNotFound, "phone not found")
	}
	return repository.phone, nil
}

func (repository *phoneRenameRepository) Load(context.Context, entities.UserID, string) (*entities.Phone, error) {
	if repository.existing != nil {
		return repository.existing, nil
	}
	return nil, stacktrace.PropagateWithCodef(gorm.ErrRecordNotFound, repositories.ErrCodeNotFound, "phone not found")
}

func (repository *phoneRenameRepository) Rename(_ context.Context, userID entities.UserID, phoneID uuid.UUID, oldNumber string, newNumber string) error {
	repository.renamedUserID = userID
	repository.renamedPhoneID = phoneID
	repository.renamedOld = oldNumber
	repository.renamedNew = newNumber
	if repository.renameErr != nil {
		return repository.renameErr
	}
	if repository.phone != nil {
		repository.phone.PhoneNumber = newNumber
	}
	return nil
}

type phoneRenameHeartbeatRepository struct {
	repositories.HeartbeatRepository
	err       error
	calls     int
	userID    entities.UserID
	oldNumber string
	newNumber string
}

func (repository *phoneRenameHeartbeatRepository) UpdateOwner(_ context.Context, userID entities.UserID, oldNumber string, newNumber string) error {
	repository.calls++
	repository.userID = userID
	repository.oldNumber = oldNumber
	repository.newNumber = newNumber
	return repository.err
}

type phoneRenameHeartbeatMonitorRepository struct {
	repositories.HeartbeatMonitorRepository
	err       error
	calls     int
	userID    entities.UserID
	oldNumber string
	newNumber string
}

func (repository *phoneRenameHeartbeatMonitorRepository) UpdateOwner(_ context.Context, userID entities.UserID, oldNumber string, newNumber string) error {
	repository.calls++
	repository.userID = userID
	repository.oldNumber = oldNumber
	repository.newNumber = newNumber
	return repository.err
}

func TestPhoneServiceUpdatePhoneNumber(t *testing.T) {
	phoneID := uuid.New()
	repository := &phoneRenameRepository{
		phone: &entities.Phone{
			ID:          phoneID,
			UserID:      entities.UserID("user-id"),
			PhoneNumber: "+18005550199",
			SIM:         entities.SIM1,
			UpdatedAt:   time.Now().UTC(),
		},
	}
	logger := &noopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	dispatcher := NewEventDispatcher(logger, tracer, nil, &phoneNotificationEventQueue{}, PushQueueConfig{})
	heartbeatRepository := &phoneRenameHeartbeatRepository{}
	heartbeatMonitorRepository := &phoneRenameHeartbeatMonitorRepository{}
	service := NewPhoneService(logger, tracer, repository, heartbeatRepository, heartbeatMonitorRepository, dispatcher)
	number, err := phonenumbers.Parse("+9779705434891", phonenumbers.UNKNOWN_REGION)
	require.NoError(t, err)

	updated, err := service.UpdatePhoneNumber(context.Background(), &PhoneNumberUpdateParams{
		Source:      "https://httpsms.test",
		UserID:      entities.UserID("user-id"),
		PhoneID:     phoneID,
		PhoneNumber: number,
	})

	require.NoError(t, err)
	assert.Equal(t, "+9779705434891", updated.PhoneNumber)
	assert.Equal(t, entities.UserID("user-id"), repository.renamedUserID)
	assert.Equal(t, phoneID, repository.renamedPhoneID)
	assert.Equal(t, "+18005550199", repository.renamedOld)
	assert.Equal(t, "+9779705434891", repository.renamedNew)
	assert.Equal(t, 1, heartbeatRepository.calls)
	assert.Equal(t, entities.UserID("user-id"), heartbeatRepository.userID)
	assert.Equal(t, "+18005550199", heartbeatRepository.oldNumber)
	assert.Equal(t, "+9779705434891", heartbeatRepository.newNumber)
	assert.Equal(t, 1, heartbeatMonitorRepository.calls)
	assert.Equal(t, entities.UserID("user-id"), heartbeatMonitorRepository.userID)
	assert.Equal(t, "+18005550199", heartbeatMonitorRepository.oldNumber)
	assert.Equal(t, "+9779705434891", heartbeatMonitorRepository.newNumber)
}

func TestPhoneServiceUpdatePhoneNumberIgnoresHeartbeatRenameFailures(t *testing.T) {
	phoneID := uuid.New()
	repository := &phoneRenameRepository{
		phone: &entities.Phone{
			ID:          phoneID,
			UserID:      entities.UserID("user-id"),
			PhoneNumber: "+18005550199",
			SIM:         entities.SIM1,
		},
	}
	logger := &noopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	heartbeatRepository := &phoneRenameHeartbeatRepository{err: assert.AnError}
	heartbeatMonitorRepository := &phoneRenameHeartbeatMonitorRepository{err: assert.AnError}
	service := NewPhoneService(
		logger,
		tracer,
		repository,
		heartbeatRepository,
		heartbeatMonitorRepository,
		NewEventDispatcher(logger, tracer, nil, &phoneNotificationEventQueue{}, PushQueueConfig{}),
	)
	number, err := phonenumbers.Parse("+9779705434891", phonenumbers.UNKNOWN_REGION)
	require.NoError(t, err)

	updated, err := service.UpdatePhoneNumber(context.Background(), &PhoneNumberUpdateParams{
		Source:      "https://httpsms.test",
		UserID:      entities.UserID("user-id"),
		PhoneID:     phoneID,
		PhoneNumber: number,
	})

	require.NoError(t, err)
	assert.Equal(t, "+9779705434891", updated.PhoneNumber)
	assert.Equal(t, 1, heartbeatRepository.calls)
	assert.Equal(t, 1, heartbeatMonitorRepository.calls)
}

func TestPhoneServiceUpdatePhoneNumberRejectsDuplicate(t *testing.T) {
	phoneID := uuid.New()
	repository := &phoneRenameRepository{
		phone: &entities.Phone{
			ID:          phoneID,
			UserID:      entities.UserID("user-id"),
			PhoneNumber: "+18005550199",
			SIM:         entities.SIM1,
		},
		existing: &entities.Phone{
			ID:          uuid.New(),
			UserID:      entities.UserID("user-id"),
			PhoneNumber: "+9779705434891",
		},
	}
	logger := &noopLogger{}
	tracer := telemetry.NewOtelLogger("test", logger)
	service := NewPhoneService(logger, tracer, repository, &phoneRenameHeartbeatRepository{}, &phoneRenameHeartbeatMonitorRepository{}, NewEventDispatcher(logger, tracer, nil, &phoneNotificationEventQueue{}, PushQueueConfig{}))
	number, err := phonenumbers.Parse("+9779705434891", phonenumbers.UNKNOWN_REGION)
	require.NoError(t, err)

	_, err = service.UpdatePhoneNumber(context.Background(), &PhoneNumberUpdateParams{
		Source:      "https://httpsms.test",
		UserID:      entities.UserID("user-id"),
		PhoneID:     phoneID,
		PhoneNumber: number,
	})

	assert.ErrorIs(t, err, ErrPhoneNumberAlreadyExists)
	assert.Empty(t, repository.renamedNew)
}

func TestPhoneUpdateName(t *testing.T) {
	existing := "SSIT front desk"
	updated := "SSIT reception"
	empty := ""
	spaces := "   "
	tests := []struct {
		name    string
		initial *string
		setting *string
		want    *string
	}{
		{name: "set", setting: &updated, want: &updated},
		{name: "replace", initial: &existing, setting: &updated, want: &updated},
		{name: "omitted preserves name", initial: &existing, want: &existing},
		{name: "empty clears name", initial: &existing, setting: &empty},
		{name: "whitespace clears name", initial: &existing, setting: &spaces},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			phone := &entities.Phone{Name: test.initial}
			params := PhoneUpsertParams{Name: test.setting}

			updated := (&PhoneService{}).update(phone, &params)

			assert.Equal(t, test.want, updated.Name)
		})
	}
}

func TestPhoneUpdateFcmToken(t *testing.T) {
	existing := "existing-token"
	updated := "updated-token"
	tests := []struct {
		name    string
		initial *string
		setting *string
		want    *string
	}{
		{name: "omitted preserves token", initial: &existing, want: &existing},
		{name: "replace", initial: &existing, setting: &updated, want: &updated},
		{name: "set when missing", setting: &updated, want: &updated},
		{name: "omitted stays unset"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			phone := &entities.Phone{FcmToken: test.initial}
			params := PhoneUpsertParams{FcmToken: test.setting, SIM: entities.SIM1}

			updated := (&PhoneService{}).update(phone, &params)

			assert.Equal(t, test.want, updated.FcmToken)
		})
	}
}

func TestPhoneUpdatePreservesPreviousPhoneNumber(t *testing.T) {
	previous := "+18005550199"
	tests := []struct {
		name    string
		initial *string
	}{
		{name: "set stays", initial: &previous},
		{name: "unset stays unset"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			phone := &entities.Phone{PhoneNumber: "+18005550199", PreviousPhoneNumber: test.initial}
			params := PhoneUpsertParams{SIM: entities.SIM1}

			updated := (&PhoneService{}).update(phone, &params)

			assert.Equal(t, test.initial, updated.PreviousPhoneNumber)
		})
	}
}

func TestPhoneUpdateArchiveNewOutgoingMessageThreads(t *testing.T) {
	enabled := true
	disabled := false
	tests := []struct {
		name    string
		initial bool
		setting *bool
		want    bool
	}{
		{name: "enable", setting: &enabled, want: true},
		{name: "disable", initial: true, setting: &disabled, want: false},
		{name: "omitted preserves enabled", initial: true, want: true},
		{name: "omitted defaults off", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			phone := &entities.Phone{ArchiveNewOutgoingMessageThreads: test.initial}
			params := PhoneUpsertParams{ArchiveNewOutgoingMessageThreads: test.setting}

			updated := (&PhoneService{}).update(phone, &params)

			assert.Equal(t, test.want, updated.ArchiveNewOutgoingMessageThreads)
		})
	}
}
