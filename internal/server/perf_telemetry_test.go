package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerformanceTelemetryHeaders_OnTargetEndpoints(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	endpoints := []string{
		"/api/config",
		"/api/dashboard",
		"/api/networth/projection",
	}

	for _, endpoint := range endpoints {
		endpoint := endpoint
		t.Run(endpoint, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			assertNonNegativeIntHeader(t, rec, perfHeaderLatencyMS)
			assertNonNegativeIntHeader(t, rec, perfHeaderSQLCount)
			assertNonNegativeFloatHeader(t, rec, perfHeaderSQLTimeMS)
		})
	}
}

func assertNonNegativeIntHeader(t *testing.T, rec *httptest.ResponseRecorder, header string) {
	t.Helper()
	value := rec.Header().Get(header)
	require.NotEmpty(t, value, "missing %s header", header)
	parsed, err := strconv.ParseInt(value, 10, 64)
	require.NoError(t, err, "header %s must be an integer", header)
	assert.GreaterOrEqual(t, parsed, int64(0), "header %s must be non-negative", header)
}

func assertNonNegativeFloatHeader(t *testing.T, rec *httptest.ResponseRecorder, header string) {
	t.Helper()
	value := rec.Header().Get(header)
	require.NotEmpty(t, value, "missing %s header", header)
	parsed, err := strconv.ParseFloat(value, 64)
	require.NoError(t, err, "header %s must be numeric", header)
	assert.GreaterOrEqual(t, parsed, 0.0, "header %s must be non-negative", header)
}

func TestSystemMetricsEndpoint_CollectsRoutesAndSlowRequests(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	globalPerfMetrics.reset()
	globalPerfMetrics.recordRequest(http.MethodGet, "/api/slow-test", http.StatusOK, 600*time.Millisecond, 12, 45.5, "live")

	reqDash := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	recDash := httptest.NewRecorder()
	router.ServeHTTP(recDash, reqDash)
	require.Equal(t, http.StatusOK, recDash.Code)

	reqMetrics := httptest.NewRequest(http.MethodGet, "/api/system/metrics", nil)
	recMetrics := httptest.NewRecorder()
	router.ServeHTTP(recMetrics, reqMetrics)
	require.Equal(t, http.StatusOK, recMetrics.Code)

	var snap PerfMetricsSnapshot
	require.NoError(t, json.Unmarshal(recMetrics.Body.Bytes(), &snap))
	assert.NotEmpty(t, snap.Routes)
	require.Len(t, snap.SlowRequests, 1)
	assert.Equal(t, "/api/slow-test", snap.SlowRequests[0].Route)
	assert.Equal(t, int64(12), snap.SlowRequests[0].SQLCount)
}
