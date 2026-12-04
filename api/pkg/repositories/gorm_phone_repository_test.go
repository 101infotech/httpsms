package repositories

import (
	"context"
	"strings"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/dgraph-io/ristretto/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestGormPhoneRepositoryRenameMergesThreadsAndDoesNotTouchHeartbeats(t *testing.T) {
	pool := &messageThreadTestConnPool{}
	db, err := gorm.Open(
		postgres.New(postgres.Config{Conn: pool, WithoutReturning: true}),
		&gorm.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true},
	)
	require.NoError(t, err)

	cache, err := ristretto.NewCache[string, *entities.Phone](&ristretto.Config[string, *entities.Phone]{
		MaxCost:     100,
		NumCounters: 1_000,
		BufferItems: 64,
	})
	require.NoError(t, err)

	logger := &messageThreadTestLogger{}
	repository := NewGormPhoneRepository(logger, telemetry.NewOtelLogger("test", logger), db, cache)

	userID := entities.UserID("user-id")
	phoneID := uuid.New()
	oldNumber := "+18005550199"
	newNumber := "+18005550200"
	require.NoError(t, repository.Rename(context.Background(), userID, phoneID, oldNumber, newNumber))
	require.NotEmpty(t, pool.statements)

	normalized := make([]string, 0, len(pool.statements))
	for _, statement := range pool.statements {
		normalized = append(normalized, strings.Join(strings.Fields(statement.query), " "))
	}

	var mergeIndex, deleteIndex, ownerUpdateIndex, phoneUpdateIndex = -1, -1, -1, -1
	for index, statement := range normalized {
		switch {
		case strings.Contains(statement, `UPDATE "phones"`):
			phoneUpdateIndex = index
			assert.Contains(t, statement, `SET "phone_number"=`)
			assert.Contains(t, statement, "previous_phone_number")
			assert.Contains(t, pool.statements[index].args, oldNumber)
			assert.Contains(t, pool.statements[index].args, newNumber)
		case strings.Contains(statement, "UPDATE message_threads AS target"):
			mergeIndex = index
			assert.Contains(t, statement, "SET last_message_id = source.last_message_id")
			assert.Contains(t, statement, "last_message_content = source.last_message_content")
			assert.Contains(t, statement, "order_timestamp = source.order_timestamp")
			assert.Contains(t, statement, "status = source.status")
			assert.Contains(t, statement, "updated_at = source.updated_at")
			assert.Contains(t, statement, "FROM message_threads AS source")
			assert.Contains(t, statement, "source.order_timestamp > target.order_timestamp")
			assert.Equal(t, []any{userID, userID, newNumber, oldNumber}, pool.statements[index].args)
		case strings.Contains(statement, "DELETE FROM message_threads AS target"):
			deleteIndex = index
			assert.Contains(t, statement, "USING message_threads AS source")
			assert.Contains(t, statement, "target.contact = source.contact")
			assert.Equal(t, []any{userID, userID, oldNumber, newNumber}, pool.statements[index].args)
		case strings.Contains(statement, `UPDATE "message_threads"`):
			ownerUpdateIndex = index
			assert.Contains(t, statement, `SET "owner"=`)
			assert.Contains(t, statement, "WHERE user_id =")
			assert.Contains(t, statement, "AND owner =")
			assert.Equal(t, []any{newNumber, userID, oldNumber}, pool.statements[index].args)
		}
	}

	require.NotEqual(t, -1, mergeIndex, "expected the thread merge SQL")
	require.NotEqual(t, -1, deleteIndex, "expected the merged thread delete SQL")
	require.NotEqual(t, -1, ownerUpdateIndex, "expected the remaining thread owner update")
	require.NotEqual(t, -1, phoneUpdateIndex, "expected the phone number update")
	assert.Less(t, phoneUpdateIndex, mergeIndex)
	assert.Less(t, mergeIndex, deleteIndex)
	assert.Less(t, deleteIndex, ownerUpdateIndex)

	for _, statement := range normalized {
		assert.NotContains(t, statement, "heartbeats")
		assert.NotContains(t, statement, "heartbeat_monitors")
	}
}
