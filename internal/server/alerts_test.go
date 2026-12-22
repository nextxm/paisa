package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAlertsAsOf_AggregatesPriceAndHealth(t *testing.T) {
	db := openTestDB(t)

	// Seed a failed price health entry
	healthPayload, err := json.Marshal(map[string]model.PriceSyncHealthEntry{
		"AAPL": {
			Commodity: "AAPL",
			Provider:  "yahoo",
			Status:    "error",
			Error:     "timeout",
		},
	})
	require.NoError(t, err)
	require.NoError(t, metadata.Set(db, model.PriceSyncHealthKey, string(healthPayload)))

	// Seed a negative balance posting so Doctor triggers a fix finding
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-neg",
		Date:          time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Account:       "Assets:Checking",
		Commodity:     config.GetConfig().DefaultCurrency,
		Quantity:      decimal.NewFromInt(-500),
		Amount:        decimal.NewFromInt(-500),
		MarketAmount:  decimal.NewFromInt(-500),
	}).Error)

	res := GetAlertsAsOf(db, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	assert.GreaterOrEqual(t, res.Counts.Total, 2)
	assert.GreaterOrEqual(t, res.Counts.Critical, 2)

	ids := make([]string, 0, len(res.Alerts))
	for _, a := range res.Alerts {
		ids = append(ids, a.ID)
	}
	assert.Contains(t, ids, "price_sync_health")
	assert.Contains(t, ids, "ledger_doctor_findings")
}

func TestGetAlertsAsOf_IncludesPendingAndRespectsNotificationConfig(t *testing.T) {
	db := openTestDB(t)

	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-pend",
		Date:          time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		Account:       "Expenses:Food",
		Commodity:     config.GetConfig().DefaultCurrency,
		Quantity:      decimal.NewFromInt(250),
		Amount:        decimal.NewFromInt(250),
		MarketAmount:  decimal.NewFromInt(250),
		Status:        "pending",
	}).Error)

	res := GetAlertsAsOf(db, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	foundPending := false
	for _, a := range res.Alerts {
		if a.ID == "pending_postings" {
			foundPending = true
		}
	}
	assert.True(t, foundPending, "expected pending_postings alert when pending posting exists")

	// Disable pending notifications in config and verify it is suppressed
	prev := config.GetConfig()
	yamlCfg := []byte("journal_path: /tmp/test.ledger\ndb_path: /tmp/test.db\nnotifications:\n  pending: false\n")
	require.NoError(t, config.LoadConfig(yamlCfg, ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+prev.JournalPath+"\ndb_path: "+prev.DBPath+"\n"), "")
	})

	res2 := GetAlertsAsOf(db, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	for _, a := range res2.Alerts {
		assert.NotEqual(t, "pending_postings", a.ID)
	}
}
