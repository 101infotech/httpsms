package emails

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func testUserEmailFactory() UserEmailFactory {
	return NewHermesUserEmailFactory(&HermesGeneratorConfig{
		AppURL:     "https://httpsms.com",
		AppName:    "httpSMS",
		AppLogoURL: "https://httpsms.com/logo.png",
	})
}

func TestFormatBillingDate_RendersInProvidedTimezone(t *testing.T) {
	// 2026-06-19 02:00 UTC
	timestamp := time.Date(2026, 6, 19, 2, 0, 0, 0, time.UTC)

	// A timezone five hours behind UTC rolls back to the previous day.
	behind := time.FixedZone("UTC-5", -5*60*60)
	assert.Equal(t, "18 June 2026", formatBillingDate(timestamp, behind))

	// A timezone ahead of UTC stays on the same day.
	ahead := time.FixedZone("UTC+10", 10*60*60)
	assert.Equal(t, "19 June 2026", formatBillingDate(timestamp, ahead))

	// UTC renders the underlying date as-is.
	assert.Equal(t, "19 June 2026", formatBillingDate(timestamp, time.UTC))
}
