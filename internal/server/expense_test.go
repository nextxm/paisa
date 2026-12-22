package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parseDay parses a YYYY-MM-DD string into a time.Time for seeding test data.
func parseDay(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// ---------------------------------------------------------------------------
// expenseCategory unit tests
// ---------------------------------------------------------------------------

func TestExpenseCategory(t *testing.T) {
	cases := []struct {
		account string
		want    string
	}{
		{"Expenses:Groceries", "Groceries"},
		{"Expenses:Groceries:Supermarket", "Groceries"},
		{"Expenses:Tax", "Tax"},
		{"Expenses", "Expenses"},
		{"", ""},
	}
	for _, tc := range cases {
		t.Run(tc.account, func(t *testing.T) {
			assert.Equal(t, tc.want, expenseCategory(tc.account))
		})
	}
}

// ---------------------------------------------------------------------------
// ComputeExpenseTrends unit tests
// ---------------------------------------------------------------------------

// TestComputeExpenseTrends_EmptyDB verifies that an empty database returns no
// trends.
func TestComputeExpenseTrends_EmptyDB(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	trends := ComputeExpenseTrends(db)
	assert.Empty(t, trends)
}

// TestComputeExpenseTrends_CurrentOnly verifies the case where there are
// expenses only in the current 30-day window (no previous-window expenses).
// VariancePct must be nil.
func TestComputeExpenseTrends_CurrentOnly(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2024-03-15"), // within last 30 days
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(100),
		Commodity:     "INR",
	}).Error)

	trends := ComputeExpenseTrends(db)
	require.Len(t, trends, 1)

	tr := trends[0]
	assert.Equal(t, "Groceries", tr.Category)
	assert.True(t, tr.CurrentMonth.Equal(decimal.NewFromFloat(100)))
	assert.True(t, tr.PreviousMonth.IsZero())
	assert.True(t, tr.Variance.Equal(decimal.NewFromFloat(100)))
	assert.Nil(t, tr.VariancePct, "VariancePct must be nil when previous is zero")
}

// TestComputeExpenseTrends_PreviousOnly verifies the case where there are
// expenses only in the previous 30-day window.  Current is zero; VariancePct
// is computed as -100%.
func TestComputeExpenseTrends_PreviousOnly(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2024-02-10"), // 39 days ago → previous window
		Account:       "Expenses:Utilities",
		Amount:        decimal.NewFromFloat(80),
		Commodity:     "INR",
	}).Error)

	trends := ComputeExpenseTrends(db)
	require.Len(t, trends, 1)

	tr := trends[0]
	assert.Equal(t, "Utilities", tr.Category)
	assert.True(t, tr.CurrentMonth.IsZero())
	assert.True(t, tr.PreviousMonth.Equal(decimal.NewFromFloat(80)))
	assert.True(t, tr.Variance.Equal(decimal.NewFromFloat(-80)))
	require.NotNil(t, tr.VariancePct)
	assert.True(t, tr.VariancePct.Equal(decimal.NewFromFloat(-100)))
}

// TestComputeExpenseTrends_VariancePct verifies the percentage calculation
// (current - previous) / previous * 100, rounded to 2 decimal places.
func TestComputeExpenseTrends_VariancePct(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	// previous window expense
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2024-02-10"),
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(420),
		Commodity:     "INR",
	}).Error)
	// current window expense
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t2",
		Date:          parseDay("2024-03-15"),
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(450),
		Commodity:     "INR",
	}).Error)

	trends := ComputeExpenseTrends(db)
	require.Len(t, trends, 1)

	tr := trends[0]
	assert.Equal(t, "Groceries", tr.Category)
	assert.True(t, tr.CurrentMonth.Equal(decimal.NewFromFloat(450)))
	assert.True(t, tr.PreviousMonth.Equal(decimal.NewFromFloat(420)))
	assert.True(t, tr.Variance.Equal(decimal.NewFromFloat(30)))
	require.NotNil(t, tr.VariancePct)
	// (450 - 420) / 420 * 100 = 7.142857... rounded to 2dp = 7.14
	assert.Truef(t, tr.VariancePct.Equal(decimal.NewFromFloat(7.14)), "got %s", tr.VariancePct.String())
}

