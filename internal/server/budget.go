package server

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/budget"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func proratedMonthlyTargetAmount(t config.BudgetTarget) decimal.Decimal {
	amt := decimal.NewFromFloat(t.Amount)
	switch strings.ToLower(strings.TrimSpace(t.Cadence)) {
	case "quarterly":
		return amt.Div(decimal.NewFromInt(3)).Round(2)
	case "annual":
		return amt.Div(decimal.NewFromInt(12)).Round(2)
	default:
		return amt
	}
}

func mergeConfiguredBudgetTargets(forecastPostings []posting.Posting, expenses []posting.Posting, targets []config.BudgetTarget, endMonth time.Time) []posting.Posting {
	if len(targets) == 0 {
		return forecastPostings
	}

	// Build target map (prorating quarterly/annual targets to monthly accruals)
	targetMap := make(map[string]decimal.Decimal, len(targets))
	for _, t := range targets {
		acc := strings.TrimSpace(t.Account)
		if acc == "" || t.Amount < 0 {
			continue
		}
		targetMap[acc] = proratedMonthlyTargetAmount(t)
	}
	if len(targetMap) == 0 {
		return forecastPostings
	}

	// Determine first and last month to cover
	firstMonth := utils.BeginningOfMonth(endMonth)
	if len(forecastPostings) > 0 && forecastPostings[0].Date.Before(firstMonth) {
		firstMonth = utils.BeginningOfMonth(forecastPostings[0].Date)
	}
	if len(expenses) > 0 {
		expFirst := utils.BeginningOfMonth(expenses[0].Date)
		if expFirst.Before(firstMonth) {
			firstMonth = expFirst
		}
	}
	lastMonth := utils.BeginningOfMonth(endMonth)
	if lastMonth.Before(firstMonth) {
		lastMonth = firstMonth
	}

	// Keep existing forecast postings for accounts NOT overridden by targetMap,
	// and replace/seed monthly forecast postings for accounts in targetMap.
	merged := make([]posting.Posting, 0, len(forecastPostings)+len(targetMap)*12)
	for _, p := range forecastPostings {
		if _, overridden := targetMap[p.Account]; !overridden {
			merged = append(merged, p)
		}
	}

	for m := firstMonth; !m.After(lastMonth); m = m.AddDate(0, 1, 0) {
		for acc, amt := range targetMap {
			merged = append(merged, posting.Posting{
				Date:     m,
				Account:  acc,
				Amount:   amt,
				Forecast: true,
			})
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if !merged[i].Date.Equal(merged[j].Date) {
			return merged[i].Date.Before(merged[j].Date)
		}
		return merged[i].Account < merged[j].Account
	})

	return merged
}

func GetBudget(db *gorm.DB) gin.H {
	return GetBudgetAsOf(db, utils.Now(), true)
}

func GetBudgetAsOf(db *gorm.DB, asOfDate time.Time, allowFutureMonths ...bool) gin.H {
	expandFuture := len(allowFutureMonths) > 0 && allowFutureMonths[0]
	endMonth := utils.EndOfMonth(asOfDate)
	forecastQ := query.Init(db).Like("Expenses:%").Forecast()
	expensesQ := query.Init(db).Like("Expenses:%")
	if !expandFuture {
		forecastQ = forecastQ.UntilDate(endMonth)
		expensesQ = expensesQ.UntilDate(endMonth)
	}
	forecastPostings := forecastQ.All()
	expenses := expensesQ.All()
	targets := config.GetConfig().Budget.Targets
	if expandFuture {
		if len(expenses) > 0 && expenses[len(expenses)-1].Date.After(endMonth) {
			endMonth = utils.EndOfMonth(expenses[len(expenses)-1].Date)
		}
		if len(forecastPostings) > 0 && forecastPostings[len(forecastPostings)-1].Date.After(endMonth) {
			endMonth = utils.EndOfMonth(forecastPostings[len(forecastPostings)-1].Date)
		}
	}
	forecastPostings = mergeConfiguredBudgetTargets(forecastPostings, expenses, targets, endMonth)
	result := budget.ComputeAsOf(db, forecastPostings, expenses, asOfDate)
	res := gin.H{
		"budgetsByMonth":        result.BudgetsByMonth,
		"checkingBalance":       result.CheckingBalance,
		"availableForBudgeting": result.AvailableForBudgeting,
	}
	if len(targets) > 0 {
		res["targets"] = targets
	}
	return res
}

func GetCurrentBudget(db *gorm.DB) gin.H {
	return GetCurrentBudgetAsOf(db, utils.Now())
}

func GetCurrentBudgetAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	monthEnd := utils.EndOfMonth(asOfDate)
	forecastPostings := query.Init(db).Like("Expenses:%").Forecast().UntilDate(monthEnd).All()
	expenses := query.Init(db).Like("Expenses:%").UntilDate(monthEnd).All()
	targets := config.GetConfig().Budget.Targets
	forecastPostings = mergeConfiguredBudgetTargets(forecastPostings, expenses, targets, monthEnd)
	result := budget.ComputeAsOf(db, forecastPostings, expenses, asOfDate)
	res := gin.H{
		"budgetsByMonth":        result.BudgetsByMonth,
		"checkingBalance":       result.CheckingBalance,
		"availableForBudgeting": result.AvailableForBudgeting,
	}
	if len(targets) > 0 {
		res["targets"] = targets
	}
	return res
}

// SaveBudgetTargetsHandler persists budget.targets to paisa.yaml.
func SaveBudgetTargetsHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var targets []config.BudgetTarget
		if err := c.ShouldBindJSON(&targets); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid budget targets: "+err.Error())
			return
		}

		cleaned := make([]config.BudgetTarget, 0, len(targets))
		for _, t := range targets {
			acc := strings.TrimSpace(t.Account)
			if acc == "" {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "account cannot be empty")
				return
			}
			if t.Amount < 0 {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "budget amount cannot be negative")
				return
			}
			cadence := strings.ToLower(strings.TrimSpace(t.Cadence))
			switch cadence {
			case "", "monthly", "quarterly", "annual":
			default:
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "cadence must be monthly, quarterly, or annual")
				return
			}
			cleaned = append(cleaned, config.BudgetTarget{
				Account:     acc,
				Amount:      t.Amount,
				Cadence:     cadence,
				SinkingFund: t.SinkingFund,
			})
		}

		if err := config.UpdateConfig(func(cfg *config.Config) error {
			cfg.Budget.Targets = cleaned
			return nil
		}); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to save configuration: "+err.Error())
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "targets": cleaned})
	}
}
