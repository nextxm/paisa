package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeIndiaRegimeComparison(t *testing.T) {
	// ₹20L ordinary income with ₹2L deductions: New Regime should beat Old Regime
	comp := computeIndiaRegimeComparison(decimal.NewFromInt(2000000), decimal.NewFromInt(200000))
	assert.Equal(t, "new", comp.RecommendedRegime)
	assert.True(t, comp.NewRegimeTax.LessThan(comp.OldRegimeTax))
	assert.True(t, comp.TaxSavings.GreaterThan(decimal.Zero))
	assert.True(t, comp.BreakevenDeductions.GreaterThan(decimal.NewFromInt(200000)))

	// ₹10L ordinary income -> New Regime tax is 0 under Sec 87A rebate (<= ₹12L taxable)
	compRebate := computeIndiaRegimeComparison(decimal.NewFromInt(1000000), decimal.Zero)
	assert.True(t, compRebate.NewRegimeTax.IsZero())
	assert.Equal(t, "new", compRebate.RecommendedRegime)

	// Sec 87A marginal relief: ₹12,85,000 gross -> ₹12,10,000 taxable (₹10,000 over ₹12L)
	// Without marginal relief, slab tax is ₹61,500; with marginal relief it is capped at ₹10,000 + 4% cess = ₹10,400
	marginalTax := computeIndiaNewRegimeTax(decimal.NewFromInt(1285000))
	assert.True(t, marginalTax.Equal(decimal.NewFromInt(10400)), "expected 10400 with marginal relief, got %s", marginalTax.String())

	// Non-salaried income (salary=0) should not receive the ₹75k salaried standard deduction:
	// ₹12,10,000 interest/business income -> taxable ₹12,10,000 -> ₹10,400 tax (with marginal relief), not ₹0
	nonSalariedTax := computeIndiaNewRegimeTax(decimal.NewFromInt(1210000), decimal.Zero)
	assert.True(t, nonSalariedTax.Equal(decimal.NewFromInt(10400)), "expected 10400 for non-salaried 12.1L, got %s", nonSalariedTax.String())
}

func TestGetTaxPlanningSummary_AdvanceTaxAndBuckets(t *testing.T) {
	db := openTestDB(t)
	asOf := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) // 14 days before Dec 15 Q3 due date

	entries := []posting.Posting{
		// Salary income in FY 2026-27
		{
			ID:        1,
			Account:   "Income:Salary",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(-1800000),
			Amount:    decimal.NewFromInt(-1800000),
			Date:      time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		},
		// Dividend income
		{
			ID:        2,
			Account:   "Income:Dividend:INFY",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(-50000),
			Amount:    decimal.NewFromInt(-50000),
			Date:      time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC),
		},
		// TDS paid in June
		{
			ID:        3,
			Account:   "Expenses:Tax:TDS",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(60000),
			Amount:    decimal.NewFromInt(60000),
			Date:      time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC),
		},
		// Auto-detected 80C PPF contribution
		{
			ID:        4,
			Account:   "Assets:Retirement:PPF",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(100000),
			Amount:    decimal.NewFromInt(100000),
			Date:      time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
		},
		// Auto-detected 80CCD(1B) NPS contribution
		{
			ID:        5,
			Account:   "Assets:Retirement:NPS",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(50000),
			Amount:    decimal.NewFromInt(50000),
			Date:      time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC),
		},
	}
	for i := range entries {
		require.NoError(t, db.Create(&entries[i]).Error)
	}

	res := GetTaxPlanningSummary(db, "2026-27", asOf)
	assert.Equal(t, "2026-27", res.FY)
	assert.True(t, res.OtherOrdinaryIncome.Equal(decimal.NewFromInt(1800000)))
	assert.True(t, res.DividendAndInterestIncome.Equal(decimal.NewFromInt(50000)))
	assert.True(t, res.TaxAlreadyPaid.Equal(decimal.NewFromInt(60000)))
	assert.True(t, res.TotalEstimatedTax.GreaterThan(decimal.NewFromInt(60000)))
	assert.Len(t, res.AdvanceTaxSchedule, 4)
	assert.Equal(t, "paid", res.AdvanceTaxSchedule[0].Status)     // Q1 15% covered by 60k TDS
	assert.Equal(t, "due_soon", res.AdvanceTaxSchedule[2].Status) // Q3 Dec 15 within 21d

	// Verify auto-detected 80C (100k / 150k) and NPS (50k / 50k)
	require.Len(t, res.Buckets, 3)
	assert.Equal(t, "80C", res.Buckets[0].Code)
	assert.True(t, res.Buckets[0].Contributed.Equal(decimal.NewFromInt(100000)))
	assert.True(t, res.Buckets[0].Remaining.Equal(decimal.NewFromInt(50000)))
	assert.Equal(t, "80CCD(1B)", res.Buckets[1].Code)
	assert.True(t, res.Buckets[1].Remaining.IsZero())
}

func TestComputeIndiaNewRegimeTaxForFY_AndTimezoneBoundary_AndExemptInterest(t *testing.T) {
	// FY 2024-25: ₹75k std ded, 0-3-7-10-12-15L slabs, ₹7L rebate
	// ₹10,00,000 salary -> ₹9,25,000 taxable -> 0-3L(0) + 3-7L(20k) + 7-9.25L(22.5k) = 42,500 + 4% = 44,200
	fy24Tax := computeIndiaNewRegimeTaxForFY(decimal.NewFromInt(1000000), 2024, decimal.NewFromInt(1000000))
	assert.True(t, fy24Tax.Equal(decimal.NewFromInt(44200)), "expected 44200 for FY24-25 10L salary, got %s", fy24Tax)

	// Same ₹10L salary in FY 2025-26 is ₹0 due to ₹12L Sec 87A rebate
	fy25Tax := computeIndiaNewRegimeTaxForFY(decimal.NewFromInt(1000000), 2025, decimal.NewFromInt(1000000))
	assert.True(t, fy25Tax.IsZero())

	// IST timezone boundary: 2025-03-31 20:00 UTC is 2025-04-01 01:30 IST (belongs to FY 2025-26)
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: Asia/Kolkata
default_currency: INR
`), ""))
	db := openTestDB(t)
	istMidnight := time.Date(2025, 4, 1, 1, 30, 0, 0, config.TimeZone())
	require.NoError(t, db.Create(&[]posting.Posting{
		{ID: 1, Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-100000), Amount: decimal.NewFromInt(-100000), Date: istMidnight},
		// Exempt PPF interest should NOT appear in DividendAndInterestIncome or 80C bucket contributions
		{ID: 2, Account: "Income:Interest:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(-15000), Amount: decimal.NewFromInt(-15000), Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), TransactionID: "99"},
		{ID: 3, Account: "Assets:Retirement:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(15000), Amount: decimal.NewFromInt(15000), Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), TransactionID: "99"},
	}).Error)

	res := GetTaxPlanningSummary(db, "2025-26", time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC))
	assert.True(t, res.OtherOrdinaryIncome.Equal(decimal.NewFromInt(100000)), "expected 100000 salary in FY25-26 IST, got %s", res.OtherOrdinaryIncome)
	assert.True(t, res.DividendAndInterestIncome.IsZero(), "expected exempt PPF interest excluded, got %s", res.DividendAndInterestIncome)
}
