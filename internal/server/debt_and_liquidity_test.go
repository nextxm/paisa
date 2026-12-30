package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetDebtPayoffAsOf_AvalancheVsSnowballAndCCUtilization(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
accounts:
  - name: Liabilities:CarLoan
    interest_rate: 9.0
    min_payment: 5000
  - name: Liabilities:CreditCard:HDFC
    interest_rate: 36.0
    min_payment: 3000
credit_cards:
  - account: Liabilities:CreditCard:HDFC
    credit_limit: 100000
    statement_end_day: 15
    due_day: 5
    network: visa
    number: "4242"
    expiration_date: "2029-12-31"
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		// Smaller balance, lower APR
		{ID: 1, Account: "Liabilities:CarLoan", Commodity: "INR", Quantity: decimal.NewFromInt(-40000), Amount: decimal.NewFromInt(-40000), Date: asOf},
		// Larger balance, much higher APR (36%), 60% CC utilization (>30% alert!)
		{ID: 2, Account: "Liabilities:CreditCard:HDFC", Commodity: "INR", Quantity: decimal.NewFromInt(-60000), Amount: decimal.NewFromInt(-60000), Date: asOf},
	}).Error)

	res := GetDebtPayoffAsOf(db, 5000, 12.0, asOf)
	assert.True(t, res.TotalDebt.Equal(decimal.NewFromInt(100000)))
	// Avalanche targets 36% CC first, saving more interest than Snowball (which targets 40k 9% car loan first)
	assert.True(t, res.Avalanche.TotalInterest.LessThan(res.Snowball.TotalInterest), "avalanche %s should beat snowball %s", res.Avalanche.TotalInterest, res.Snowball.TotalInterest)
	assert.True(t, res.Avalanche.InterestSavedVsBaseline.GreaterThan(decimal.Zero))
	require.NotNil(t, res.PrepayVsInvest)
	assert.Equal(t, "prepay", res.PrepayVsInvest.Recommendation)

	require.Len(t, res.CreditCardUtilization, 1)
	assert.True(t, res.CreditCardUtilization[0].HighUtilization)
	assert.True(t, res.CreditCardUtilization[0].UtilizationPct.Equal(decimal.NewFromInt(60)))
}

func TestGetLiquidityForecastAsOf_ProjectsRecurringAndFlagsOverdraft(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		// Starting checking balance: 50,000
		{ID: 1, TransactionID: "t0", Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(110000), Amount: decimal.NewFromInt(110000), Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		// Recurring monthly rent of 30,000 (Apr 15, May 15 -> next Jun 15, Jul 15, Aug 14 -> drains 50k!)
		{ID: 2, TransactionID: "t1", Payee: "Landlord Rent", Account: "Expenses:Rent", Commodity: "INR", Quantity: decimal.NewFromInt(30000), Amount: decimal.NewFromInt(30000), TagRecurring: "rent", Date: time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)},
		{ID: 3, TransactionID: "t1", Payee: "Landlord Rent", Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(-30000), Amount: decimal.NewFromInt(-30000), TagRecurring: "rent", Date: time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)},
		{ID: 4, TransactionID: "t2", Payee: "Landlord Rent", Account: "Expenses:Rent", Commodity: "INR", Quantity: decimal.NewFromInt(30000), Amount: decimal.NewFromInt(30000), TagRecurring: "rent", Date: time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)},
		{ID: 5, TransactionID: "t2", Payee: "Landlord Rent", Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(-30000), Amount: decimal.NewFromInt(-30000), TagRecurring: "rent", Date: time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)},
	}).Error)

	fc := GetLiquidityForecastAsOf(db, 90, asOf)
	assert.True(t, fc.StartingLiquid.Equal(decimal.NewFromInt(50000)))
	assert.GreaterOrEqual(t, len(fc.Events), 2)
	// After 1st rent (Jun 14): 20k; after 2nd rent (Jul 14): -10k -> OverdraftRisk = true!
	assert.True(t, fc.OverdraftRisk)
	assert.True(t, fc.LowestBalance.IsNegative())
}

func TestGetLiquidityForecastAsOf_HorizonClampingAndInactiveExclusion(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		ID:            10,
		TransactionID: "liq-1",
		Account:       "Assets:Checking:Bank",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(25000),
		Amount:        decimal.NewFromInt(25000),
		Date:          time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}).Error)

	// horizonDays <= 0 defaults to 90; > 180 clamps to 180
	defaultHorizon := GetLiquidityForecastAsOf(db, 0, asOf)
	assert.Equal(t, 90, defaultHorizon.HorizonDays)
	assert.True(t, defaultHorizon.StartingLiquid.Equal(decimal.NewFromInt(25000)))
	assert.False(t, defaultHorizon.OverdraftRisk)

	clampedHorizon := GetLiquidityForecastAsOf(db, 365, asOf)
	assert.Equal(t, 180, clampedHorizon.HorizonDays)
}

func TestGetDebtPayoffAsOf_NonConvergentMinPayment(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
accounts:
  - name: Liabilities:CreditCard:HighAPR
    interest_rate: 36.0
    min_payment: 100
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		ID:            1,
		TransactionID: "cc-1",
		Account:       "Liabilities:CreditCard:HighAPR",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(-100000),
		Amount:        decimal.NewFromInt(-100000),
		Date:          asOf,
	}).Error)

	// Monthly interest is 3000 > min_payment 100, so it cannot converge
	res := GetDebtPayoffAsOf(db, 0, 12.0, asOf)
	assert.Equal(t, -1, res.Avalanche.MonthsToPayoff)
	assert.Equal(t, "", res.Avalanche.PayoffDate)
}

func TestGetLiquidityForecastAsOf_NoDoubleCountUnpaidCC(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
credit_cards:
  - account: Liabilities:CreditCard:HDFC
    credit_limit: 100000
    statement_end_day: 15
    due_day: 5
    network: visa
    number: "4242"
    expiration_date: "2029-12-31"
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{ID: 1, TransactionID: "chk", Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(50000), Amount: decimal.NewFromInt(50000), Date: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
		// Cycle 2026-05 (statement end May 15, due Jun 5): 10,000
		{ID: 2, TransactionID: "cc1", Account: "Liabilities:CreditCard:HDFC", Commodity: "INR", Quantity: decimal.NewFromInt(-10000), Amount: decimal.NewFromInt(-10000), Date: time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)},
		// Cycle 2026-06 (statement end Jun 15, due Jul 5): +5,000 (cumulative 15,000)
		{ID: 3, TransactionID: "cc2", Account: "Liabilities:CreditCard:HDFC", Commodity: "INR", Quantity: decimal.NewFromInt(-5000), Amount: decimal.NewFromInt(-5000), Date: time.Date(2026, 5, 25, 0, 0, 0, 0, time.UTC)},
	}).Error)

	fc := GetLiquidityForecastAsOf(db, 90, asOf)
	ccOutflow := decimal.Zero
	for _, ev := range fc.Events {
		if ev.Source == "credit_card" {
			ccOutflow = ccOutflow.Add(ev.Amount.Abs())
		}
	}
	assert.True(t, ccOutflow.Equal(decimal.NewFromInt(15000)), "expected incremental CC outflows totaling 15000, got %s", ccOutflow)
}
