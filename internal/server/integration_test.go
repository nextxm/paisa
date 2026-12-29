package server

// Integration tests for the readonly policy and error envelope contract.
//
// These tests build the full router via Build() and verify end-to-end behaviour
// so that CI fails whenever either contract is broken.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadTestConfig sets up a minimal config with the given readonly flag and
// restores the previous config when the test ends.
func loadTestConfig(t *testing.T, readonly bool) {
	t.Helper()
	orig := config.GetConfig()

	readonlyStr := "false"
	if readonly {
		readonlyStr = "true"
	}
	yaml := "journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\nreadonly: " + readonlyStr
	require.NoError(t, config.LoadConfig([]byte(yaml), ""), "loadTestConfig: LoadConfig failed")

	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
}

// writeEndpoints lists every mutating endpoint that must be protected by the
// readonly policy.  Each entry is (method, path, body).
var writeEndpoints = []struct {
	method string
	path   string
	body   string
}{
	{http.MethodPost, "/api/config", `{"journal_path":"main.ledger"}`},
	{http.MethodPost, "/api/init", ``},
	{http.MethodPost, "/api/sync", `{"journal":false}`},
	{http.MethodPost, "/api/price/delete", ``},
	{http.MethodPost, "/api/price/providers/delete/test", ``},
	{http.MethodPost, "/api/editor/save", `{"name":"main.ledger","content":""}`},
	{http.MethodPost, "/api/sheets/save", `{"name":"main.paisa","content":""}`},
	{http.MethodPost, "/api/import/presets", `{"name":"preset","delimiter":","}`},
	{http.MethodDelete, "/api/import/presets", `{"name":"preset"}`},
	{http.MethodPost, "/api/templates/upsert", `{"name":"t","content":""}`},
	{http.MethodPost, "/api/templates/delete", `{"name":"t"}`},
	{http.MethodPost, "/api/diagnosis/duplicates/suppress", `{"posting_id_1":1,"posting_id_2":2}`},
	{http.MethodPut, "/api/projection/buckets/config", `{"inflation_rate":7.5}`},
	{http.MethodDelete, "/api/projection/buckets/config", ``},
}

// ---------------------------------------------------------------------------
// Readonly policy integration tests
// ---------------------------------------------------------------------------

// TestIntegration_ReadonlyPolicy_AllWriteEndpointsReturn403 verifies that every
// mutating endpoint returns HTTP 403 Forbidden (not 200 or 404) when the server
// is configured with readonly: true.
func TestIntegration_ReadonlyPolicy_AllWriteEndpointsReturn403(t *testing.T) {
	loadTestConfig(t, true)
	db := openTestDB(t)
	router := Build(db, false)

	for _, ep := range writeEndpoints {
		ep := ep // capture
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			var bodyReader *strings.Reader
			if ep.body != "" {
				bodyReader = strings.NewReader(ep.body)
			} else {
				bodyReader = strings.NewReader("")
			}

			req := httptest.NewRequest(ep.method, ep.path, bodyReader)
			if ep.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusForbidden, rec.Code,
				"endpoint %s %s must return 403 in readonly mode", ep.method, ep.path)
		})
	}
}

// TestIntegration_ReadonlyPolicy_ErrorEnvelopeShape verifies that every write
// endpoint returns the canonical error envelope when blocked by readonly mode.
func TestIntegration_ReadonlyPolicy_ErrorEnvelopeShape(t *testing.T) {
	loadTestConfig(t, true)
	db := openTestDB(t)
	router := Build(db, false)

	for _, ep := range writeEndpoints {
		ep := ep // capture
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			var bodyReader *strings.Reader
			if ep.body != "" {
				bodyReader = strings.NewReader(ep.body)
			} else {
				bodyReader = strings.NewReader("")
			}

			req := httptest.NewRequest(ep.method, ep.path, bodyReader)
			if ep.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusForbidden, rec.Code)

			// Top-level must contain exactly one key: "error".
			var top map[string]json.RawMessage
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&top),
				"response body must be valid JSON")
			assert.Len(t, top, 1, "error envelope must have exactly one top-level key")
			rawErr, ok := top["error"]
			assert.True(t, ok, "top-level key must be \"error\"")

			// The nested error object must have "code" and "message".
			var detail ErrorDetail
			require.NoError(t, json.Unmarshal(rawErr, &detail),
				"\"error\" value must unmarshal into ErrorDetail")
			assert.Equal(t, ErrCodeReadonly, detail.Code,
				"error code must be READONLY")
			assert.NotEmpty(t, detail.Message,
				"error message must not be empty")
		})
	}
}

