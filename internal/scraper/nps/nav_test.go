package nps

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
	t.Run("parses valid NPS response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"date":"2024-05-10","nav":"42.1250"}]}`))
		}))
		defer srv.Close()

		prices, err := getNavFromURL(srv.URL, "SM001", "NPS_EQUITY")
		require.NoError(t, err)
		require.Len(t, prices, 1)
		assert.Equal(t, config.NPS, prices[0].CommodityType)
		assert.Equal(t, "SM001", prices[0].CommodityID)
		assert.Equal(t, "NPS_EQUITY", prices[0].CommodityName)
		assert.Equal(t, "INR", prices[0].QuoteCommodity)
		assert.Equal(t, "2024-05-10", prices[0].Date.Format("2006-01-02"))
		assert.True(t, decimal.RequireFromString("42.1250").Equal(prices[0].Value))
	})

	t.Run("returns error on non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		_, err := getNavFromURL(srv.URL, "SM001", "NPS_EQUITY")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "404")
	})

	t.Run("returns error on invalid date format", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"date":"10-05-2024","nav":"42.12"}]}`))
		}))
		defer srv.Close()

		_, err := getNavFromURL(srv.URL, "SM001", "NPS_EQUITY")
		assert.Error(t, err)
	})
}