// TestComputeExpenseTrends_TaxExcluded verifies that Expenses:Tax postings are
// not included in the trend results.
func TestComputeExpenseTrends_TaxExcluded(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2024-03-15"),
		Account:       "Expenses:Tax:IncomeTax",
		Amount:        decimal.NewFromFloat(5000),
		Commodity:     "INR",
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t2",
		Date:          parseDay("2024-03-16"),
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(300),
		Commodity:     "INR",
	}).Error)

	trends := ComputeExpenseTrends(db)
	// Only Groceries should appear; Tax must be excluded.
	require.Len(t, trends, 1)
	assert.Equal(t, "Groceries", trends[0].Category)
}

// TestComputeExpenseTrends_MultipleCategories verifies that multiple categories
// are returned sorted alphabetically.
func TestComputeExpenseTrends_MultipleCategories(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	accounts := []string{"Expenses:Utilities", "Expenses:Groceries", "Expenses:Dining"}
	for i, acc := range accounts {
		require.NoError(t, db.Create(&posting.Posting{
			TransactionID: "t" + strconv.Itoa(i),
			Date:          parseDay("2024-03-15"),
			Account:       acc,
			Amount:        decimal.NewFromFloat(float64((i + 1) * 100)),
			Commodity:     "INR",
		}).Error)
	}

	trends := ComputeExpenseTrends(db)
	require.Len(t, trends, 3)
	assert.Equal(t, "Dining", trends[0].Category)
	assert.Equal(t, "Groceries", trends[1].Category)
	assert.Equal(t, "Utilities", trends[2].Category)
}

// TestComputeExpenseTrends_OutsideWindowIgnored verifies that postings older
// than 60 days are not included in either window.
func TestComputeExpenseTrends_OutsideWindowIgnored(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	// This posting is 61 days before "now" – outside the 60-day window.
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2024-01-19"),
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(500),
		Commodity:     "INR",
	}).Error)

	trends := ComputeExpenseTrends(db)
	assert.Empty(t, trends, "postings outside the 60-day window must be ignored")
}

func TestComputeYoYMonthlySeries_InitializesYearsAndHandlesLeapDay(t *testing.T) {
	utils.SetNow("2025-03-20")
	defer utils.UnsetNow()

	series := computeYoYMonthlySeries(
		[]posting.Posting{
			{Date: parseDay("2024-02-29"), Amount: decimal.NewFromFloat(120.5)},
			{Date: parseDay("2025-01-03"), Amount: decimal.NewFromFloat(80)},
		},
		2,
		0,
		nil,
	)

	require.Contains(t, series, "2025")
	require.Contains(t, series, "2024")
	assert.Len(t, series["2025"].Month, 12)
	assert.Len(t, series["2024"].Month, 12)

	assert.True(t, series["2024"].Month["2024-02"].Equal(decimal.NewFromFloat(120.5)))
	assert.True(t, series["2025"].Month["2025-01"].Equal(decimal.NewFromFloat(80)))
}

func TestGetExpense_MultiYearSeries(t *testing.T) {
	loadTestConfig(t, false)
	utils.SetNow("2025-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t1",
		Date:          parseDay("2025-01-10"),
		Account:       "Expenses:Groceries",
		Amount:        decimal.NewFromFloat(100),
		Commodity:     "INR",
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "t2",
		Date:          parseDay("2024-01-12"),
		Account:       "Expenses:Dining",
		Amount:        decimal.NewFromFloat(60),
		Commodity:     "INR",
	}).Error)

	response := GetExpense(db, 2, 0, "")
	series := response["multi_year"].(map[string]YoYMonthlySeries)

	assert.True(t, series["2025"].Total.Equal(decimal.NewFromFloat(100)))
	assert.True(t, series["2024"].Total.Equal(decimal.NewFromFloat(60)))
	assert.True(t, series["2025"].Month["2025-01"].Equal(decimal.NewFromFloat(100)))
	assert.True(t, series["2024"].Month["2024-01"].Equal(decimal.NewFromFloat(60)))
}

