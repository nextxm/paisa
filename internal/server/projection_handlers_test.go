package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetProjectionDrawdown_WithAndWithoutImpact(t *testing.T) {
	orig := config.GetConfig()
	yaml := `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
`
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
	utils.SetNow("2024-06-01")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "pr-1",
		Date:          time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		Account:       "Assets:Checking:SBI",
		Commodity:     "INR",
		Amount:        decimal.NewFromInt(500000),
		Quantity:      decimal.NewFromInt(500000),
		AmountNum:     500000,
		QuantityNum:   500000,
	}).Error)

	noImpact := GetProjectionDrawdown(db, DrawdownRequest{
		Amount:                  100000,
		IncludeProjectionImpact: false,
	})
	assert.Contains(t, noImpact, "drawdown")
	assert.NotContains(t, noImpact, "impact")

	withImpact := GetProjectionDrawdown(db, DrawdownRequest{
		Amount:                  100000,
		IncludeProjectionImpact: true,
		Baseline: SimulateRequest{
			Iterations:      50,
			MonthsToProject: 24,
		},
	})
	impact, ok := withImpact["impact"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, impact, "drawdown_outflow")
	assert.Contains(t, impact, "baseline")
	assert.Contains(t, impact, "post_drawdown")
	assert.Contains(t, impact, "delta")
}

func TestGetProjectionWhatIf_ComparesScenarios(t *testing.T) {
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ndefault_currency: INR\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
	utils.SetNow("2024-06-01")
	defer utils.UnsetNow()

	db := openTestDB(t)
	contrib := 25000.0
	ret := 0.12
	res := GetProjectionWhatIf(db, WhatIfRequest{
		Baseline: SimulateRequest{
			Iterations:      50,
			MonthsToProject: 24,
		},
		Scenarios: []WhatIfScenarioRequest{
			{Name: "Higher Savings", Overrides: SimulateRequest{MonthlyContrib: &contrib}},
			{Name: "Higher Return", Overrides: SimulateRequest{ExpectedReturn: &ret}},
		},
	})

	assert.Contains(t, res, "baseline")
	scenarios, ok := res["scenarios"].([]projectionWhatIfScenario)
	require.True(t, ok)
	require.Len(t, scenarios, 2)
	assert.Equal(t, "Higher Savings", scenarios[0].Name)
	assert.Equal(t, "Higher Return", scenarios[1].Name)
}
