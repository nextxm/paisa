package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type transactionListResponse struct {
	TotalCount   int `json:"total_count"`
	Transactions []struct {
		ID       string `json:"id"`
		Payee    string `json:"payee"`
		Postings []struct {
			Account string `json:"account"`
		} `json:"postings"`
	} `json:"transactions"`
}

func buildTransactionRouter(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	r := gin.New()
	r.GET("/api/transaction", func(c *gin.Context) {
		GetTransactionsHandler(db, c)
	})
	return r
}

func seedTransactions(t *testing.T, db *gorm.DB, postings []posting.Posting) {
	t.Helper()
	for i := range postings {
		require.NoError(t, db.Create(&postings[i]).Error)
	}
}

func decodeTransactionResponse(t *testing.T, rec *httptest.ResponseRecorder) transactionListResponse {
	t.Helper()
	var body transactionListResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	return body
}

func TestGetTransactionsHandler_NoFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)
	req := httptest.NewRequest(http.MethodGet, "/api/transaction", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 2, "expected 2 transactions without filter")
}

func TestGetTransactionsHandler_AccountFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx3", Date: d, Payee: "Investment", Account: "assets:savings", Forecast: false},
		{TransactionID: "tx3", Date: d, Payee: "Investment", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)

	// Filter to "assets:savings" — should only get tx3
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?account=assets:savings", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 1, "expected 1 transaction for assets:savings")
	assert.Equal(t, "Investment", body.Transactions[0].Payee)
}

func TestGetTransactionsHandler_AccountPrefixFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx1", Date: d, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx2", Date: d, Payee: "Groceries", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)

	// Filter to "income" prefix — should only get tx1
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?account=income", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 1, "expected 1 transaction for income prefix")
	assert.Equal(t, "Salary", body.Transactions[0].Payee)
}

func TestGetTransactionsHandler_LimitFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 16, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 1, 17, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "expenses:rent", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)

	req := httptest.NewRequest(http.MethodGet, "/api/transaction?limit=2", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 2, "expected 2 transactions with limit=2")
}

func TestGetTransactionsHandler_OffsetFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 16, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 1, 17, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "expenses:rent", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)

	// Transactions are sorted newest-first: Rent (d3), Salary (d2), Groceries (d1).
	// offset=1 should skip Rent and return Salary and Groceries.
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?offset=1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 2, "expected 2 transactions with offset=1")
	assert.Equal(t, "Salary", body.Transactions[0].Payee)
}

func TestGetTransactionsHandler_LimitAndOffsetFilter(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 16, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 1, 17, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "expenses:food", Forecast: false},
		{TransactionID: "tx1", Date: d1, Payee: "Groceries", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "income:salary", Forecast: false},
		{TransactionID: "tx2", Date: d2, Payee: "Salary", Account: "assets:checking", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "expenses:rent", Forecast: false},
		{TransactionID: "tx3", Date: d3, Payee: "Rent", Account: "assets:checking", Forecast: false},
	})

	r := buildTransactionRouter(t, db)

	// newest-first: Rent, Salary, Groceries → offset=1&limit=1 should return just Salary
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?offset=1&limit=1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	require.Len(t, body.Transactions, 1, "expected 1 transaction with offset=1&limit=1")
	assert.Equal(t, "Salary", body.Transactions[0].Payee)
}

func TestParseTransactionFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(
		http.MethodGet,
		"/api/transaction?q=Amazon&amount_min=10.5&amount_max=200&account=expenses:shopping&commodity=INR&date_from=2024-01-01&date_to=2024-12-31",
		nil,
	)

	filters := parseTransactionFilters(c)

	require.NotNil(t, filters.AmountMin)
	require.NotNil(t, filters.AmountMax)
	require.NotNil(t, filters.DateFrom)
	require.NotNil(t, filters.DateTo)
	assert.Equal(t, "Amazon", filters.Query)
	assert.Equal(t, 10.5, *filters.AmountMin)
	assert.Equal(t, 200.0, *filters.AmountMax)
	assert.Equal(t, "expenses:shopping", filters.Account)
	assert.Equal(t, "INR", filters.Commodity)
	assert.Equal(t, "2024-01-01", filters.DateFrom.Format("2006-01-02"))
	assert.Equal(t, "2024-12-31", filters.DateTo.Format("2006-01-02"))
}

