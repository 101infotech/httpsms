package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContactFilter_SanitizeAndJSON(t *testing.T) {
	filter := ContactFilter{
		Brands: []string{" Saubhagya Ghar ", "", "Saubhagya Ghar"},
		Stages: []string{"Not Interested", "new"},
		Areas:  []string{"Outside Valley", "unknown", "valley"},
	}.Sanitize()

	assert.Equal(t, []string{"Saubhagya Ghar"}, filter.Brands)
	assert.Equal(t, []string{"not_interested", "new"}, filter.Stages)
	assert.Equal(t, []string{"outside", "unknown", "valley"}, filter.Areas)
	assert.False(t, filter.IsEmpty())
	assert.True(t, ContactFilter{}.IsEmpty())

	value, err := filter.Value()
	require.NoError(t, err)
	var scanned ContactFilter
	require.NoError(t, scanned.Scan(value))
	assert.Equal(t, filter, scanned)
}
