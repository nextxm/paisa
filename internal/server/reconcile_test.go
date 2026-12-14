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

func TestReconcileAccountHandler_ApprovesAndAppendsAssertion(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	journalPath := filepath.Join(tmpDir, "main.beancount")
	initial := "2026-12-01 ! \"Coffee Shop\"\n  Expenses:Food  120 INR\n  Assets:Checking  -120 INR\n"
	require.NoError(t, os.WriteFile(journalPath, []byte(initial), 0644))

	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})
	require.NoError(t, config.LoadConfig(
		fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: beancount\ndefault_currency: INR\n", journalPath, filepath.Join(tmpDir, "paisa.db")),
		"",
	))

	router := gin.New()
	router.POST("/api/account/reconcile", ReconcileAccountHandler())

	body := ReconcileAccountRequest{
		Account:          "Assets:Checking",
		StatementDate:    "2026-12-02",
		StatementBalance: 5000,
		Currency:         "INR",
		ApproveItems: []ApprovePendingItem{
			{FileName: "main.beancount", BeginLine: 1},
		},
		AppendBalanceAssertion: true,
	}
	payload, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, "/api/account/reconcile", bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, true, resp["success"])
	assert.Equal(t, float64(1), resp["approved_count"])
	assert.Equal(t, true, resp["assertion_written"])

	updated, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	assert.Contains(t, string(updated), "2026-12-01 * \"Coffee Shop\"")
	assert.Contains(t, string(updated), "2026-12-03 balance Assets:Checking 5000.00 INR")
}

func TestFormatBalanceAssertion_LedgerDialect(t *testing.T) {
	assert.Equal(
		t,
		"2026-12-02 * Balance Assertion\n    Assets:Checking    0 = 1234.50 USD\n",
		formatBalanceAssertion("ledger", "2026-12-02", "Assets:Checking", 1234.5, "USD"),
	)
}

func TestFormatBalanceAssertion_BeancountNextDay(t *testing.T) {
	assert.Equal(
		t,
		"2026-12-03 balance Assets:Checking 5000.00 INR\n",
		formatBalanceAssertion("beancount", "2026-12-02", "Assets:Checking", 5000, "INR"),
	)
}
