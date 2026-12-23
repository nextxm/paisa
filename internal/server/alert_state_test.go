package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyAlertStateAction(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	expired := now.Add(-1 * time.Hour).Format(time.RFC3339)
	future := now.Add(24 * time.Hour).Format(time.RFC3339)

	initial := map[string]AlertState{
		"old_snooze": {SnoozedUntil: expired},
		"keep_me":    {SnoozedUntil: future},
	}

	// Dismiss prunes expired snoozes and marks target dismissed.
	states, errMsg := applyAlertStateAction(initial, AlertStateRequest{Action: "dismiss", ID: "budget_pacing"}, now)
	require.Empty(t, errMsg)
	assert.NotContains(t, states, "old_snooze")
	assert.Contains(t, states, "keep_me")
	assert.True(t, states["budget_pacing"].Dismissed)

	// Snooze defaults to 7 days.
	states, errMsg = applyAlertStateAction(states, AlertStateRequest{Action: "snooze", ID: "price_sync_health"}, now)
	require.Empty(t, errMsg)
	assert.Equal(t, now.AddDate(0, 0, 7).Format(time.RFC3339), states["price_sync_health"].SnoozedUntil)

	// Restore removes the target alert state.
	states, errMsg = applyAlertStateAction(states, AlertStateRequest{Action: "restore", ID: "budget_pacing"}, now)
	require.Empty(t, errMsg)
	assert.NotContains(t, states, "budget_pacing")

	// Dismiss all marks multiple IDs.
	states, errMsg = applyAlertStateAction(states, AlertStateRequest{Action: "dismiss_all", IDs: []string{"a", "b"}}, now)
	require.Empty(t, errMsg)
	assert.True(t, states["a"].Dismissed)
	assert.True(t, states["b"].Dismissed)

	// Invalid action returns an error message.
	_, errMsg = applyAlertStateAction(states, AlertStateRequest{Action: "bogus"}, now)
	assert.NotEmpty(t, errMsg)

	// Clear all wipes all states.
	states, errMsg = applyAlertStateAction(states, AlertStateRequest{Action: "clear_all"}, now)
	require.Empty(t, errMsg)
	assert.Empty(t, states)
}
