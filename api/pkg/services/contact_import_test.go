package services

import (
	"context"
	"testing"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContactService_Import_UpdatesByPhoneAndMergesDuplicateRows(t *testing.T) {
	existingID := uuid.New()
	repo := &fakeContactRepo{contacts: []*entities.Contact{{
		ID: existingID, UserID: "u1", Name: "Ram", Stage: entities.ContactStageNew,
		PhoneNumbers: pq.StringArray{"+9779851000001"},
	}}}
	service := newContactServiceForTest(t, repo, nil)

	imported := []*entities.Contact{
		{ID: uuid.New(), UserID: "u1", Name: "Ram Thapa", PhoneNumbers: pq.StringArray{"+9779851000001"}, Stage: entities.ContactStageBooked, Brands: pq.StringArray{"Saubhagya Construction"}},
		{ID: uuid.New(), UserID: "u1", Name: "Sita", PhoneNumbers: pq.StringArray{"+9779841000002"}, Stage: entities.ContactStageNew},
		{ID: uuid.New(), UserID: "u1", Name: "Sita Rai", PhoneNumbers: pq.StringArray{"+9779841000002"}, Stage: entities.ContactStageNew, Interests: pq.StringArray{"Free Class"}},
	}

	prepared, err := service.PrepareImport(context.Background(), "u1", imported)
	require.NoError(t, err)
	require.Len(t, prepared.Create, 1, "the two Sita rows are one new contact")
	require.Len(t, prepared.Update, 1)
	assert.Equal(t, existingID, prepared.Update[0].ID)
	assert.Equal(t, "Sita Rai", prepared.Create[0].Name)
	assert.Equal(t, pq.StringArray{"Free Class"}, prepared.Create[0].Interests)

	require.NoError(t, service.CommitImport(context.Background(), "u1", prepared))
	require.Len(t, repo.contacts, 2)
	assert.Equal(t, "Ram Thapa", repo.contacts[0].Name)
	assert.Equal(t, entities.ContactStageBooked, repo.contacts[0].Stage)
	assert.Equal(t, pq.StringArray{"Saubhagya Construction"}, repo.contacts[0].Brands)
}

func TestContactService_Import_DoesNotTouchOtherUsers(t *testing.T) {
	repo := &fakeContactRepo{contacts: []*entities.Contact{{
		ID: uuid.New(), UserID: "other", Name: "Ram", PhoneNumbers: pq.StringArray{"+9779851000001"},
	}}}
	service := newContactServiceForTest(t, repo, nil)

	prepared, err := service.PrepareImport(context.Background(), "u1", []*entities.Contact{
		{ID: uuid.New(), UserID: "u1", Name: "Ram", PhoneNumbers: pq.StringArray{"+9779851000001"}},
	})
	require.NoError(t, err)
	assert.Len(t, prepared.Create, 1)
	assert.Empty(t, prepared.Update)
}
