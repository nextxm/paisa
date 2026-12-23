package india

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCostInflationIndexFromURL(t *testing.T) {
	t.Run("parses valid response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Data":[{"financial_year":"2023-24","cost_inflation_index":348},{"financial_year":"2024-25","cost_inflation_index":363}]}`))
		}))
		defer srv.Close()

		res, err := getCostInflationIndexFromURL(srv.URL)
		require.NoError(t, err)
		require.Len(t, res, 2)
		assert.Equal(t, "2023-24", res[0].FinancialYear)
		assert.Equal(t, uint(348), res[0].CostInflationIndex)
		assert.Equal(t, "2024-25", res[1].FinancialYear)
		assert.Equal(t, uint(363), res[1].CostInflationIndex)
	})

	t.Run("returns error on non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer srv.Close()

		_, err := getCostInflationIndexFromURL(srv.URL)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "502")
	})

	t.Run("returns error on invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer srv.Close()

		_, err := getCostInflationIndexFromURL(srv.URL)
		assert.Error(t, err)
	})
}
