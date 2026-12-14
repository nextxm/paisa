package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeRiskMetrics_DrawdownVolatilityAndRolling(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	// Build a 400-day series: rallies to 120 on day 100, drops 25% to 90 on day 150, recovers to 132 by day 400
	timeline := make([]Networth, 0, 401)
	for d := 0; d <= 400; d++ {
		var val float64
		switch {
		case d <= 100:
			val = 100.0 + 0.20*float64(d) // 100 -> 120
		case d <= 150:
			val = 120.0 - 0.60*float64(d-100) // 120 -> 90 (-25% DD)
		default:
			val = 90.0 + 0.168*float64(d-150) // 90 -> 132
		}
		timeline = append(timeline, Networth{
			Date:                start.AddDate(0, 0, d),
			BalanceAmount:       decimal.NewFromFloat(val),
			NetInvestmentAmount: decimal.NewFromInt(100),
		})
	}

	rm := computeRiskMetrics(timeline, 6.0)
	require.NotNil(t, rm)
	assert.True(t, rm.MaxDrawdownPct.LessThanOrEqual(decimal.NewFromFloat(-24.5)), "expected max DD ~ -25%%, got %s", rm.MaxDrawdownPct)
	assert.False(t, rm.InDrawdown)
	assert.Greater(t, rm.RecoveryDays, 50)
	assert.True(t, rm.VolatilityPct.GreaterThan(decimal.Zero))
	require.NotNil(t, rm.Rolling1YPct)
	assert.True(t, rm.Rolling1YPct.GreaterThan(decimal.Zero))
	assert.Nil(t, rm.Rolling3YPct)
}

func TestPortfolio_DirectStocksConcentrationAndAssetLocation(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: HDFCBANK
    type: stock
    price:
      provider: com-yahoo
      code: HDFCBANK.NS
  - name: INFY
    type: stock
    price:
      provider: com-yahoo
      code: INFY.NS
`), ""))
	db := openTestDB(t)
	cache.Clear()
	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "HDFCBANK", QuoteCommodity: "INR", Value: decimal.NewFromInt(1600), Date: asOf},
		{CommodityName: "INFY", QuoteCommodity: "INR", Value: decimal.NewFromInt(1500), Date: asOf},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		{ID: 1, Account: "Assets:Equity:Direct:HDFCBANK", Commodity: "HDFCBANK", Quantity: decimal.NewFromInt(50), Amount: decimal.NewFromInt(70000), Date: asOf},
		{ID: 2, Account: "Assets:Equity:Direct:INFY", Commodity: "INFY", Quantity: decimal.NewFromInt(10), Amount: decimal.NewFromInt(14000), Date: asOf},
		{ID: 3, Account: "Assets:Retirement:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(50000), Amount: decimal.NewFromInt(50000), Date: asOf},
		{ID: 4, Account: "Assets:Retirement:NPS", Commodity: "INR", Quantity: decimal.NewFromInt(30000), Amount: decimal.NewFromInt(30000), Date: asOf},
	}).Error)

	groups := GetAccountPortfolioAllocationAsOf(db, "Assets", asOf)
	assert.Contains(t, groups.Commomdities, "HDFCBANK")
	assert.Contains(t, groups.Commomdities, "INFY")
	// HDFCBANK is 80k out of 95k direct equity -> >80% single issuer concentration warning
	require.NotEmpty(t, groups.ConcentrationWarnings)
	assert.Equal(t, "single_issuer", groups.ConcentrationWarnings[0].Kind)
	assert.Equal(t, "HDFCBANK", groups.ConcentrationWarnings[0].Name)

	// Asset Location should detect taxable, tax_deferred (NPS), and tax_exempt (PPF)
	require.Len(t, groups.AssetLocation, 3)
}

func TestRollupPortfolioAggregate_ZeroTotalDoesNotPanic(t *testing.T) {
	dim := PortfolioDimension{
		FilterFn:   func(b CommodityBreakdown, _ int) bool { return true },
		GroupFn:    func(b CommodityBreakdown) string { return "Equity" },
		SubGroupFn: func(b CommodityBreakdown) string { return "Direct" },
	}
	cbs := []CommodityBreakdown{
		{CommodityName: "INFY", Amount: decimal.Zero},
	}
	assert.NotPanics(t, func() {
		res := rollupPortfolioAggregate(dim, cbs)
		require.Len(t, res, 1)
		assert.True(t, res[0].Percentage.IsZero())
	})
}

func TestScenarioOverridesToMap_PreservesExplicitZero(t *testing.T) {
	zero := 0.0
	m := scenarioOverridesToMap(SimulateRequest{MonthlyContrib: &zero, ContribGrowthPct: &zero})
	v, ok := m["monthly_contribution"]
	require.True(t, ok)
	assert.True(t, v.IsZero())
	g, ok := m["contribution_growth_rate"]
	require.True(t, ok)
	assert.True(t, g.IsZero())
}