func TestParseTransactionFilters_InvalidValuesIgnored(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(
		http.MethodGet,
		"/api/transaction?amount_min=invalid&amount_max=oops&date_from=bad&date_to=nope",
		nil,
	)

	filters := parseTransactionFilters(c)

	assert.Nil(t, filters.AmountMin)
	assert.Nil(t, filters.AmountMax)
	assert.Nil(t, filters.DateFrom)
	assert.Nil(t, filters.DateTo)
}

func TestGetTransactionsHandler_CombinedFilters(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 3, 10, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{
			TransactionID: "tx1", Date: d1, Payee: "Amazon Purchase", Account: "expenses:shopping",
			Commodity: "INR", Amount: decimal.NewFromInt(-15000), TransactionNote: "electronics order", Forecast: false,
		},
		{
			TransactionID: "tx1", Date: d1, Payee: "Amazon Purchase", Account: "assets:checking",
			Commodity: "INR", Amount: decimal.NewFromInt(15000), TransactionNote: "electronics order", Forecast: false,
		},
		{
			TransactionID: "tx2", Date: d2, Payee: "Amazon Pantry", Account: "expenses:groceries",
			Commodity: "INR", Amount: decimal.NewFromInt(-9000), TransactionNote: "grocery order", Forecast: false,
		},
		{
			TransactionID: "tx2", Date: d2, Payee: "Amazon Pantry", Account: "assets:checking",
			Commodity: "INR", Amount: decimal.NewFromInt(9000), TransactionNote: "grocery order", Forecast: false,
		},
		{
			TransactionID: "tx3", Date: d1, Payee: "Amazon USD Purchase", Account: "expenses:shopping",
			Commodity: "USD", Amount: decimal.NewFromInt(-16000), TransactionNote: "electronics order", Forecast: false,
		},
		{
			TransactionID: "tx3", Date: d1, Payee: "Amazon USD Purchase", Account: "assets:checking",
			Commodity: "USD", Amount: decimal.NewFromInt(16000), TransactionNote: "electronics order", Forecast: false,
		},
	})

	r := buildTransactionRouter(t, db)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/transaction?q=amazon&amount_min=10000&amount_max=20000&account=expenses:shopping&commodity=INR&date_from=2024-01-01&date_to=2024-01-31",
		nil,
	)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	require.Len(t, body.Transactions, 1, "expected only one transaction matching all filters")
	assert.Equal(t, "Amazon Purchase", body.Transactions[0].Payee)
	assert.Equal(t, 1, body.TotalCount)
}

func TestGetTransactionsHandler_PaginationStatusAndTag(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 12, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 1, 14, 0, 0, 0, 0, time.UTC)

	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Rent", Account: "expenses:housing", Status: "cleared", TagRecurring: "rent"},
		{TransactionID: "tx1", Date: d1, Payee: "Rent", Account: "assets:checking", Status: "cleared", TagRecurring: "rent"},
		{TransactionID: "tx2", Date: d2, Payee: "Flight", Account: "expenses:travel", Status: "pending", TransactionNote: "Goa #vacation"},
		{TransactionID: "tx2", Date: d2, Payee: "Flight", Account: "assets:checking", Status: "pending", TransactionNote: "Goa #vacation"},
		{TransactionID: "tx3", Date: d3, Payee: "Cafe", Account: "expenses:food", Status: "unmarked"},
		{TransactionID: "tx3", Date: d3, Payee: "Cafe", Account: "assets:checking", Status: "unmarked"},
	})

	r := buildTransactionRouter(t, db)

	// 1. Pagination returns total_count=3 even with limit=1&offset=1
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?limit=1&offset=1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Equal(t, 3, body.TotalCount)
	require.Len(t, body.Transactions, 1)
	assert.Equal(t, "Flight", body.Transactions[0].Payee)

	// 2. Status filter
	reqPending := httptest.NewRequest(http.MethodGet, "/api/transaction?status=pending", nil)
	recPending := httptest.NewRecorder()
	r.ServeHTTP(recPending, reqPending)
	require.Equal(t, http.StatusOK, recPending.Code)
	bodyPending := decodeTransactionResponse(t, recPending)
	assert.Equal(t, 1, bodyPending.TotalCount)
	assert.Equal(t, "Flight", bodyPending.Transactions[0].Payee)

	// 3. Tag filter (note #tag and recurring tag)
	reqTag := httptest.NewRequest(http.MethodGet, "/api/transaction?tag=vacation", nil)
	recTag := httptest.NewRecorder()
	r.ServeHTTP(recTag, reqTag)
	require.Equal(t, http.StatusOK, recTag.Code)
	bodyTag := decodeTransactionResponse(t, recTag)
	assert.Equal(t, 1, bodyTag.TotalCount)
	assert.Equal(t, "Flight", bodyTag.Transactions[0].Payee)
}

