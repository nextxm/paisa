package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountLifecycleHandler_OpenAndCloseBeancount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	journalPath := filepath.Join(tmpDir, "main.beancount")
	require.NoError(t, os.WriteFile(journalPath, []byte(""), 0644))

	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})
	require.NoError(t, config.LoadConfig(
		fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: beancount\n", journalPath, filepath.Join(tmpDir, "paisa.db")),
		"",
	))

	router := gin.New()
	router.POST("/api/account/lifecycle", AccountLifecycleHandler())

	runReq := func(req AccountLifecycleRequest) int {
		payload, err := json.Marshal(req)
		require.NoError(t, err)
		httpReq, err := http.NewRequest(http.MethodPost, "/api/account/lifecycle", bytes.NewReader(payload))
		require.NoError(t, err)
		httpReq.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httpReq)
		return w.Code
	}

	assert.Equal(t, http.StatusOK, runReq(AccountLifecycleRequest{
		Action:   "open",
		Account:  "Assets:Bank:HDFC",
		Date:     "2026-12-01",
		Currency: "INR",
	}))
	assert.Equal(t, http.StatusOK, runReq(AccountLifecycleRequest{
		Action:  "close",
		Account: "Assets:Bank:Old",
		Date:    "2026-12-02",
	}))

	updated, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	assert.Contains(t, string(updated), "2026-12-01 open Assets:Bank:HDFC INR\n")
	assert.Contains(t, string(updated), "2026-12-02 close Assets:Bank:Old\n")

	closed, closedDates := collectClosedAccountsWithDates([]string{"Assets:Bank:HDFC", "Assets:Bank:Old"})
	assert.Equal(t, []string{"Assets:Bank:Old"}, closed)
	assert.Equal(t, map[string]string{"Assets:Bank:Old": "2026-12-02"}, closedDates)
}
