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
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"time"
)

func buildImportTestRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/import/statement", HandleParseStatement(db))
	r.POST("/api/import/commit", HandleCommitImport(db))
	r.GET("/api/import/last", HandleGetLastImport(db))
	r.POST("/api/import/undo", HandleUndoLastImport(db))
	r.GET("/api/import/pending", HandleGetPendingImports(db))
	r.POST("/api/import/approve", HandleApprovePendingImports(db))
	r.GET("/api/rules", HandleGetRules(db))
	r.POST("/api/rules", HandleSaveRule(db))
	r.DELETE("/api/rules/:id", HandleDeleteRule(db))
	return r
}

func TestImportRules_API(t *testing.T) {
	db := openTestDB(t)
	router := buildImportTestRouter(db)

	// 1. Create a rule
	rulePayload := `{
		"name": "Groceries Rule",
		"payee_pattern": "Whole Foods",
		"target_account": "Expenses:Groceries",
		"priority": 10
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/rules", bytes.NewBufferString(rulePayload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var saveResp struct {
		Rule  import_rule.Rule `json:"rule"`
		Saved bool             `json:"saved"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&saveResp))
	assert.True(t, saveResp.Saved)
	assert.NotZero(t, saveResp.Rule.ID)

	// 2. List rules
	reqList := httptest.NewRequest(http.MethodGet, "/api/rules", nil)
	recList := httptest.NewRecorder()
	router.ServeHTTP(recList, reqList)
	require.Equal(t, http.StatusOK, recList.Code)

	var listResp struct {
		Rules []import_rule.Rule `json:"rules"`
	}
	require.NoError(t, json.NewDecoder(recList.Body).Decode(&listResp))
	require.Len(t, listResp.Rules, 1)
	assert.Equal(t, "Groceries Rule", listResp.Rules[0].Name)

	// 3. Test Statement Parsing with the saved rule
	stmtPayload := `{
		"format": "csv",
		"content": "Date,Description,Debit,Credit\n2026-10-01,Whole Foods Market,45.20,\n"
	}`
	reqParse := httptest.NewRequest(http.MethodPost, "/api/import/statement", bytes.NewBufferString(stmtPayload))
	reqParse.Header.Set("Content-Type", "application/json")
	recParse := httptest.NewRecorder()
	router.ServeHTTP(recParse, reqParse)
	require.Equal(t, http.StatusOK, recParse.Code)

	var parseResp struct {
		TotalParsed  int `json:"total_parsed"`
		Transactions []struct {
			Payee           string `json:"payee"`
			SelectedAccount string `json:"selected_account"`
			MatchedRuleName string `json:"matched_rule_name"`
		} `json:"transactions"`
	}
	require.NoError(t, json.NewDecoder(recParse.Body).Decode(&parseResp))
	assert.Equal(t, 1, parseResp.TotalParsed)
	assert.Equal(t, "Expenses:Groceries", parseResp.Transactions[0].SelectedAccount)
	assert.Equal(t, "Groceries Rule", parseResp.Transactions[0].MatchedRuleName)
}

func TestFormatTransactionsForCommit_GroupByDate(t *testing.T) {
	db := openTestDB(t)

	req := CommitImportRequest{
		BaseAccount: "Liabilities:CreditCard:ICICI",
		GroupByDate: true,
		Transactions: []CommitCandidateTransaction{
			{
				Date:            "2026-10-11",
				Payee:           "UPI-Smart Ba-14336279452-REF998877",
				Amount:          366.55,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Groceries",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI/SWIGGY/14333153570/swiggy@icici",
				Amount:          309.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Dining",
			},
			{
				Date:            "2026-09-26",
				Payee:           "BBPS Payment received 14238609506",
				Amount:          4083.00,
				Currency:        "", // Should fallback to defaultCommodity
				IsDebit:         false,
				SelectedAccount: "Assets:Checking",
			},
		},
	}

	out := formatTransactionsForCommit(db, req, "INR")
	assert.Contains(t, out, `2026-10-11 * "Consolidated Debits (2 items)"`)
	assert.Contains(t, out, "366.55 INR  ; Smart Ba")
	assert.NotContains(t, out, "14336279452")
	assert.NotContains(t, out, "REF998877")
	assert.Contains(t, out, "309.00 INR  ; SWIGGY")
	assert.NotContains(t, out, "swiggy@icici")
	assert.Contains(t, out, "-675.55 INR")
	assert.Contains(t, out, `2026-09-26 * "Payment received"`)
	assert.NotContains(t, out, "14238609506")
	assert.Contains(t, out, "4083.00 INR")
}

