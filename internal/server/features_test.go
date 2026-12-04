package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeatureMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	err := config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
features:
  planning:
    enabled: false
  market_data:
    tabs:
      fx: false
`), "")
	require.NoError(t, err)

	r := gin.New()
	r.GET("/planning", FeatureMiddleware(config.FeatureModulePlanning, "projection"), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	r.GET("/cashflow", FeatureMiddleware(config.FeatureModuleCashFlow, "cashflow"), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	r.GET("/filters", FeatureAnyMiddleware([2]string{config.FeatureModuleMarketData, "prices"}, [2]string{config.FeatureModuleMarketData, "fx"}), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Disabled module -> 403
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/planning", nil))
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), string(ErrCodeFeatureDisabled))

	// Core tab -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/cashflow", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	// FeatureAnyMiddleware with prices enabled & fx disabled -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/filters", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}
