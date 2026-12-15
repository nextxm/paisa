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

func TestBulkTriageHandler_Actions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	journalPath := filepath.Join(tmpDir, "main.beancount")
	initial := "" +
		"2026-01-01 open Expenses:Misc\n" +
		"2026-01-01 open Expenses:Food\n" +
		"2026-01-01 open Assets:Checking\n\n" +
		"2026-12-01 ! \"Coffee Shop\"\n" +
		"  Expenses:Misc  120 INR\n" +
		"  Assets:Checking  -120 INR\n\n" +
		"2026-12-02 * \"Bookstore\" #reading\n" +
		"  Expenses:Misc  450 INR\n" +
		"  Assets:Checking  -450 INR\n"
	require.NoError(t, os.WriteFile(journalPath, []byte(initial), 0644))

	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})
	require.NoError(t, config.LoadConfig(
		fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: beancount\n", journalPath, filepath.Join(tmpDir, "paisa.db")),
		"",
	))

	router := gin.New()
	router.POST("/api/transaction/bulk-triage", BulkTriageHandler())

	runReq := func(req BulkTriageRequest) map[string]any {
		payload, err := json.Marshal(req)
		require.NoError(t, err)
		httpReq, err := http.NewRequest(http.MethodPost, "/api/transaction/bulk-triage", bytes.NewReader(payload))
		require.NoError(t, err)
		httpReq.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httpReq)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp
	}

	items := []BulkTriageItem{
		{FileName: "main.beancount", BeginLine: 5, EndLine: 7},
		{FileName: "main.beancount", BeginLine: 9, EndLine: 11},
	}

	// 1. Set status *
	resp := runReq(BulkTriageRequest{Items: items, Action: "set_status", Status: "*"})
	assert.Equal(t, float64(1), resp["updated_count"])

	// 2. Add tag #triage
	resp = runReq(BulkTriageRequest{Items: items, Action: "add_tag", Tag: "triage"})
	assert.Equal(t, float64(2), resp["updated_count"])

	// 3. Remove tag #reading
	resp = runReq(BulkTriageRequest{Items: items, Action: "remove_tag", Tag: "#reading"})
	assert.Equal(t, float64(1), resp["updated_count"])

	// 4. Replace account Expenses:Misc -> Expenses:Food
	resp = runReq(BulkTriageRequest{
		Items:       items,
		Action:      "replace_account",
		FromAccount: "Expenses:Misc",
		ToAccount:   "Expenses:Food",
	})
	assert.Equal(t, float64(2), resp["updated_count"])

	updated, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	text := string(updated)
	assert.Contains(t, text, "2026-12-01 * \"Coffee Shop\" #triage")
	assert.Contains(t, text, "2026-12-02 * \"Bookstore\" #triage")
	assert.NotContains(t, text, "#reading")
	assert.NotContains(t, text, "  Expenses:Misc")
	assert.Contains(t, text, "Expenses:Food  120 INR")
	assert.Contains(t, text, "Expenses:Food  450 INR")
}

func TestBulkTriageHelpers_LedgerTagAndBeancountTxn(t *testing.T) {
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})

	// Ledger dialect: tag goes inside ; comment and newlines are stripped
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\nledger_cli: ledger\n"), ""))
	tagged, ok := addTagToHeaderLine("2026-12-01 * Coffee Shop", "reimbursable\n;evil")
	assert.True(t, ok)
	assert.Equal(t, "2026-12-01 * Coffee Shop  ; #reimbursable;evil", tagged)

	// Beancount txn header: replaces txn with * or !
	updated, ok := setStatusOnHeaderLine(`2026-12-01 txn "Coffee Shop"`, "*")
	assert.True(t, ok)
	assert.Equal(t, `2026-12-01 * "Coffee Shop"`, updated)
}