func TestFormatTransactionsForCommit_ComplexBankStatementUPIStrings(t *testing.T) {
	db := openTestDB(t)

	req := CommitImportRequest{
		BaseAccount: "Liabilities:INR:CC:ICICI",
		GroupByDate: true,
		Transactions: []CommitCandidateTransaction{
			{
				Date:            "2026-10-11",
				Payee:           "UPI-628488132438-AXB20261011065534179345543681884180_UPI-628488132438-Smart Ba",
				Amount:          366.55,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Groceries",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI-153753889520-UPI5ca7522e9efb5a2887d8e2ac5a2bf462_UPI-153753889520-ZEPTONOW",
				Amount:          427.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Groceries",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI-628483076887-AXB20261011065534179345543681884170_UPI-628483076887-SWIGGY  ",
				Amount:          309.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Dining-Out",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI-628476888036-RBA01a128edf6bbb180c3c81ac01df186f8_UPI-628476888036-Amazon I",
				Amount:          403.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Shopping",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI-628476639026-RBA01a1271bf68fe97d2e804990fc5898e2_UPI-628476639026-Amazon B",
				Amount:          379.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Shopping",
			},
			{
				Date:            "2026-10-11",
				Payee:           "UPI-628476637684-APL01a1271ada1c694c5e121259e7805ae8_UPI-628476637684-Amazon I",
				Amount:          701.78,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Shopping",
			},
		},
	}

	out := formatTransactionsForCommit(db, req, "INR")
	assert.Contains(t, out, `2026-10-11 * "Consolidated Debits (6 items)"`)
	assert.Contains(t, out, "366.55 INR  ; Smart Ba")
	assert.Contains(t, out, "427.00 INR  ; ZEPTONOW")
	assert.Contains(t, out, "309.00 INR  ; SWIGGY")
	assert.Contains(t, out, "403.00 INR  ; Amazon I")
	assert.Contains(t, out, "379.00 INR  ; Amazon B")
	assert.Contains(t, out, "701.78 INR  ; Amazon I")
	assert.NotContains(t, out, "AXB20261011065534179345543681884")
	assert.NotContains(t, out, "UPI5ca7522e9efb5a2887d8e2ac5a2bf")
	assert.NotContains(t, out, "RBA01a128edf6bbb180c3c81ac01df18")
	assert.NotContains(t, out, "APL01a1271ada1c694c5e121259e7805")
}

func TestFormatTransactionsForCommit_FlagForReviewAndBeancount(t *testing.T) {
	db := openTestDB(t)
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\nledger_cli: beancount\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})

	req := CommitImportRequest{
		BaseAccount:   "Assets:Checking:SBI",
		GroupByDate:   true,
		FlagForReview: true,
		Transactions: []CommitCandidateTransaction{
			{
				Date:            "2026-10-15",
				Payee:           "UPI/SWIGGY/12345",
				Amount:          250.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Food:Dining",
			},
			{
				Date:            "2026-10-15",
				Payee:           "UPI/ZEPTO/67890",
				Amount:          150.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Food:Groceries",
			},
			{
				Date:            "2026-10-16",
				Payee:           "INTEREST CREDIT",
				Amount:          42.50,
				Currency:        "INR",
				IsDebit:         false,
				SelectedAccount: "Income:Interest",
			},
		},
	}

	out := formatTransactionsForCommit(db, req, "INR")
	assert.Contains(t, out, `2026-10-15 ! "Consolidated Debits (2 items)"`)
	assert.Contains(t, out, "250.00 INR  ; SWIGGY")
	assert.Contains(t, out, "150.00 INR  ; ZEPTO")
	assert.Contains(t, out, "-400.00 INR")
	assert.Contains(t, out, `2026-10-16 ! "INTEREST CREDIT"`)

	// Verify batch FlagForReview=true is not overridden by per-tx FlagForReview=false
	falseVal := false
	reqSingle := CommitImportRequest{
		BaseAccount:   "Assets:Checking:SBI",
		GroupByDate:   true,
		FlagForReview: true,
		Transactions: []CommitCandidateTransaction{
			{
				Date:            "2026-10-17",
				Payee:           "NETFLIX",
				Amount:          649.00,
				Currency:        "INR",
				IsDebit:         true,
				SelectedAccount: "Expenses:Entertainment",
				FlagForReview:   &falseVal,
			},
		},
	}
	singleOut := formatTransactionsForCommit(db, reqSingle, "INR")
	assert.Contains(t, singleOut, `2026-10-17 ! "NETFLIX"`)
}

func TestResolveCommitTargetFile(t *testing.T) {
	tmpDir := t.TempDir()
	orig := config.GetConfig()
	journalPath := filepath.ToSlash(filepath.Join(tmpDir, "main.ledger"))
	require.NoError(t, config.LoadConfig([]byte("journal_path: "+journalPath+"\ndb_path: paisa.db\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\n", orig.JournalPath, orig.DBPath), "")
	})

	resolved, err := resolveCommitTargetFile("import.beancount")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tmpDir, "import.beancount"), resolved)

	_, err = resolveCommitTargetFile("../outside.beancount")
	require.Error(t, err)
}

