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

func TestComputeHoldingLots_FIFOAndUnrealizedGain(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&price.Price{
		Date:          now,
		CommodityName: "NIFTY",
		Value:         decimal.NewFromInt(150),
	}).Error)

	postings := []posting.Posting{
		{
			Date:      now.AddDate(-2, 0, 0),
			Account:   "Assets:Equity:Nifty",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(10),
			Amount:    decimal.NewFromInt(1000),
		},
		{
			Date:      now.AddDate(0, -3, 0),
			Account:   "Assets:Equity:Nifty",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(10),
			Amount:    decimal.NewFromInt(1200),
		},
		{
			Date:      now.AddDate(0, -1, 0),
			Account:   "Assets:Equity:Nifty",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(-4),
			Amount:    decimal.NewFromInt(-560),
		},
	}

	lots := computeHoldingLots(db, "Assets:Equity:Nifty", postings, now)
	require.Len(t, lots, 2)

	// First lot had 10 - 4 = 6 units remaining
	assert.True(t, lots[0].Units.Equal(decimal.NewFromInt(6)))
	assert.True(t, lots[0].CurrentUnitPrice.Equal(decimal.NewFromInt(150)))
	assert.True(t, lots[0].MarketValue.Equal(decimal.NewFromInt(900)))
	assert.Equal(t, "LONG", lots[0].Term)

	// Second lot has 10 units remaining
	assert.True(t, lots[1].Units.Equal(decimal.NewFromInt(10)))
	assert.True(t, lots[1].MarketValue.Equal(decimal.NewFromInt(1500)))
	assert.Equal(t, "SHORT", lots[1].Term)
}
