package simulator

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimulator_ZeroInflationGoalAndPostFIREWithdrawal(t *testing.T) {
	ClearCache()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Zero-return deterministic simulation starting already at FIRE (NW 10,000,000 >= target 25 * 400,000)
	// Month 0 reaches FIRE; subsequent months stop 50k contrib and withdraw 400k/12 expenses.
	res := Run(SimulationConfig{
		Iterations:       10,
		MonthsToProject:  12,
		StartDate:        start,
		CurrentNetworth:  decimal.NewFromInt(10000000),
		MonthlyContrib:   decimal.NewFromInt(50000),
		ExpectedReturn:   decimal.Zero,
		ReturnVolatility: decimal.Zero,
		InflationRate:    decimal.Zero,
		SWR:              decimal.NewFromInt(4),
		AnnualExpenses:   decimal.NewFromInt(400000),
		Goals: []GoalCashflow{
			{
				GoalID:           "fixed-goal",
				Name:             "Fixed Goal",
				Month:            6,
				Amount:           decimal.NewFromInt(100000),
				InflationRate:    decimal.Zero,
				HasInflationRate: true,
			},
		},
	})

	require.NotEmpty(t, res.Bands["p50"])
	final := res.Bands["p50"][len(res.Bands["p50"])-1].BalanceAmount
	// Should be less than start (withdrawals + goal, no post-FIRE contributions)
	assert.True(t, final.LessThan(decimal.NewFromInt(10000000)), "expected post-FIRE balance < 10M, got %s", final)
	require.Len(t, res.GoalProbabilities, 1)
	assert.Equal(t, 1.0, res.GoalProbabilities[0].Probability)
}
