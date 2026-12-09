package model

import (
	"fmt"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type stubHealthProvider struct {
	code   string
	prices []*price.Price
	err    error
}

func (s *stubHealthProvider) Code() string                                  { return s.code }
func (s *stubHealthProvider) Label() string                                 { return s.code }
func (s *stubHealthProvider) Description() string                           { return s.code }
func (s *stubHealthProvider) AutoCompleteFields() []price.AutoCompleteField { return nil }
func (s *stubHealthProvider) AutoComplete(*gorm.DB, string, map[string]string) []price.AutoCompleteItem {
	return nil
}
func (s *stubHealthProvider) ClearCache(*gorm.DB) {}
func (s *stubHealthProvider) GetPrices(_ string, _ string, _ time.Time) ([]*price.Price, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.prices, nil
}

func TestSyncCommodities_FallbackAndHealthPersistence(t *testing.T) {
	db := openSyncCommoditiesTestDB(t)

	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	providers := map[string]price.PriceProvider{
		"primary-fail": &stubHealthProvider{
			code: "primary-fail",
			err:  fmt.Errorf("rate limited"),
		},
		"fallback-ok": &stubHealthProvider{
			code: "fallback-ok",
			prices: []*price.Price{
				{
					Date:           now,
					CommodityName:  "ACME",
					QuoteCommodity: "INR",
					Value:          decimal.NewFromInt(125),
				},
			},
		},
		"broken-only": &stubHealthProvider{
			code: "broken-only",
			err:  fmt.Errorf("network timeout"),
		},
	}

	commodities := []config.Commodity{
		{
			Name: "ACME",
			Type: config.Stock,
			Price: config.Price{
				Provider:         "primary-fail",
				Code:             "ACME.NS",
				FallbackProvider: "fallback-ok",
				FallbackCode:     "ACME",
			},
		},
		{
			Name: "BROKEN",
			Type: config.Stock,
			Price: config.Price{
				Provider: "broken-only",
				Code:     "BRK",
			},
		},
	}

	res, syncErr := syncCommodities(db, commodities, func(code string) price.PriceProvider {
		return providers[code]
	}, 2, true, nil)

	require.Error(t, syncErr)
	require.Len(t, res.Failures, 1)
	assert.Contains(t, res.Failures[0], "BROKEN")

	health := GetPriceSyncHealth(db)
	require.Contains(t, health, "ACME")
	assert.Equal(t, "fallback", health["ACME"].Status)
	assert.True(t, health["ACME"].UsedFallback)
	assert.Equal(t, "fallback-ok", health["ACME"].ActiveProvider)
	assert.Equal(t, 1, health["ACME"].RowsFetched)
	assert.NotNil(t, health["ACME"].LastSuccessAt)

	require.Contains(t, health, "BROKEN")
	assert.Equal(t, "error", health["BROKEN"].Status)
	assert.Contains(t, health["BROKEN"].Error, "network timeout")
}
