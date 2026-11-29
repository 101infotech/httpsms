package services

import (
	"context"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type entitlementUserRepository struct {
	repositories.UserRepository
	user      *entities.User
	loadCalls int
}

func (repository *entitlementUserRepository) Load(_ context.Context, _ entities.UserID) (*entities.User, error) {
	repository.loadCalls++
	return repository.user, nil
}

func newEntitlementServiceForTest(enabled bool, repository repositories.UserRepository) *EntitlementService {
	logger := newRecordingLogger()
	return NewEntitlementService(logger, telemetry.NewOtelLogger("test", logger), enabled, repository)
}

func TestEntitlementService_CheckAdditional_DisabledAllowsWithoutLoadingUserOrCount(t *testing.T) {
	repository := &entitlementUserRepository{}
	service := newEntitlementServiceForTest(false, repository)
	countCalls := 0

	result, err := service.CheckAdditional(context.Background(), "user-id", "Contact", 1000, func() (int, error) {
		countCalls++
		return 200, nil
	})

	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.Zero(t, repository.loadCalls)
	assert.Zero(t, countCalls)
}

func TestEntitlementService_CheckAdditional_IsUnlimitedForEverySubscription(t *testing.T) {
	tests := []struct {
		name             string
		subscriptionName entities.SubscriptionName
		currentCount     int
		additionalCount  int
	}{
		{
			name:             "free user can add far more than the old 200 contact limit",
			subscriptionName: entities.SubscriptionNameFree,
			currentCount:     199,
			additionalCount:  5000,
		},
		{
			name:             "pro user can add far more than the old 5000 contact limit",
			subscriptionName: entities.SubscriptionNameProMonthly,
			currentCount:     4999,
			additionalCount:  50_000,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &entitlementUserRepository{
				user: &entities.User{SubscriptionName: test.subscriptionName},
			}
			service := newEntitlementServiceForTest(true, repository)

			result, err := service.CheckAdditional(context.Background(), "user-id", "Contact", test.additionalCount, func() (int, error) {
				return test.currentCount, nil
			})

			require.NoError(t, err)
			assert.True(t, result.Allowed)
			assert.Empty(t, result.Message)
		})
	}
}

func TestEntitlementService_CheckAdditional_EntityLimitsAreUnlimited(t *testing.T) {
	for _, entityName := range []string{entities.EntityNameMessageSendSchedule, entities.EntityNamePhoneAPIKey} {
		t.Run(entityName, func(t *testing.T) {
			repository := &entitlementUserRepository{
				user: &entities.User{SubscriptionName: entities.SubscriptionNameFree},
			}
			service := newEntitlementServiceForTest(true, repository)

			result, err := service.CheckAdditional(context.Background(), "user-id", entityName, 10, func() (int, error) {
				return 100, nil
			})

			require.NoError(t, err)
			assert.True(t, result.Allowed)
		})
	}
}
