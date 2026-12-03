package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestReportSummaryAndAsOfDateEndpoints(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ndefault_currency: INR\nchecking_accounts:\n  - Assets:Checking\n"), ""))
	db := openTestDB(t)

	d1 := time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 2, 15, 0, 0, 0, 0, time.UTC)

	seed := []posting.Posting{
		{TransactionID: "t1", Date: d1, Payee: "Employer", Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-100000), Amount: decimal.NewFromInt(-100000)},
		{TransactionID: "t1", Date: d1, Payee: "Employer", Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(100000), Amount: decimal.NewFromInt(100000)},
		{TransactionID: "t2", Date: d1, Payee: "Supermarket", Account: "Expenses:Groceries", Commodity: "INR", Quantity: decimal.NewFromInt(15000), Amount: decimal.NewFromInt(15000)},
		{TransactionID: "t2", Date: d1, Payee: "Supermarket", Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(-15000), Amount: decimal.NewFromInt(-15000)},
		{TransactionID: "t3", Date: d2, Payee: "Employer", Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-100000), Amount: decimal.NewFromInt(-100000)},
		{TransactionID: "t3", Date: d2, Payee: "Employer", Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(100000), Amount: decimal.NewFromInt(100000)},
		{TransactionID: "t4", Date: d2, Payee: "Rent", Account: "Expenses:Housing", Commodity: "INR", Quantity: decimal.NewFromInt(25000), Amount: decimal.NewFromInt(25000)},
		{TransactionID: "t4", Date: d2, Payee: "Rent", Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(-25000), Amount: decimal.NewFromInt(-25000)},
	}
	require.NoError(t, db.Create(&seed).Error)

	gin.SetMode(gin.TestMode)
	router := Build(db, false)

	// 1. /api/report/summary for 2025-02 should show net worth start=85000, end=160000, income=100000, expenses=25000
	req := httptest.NewRequest(http.MethodGet, "/api/report/summary?period=2025-02", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var summary ReportSummary
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &summary))
	require.Equal(t, "2025-02", summary.Period)
	require.True(t, summary.Networth.Start.Equal(decimal.NewFromInt(85000)), "expected start 85000, got %s", summary.Networth.Start)
	require.True(t, summary.Networth.End.Equal(decimal.NewFromInt(160000)), "expected end 160000, got %s", summary.Networth.End)
	require.True(t, summary.Networth.Change.Equal(decimal.NewFromInt(75000)))
	require.True(t, summary.CashFlow.Income.Equal(decimal.NewFromInt(100000)))
	require.True(t, summary.CashFlow.Expenses.Equal(decimal.NewFromInt(25000)))
	require.True(t, summary.CashFlow.NetSavings.Equal(decimal.NewFromInt(75000)))

	// 2. /api/dashboard?as_of_date=2025-01-31 should exclude February transactions
	reqDash := httptest.NewRequest(http.MethodGet, "/api/dashboard?as_of_date=2025-01-31", nil)
	wDash := httptest.NewRecorder()
	router.ServeHTTP(wDash, reqDash)
	require.Equal(t, http.StatusOK, wDash.Code)

	var dashResp struct {
		Networth struct {
			Networth struct {
				BalanceAmount decimal.Decimal `json:"balanceAmount"`
			} `json:"networth"`
		} `json:"networth"`
	}
	require.NoError(t, json.Unmarshal(wDash.Body.Bytes(), &dashResp))
	require.True(t, dashResp.Networth.Networth.BalanceAmount.Equal(decimal.NewFromInt(85000)), "expected Jan networth 85000, got %s", dashResp.Networth.Networth.BalanceAmount)

	// 3. /api/networth?as_of_date=2025-01-31 should only include Jan timeline
	reqNW := httptest.NewRequest(http.MethodGet, "/api/networth?as_of_date=2025-01-31", nil)
	wNW := httptest.NewRecorder()
	router.ServeHTTP(wNW, reqNW)
	require.Equal(t, http.StatusOK, wNW.Code)

	var nwResp struct {
		NetworthTimeline []Networth `json:"networthTimeline"`
	}
	require.NoError(t, json.Unmarshal(wNW.Body.Bytes(), &nwResp))
	require.NotEmpty(t, nwResp.NetworthTimeline)
	last := nwResp.NetworthTimeline[len(nwResp.NetworthTimeline)-1]
	require.True(t, last.BalanceAmount.Equal(decimal.NewFromInt(85000)), "expected Jan networth 85000, got %s", last.BalanceAmount)

	// 4. /api/cash_flow?as_of_date=2025-01-31 should only have Jan
	reqCF := httptest.NewRequest(http.MethodGet, "/api/cash_flow?as_of_date=2025-01-31", nil)
	wCF := httptest.NewRecorder()
	router.ServeHTTP(wCF, reqCF)
	require.Equal(t, http.StatusOK, wCF.Code)

	var cfResp struct {
		CashFlows []CashFlow `json:"cash_flows"`
	}
	require.NoError(t, json.Unmarshal(wCF.Body.Bytes(), &cfResp))
	require.Len(t, cfResp.CashFlows, 1)
	require.True(t, cfResp.CashFlows[0].Income.Equal(decimal.NewFromInt(100000)))

	// 5. /api/gain?as_of_date=2025-01-31 should succeed
	reqGain := httptest.NewRequest(http.MethodGet, "/api/gain?as_of_date=2025-01-31", nil)
	wGain := httptest.NewRecorder()
	router.ServeHTTP(wGain, reqGain)
	require.Equal(t, http.StatusOK, wGain.Code)
}