func TestGetDailyExpense_GroupsByDateAndCategory(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	for _, seeded := range []posting.Posting{
		{
			TransactionID: "t1",
			Date:          parseDay("2024-02-03"),
			Account:       "Expenses:Groceries",
			Amount:        decimal.NewFromInt(50),
			Commodity:     "INR",
		},
		{
			TransactionID: "t2",
			Date:          parseDay("2024-02-03"),
			Account:       "Expenses:Dining",
			Amount:        decimal.NewFromInt(30),
			Commodity:     "INR",
		},
		{
			TransactionID: "t3",
			Date:          parseDay("2024-02-04"),
			Account:       "Expenses:Groceries",
			Amount:        decimal.NewFromInt(20),
			Commodity:     "INR",
		},
		{
			TransactionID: "t4",
			Date:          parseDay("2024-02-03"),
			Account:       "Expenses:Tax:IncomeTax",
			Amount:        decimal.NewFromInt(500),
			Commodity:     "INR",
		},
	} {
		require.NoError(t, db.Create(&seeded).Error)
	}

	response := GetDailyExpense(db, parseDay("2024-02-01"), parseDay("2024-02-29"), true)
	require.Equal(t, parseDay("2024-02-01"), response.FromDate)
	require.Equal(t, parseDay("2024-02-29"), response.ToDate)
	require.Equal(t, []string{"Dining", "Groceries"}, response.Categories)
	require.Len(t, response.Days, 2)

	assert.True(t, response.Days[0].Date.Equal(parseDay("2024-02-03")))
	assert.True(t, response.Days[0].Total.Equal(decimal.NewFromInt(80)))
	assert.True(t, response.Days[0].ByCategory["Dining"].Equal(decimal.NewFromInt(30)))
	assert.True(t, response.Days[0].ByCategory["Groceries"].Equal(decimal.NewFromInt(50)))

	assert.True(t, response.Days[1].Date.Equal(parseDay("2024-02-04")))
	assert.True(t, response.Days[1].Total.Equal(decimal.NewFromInt(20)))
	assert.True(t, response.Days[1].ByCategory["Groceries"].Equal(decimal.NewFromInt(20)))
}

func TestExpenseDailyEndpoint_InvalidRangeReturns400(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodGet, "/api/expense/daily?from=2024-03-01&to=2024-02-01", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var envelope map[string]ErrorDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	assert.Equal(t, ErrCodeInvalidRequest, envelope["error"].Code)
	assert.Equal(t, "from cannot be after to", envelope["error"].Message)
}

func TestGetDailyExpense_AppliesReportCurrencyFX(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	// Seed INR -> USD FX rate (1 USD = 80 INR, or 1 INR = 0.0125 USD)
	require.NoError(t, db.Create(&price.Price{
		Date:           parseDay("2024-02-01"),
		CommodityType:  config.Unknown,
		CommodityID:    "USD",
		CommodityName:  "USD",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(80),
		Source:         "test",
	}).Error)

	require.NoError(t, db.Create(&posting.Posting{
		Date:          parseDay("2024-02-02"),
		Account:       "Expenses:Dining",
		Amount:        decimal.NewFromInt(800),
		Commodity:     "INR",
		TransactionID: "tx-fx-1",
	}).Error)

	response := GetDailyExpense(db, parseDay("2024-02-01"), parseDay("2024-02-29"), true, "USD")
	require.Len(t, response.Days, 1)
	assert.True(t, response.Days[0].Total.Equal(decimal.NewFromInt(10)), "expected 800 INR = 10 USD, got %s", response.Days[0].Total)
	assert.True(t, response.Days[0].ByCategory["Dining"].Equal(decimal.NewFromInt(10)))
}
