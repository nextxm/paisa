package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetTaxLots_UnifiedRealizedUnrealizedAndCountdown(t *testing.T) {
	db := openTestDB(t)

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	// Buy 100 units on 2025-07-15 (335 days before 2026-06-15 -> 30d to 365d LTCG!)
	buy1 := posting.Posting{
		ID:        1,
		Account:   "Assets:Stocks:TCS",
		Commodity: "TCS",
		Quantity:  decimal.NewFromInt(100),
		Amount:    decimal.NewFromInt(100000),
		Date:      time.Date(2025, 7, 15, 0, 0, 0, 0, time.UTC),
	}
	// Sell 40 units on 2026-04-10 (realized in IN FY 2026-27, US TY 2026)
	sell1 := posting.Posting{
		ID:        2,
		Account:   "Assets:Stocks:TCS",
		Commodity: "TCS",
		Quantity:  decimal.NewFromInt(-40),
		Amount:    decimal.NewFromInt(-48000),
		Date:      time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC),
	}
	// Buy 20 units at high price -> unrealized loss candidate
	buyLoss := posting.Posting{
		ID:        3,
		Account:   "Assets:Stocks:LOSER",
		Commodity: "LOSER",
		Quantity:  decimal.NewFromInt(20),
		Amount:    decimal.NewFromInt(20000),
		Date:      time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
	}

	require.NoError(t, db.Create(&buy1).Error)
	require.NoError(t, db.Create(&sell1).Error)
	require.NoError(t, db.Create(&buyLoss).Error)

	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "TCS",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(1300),
		Date:           asOf,
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "LOSER",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(700),
		Date:           asOf,
	}).Error)

	resIN := GetTaxLots(db, "IN", "", asOf)
	assert.Equal(t, JurisdictionIN, resIN.Jurisdiction)
	assert.Equal(t, 2, resIN.Summary.TotalOpenLots)
	assert.Equal(t, 1, resIN.Summary.TotalRealizedLots)
	assert.Equal(t, 1, resIN.Summary.ApproachingLTCGCount)
	assert.Equal(t, 1, resIN.Summary.LossHarvestCount)
	assert.Contains(t, resIN.AvailableFYs, "2026-27")

	// Verify countdown on open TCS lot (60 units remaining)
	var tcsOpen *TaxLotEntry
	for i := range resIN.Lots {
		if resIN.Lots[i].Status == "unrealized" && resIN.Lots[i].Commodity == "TCS" {
			tcsOpen = &resIN.Lots[i]
			break
		}
	}
	require.NotNil(t, tcsOpen)
	assert.Equal(t, 335, tcsOpen.HoldingDays)
	assert.Equal(t, 30, tcsOpen.DaysToLTCG)
	assert.True(t, tcsOpen.Units.Equal(decimal.NewFromInt(60)))

	// Verify US jurisdiction uses calendar year FY and 366d threshold
	resUS := GetTaxLots(db, "US", "2026", asOf)
	assert.Equal(t, JurisdictionUS, resUS.Jurisdiction)
	assert.Contains(t, resUS.AvailableFYs, "2026")
	assert.Equal(t, 1, resUS.Summary.TotalRealizedLots)
}