func TestGetTransactionsHandler_AccountRunningBalancesWithPagination(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 1, 20, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Salary", Account: "assets:checking", Amount: decimal.NewFromInt(5000), Commodity: "INR"},
		{TransactionID: "tx1", Date: d1, Payee: "Salary", Account: "income:salary", Amount: decimal.NewFromInt(-5000), Commodity: "INR"},
		{TransactionID: "tx2", Date: d2, Payee: "Rent", Account: "assets:checking", Amount: decimal.NewFromInt(-1500), Commodity: "INR"},
		{TransactionID: "tx2", Date: d2, Payee: "Rent", Account: "expenses:rent", Amount: decimal.NewFromInt(1500), Commodity: "INR"},
		{TransactionID: "tx3", Date: d3, Payee: "Groceries", Account: "assets:checking", Amount: decimal.NewFromInt(-300), Commodity: "INR"},
		{TransactionID: "tx3", Date: d3, Payee: "Groceries", Account: "expenses:food", Amount: decimal.NewFromInt(300), Commodity: "INR"},
	})

	r := buildTransactionRouter(t, db)

	// Page 1 (newest): tx3 (-300) -> running balance 3200, filtered_total = 3200
	req1 := httptest.NewRequest(http.MethodGet, "/api/transaction?account=assets:checking&limit=1&offset=0", nil)
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	var resp1 struct {
		TotalCount         int                `json:"total_count"`
		FilteredTotal      float64            `json:"filtered_total"`
		RunningBalanceMode string             `json:"running_balance_mode"`
		RunningBalances    map[string]float64 `json:"running_balances"`
		Transactions       []struct {
			ID string `json:"id"`
		} `json:"transactions"`
	}
	require.NoError(t, json.NewDecoder(rec1.Body).Decode(&resp1))
	assert.Equal(t, 3, resp1.TotalCount)
	assert.Equal(t, 3200.0, resp1.FilteredTotal)
	assert.Equal(t, "account", resp1.RunningBalanceMode)
	require.Len(t, resp1.Transactions, 1)
	assert.Equal(t, "tx3", resp1.Transactions[0].ID)
	assert.Equal(t, 3200.0, resp1.RunningBalances["tx3"])

	// Page 2 (offset=1): tx2 (-1500) -> running balance 3500 (5000 - 1500)
	req2 := httptest.NewRequest(http.MethodGet, "/api/transaction?account=assets:checking&limit=1&offset=1", nil)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)

	var resp2 struct {
		RunningBalances map[string]float64 `json:"running_balances"`
		Transactions    []struct {
			ID string `json:"id"`
		} `json:"transactions"`
	}
	require.NoError(t, json.NewDecoder(rec2.Body).Decode(&resp2))
	require.Len(t, resp2.Transactions, 1)
	assert.Equal(t, "tx2", resp2.Transactions[0].ID)
	assert.Equal(t, 3500.0, resp2.RunningBalances["tx2"])
}

