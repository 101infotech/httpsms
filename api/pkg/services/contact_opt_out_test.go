package services

import (
	"context"
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContactService_OptOutByReply_MarksExistingContacts(t *testing.T) {
	number := "+9779841000001"
	earlier := time.Now().Add(-time.Hour)
	active := &entities.Contact{ID: uuid.New(), UserID: "u1", Name: "Ram", PhoneNumbers: pq.StringArray{number}, Stage: entities.ContactStageContacted}
	already := &entities.Contact{ID: uuid.New(), UserID: "u1", Name: "Ram 2", PhoneNumbers: pq.StringArray{number}, OptedOutAt: &earlier, OptOutReason: "wrong number"}
	repo := &fakeContactRepo{contacts: []*entities.Contact{active, already}}
	service := newContactServiceForTest(t, repo, nil)

	// A cached lookup before the reply must not hide the opt-out afterwards.
	_, err := service.GetContactMap(context.Background(), "u1", []string{number})
	require.NoError(t, err)

	changed, err := service.OptOutByReply(context.Background(), "u1", number, "STOP")
	require.NoError(t, err)
	assert.Equal(t, 1, changed)
	require.Len(t, repo.updateCalls, 1)
	assert.NotNil(t, repo.updateCalls[0].OptedOutAt)
	assert.Equal(t, `replied "STOP"`, repo.updateCalls[0].OptOutReason)
	assert.Equal(t, entities.ContactStageContacted, repo.updateCalls[0].Stage)
	assert.Equal(t, "wrong number", already.OptOutReason)

	contacts, err := service.GetContactMap(context.Background(), "u1", []string{number})
	require.NoError(t, err)
	assert.NotNil(t, contacts[number].OptedOutAt)
}

func TestContactService_OptOutByReply_SavesUnknownNumber(t *testing.T) {
	repo := &fakeContactRepo{}
	service := newContactServiceForTest(t, repo, nil)

	changed, err := service.OptOutByReply(context.Background(), "u1", "+9779841000009", "बन्द")
	require.NoError(t, err)
	assert.Equal(t, 1, changed)
	require.Len(t, repo.contacts, 1)
	saved := repo.contacts[0]
	assert.Equal(t, pq.StringArray{"+9779841000009"}, saved.PhoneNumbers)
	assert.NotNil(t, saved.OptedOutAt)
	assert.Equal(t, `replied "बन्द"`, saved.OptOutReason)
	assert.Equal(t, entities.ContactStageNew, saved.Stage)
}
