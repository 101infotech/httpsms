package entities

import (
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
)

func TestContact_MergeImport(t *testing.T) {
	optedOut := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	existing := &Contact{
		Name:         "Ram",
		PhoneNumbers: pq.StringArray{"+9779851000001"},
		Emails:       pq.StringArray{"Ram@example.com"},
		Groups:       pq.StringArray{"Event"},
		Brands:       pq.StringArray{"Saubhagya Ghar"},
		Stage:        ContactStageCustomer,
		Area:         ContactAreaValley,
		OptedOutAt:   &optedOut,
		OptOutReason: "replied STOP",
		Properties:   ContactProperties{"City": "Lalitpur"},
	}

	existing.MergeImport(&Contact{
		Name:         "Ram Thapa",
		PhoneNumbers: pq.StringArray{"+9779851000001", "+9779841000009"},
		Emails:       pq.StringArray{"ram@example.com"},
		Groups:       pq.StringArray{"event", "VIP"},
		Brands:       pq.StringArray{"Saubhagya Construction"},
		Interests:    pq.StringArray{"Naksa Pass"},
		Stage:        ContactStageNew,
		Area:         ContactAreaUnknown,
		Properties:   ContactProperties{"ERP IDs": "7"},
		UpdatedAt:    now,
	})

	assert.Equal(t, "Ram Thapa", existing.Name)
	assert.Equal(t, pq.StringArray{"+9779851000001", "+9779841000009"}, existing.PhoneNumbers)
	assert.Equal(t, pq.StringArray{"Ram@example.com"}, existing.Emails)
	assert.Equal(t, pq.StringArray{"Event", "VIP"}, existing.Groups)
	assert.Equal(t, pq.StringArray{"Saubhagya Construction"}, existing.Brands)
	assert.Equal(t, pq.StringArray{"Naksa Pass"}, existing.Interests)
	assert.Equal(t, ContactStageCustomer, existing.Stage, "an imported 'new' must not reset a later stage")
	assert.Equal(t, ContactAreaValley, existing.Area, "an unknown area keeps the known one")
	assert.Equal(t, &optedOut, existing.OptedOutAt, "an import never undoes an opt-out")
	assert.Equal(t, ContactProperties{"City": "Lalitpur", "ERP IDs": "7"}, existing.Properties)
	assert.Equal(t, now, existing.UpdatedAt)
}

func TestContact_MergeImport_SetsLaterStageAndOptOut(t *testing.T) {
	when := time.Now()
	existing := &Contact{Stage: ContactStageCustomer}
	existing.MergeImport(&Contact{Stage: ContactStageLost, OptedOutAt: &when, OptOutReason: "wrong number"})

	assert.Equal(t, ContactStageLost, existing.Stage)
	assert.Equal(t, &when, existing.OptedOutAt)
	assert.Equal(t, "wrong number", existing.OptOutReason)
}

func TestParseContactStageAndArea(t *testing.T) {
	stage, ok := ParseContactStage(" Not Interested ")
	assert.True(t, ok)
	assert.Equal(t, ContactStageNotInterested, stage)
	_, ok = ParseContactStage("hot")
	assert.False(t, ok)

	area, ok := ParseContactArea("Out of Valley")
	assert.True(t, ok)
	assert.Equal(t, ContactAreaOutside, area)
	area, ok = ParseContactArea("unknown")
	assert.True(t, ok)
	assert.Equal(t, ContactAreaUnknown, area)
	_, ok = ParseContactArea("pokhara")
	assert.False(t, ok)
}
