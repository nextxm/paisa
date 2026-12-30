package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeSecurityOverview_52WAndATH(t *testing.T) {
	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	prices := []price.Price{
		{ID: 1, CommodityName: "NIFTY", QuoteCommodity: "INR", Source: "yahoo", Date: time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC), Value: decimal.NewFromInt(200)},
		{ID: 2, CommodityName: "NIFTY", QuoteCommodity: "INR", Source: "yahoo", Date: time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), Value: decimal.NewFromInt(100)},
		{ID: 3, CommodityName: "NIFTY", QuoteCommodity: "INR", Source: "yahoo", Date: time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC), Value: decimal.NewFromInt(150)},
		{ID: 4, CommodityName: "NIFTY", QuoteCommodity: "INR", Source: "yahoo", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Value: decimal.NewFromInt(180)},
	}

	item := computeSecurityOverview("NIFTY", config.Commodity{Name: "NIFTY", Type: "equity"}, prices, 10, 1800, asOf)
	assert.Equal(t, "NIFTY", item.Commodity)
	assert.Equal(t, 180.0, item.LatestPrice)
	assert.Equal(t, "2026-06-01", item.LatestDate)
	require.NotNil(t, item.Change1DPct)
	assert.InDelta(t, 20.0, *item.Change1DPct, 0.01) // 150 -> 180 (+20%)
	require.NotNil(t, item.ATH)
	assert.Equal(t, 200.0, *item.ATH) // 2024 peak
	require.NotNil(t, item.DrawdownATHPct)
	assert.InDelta(t, -10.0, *item.DrawdownATHPct, 0.01) // 180 vs 200 (-10%)
	require.NotNil(t, item.High52W)
	require.NotNil(t, item.Low52W)
	assert.Equal(t, 180.0, *item.High52W)
	assert.Equal(t, 100.0, *item.Low52W)
	assert.Equal(t, []float64{200, 100, 150, 180}, item.Sparkline)
}
