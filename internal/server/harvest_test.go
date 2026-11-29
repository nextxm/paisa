package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetHarvestAndCapitalGains_EmptyCommoditiesReturnEmpty(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	require.NoError(t, db.Create(&posting.Posting{
		TransactionID:  "tx-bank-1",
		Date:           time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC),
		Account:        "Assets:CAD:Bank:CIBC",
		Commodity:      "CAD",
		Quantity:       decimal.NewFromInt(2455),
		Amount:         decimal.NewFromInt(156103),
		OriginalAmount: decimal.NewFromInt(2455),
	}).Error)

	harvestRes := GetHarvest(db)
	harvestables, ok := harvestRes["harvestables"].(map[string]Harvestable)
	require.True(t, ok)
	assert.Empty(t, harvestables)

	cgRes := GetCapitalGains(db)
	capitalGains, ok := cgRes["capital_gains"].(map[string]CapitalGain)
	require.True(t, ok)
	assert.Empty(t, capitalGains)
}