// TestIntegration_ReadonlyPolicy_ReadEndpointsUnaffected verifies that read-only
// (GET) endpoints continue to work normally when readonly mode is enabled.
func TestIntegration_ReadonlyPolicy_ReadEndpointsUnaffected(t *testing.T) {
	loadTestConfig(t, true)
	db := openTestDB(t)
	router := Build(db, false)

	readEndpoints := []string{
		"/api/ping",
		"/api/config",
	}

	for _, path := range readEndpoints {
		path := path
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code,
				"GET %s must not be blocked by readonly mode", path)
		})
	}
}

// TestIntegration_StaticAssets_SiteManifestReturnsJSON verifies that
// /site.webmanifest is served as a static manifest file and does not fall
// through to the SPA HTML fallback.
func TestIntegration_StaticAssets_SiteManifestReturnsJSON(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodGet, "/site.webmanifest", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.Bytes()
	assert.True(t, json.Valid(body), "site.webmanifest must be valid JSON")
	assert.NotContains(t, strings.ToLower(string(body)), "<!doctype html>", "manifest must not return HTML")
}

func TestIntegration_ProjectionWhatIfReturnsBaselineAndScenarios(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodPost, "/api/projection/whatif", strings.NewReader(`{
		"baseline": {"iterations": 10, "months_to_project": 24},
		"scenarios": [
			{"name": "Increase SIP", "overrides": {"monthly_contribution": 25000}},
			{"name": "Lower Return", "overrides": {"expected_return": 6}}
		]
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var payload map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&payload))
	_, hasProfile := payload["profile"]
	assert.True(t, hasProfile)
	_, hasBaseline := payload["baseline"]
	assert.True(t, hasBaseline)

	var scenarios []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(payload["scenarios"], &scenarios))
	assert.Len(t, scenarios, 2)
	var firstName string
	require.NoError(t, json.Unmarshal(scenarios[0]["name"], &firstName))
	assert.Equal(t, "Increase SIP", firstName)
}

func TestIntegration_ProjectionDrawdownReturnsEnvelope(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodPost, "/api/projection/drawdown", strings.NewReader(`{
		"amount": 250000,
		"include_projection_impact": true,
		"baseline": {"iterations": 10, "months_to_project": 24}
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var payload map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&payload))
	_, ok := payload["drawdown"]
	assert.True(t, ok, "response must contain drawdown key")
	_, hasAvailableAccounts := payload["available_accounts"]
	assert.True(t, hasAvailableAccounts, "response must contain available_accounts key")
	_, hasAvailableAssets := payload["available_assets"]
	assert.True(t, hasAvailableAssets, "response must contain available_assets key")
	_, hasImpact := payload["impact"]
	assert.True(t, hasImpact, "response must contain impact key when requested")

	var impact map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(payload["impact"], &impact))
	_, hasBaseline := impact["baseline"]
	assert.True(t, hasBaseline)
	_, hasPostDrawdown := impact["post_drawdown"]
	assert.True(t, hasPostDrawdown)
	_, hasDelta := impact["delta"]
	assert.True(t, hasDelta)
}

