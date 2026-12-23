package mutualfund

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetNavFromURL(t *testing.T) {
	t.Run("parses valid mfapi response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"date":"15-04-2024","nav":"123.4567"},{"date":"14-04-2024","nav":"122.1000"}]}`))
		}))
		defer srv.Close()

		prices, err := getNavFromURL(srv.URL, "120716", "UTI_NIFTY")
		require.NoError(t, err)
		require.Len(t, prices, 2)
		assert.Equal(t, config.MutualFund, prices[0].CommodityType)
		assert.Equal(t, "120716", prices[0].CommodityID)
		assert.Equal(t, "UTI_NIFTY", prices[0].CommodityName)
		assert.Equal(t, "INR", prices[0].QuoteCommodity)
		assert.Equal(t, "2024-04-15", prices[0].Date.Format("2006-01-02"))
		assert.True(t, decimal.RequireFromString("123.4567").Equal(prices[0].Value))
	})

	t.Run("returns error on non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		_, err := getNavFromURL(srv.URL, "120716", "UTI_NIFTY")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "503")
	})

	t.Run("returns error on malformed date or nav", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"date":"2024-04-15","nav":"123.45"}]}`))
		}))
		defer srv.Close()

		_, err := getNavFromURL(srv.URL, "120716", "UTI_NIFTY")
		assert.Error(t, err)
	})
}
