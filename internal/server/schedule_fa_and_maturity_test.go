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

func TestGetScheduleFA_PeakClosingProceedsAndDividends(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: AAPL
    type: stock
    price:
      provider: com-yahoo
      code: AAPL
`), ""))
	db := openTestDB(t)
	cache.Clear()

	// FX rate USD -> INR = 84
	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "USD", QuoteCommodity: "INR", Value: decimal.NewFromInt(84), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{CommodityName: "AAPL", QuoteCommodity: "USD", Value: decimal.NewFromInt(200), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{CommodityName: "AAPL", QuoteCommodity: "USD", Value: decimal.NewFromInt(250), Date: time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)}, // Peak!
		{CommodityName: "AAPL", QuoteCommodity: "USD", Value: decimal.NewFromInt(220), Date: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		// Held 10 AAPL from 2024
		{ID: 1, Account: "Assets:US:Stocks:AAPL", Commodity: "AAPL", Quantity: decimal.NewFromInt(10), Amount: decimal.NewFromInt(150000), Date: time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)},
		// Sold 2 AAPL in Oct 2025
		{ID: 2, Account: "Assets:US:Stocks:AAPL", Commodity: "AAPL", Quantity: decimal.NewFromInt(-2), Amount: decimal.NewFromInt(-38000), Date: time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)},
		// Dividend in Aug 2025
		{ID: 3, Account: "Income:Dividend:AAPL", Commodity: "INR", Quantity: decimal.NewFromInt(-4200), Amount: decimal.NewFromInt(-4200), Date: time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC)},
	}).Error)

	res := GetScheduleFA(db, 2025, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	assert.Equal(t, 2025, res.CalendarYear)
	require.Len(t, res.Entries, 1)
	e := res.Entries[0]
	assert.Equal(t, "AAPL", e.Commodity)
	assert.Equal(t, "USD", e.SourceCurrency)
	assert.Equal(t, "2024-05-01", e.FirstAcquiredDate)
	// Peak on 2025-06-15: 10 * 250 * 84 = 210,000
	assert.Equal(t, "2025-06-15", e.PeakDate)
	assert.True(t, e.PeakValue.Equal(decimal.NewFromInt(210000)), "expected peak 210000, got %s", e.PeakValue)
	// Closing on 2025-12-31: 8 * 220 * 84 = 147,840
	assert.True(t, e.ClosingValue.Equal(decimal.NewFromInt(147840)), "expected closing 147840, got %s", e.ClosingValue)
	assert.True(t, e.GrossProceeds.Equal(decimal.NewFromInt(38000)))
	assert.True(t, e.GrossDividends.Equal(decimal.NewFromInt(4200)))
	// Initial value uses FIFO cost basis of pre-year open lots (150,000)
	assert.True(t, e.InitialValue.Equal(decimal.NewFromInt(150000)), "expected FIFO initial value 150000, got %s", e.InitialValue)
}

func TestGetScheduleFA_ForeignCurrencyCashIncluded_BaseExcluded(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
currencies:
  - USD
`), ""))
	db := openTestDB(t)
	cache.Clear()

	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "USD", QuoteCommodity: "INR", Value: decimal.NewFromInt(85), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		// Base currency INR cash should be excluded
		{ID: 1, Account: "Assets:Checking:India", Commodity: "INR", Quantity: decimal.NewFromInt(50000), Amount: decimal.NewFromInt(50000), Date: time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)},
		// Foreign currency USD cash should be included
		{ID: 2, Account: "Assets:Checking:US_Bank", Commodity: "USD", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(85000), Date: time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)},
	}).Error)

	res := GetScheduleFA(db, 2025, time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC))
	require.Len(t, res.Entries, 1)
	assert.Equal(t, "USD", res.Entries[0].Commodity)
	assert.Equal(t, "USD", res.Entries[0].SourceCurrency)
	assert.True(t, res.Entries[0].ClosingValue.Equal(decimal.NewFromInt(85000)))
}

func TestGetMaturityAndFeesAsOf(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
checking_accounts:
  - Assets:Checking:*
accounts:
  - name: Assets:FixedIncome:HDFC_FD
    maturity_date: "2026-07-10"
    interest_rate: 7.25
commodities:
  - name: ACTIVE_MF
    type: mutualfund
    expense_ratio: 1.5
    price:
      provider: in-mfapi
      code: "100001"
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&price.Price{
		CommodityName: "ACTIVE_MF", QuoteCommodity: "INR", Value: decimal.NewFromInt(100), Date: asOf,
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		{ID: 1, Account: "Assets:FixedIncome:HDFC_FD", Commodity: "INR", Quantity: decimal.NewFromInt(200000), Amount: decimal.NewFromInt(200000), Date: time.Date(2025, 7, 10, 0, 0, 0, 0, time.UTC)},
		{ID: 2, Account: "Assets:Equity:ActiveMF", Commodity: "ACTIVE_MF", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(80000), Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 3, Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(100000), Amount: decimal.NewFromInt(100000), Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 4, Account: "Income:Interest:HDFC_FD", Commodity: "INR", Quantity: decimal.NewFromInt(-14000), Amount: decimal.NewFromInt(-14000), Date: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)},
	}).Error)

	res := GetMaturityAndFeesAsOf(db, asOf)
	require.Len(t, res.MaturityLadder, 1)
	assert.Equal(t, "maturing_soon", res.MaturityLadder[0].Status)
	assert.Equal(t, 39, res.MaturityLadder[0].DaysRemaining)

	require.Len(t, res.FeeDragItems, 1)
	// 1000 * 100 = 100,000 * 1.5% = 1500/yr
	assert.True(t, res.TotalAnnualFee.Equal(decimal.NewFromInt(1500)))
	assert.True(t, res.IdleCashBalance.Equal(decimal.NewFromInt(100000)))
	assert.True(t, res.EstIdleCashDragYr.Equal(decimal.NewFromInt(3500)))
	assert.True(t, res.TTMPassiveIncome.Equal(decimal.NewFromInt(14000)))
	assert.True(t, res.PassiveYieldOnCost.GreaterThan(decimal.Zero))
}
