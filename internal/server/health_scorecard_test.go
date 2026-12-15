package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFinancialHealthScorecardAsOf_InvestableVsTotalAndRatios(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	entries := []posting.Posting{
		// Liquid checking: 300k
		{ID: 1, Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(300000), Amount: decimal.NewFromInt(300000), Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		// Investable equity: 1,200k
		{ID: 2, Account: "Assets:Equity:Index", Commodity: "INR", Quantity: decimal.NewFromInt(1200000), Amount: decimal.NewFromInt(1200000), Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		// Primary residence (excluded from investable NW!): 5,000k
		{ID: 3, Account: "Assets:RealEstate:Home", Commodity: "INR", Quantity: decimal.NewFromInt(5000000), Amount: decimal.NewFromInt(5000000), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		// Home loan liability: -1,000k
		{ID: 4, Account: "Liabilities:HomeLoan", Commodity: "INR", Quantity: decimal.NewFromInt(-1000000), Amount: decimal.NewFromInt(-1000000), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		// Annual salary income: 1,200k
		{ID: 5, Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-1200000), Amount: decimal.NewFromInt(-1200000), Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		// Passive dividend income: 60k
		{ID: 6, Account: "Income:Dividend:Index", Commodity: "INR", Quantity: decimal.NewFromInt(-60000), Amount: decimal.NewFromInt(-60000), Date: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
		// Essential expenses (Rent + Groceries): 360k -> 30k/mo -> 300k liquid = 10.0 months emergency runway!
		{ID: 7, Account: "Expenses:Rent", Commodity: "INR", Quantity: decimal.NewFromInt(240000), Amount: decimal.NewFromInt(240000), Date: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 8, Account: "Expenses:Groceries", Commodity: "INR", Quantity: decimal.NewFromInt(120000), Amount: decimal.NewFromInt(120000), Date: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		// Discretionary expenses (Travel): 240k
		{ID: 9, Account: "Expenses:Travel", Commodity: "INR", Quantity: decimal.NewFromInt(240000), Amount: decimal.NewFromInt(240000), Date: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)},
	}
	for i := range entries {
		require.NoError(t, db.Create(&entries[i]).Error)
	}

	sc := GetFinancialHealthScorecardAsOf(db, asOf)
	// Total NW = (300k + 1200k + 5000k) - 1000k = 5,500k
	assert.True(t, sc.TotalNetworth.Equal(decimal.NewFromInt(5500000)))
	// Investable NW = (300k + 1200k) - 1000k = 500k (excludes 5,000k home!)
	assert.True(t, sc.InvestableNetworth.Equal(decimal.NewFromInt(500000)))
	assert.True(t, sc.IlliquidAssets.Equal(decimal.NewFromInt(5000000)))
	// Emergency runway = 300k / 30k = 10.0 months
	assert.True(t, sc.EmergencyFundMonths.Equal(decimal.NewFromInt(10)))
	// Passive income coverage = 60k / 360k = 16.7%
	assert.True(t, sc.PassiveIncomeCoveragePct.Equal(decimal.NewFromFloat(16.7)))
	assert.Greater(t, sc.HealthScore, 50)
	assert.Len(t, sc.Signals, 4)
}

func TestGetFinancialHealthScorecardAsOf_RefundsAndZeroAssetDebt(t *testing.T) {
	db := openTestDB(t)
	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	entries := []posting.Posting{
		// Zero assets, ₹500k liability -> Debt-to-Asset should be 100% (action), NOT 0% (strong)
		{ID: 1, Account: "Liabilities:Loan", Commodity: "INR", Quantity: decimal.NewFromInt(-500000), Amount: decimal.NewFromInt(-500000), Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		// Expense + refund
		{ID: 2, Account: "Expenses:Travel", Commodity: "INR", Quantity: decimal.NewFromInt(10000), Amount: decimal.NewFromInt(10000), Date: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 3, Account: "Expenses:Travel", Commodity: "INR", Quantity: decimal.NewFromInt(-4000), Amount: decimal.NewFromInt(-4000), Date: time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)},
	}
	for i := range entries {
		require.NoError(t, db.Create(&entries[i]).Error)
	}

	sc := GetFinancialHealthScorecardAsOf(db, asOf)
	assert.True(t, sc.AnnualDiscretionaryExpenses.Equal(decimal.NewFromInt(6000)))
	assert.True(t, sc.DebtToAssetPct.Equal(decimal.NewFromInt(100)))
	assert.Equal(t, "action", sc.Signals[2].Status)
}

func TestGetFinancialHealthScorecardAsOf_AfterTaxSavingsRate(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]posting.Posting{
		// Gross salary 1,000,000; tax 200,000 -> after-tax income 800,000
		{ID: 1, Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-1000000), Amount: decimal.NewFromInt(-1000000), Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 2, Account: "Expenses:Tax:IncomeTax", Commodity: "INR", Quantity: decimal.NewFromInt(200000), Amount: decimal.NewFromInt(200000), Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		// Living expenses 400,000 -> savings = 800k - 400k = 400k -> 50.0% after-tax savings rate
		{ID: 3, Account: "Expenses:Rent", Commodity: "INR", Quantity: decimal.NewFromInt(400000), Amount: decimal.NewFromInt(400000), Date: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
	}).Error)

	sc := GetFinancialHealthScorecardAsOf(db, asOf)
	assert.True(t, sc.SavingsPct.Equal(decimal.NewFromInt(50)), "expected 50%% after-tax savings rate, got %s", sc.SavingsPct)
}

func TestSnapshotPolicy_CalendarDateRollover_AndDoctorExchangePriceMissing(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	utils.SetNow("2026-06-01")
	defer utils.UnsetNow()
	require.NoError(t, setSnapshotDirty(db, snapshotKindDashboard, false))
	assert.False(t, isSnapshotDirty(db, snapshotKindDashboard))

	// Next day -> snapshot should automatically be marked dirty
	utils.SetNow("2026-06-02")
	assert.True(t, isSnapshotDirty(db, snapshotKindDashboard))

	// Doctor ExchangePriceMissing should flag commodity with no price in DB
	require.NoError(t, db.Create(&posting.Posting{
		ID: 1, Account: "Assets:Stocks:XYZ", Commodity: "XYZ", Quantity: decimal.NewFromInt(10), Amount: decimal.NewFromInt(1000), Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}).Error)
	findings := evaluateExchangePriceMissing(db)
	require.Len(t, findings, 1)
	assert.Equal(t, "exchange_price_missing:XYZ", findings[0].ID)
}
