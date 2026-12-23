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

func TestGetCapitalGainsAsOf_MultiCommodityAndAsOfCutoff(t *testing.T) {
	orig := config.GetConfig()
	yaml := `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
financial_year_starting_month: 4
commodities:
  - name: INFY
    type: stock
    tax_category: equity
    price:
      provider: com-yahoo
      code: INFY
  - name: DEBTFUND
    type: mutualfund
    tax_category: debt
    price:
      provider: in-mfapi
      code: DEBTFUND
`
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	db := openTestDB(t)
	rows := []posting.Posting{
		// INFY buy 10 @ 1000, sell 4 @ 1500 in FY 2024-25
		{
			TransactionID: "cg-1",
			Date:          time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Assets:Brokerage",
			Commodity:     "INFY",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(10000),
		},
		{
			TransactionID: "cg-2",
			Date:          time.Date(2024, 8, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Assets:Brokerage",
			Commodity:     "INFY",
			Quantity:      decimal.NewFromInt(-4),
			Amount:        decimal.NewFromInt(-6000),
		},
		// DEBTFUND buy 10 @ 100, sell 5 @ 120 in FY 2024-25
		{
			TransactionID: "cg-3",
			Date:          time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Assets:Brokerage",
			Commodity:     "DEBTFUND",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(1000),
		},
		{
			TransactionID: "cg-4",
			Date:          time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Assets:Brokerage",
			Commodity:     "DEBTFUND",
			Quantity:      decimal.NewFromInt(-5),
			Amount:        decimal.NewFromInt(-600),
		},
		// Future sell after asOfDate -> must be excluded when asOfDate is 2024-10-01
		{
			TransactionID: "cg-5",
			Date:          time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Assets:Brokerage",
			Commodity:     "INFY",
			Quantity:      decimal.NewFromInt(-2),
			Amount:        decimal.NewFromInt(-4000),
		},
	}
	for _, r := range rows {
		require.NoError(t, db.Create(&r).Error)
	}

	res := GetCapitalGainsAsOf(db, "", time.Date(2024, 10, 1, 0, 0, 0, 0, time.UTC))
	cgMap, ok := res["capital_gains"].(map[string]CapitalGain)
	require.True(t, ok)

	brokerage, ok := cgMap["Assets:Brokerage"]
	require.True(t, ok)
	fy, ok := brokerage.FY["2024-25"]
	require.True(t, ok)

	// Merged units: 4 (INFY) + 5 (DEBTFUND) = 9; future sell of 2 INFY excluded
	assert.True(t, decimal.NewFromInt(9).Equal(fy.Units))
	// Merged cost: 4000 + 500 = 4500; merged proceeds: 6000 + 600 = 6600
	assert.True(t, decimal.NewFromInt(4500).Equal(fy.PurchasePrice))
	assert.True(t, decimal.NewFromInt(6600).Equal(fy.SellPrice))
	assert.Len(t, fy.PostingPairs, 2)
}
