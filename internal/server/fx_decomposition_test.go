package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecomposeMultiCurrencyGain(t *testing.T) {
	db := openTestDB(t)

	buyDate := time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC)
	sellDate := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

	// AAPL native quotes in USD
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "AAPL",
		QuoteCommodity: "USD",
		Value:          decimal.NewFromInt(100),
		Date:           buyDate,
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "AAPL",
		QuoteCommodity: "USD",
		Value:          decimal.NewFromInt(120),
		Date:           sellDate,
	}).Error)

	// USD -> INR FX rates: 80 on buyDate, 85 on sellDate
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "USD",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(80),
		Date:           buyDate,
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "USD",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(85),
		Date:           sellDate,
	}).Error)

	// 10 shares: cost 1000 USD = 80,000 INR; proceeds 1200 USD = 102,000 INR
	bd := decomposeMultiCurrencyGain(
		db,
		"AAPL",
		buyDate,
		sellDate,
		decimal.NewFromInt(80000),
		decimal.NewFromInt(102000),
	)

	assert.True(t, bd.IsMultiCurrency)
	assert.Equal(t, "USD", bd.SourceCurrency)
	assert.Equal(t, "INR", bd.BaseCurrency)
	assert.True(t, bd.SourceCostBasis.Equal(decimal.NewFromInt(1000)))
	assert.True(t, bd.SourceProceedsOrValue.Equal(decimal.NewFromInt(1200)))
	assert.True(t, bd.SourceGain.Equal(decimal.NewFromInt(200)))
	assert.True(t, bd.AssetGainBase.Equal(decimal.NewFromInt(17000)))
	assert.True(t, bd.FXGainBase.Equal(decimal.NewFromInt(5000)))
	assert.True(t, bd.AssetGainBase.Add(bd.FXGainBase).Equal(decimal.NewFromInt(22000)))
}
