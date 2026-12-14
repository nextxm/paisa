package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeConfiguredBudgetTargets(t *testing.T) {
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	expenses := []posting.Posting{
		{Date: month, Account: "Expenses:Food", Amount: decimal.NewFromInt(3000)},
	}
	targets := []config.BudgetTarget{
		{Account: "Expenses:Food", Amount: 8000},
		{Account: "Expenses:Rent", Amount: 20000},
	}

	merged := mergeConfiguredBudgetTargets(nil, expenses, targets, month)
	require.GreaterOrEqual(t, len(merged), 2)

	foundFood := false
	foundRent := false
	for _, p := range merged {
		if p.Date.Format("2006-01") == "2026-12" && p.Account == "Expenses:Food" {
			assert.True(t, p.Amount.Equal(decimal.NewFromInt(8000)))
			assert.True(t, p.Forecast)
			foundFood = true
		}
		if p.Date.Format("2006-01") == "2026-12" && p.Account == "Expenses:Rent" {
			assert.True(t, p.Amount.Equal(decimal.NewFromInt(20000)))
			assert.True(t, p.Forecast)
			foundRent = true
		}
	}
	assert.True(t, foundFood)
	assert.True(t, foundRent)
}

func TestSaveBudgetTargetsHandler_ValidatesNegativeAmount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/budget/targets", SaveBudgetTargetsHandler())

	payload, err := json.Marshal([]config.BudgetTarget{
		{Account: "Expenses:Food", Amount: -100},
	})
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPost, "/api/budget/targets", bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestMergeConfiguredBudgetTargets_ProratesQuarterlyAndAnnual(t *testing.T) {
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	targets := []config.BudgetTarget{
		{Account: "Expenses:Water", Amount: 900, Cadence: "quarterly", SinkingFund: true},
		{Account: "Expenses:Insurance", Amount: 12000, Cadence: "annual", SinkingFund: true},
	}

	merged := mergeConfiguredBudgetTargets(nil, nil, targets, month)
	byAcc := make(map[string]decimal.Decimal)
	for _, p := range merged {
		if p.Date.Format("2006-01") == "2026-12" {
			byAcc[p.Account] = p.Amount
		}
	}
	assert.True(t, byAcc["Expenses:Water"].Equal(decimal.NewFromInt(300)))
	assert.True(t, byAcc["Expenses:Insurance"].Equal(decimal.NewFromInt(1000)))
}

func TestMergeConfiguredBudgetTargets_SortedChronologically(t *testing.T) {
	forecast := []posting.Posting{
		{Date: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), Account: "Expenses:Rent", Amount: decimal.NewFromInt(1000), Forecast: true},
	}
	targets := []config.BudgetTarget{
		{Account: "Expenses:Food", Amount: 500, Cadence: "monthly"},
	}
	endMonth := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	merged := mergeConfiguredBudgetTargets(forecast, nil, targets, endMonth)
	for i := 1; i < len(merged); i++ {
		assert.False(t, merged[i].Date.Before(merged[i-1].Date), "merged postings must be sorted chronologically")
	}
}
