package server

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/server/goal"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type dashboardStageTimings map[string]int64

func buildDashboardWithTimings(db *gorm.DB) (gin.H, dashboardStageTimings) {
	return buildDashboardWithTimingsAsOf(db, utils.ToDate(utils.Now()))
}

func buildDashboardWithTimingsAsOf(db *gorm.DB, asOfDate time.Time) (gin.H, dashboardStageTimings) {
	timings := dashboardStageTimings{}

	measure := func(name string, fn func() any) any {
		start := time.Now()
		v := fn()
		timings[name] = time.Since(start).Milliseconds()
		return v
	}

	result := gin.H{
		"checkingBalances": measure("checkingBalances", func() any { return assets.GetCheckingBalanceAsOf(db, "", asOfDate) }),
		"networth":         measure("networth", func() any { return GetCurrentNetworthAsOf(db, asOfDate) }),
		"expenses":         measure("expenses", func() any { return GetCurrentExpenseAsOf(db, asOfDate) }),
		"cashFlows":        measure("cashFlows", func() any { return GetCurrentCashFlowAsOf(db, asOfDate) }),
		"transactionSequences": measure("transactionSequences", func() any {
			return ComputeRecurringTransactionsAsOf(query.Init(db).Where("tag_recurring != '' AND tag_recurring IS NOT NULL").UntilDate(asOfDate).All(), asOfDate)
		}),
		"transactions":     measure("transactions", func() any { return GetLatestTransactionsAsOf(db, asOfDate) }),
		"budget":           measure("budget", func() any { return GetCurrentBudgetAsOf(db, asOfDate) }),
		"goalSummaries":    measure("goalSummaries", func() any { return goal.GetGoalSummariesAsOf(db, asOfDate) }),
		"investmentIncome": measure("investmentIncome", func() any { return GetInvestmentIncomeSummary(db, asOfDate) }),
	}

	return result, timings
}

func encodeDashboardStageTimings(timings dashboardStageTimings) string {
	if len(timings) == 0 {
		return ""
	}

	keys := make([]string, 0, len(timings))
	for k := range timings {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+strconv.FormatInt(timings[k], 10))
	}
	return strings.Join(parts, ",")
}

func GetDashboard(db *gorm.DB) gin.H {
	result, _ := buildDashboardWithTimings(db)
	return result
}
