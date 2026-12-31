package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupTempConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "paisa.yaml")
	yamlContent := []byte("journal_path: journal.ledger\ndb_path: paisa.db\n")
	require.NoError(t, config.LoadConfig(yamlContent, cfgPath))
}

func newTaxonomyTestRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/taxonomies", GetTaxonomies())
	r.GET("/api/taxonomies/templates", GetTaxonomyTemplates())
	r.GET("/api/taxonomies/:id/evaluate", EvaluateTaxonomyHandler(db))
	r.POST("/api/taxonomies/:id/rebalance", RebalanceTaxonomyHandler(db))
	r.POST("/api/taxonomies", CreateTaxonomy(db))
	r.PATCH("/api/taxonomies/:id", UpdateTaxonomy())
	r.DELETE("/api/taxonomies/:id", DeleteTaxonomy())
	r.POST("/api/taxonomies/:id/categories", AddTaxonomyCategory())
	r.PATCH("/api/taxonomies/:id/categories/:catId", UpdateTaxonomyCategory())
	r.DELETE("/api/taxonomies/:id/categories/:catId", DeleteTaxonomyCategory())
	r.PUT("/api/taxonomies/:id/assignments", SetTaxonomyAssignments())
	return r
}

func TestTaxonomyCRUDHandlers(t *testing.T) {
	setupTempConfig(t)
	db := openTestDB(t)
	r := newTaxonomyTestRouter(db)

	// 1. List templates
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/taxonomies/templates", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// 2. Create taxonomy from asset_classes template
	createBody, _ := json.Marshal(map[string]any{
		"template_key": "asset_classes",
	})
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/api/taxonomies", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	// 3. Duplicate creation fails with 400 APIError envelope
	wDup := httptest.NewRecorder()
	reqDup, _ := http.NewRequest(http.MethodPost, "/api/taxonomies", bytes.NewReader(createBody))
	reqDup.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(wDup, reqDup)
	assert.Equal(t, http.StatusBadRequest, wDup.Code)

	// 4. Add category
	addCatBody, _ := json.Marshal(map[string]any{
		"parent_id": "equities",
		"id":        "eq_smallcap",
		"name":      "Small Cap",
		"color":     "#93c5fd",
		"target":    15.0,
	})
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/api/taxonomies/asset_classes/categories", bytes.NewReader(addCatBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// 5. Assign split weights (65/35)
	assignBody, _ := json.Marshal(map[string]any{
		"account":   "Assets:MF:Kuvera",
		"commodity": "HDFC_HYBRID",
		"splits": []map[string]any{
			{"category_id": "eq_domestic", "weight": 65},
			{"category_id": "debt", "weight": 35},
		},
	})
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPut, "/api/taxonomies/asset_classes/assignments", bytes.NewReader(assignBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// 6. Verify persisted in config.GetConfig().Taxonomies
	taxonomies := config.GetConfig().Taxonomies
	require.Len(t, taxonomies, 1)
	assert.Equal(t, "asset_classes", taxonomies[0].ID)

	// 6b. Evaluate taxonomy
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/taxonomies/asset_classes/evaluate?as_of_date=2026-12-30", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var evalResp service.TaxonomyEvaluation
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &evalResp))
	assert.Equal(t, "asset_classes", evalResp.TaxonomyID)

	// 6c. Rebalance taxonomy (cash injection)
	rebBody, _ := json.Marshal(map[string]any{"cash": 100000, "mode": "cash_injection"})
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodPost, "/api/taxonomies/asset_classes/rebalance?as_of_date=2026-12-30", bytes.NewReader(rebBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var rebResp RebalancePlan
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &rebResp))
	assert.Equal(t, "cash_injection", rebResp.Mode)

	// 6d. Evaluate missing taxonomy returns 404
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, "/api/taxonomies/missing/evaluate", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)

	// 7. Delete category & delete taxonomy
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodDelete, "/api/taxonomies/asset_classes/categories/eq_smallcap", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodDelete, "/api/taxonomies/asset_classes", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, config.GetConfig().Taxonomies)
}
