package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetPriceHealth(t *testing.T) {
	db := openTestDB(t)

	now := time.Now().UTC()
	staleDate := now.AddDate(0, 0, -20)

	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "RELIANCE",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(2500),
		Date:           now,
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "OLDCO",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(100),
		Date:           staleDate,
	}).Error)

	healthPayload, err := json.Marshal(map[string]model.PriceSyncHealthEntry{
		"RELIANCE": {
			Commodity:        "RELIANCE",
			Provider:         "com-yahoo",
			FallbackProvider: "com-finbodhi-stock",
			ActiveProvider:   "com-finbodhi-stock",
			Status:           "fallback",
			UsedFallback:     true,
			LastAttemptAt:    now,
			LastSuccessAt:    &now,
			RowsFetched:      5,
		},
		"OLDCO": {
			Commodity:     "OLDCO",
			Provider:      "com-yahoo",
			Status:        "ok",
			LastAttemptAt: now,
			LastSuccessAt: &now,
		},
		"FAILCO": {
			Commodity:     "FAILCO",
			Provider:      "in-mfapi",
			Status:        "error",
			LastAttemptAt: now,
			Error:         "HTTP 502 Bad Gateway",
		},
	})
	require.NoError(t, err)
	require.NoError(t, metadata.Set(db, model.PriceSyncHealthKey, string(healthPayload)))

	resp := GetPriceHealth(db)
	assert.Equal(t, 3, resp.Summary.Total)
	assert.Equal(t, 1, resp.Summary.Error)
	assert.Equal(t, 1, resp.Summary.Stale)
	assert.Equal(t, 1, resp.Summary.Fallback)
	assert.Equal(t, "FAILCO", resp.Items[0].Commodity)
	assert.Equal(t, "OLDCO", resp.Items[1].Commodity)
	assert.Equal(t, "RELIANCE", resp.Items[2].Commodity)
}