func TestHandleCommitImport_UndoLastImport(t *testing.T) {
	db := openTestDB(t)
	router := buildImportTestRouter(db)

	tmpDir := t.TempDir()
	orig := config.GetConfig()
	journalPath := filepath.ToSlash(filepath.Join(tmpDir, "main.ledger"))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.ledger"), []byte(""), 0644))
	require.NoError(t, config.LoadConfig([]byte("journal_path: "+journalPath+"\ndb_path: paisa.db\nledger_cli: ledger\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})

	payload := `{
		"base_account": "Assets:Checking:SBI",
		"commodity": "INR",
		"target_file": "import.beancount",
		"flag_for_review": true,
		"transactions": [{
			"date": "2026-10-15",
			"payee": "SWIGGY",
			"amount": 250.0,
			"currency": "INR",
			"is_debit": true,
			"selected_account": "Expenses:Food:Dining"
		}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/import/commit", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	targetPath := filepath.Join(tmpDir, "import.beancount")
	written, err := os.ReadFile(targetPath)
	require.NoError(t, err)
	assert.Contains(t, string(written), `2026-10-15 ! "SWIGGY"`)

	// Check /api/import/last
	recLast := httptest.NewRecorder()
	router.ServeHTTP(recLast, httptest.NewRequest(http.MethodGet, "/api/import/last", nil))
	require.Equal(t, http.StatusOK, recLast.Code)
	assert.Contains(t, recLast.Body.String(), `"committed_count":1`)

	// Undo last import
	recUndo := httptest.NewRecorder()
	router.ServeHTTP(recUndo, httptest.NewRequest(http.MethodPost, "/api/import/undo", nil))
	require.Equal(t, http.StatusOK, recUndo.Code)
	assert.Contains(t, recUndo.Body.String(), `"reverted_count":1`)

	reverted, err := os.ReadFile(targetPath)
	require.NoError(t, err)
	assert.Equal(t, "", string(reverted))
}

func TestHandlePendingAndApproveImports(t *testing.T) {
	db := openTestDB(t)
	router := buildImportTestRouter(db)

	tmpDir := t.TempDir()
	orig := config.GetConfig()
	journalPath := filepath.ToSlash(filepath.Join(tmpDir, "main.ledger"))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.ledger"), []byte(""), 0644))
	importFile := filepath.Join(tmpDir, "import.beancount")
	require.NoError(t, os.WriteFile(importFile, []byte("2026-10-15 ! \"SWIGGY\"\n  Assets:Checking:SBI  -250.00 INR\n  Expenses:Food:Dining  250.00 INR\n"), 0644))
	require.NoError(t, config.LoadConfig([]byte("journal_path: "+journalPath+"\ndb_path: paisa.db\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\n", orig.JournalPath, orig.DBPath), "")
	})

	d := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID:        "tx-pending-1",
		Date:                 d,
		Payee:                "SWIGGY",
		Account:              "Expenses:Food:Dining",
		Amount:               decimal.NewFromFloat(250.00),
		Commodity:            "INR",
		Status:               "pending",
		FileName:             "import.beancount",
		TransactionBeginLine: 1,
		TransactionEndLine:   3,
	}).Error)

	recPending := httptest.NewRecorder()
	router.ServeHTTP(recPending, httptest.NewRequest(http.MethodGet, "/api/import/pending", nil))
	require.Equal(t, http.StatusOK, recPending.Code)
	assert.Contains(t, recPending.Body.String(), `"total":1`)
	assert.Contains(t, recPending.Body.String(), `"SWIGGY"`)

	approvePayload := `{"items":[{"file_name":"import.beancount","begin_line":1}]}`
	reqApprove := httptest.NewRequest(http.MethodPost, "/api/import/approve", bytes.NewBufferString(approvePayload))
	reqApprove.Header.Set("Content-Type", "application/json")
	recApprove := httptest.NewRecorder()
	router.ServeHTTP(recApprove, reqApprove)
	require.Equal(t, http.StatusOK, recApprove.Code)
	assert.Contains(t, recApprove.Body.String(), `"approved_count":1`)

	updated, err := os.ReadFile(importFile)
	require.NoError(t, err)
	assert.Contains(t, string(updated), `2026-10-15 * "SWIGGY"`)
}

func TestFormatTransactionsForCommit_InvestmentLot(t *testing.T) {
	db := openTestDB(t)
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\nledger_cli: beancount\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig(fmt.Appendf(nil, "journal_path: %s\ndb_path: %s\nledger_cli: %s\n", orig.JournalPath, orig.DBPath, orig.LedgerCli), "")
	})

	req := CommitImportRequest{
		BaseAccount:   "Assets:Checking:Zerodha",
		FlagForReview: true,
		Transactions: []CommitCandidateTransaction{
			{
				Date:            "2026-10-15",
				Payee:           "Buy NIFTY",
				Amount:          2577.75,
				Currency:        "INR",
				IsDebit:         true,
				Units:           10.5,
				Price:           245.50,
				Commodity:       "NIFTY",
				Action:          "buy",
				SelectedAccount: "Assets:Equity:NIFTY",
			},
		},
	}

	out := formatTransactionsForCommit(db, req, "INR")
	assert.Contains(t, out, `2026-10-15 ! "Buy NIFTY"`)
	assert.Contains(t, out, "10.5000 NIFTY {245.50 INR}")
	assert.Contains(t, out, "-2577.75 INR")
}
