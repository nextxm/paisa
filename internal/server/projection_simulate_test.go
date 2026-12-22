package server

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestBuildProjectionSimulationConfig_AnnualExpensesOverride(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	override := 480000.0
	_, cfg, _ := buildProjectionSimulationConfig(db, SimulateRequest{
		AnnualExpenses: &override,
	})
	assert.True(t, cfg.AnnualExpenses.Equal(decimal.NewFromFloat(override)))
}
