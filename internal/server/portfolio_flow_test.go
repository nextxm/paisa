package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/portfolio"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeBreakdownsAndEvaluateConcentrationWarnings(t *testing.T) {
	merged := mergeBreakdowns([]CommodityBreakdown{
		{CommodityName: "FUND_A", SecurityName: "Reliance", SecurityID: "INE002A01018", SecurityIndustry: "Energy", Amount: decimal.NewFromInt(600)},
		{CommodityName: "FUND_A", SecurityName: "Reliance", SecurityID: "INE002A01018-DUP", SecurityIndustry: "Energy", Amount: decimal.NewFromInt(400)},
	})
	require.Len(t, merged, 1)
	assert.True(t, decimal.NewFromInt(1000).Equal(merged[0].Amount))
	assert.Equal(t, "INE002A01018,INE002A01018-DUP", merged[0].SecurityID)

	securities := []PortfolioAggregate{
		{Group: "Infosys", Percentage: decimal.NewFromInt(12)},
		{Group: "TCS", Percentage: decimal.NewFromInt(18)},
		{Group: "HDFC", Percentage: decimal.NewFromInt(5)},
	}
	industries := []PortfolioAggregate{
		{Group: "unknown", Percentage: decimal.NewFromInt(40)},
		{Group: "Direct Equity", Percentage: decimal.NewFromInt(35)},
		{Group: "IT Services", Percentage: decimal.NewFromInt(30)},
	}

	warnings := evaluateConcentrationWarnings(securities, industries)
	require.Len(t, warnings, 3)
	assert.Equal(t, "info", warnings[0].Severity)
	assert.Equal(t, "Infosys", warnings[0].Name)
	assert.Equal(t, "warning", warnings[1].Severity)
	assert.Equal(t, "TCS", warnings[1].Name)
	assert.Equal(t, "IT Services", warnings[2].Name)
}

func TestGetAccountPortfolioAllocationAsOf(t *testing.T) {
	orig := config.GetConfig()
	yaml := `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: NIFTY50
    type: mutualfund
    tax_category: equity
    price:
      provider: in-mfapi
      code: NIFTY50_CODE
`
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	db := openTestDB(t)
	cache.Clear()
	require.NoError(t, db.Create(&price.Price{
		Date:           time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
		CommodityType:  config.MutualFund,
		CommodityID:    "NIFTY50_CODE",
		CommodityName:  "NIFTY50",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(100),
		Source:         "provider",
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "pf-1",
		Date:          time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC),
		Account:       "Assets:MF:Nifty",
		Commodity:     "NIFTY50",
		Quantity:      decimal.NewFromInt(10),
		Amount:        decimal.NewFromInt(1000),
		AmountNum:     1000,
		QuantityNum:   10,
	}).Error)

	require.NoError(t, portfolio.UpsertAll(db, config.MutualFund, "NIFTY50_CODE", []*portfolio.Portfolio{
		{
			SecurityName:     "Reliance Industries",
			SecurityID:       "RELIANCE",
			SecurityIndustry: "Energy",
			SecurityType:     "equity",
			SecurityRating:   "AAA",
			Percentage:       decimal.NewFromInt(60),
		},
		{
			SecurityName:     "HDFC Bank",
			SecurityID:       "HDFCBANK",
			SecurityIndustry: "Financials",
			SecurityType:     "equity",
			SecurityRating:   "AAA",
			Percentage:       decimal.NewFromInt(40),
		},
	}))

	res := GetAccountPortfolioAllocationAsOf(db, "Assets:MF:Nifty", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	require.Len(t, res.NameAndSecurityType, 2)
	assert.Equal(t, "Reliance Industries", res.NameAndSecurityType[0].Group)
	assert.True(t, decimal.NewFromInt(60).Equal(res.NameAndSecurityType[0].Percentage))
	assert.Len(t, res.Industry, 2)
}
