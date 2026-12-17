package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupExplainTestServer(t *testing.T) *gin.Engine {
	t.Helper()
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: FUND_A
    type: mutualfund
    price:
      provider: in-mfapi
      code: "100001"
  - name: NIFTY50
    type: stock
    price:
      provider: com-yahoo
      code: "^NSEI"
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "FUND_A", Date: d1, Value: decimal.NewFromInt(100), QuoteCommodity: "INR"},
		{CommodityName: "FUND_A", Date: d2, Value: decimal.NewFromInt(125), QuoteCommodity: "INR"},
		{CommodityName: "NIFTY50", Date: d1, Value: decimal.NewFromInt(20000), QuoteCommodity: "INR"},
		{CommodityName: "NIFTY50", Date: d2, Value: decimal.NewFromInt(22000), QuoteCommodity: "INR"},
		{CommodityName: "USD", Date: d2, Value: decimal.NewFromInt(85), QuoteCommodity: "INR"},
	}).Error)
	cache.Clear()
	service.ClearPriceCache()
	service.ClearRateCache()

	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "tx1",
			Date:          d1,
			Account:       "Assets:Equity:FundA",
			Commodity:     "FUND_A",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(1000),
		},
		{
			TransactionID: "tx1",
			Date:          d1,
			Account:       "Assets:Checking",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(-1000),
			Amount:        decimal.NewFromInt(-1000),
		},
	}).Error)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerWealthRoutes(r, r.Group("/"), db)
	return r
}

func TestExplainEndpoint_Metrics(t *testing.T) {
	r := setupExplainTestServer(t)

	t.Run("networth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/explain?metric=networth&as_of_date=2025-01-01&report_currency=USD", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp ExplainResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "networth", resp.Metric)
		assert.Equal(t, "USD", resp.Currency)
		assert.NotEmpty(t, resp.Formula)
		assert.NotEmpty(t, resp.Steps)
		require.Len(t, resp.FXRates, 1)
		assert.Equal(t, "INR", resp.FXRates[0].Base)
		assert.Equal(t, "USD", resp.FXRates[0].Quote)
	})

	t.Run("xirr", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/explain?metric=xirr&scope=portfolio&as_of_date=2025-01-01", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp ExplainResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "xirr", resp.Metric)
		assert.NotEmpty(t, resp.Formula)
		assert.GreaterOrEqual(t, len(resp.Cashflows), 2)
	})

	t.Run("asset_xirr", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/explain?metric=asset_xirr&scope=account&account=Assets:Equity:FundA&as_of_date=2025-01-01", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp ExplainResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "xirr", resp.Metric) // FundA is in default currency so falls back cleanly
		assert.NotEmpty(t, resp.Formula)
		assert.GreaterOrEqual(t, len(resp.Cashflows), 2)
	})

	t.Run("twr", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/explain?metric=twr&account=Assets:Equity:FundA&as_of_date=2025-01-01", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp ExplainResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "twr", resp.Metric)
		assert.NotEmpty(t, resp.Steps)
	})

	t.Run("alpha", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/explain?metric=alpha&scope=portfolio&benchmark=NIFTY50&as_of_date=2025-01-01", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())

		var resp ExplainResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "alpha", resp.Metric)
		assert.Contains(t, resp.Title, "NIFTY50")
		assert.NotEmpty(t, resp.Steps)
	})

	t.Run("validation errors", func(t *testing.T) {
		for _, url := range []string{
			"/api/explain",
			"/api/explain?metric=unknown",
			"/api/explain?metric=alpha&scope=portfolio",
		} {
			req := httptest.NewRequest(http.MethodGet, url, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			assert.Equal(t, http.StatusBadRequest, w.Code, "url=%s", url)
		}
	})
}