func TestIntegration_ProjectionBucketsReturnsEnvelope(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodPost, "/api/projection/buckets", strings.NewReader(`{
		"annual_expenses": 1200000,
		"b1_target_years": 2,
		"b2_target_years": 5,
		"scenario": "normal"
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var payload map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&payload))
	_, hasHoldings := payload["holdings"]
	assert.True(t, hasHoldings, "response must contain holdings key")
	_, hasSimulation := payload["simulation"]
	assert.True(t, hasSimulation, "response must contain simulation key")
	_, hasProfile := payload["profile"]
	assert.True(t, hasProfile, "response must contain profile key")
}

func TestIntegration_BucketStrategyConfigPutAndDelete(t *testing.T) {
	orig := config.GetConfig()
	origPath := config.GetConfigPath()
	tmpPath := filepath.Join(t.TempDir(), "paisa.yaml")
	initialYAML := "journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ndefault_currency: EUR\n"
	require.NoError(t, os.WriteFile(tmpPath, []byte(initialYAML), 0600))
	require.NoError(t, config.LoadConfig([]byte(initialYAML), tmpPath))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), origPath)
	})

	db := openTestDB(t)
	router := Build(db, false)

	putReq := httptest.NewRequest(http.MethodPut, "/api/projection/buckets/config", strings.NewReader(`{
		"annual_expenses": 900000,
		"inflation_rate": 7.5,
		"b1_target_years": 2.5,
		"b2_target_years": 6,
		"refill_rule": "annual",
		"scenario": "crash",
		"overrides": {"Assets:Bank:HDFC::INR": "b2"}
	}`))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	router.ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code, "body: %s", putRec.Body.String())

	// Unrelated config keys must remain intact while bucket_strategy persists.
	cfg := config.GetConfig()
	assert.Equal(t, "EUR", cfg.DefaultCurrency)
	assert.Equal(t, 7.5, cfg.BucketStrategy.InflationRate)
	assert.Equal(t, "annual", cfg.BucketStrategy.RefillRule)
	assert.Equal(t, "b2", cfg.BucketStrategy.Overrides["Assets:Bank:HDFC::INR"])

	// Subsequent simulation with empty request hydrates saved inflation_rate.
	simReq := httptest.NewRequest(http.MethodPost, "/api/projection/buckets", strings.NewReader(`{}`))
	simReq.Header.Set("Content-Type", "application/json")
	simRec := httptest.NewRecorder()
	router.ServeHTTP(simRec, simReq)
	require.Equal(t, http.StatusOK, simRec.Code)
	var simBody struct {
		Simulation struct {
			InflationRate  float64 `json:"inflation_rate"`
			AnnualExpenses float64 `json:"annual_expenses"`
		} `json:"simulation"`
	}
	require.NoError(t, json.NewDecoder(simRec.Body).Decode(&simBody))
	assert.Equal(t, 7.5, simBody.Simulation.InflationRate)
	assert.Equal(t, 900000.0, simBody.Simulation.AnnualExpenses)

	// DELETE clears bucket_strategy without touching default_currency.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/projection/buckets/config", nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code)
	cfgAfter := config.GetConfig()
	assert.Equal(t, "EUR", cfgAfter.DefaultCurrency)
	assert.Equal(t, 0.0, cfgAfter.BucketStrategy.InflationRate)
	assert.Empty(t, cfgAfter.BucketStrategy.Overrides)
}

func TestIntegration_PlanningBucketsOnlyFeatureFlag(t *testing.T) {
	orig := config.GetConfig()
	yaml := `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
features:
  planning:
    enabled: true
    tabs:
      projection: false
      whatif: false
      drawdown: false
      buckets: true
`
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	db := openTestDB(t)
	router := Build(db, false)

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/projection/buckets", `{}`},
		{http.MethodGet, "/api/networth/projection", ``},
		{http.MethodGet, "/api/projection/dna", ``},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code, "%s %s should succeed when planning.buckets is enabled", tc.method, tc.path)
	}
}

// ---------------------------------------------------------------------------
// Error envelope contract integration tests
// ---------------------------------------------------------------------------

// TestIntegration_ErrorEnvelope_InvalidJSONOnWriteEndpoints verifies that
// malformed request bodies on write endpoints produce a 400 INVALID_REQUEST
// error with the canonical envelope shape, not a 403 READONLY, and that the
// server is running in non-readonly mode.
func TestIntegration_ErrorEnvelope_InvalidJSONOnWriteEndpoints(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	// These endpoints use BindJSONOrError and must return 400 on bad input.
	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/sync"},
		{http.MethodPost, "/api/editor/save"},
		{http.MethodPost, "/api/sheets/save"},
		{http.MethodPost, "/api/import/presets"},
		{http.MethodDelete, "/api/import/presets"},
		{http.MethodPost, "/api/templates/upsert"},
		{http.MethodPost, "/api/templates/delete"},
	}

	for _, ep := range endpoints {
		ep := ep
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(`{not json}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Code,
				"endpoint %s %s must return 400 on malformed JSON", ep.method, ep.path)

			var top map[string]json.RawMessage
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&top))
			assert.Len(t, top, 1)
			_, hasError := top["error"]
			assert.True(t, hasError, "response must contain top-level \"error\" key")

			rawErr := top["error"]
			var detail ErrorDetail
			require.NoError(t, json.Unmarshal(rawErr, &detail))
			assert.Equal(t, ErrCodeInvalidRequest, detail.Code)
			assert.NotEmpty(t, detail.Message)
		})
	}
}

// TestIntegration_ErrorEnvelope_ContentTypeJSON verifies that error responses
// always carry the application/json content type.
func TestIntegration_ErrorEnvelope_ContentTypeJSON(t *testing.T) {
	loadTestConfig(t, true)
	db := openTestDB(t)
	router := Build(db, false)

	// Pick one representative write endpoint.
	req := httptest.NewRequest(http.MethodPost, "/api/sync", strings.NewReader(`{"journal":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	ct := rec.Header().Get("Content-Type")
	assert.Contains(t, ct, "application/json",
		"error responses must have Content-Type: application/json")
}

// TestIntegration_ErrorEnvelope_CodeIsString verifies that the "code" field is
// always a JSON string (not a number or null), matching the ErrorCode type.
func TestIntegration_ErrorEnvelope_CodeIsString(t *testing.T) {
	loadTestConfig(t, true)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodPost, "/api/sync", strings.NewReader(`{"journal":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)

	var top map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&top))

	var errObj map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(top["error"], &errObj))

	codeRaw, ok := errObj["code"]
	assert.True(t, ok, "\"code\" field must be present in error object")

	// A JSON string starts with '"'.
	assert.Equal(t, byte('"'), codeRaw[0], "error.code must be a JSON string")
}
