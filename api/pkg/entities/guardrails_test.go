package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsOptOutReply(t *testing.T) {
	for _, reply := range []string{"STOP", " stop. ", "Stop!", "बन्द", "बन्द गर्नुहोस्।", "Nagarne", "na garne", "SMS band", "नपठाउनुहोस्", "UNSUBSCRIBE"} {
		assert.True(t, IsOptOutReply(reply), reply)
	}
	for _, reply := range []string{"", "stop by the site tomorrow", "ok", "band baja", "naksa kati ho?", "I want to cancel booking"} {
		assert.False(t, IsOptOutReply(reply), reply)
	}
}

func TestStageAllowed(t *testing.T) {
	assert.True(t, StageAllowed(TemplateKindSales, ContactStageNew))
	assert.True(t, StageAllowed(TemplateKindSales, ContactStageLost))
	assert.False(t, StageAllowed(TemplateKindSales, ContactStageBooked))
	assert.False(t, StageAllowed(TemplateKindSales, ContactStageCustomer))
	assert.False(t, StageAllowed(TemplateKindSales, ContactStageNotInterested))

	assert.True(t, StageAllowed(TemplateKindNews, ContactStageNotInterested))
	assert.True(t, StageAllowed("", ContactStageCustomer))

	assert.True(t, StageAllowed(TemplateKindCustomers, ContactStageBooked))
	assert.False(t, StageAllowed(TemplateKindCustomers, ContactStageNew))
}