func TestGetTransactionsHandler_SameDateCreditsBeforeDebits(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	// Seed debit (tx1) with lower ID and credit (tx2) with higher ID on the same date.
	// Chronologically, credit (tx2: +5000 -> 5000) must be applied before debit (tx1: -3000 -> 2000).
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d, Payee: "Rent", Account: "assets:checking", Amount: decimal.NewFromInt(-3000), Commodity: "INR"},
		{TransactionID: "tx1", Date: d, Payee: "Rent", Account: "expenses:rent", Amount: decimal.NewFromInt(3000), Commodity: "INR"},
		{TransactionID: "tx2", Date: d, Payee: "Salary", Account: "assets:checking", Amount: decimal.NewFromInt(5000), Commodity: "INR"},
		{TransactionID: "tx2", Date: d, Payee: "Salary", Account: "income:salary", Amount: decimal.NewFromInt(-5000), Commodity: "INR"},
	})

	r := buildTransactionRouter(t, db)
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?account=assets:checking", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		RunningBalances map[string]float64 `json:"running_balances"`
		Transactions    []struct {
			ID string `json:"id"`
		} `json:"transactions"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	require.Len(t, resp.Transactions, 2)
	// Newest-first display: debit (tx1) on top with final 2000, credit (tx2) below with 5000.
	assert.Equal(t, "tx1", resp.Transactions[0].ID)
	assert.Equal(t, 2000.0, resp.RunningBalances["tx1"])
	assert.Equal(t, "tx2", resp.Transactions[1].ID)
	assert.Equal(t, 5000.0, resp.RunningBalances["tx2"])
}

func TestGetTransactionsHandler_ActualCurrencyRunningBalance(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC)
	// Quantity is in USD (actual currency), while Amount is converted to INR (default currency).
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Deposit", Account: "assets:checking:us", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(8400), Commodity: "USD"},
		{TransactionID: "tx1", Date: d1, Payee: "Deposit", Account: "income:salary", Quantity: decimal.NewFromInt(-100), Amount: decimal.NewFromInt(-8400), Commodity: "USD"},
		{TransactionID: "tx2", Date: d2, Payee: "Coffee", Account: "assets:checking:us", Quantity: decimal.NewFromInt(-15), Amount: decimal.NewFromInt(-1260), Commodity: "USD"},
		{TransactionID: "tx2", Date: d2, Payee: "Coffee", Account: "expenses:food", Quantity: decimal.NewFromInt(15), Amount: decimal.NewFromInt(1260), Commodity: "USD"},
	})

	r := buildTransactionRouter(t, db)
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?account=assets:checking:us", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		RunningBalanceCommodity   string                        `json:"running_balance_commodity"`
		FilteredTotal             float64                       `json:"filtered_total"`
		FilteredTotals            map[string]float64            `json:"filtered_totals"`
		RunningBalanceByCommodity map[string]map[string]float64 `json:"running_balance_by_commodity"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "USD", resp.RunningBalanceCommodity)
	assert.Equal(t, 85.0, resp.FilteredTotal)
	assert.Equal(t, 85.0, resp.FilteredTotals["USD"])
	assert.Equal(t, 100.0, resp.RunningBalanceByCommodity["tx1"]["USD"])
	assert.Equal(t, 85.0, resp.RunningBalanceByCommodity["tx2"]["USD"])
}

func TestGetTransactionsHandler_IgnoresNaNAndInfAmountFilters(t *testing.T) {
	db := openTestDB(t)
	gin.SetMode(gin.TestMode)

	d1 := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	seedTransactions(t, db, []posting.Posting{
		{TransactionID: "tx1", Date: d1, Payee: "Coffee", Account: "expenses:food", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100), Commodity: "INR"},
		{TransactionID: "tx1", Date: d1, Payee: "Coffee", Account: "assets:checking", Quantity: decimal.NewFromInt(-100), Amount: decimal.NewFromInt(-100), Commodity: "INR"},
	})

	r := buildTransactionRouter(t, db)
	req := httptest.NewRequest(http.MethodGet, "/api/transaction?amount_min=NaN&amount_max=Inf", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := decodeTransactionResponse(t, rec)
	assert.Len(t, body.Transactions, 1)
}
