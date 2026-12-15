package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluateLotIntegrity_OversoldAndZeroCost(t *testing.T) {
	db := openTestDB(t)

	// 1. Oversold: buy 10, sell 15
	buy := posting.Posting{
		ID:                   1,
		Account:              "Assets:Stocks:AAPL",
		Commodity:            "AAPL",
		Quantity:             decimal.NewFromInt(10),
		Amount:               decimal.NewFromInt(1000),
		Date:                 time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
		FileName:             "main.ledger",
		TransactionBeginLine: 10,
	}
	sell := posting.Posting{
		ID:                   2,
		Account:              "Assets:Stocks:AAPL",
		Commodity:            "AAPL",
		Quantity:             decimal.NewFromInt(-15),
		Amount:               decimal.NewFromInt(-1800),
		Date:                 time.Date(2025, 3, 15, 0, 0, 0, 0, time.UTC),
		FileName:             "main.ledger",
		TransactionBeginLine: 20,
	}
	// 2. Zero cost basis acquisition
	bonus := posting.Posting{
		ID:                   3,
		Account:              "Assets:Stocks:INFY",
		Commodity:            "INFY",
		Quantity:             decimal.NewFromInt(50),
		Amount:               decimal.Zero,
		Date:                 time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
		FileName:             "main.ledger",
		TransactionBeginLine: 30,
	}
	require.NoError(t, db.Create(&buy).Error)
	require.NoError(t, db.Create(&sell).Error)
	require.NoError(t, db.Create(&bonus).Error)

	findings := evaluateLotIntegrity(db)
	require.Len(t, findings, 2)

	byRule := map[string]DoctorFinding{}
	for _, f := range findings {
		byRule[f.RuleID] = f
	}

	oversold, ok := byRule["lot_oversold"]
	require.True(t, ok)
	assert.Equal(t, SeverityFix, oversold.Severity)
	assert.Contains(t, oversold.Details, "5.0000 AAPL")

	zeroCost, ok := byRule["lot_zero_cost_basis"]
	require.True(t, ok)
	assert.Equal(t, SeverityReview, zeroCost.Severity)
	assert.Contains(t, zeroCost.Details, "50.0000 INFY")
}

func TestBuildCorporateActionPreview_SplitBonusMergerRename(t *testing.T) {
	db := openTestDB(t)

	buy := posting.Posting{
		ID:        1,
		Account:   "Assets:Stocks:ACME",
		Commodity: "ACME",
		Quantity:  decimal.NewFromInt(100),
		Amount:    decimal.NewFromInt(10000),
		Date:      time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
	}
	require.NoError(t, db.Create(&buy).Error)

	// Split 2:1 -> 200 units @ 50
	splitPrev, err := buildCorporateActionPreview(db, CorporateActionRequest{
		ActionType:  CorporateActionSplit,
		Date:        "2025-06-01",
		Account:     "Assets:Stocks:ACME",
		Commodity:   "ACME",
		Numerator:   "2",
		Denominator: "1",
	})
	require.NoError(t, err)
	assert.True(t, splitPrev.CurrentUnits.Equal(decimal.NewFromInt(100)))
	assert.True(t, splitPrev.NewUnits.Equal(decimal.NewFromInt(200)))
	assert.True(t, splitPrev.NewUnitCost.Equal(decimal.NewFromInt(50)))
	assert.Contains(t, splitPrev.Entry, "Stock Split 2:1 (ACME)")

	// Bonus 1:2 -> +50 units -> 150 total
	bonusPrev, err := buildCorporateActionPreview(db, CorporateActionRequest{
		ActionType:  CorporateActionBonus,
		Date:        "2025-06-01",
		Account:     "Assets:Stocks:ACME",
		Commodity:   "ACME",
		Numerator:   "1",
		Denominator: "2",
	})
	require.NoError(t, err)
	assert.True(t, bonusPrev.NewUnits.Equal(decimal.NewFromInt(150)))
	assert.Contains(t, bonusPrev.Entry, "50.0000 ACME")
	assert.Contains(t, bonusPrev.Entry, "Equity:CorporateActions")

	// Merger 1:2 with cash in lieu 2000 -> 50 NEW units, remaining cost 8000 -> 160/unit
	mergerPrev, err := buildCorporateActionPreview(db, CorporateActionRequest{
		ActionType:      CorporateActionMerger,
		Date:            "2025-06-01",
		Account:         "Assets:Stocks:ACME",
		Commodity:       "ACME",
		TargetAccount:   "Assets:Stocks:NEWCO",
		TargetCommodity: "NEWCO",
		Numerator:       "1",
		Denominator:     "2",
		CashInLieu:      "2000",
		CashAccount:     "Assets:Bank:Checking",
	})
	require.NoError(t, err)
	assert.True(t, mergerPrev.NewUnits.Equal(decimal.NewFromInt(50)))
	assert.True(t, mergerPrev.NewUnitCost.Equal(decimal.NewFromInt(160)))
	assert.Contains(t, mergerPrev.Entry, "Assets:Bank:Checking")

	// Rename
	renamePrev, err := buildCorporateActionPreview(db, CorporateActionRequest{
		ActionType:      CorporateActionRename,
		Date:            "2025-06-01",
		Account:         "Assets:Stocks:ACME",
		Commodity:       "ACME",
		TargetCommodity: "ACME2",
	})
	require.NoError(t, err)
	assert.True(t, renamePrev.NewUnits.Equal(decimal.NewFromInt(100)))
	assert.Contains(t, renamePrev.Entry, "Ticker Rename (ACME -> ACME2)")

	// Merger where cashInLieu exceeds cost basis (15000 > 10000) -> emits Income:CapitalGains leg for 5000
	excessMergerPrev, err := buildCorporateActionPreview(db, CorporateActionRequest{
		ActionType:      CorporateActionMerger,
		Date:            "2025-06-01",
		Account:         "Assets:Stocks:ACME",
		Commodity:       "ACME",
		TargetAccount:   "Assets:Stocks:NEWCO",
		TargetCommodity: "NEWCO",
		Numerator:       "1",
		Denominator:     "2",
		CashInLieu:      "15000",
		CashAccount:     "Assets:Bank:Checking",
	})
	require.NoError(t, err)
	assert.True(t, excessMergerPrev.NewUnitCost.IsZero())
	assert.Contains(t, excessMergerPrev.Entry, "Income:CapitalGains:Stocks:ACME")
	assert.Contains(t, excessMergerPrev.Entry, "-5000.00 INR")
}
