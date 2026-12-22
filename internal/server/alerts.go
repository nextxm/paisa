package server

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/budget"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type AlertItem struct {
	ID       string `json:"id"`
	Severity string `json:"severity"` // "critical" | "warning" | "info"
	Category string `json:"category"` // "liquidity" | "credit" | "tax" | "maturity" | "prices" | "health"
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Href     string `json:"href"`
}

type AlertCounts struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
	Total    int `json:"total"`
}

type AlertsResponse struct {
	AsOfDate string      `json:"as_of_date"`
	Counts   AlertCounts `json:"counts"`
	Alerts   []AlertItem `json:"alerts"`
}

func severityRank(severity string) int {
	switch severity {
	case "critical":
		return 0
	case "warning":
		return 1
	default:
		return 2
	}
}

func GetAlertsAsOf(db *gorm.DB, asOfDate time.Time) AlertsResponse {
	refDate := utils.Now()
	if !asOfDate.IsZero() {
		refDate = utils.EndOfDay(asOfDate)
	}

	alerts := make([]AlertItem, 0)

	// 1. Fixed-income maturity / lock-in events
	if config.IsNotificationEnabled("maturity") && config.IsFeatureEnabled("wealth", "income") {
		mf := GetMaturityAndFeesAsOf(db, refDate)
		maturingCount := 0
		maturedCount := 0
		for _, item := range mf.MaturityLadder {
			if item.Status == "matured" {
				maturedCount++
			} else if item.Status == "maturing_soon" {
				maturingCount++
			}
		}
		if maturedCount > 0 || maturingCount > 0 {
			alerts = append(alerts, AlertItem{
				ID:       "fixed_income_maturity",
				Severity: "warning",
				Category: "maturity",
				Title:    "Fixed-income maturity attention",
				Detail:   fmt.Sprintf("%d matured and %d maturing within 60 days.", maturedCount, maturingCount),
				Href:     "/wealth?tab=income",
			})
		}
	}

	// 2. Price sync errors / stale prices
	if config.IsNotificationEnabled("prices") && config.IsFeatureEnabled("market_data", "prices") {
		ph := GetPriceHealth(db)
		if ph.Summary.Error > 0 || ph.Summary.Stale > 0 {
			severity := "warning"
			if ph.Summary.Error > 0 {
				severity = "critical"
			}
			alerts = append(alerts, AlertItem{
				ID:       "price_sync_health",
				Severity: severity,
				Category: "prices",
				Title:    "Market price sync needs attention",
				Detail:   fmt.Sprintf("%d error(s), %d stale (>2d) out of %d commodities.", ph.Summary.Error, ph.Summary.Stale, ph.Summary.Total),
				Href:     "/market-data",
			})
		}
	}

	// 3. Ledger Doctor findings (reuse doctor snapshot when fresh)
	if config.IsNotificationEnabled("health") && config.IsFeatureEnabled("ledger", "health") {
		var findings UnifiedFindingsResponse
		if payload, ok := getDoctorSnapshotPayload(db); !ok || json.Unmarshal(payload, &findings) != nil {
			findings = GetUnifiedFindings(db)
		}
		if findings.Summary.FixCount > 0 || findings.Summary.ReviewCount > 0 {
			severity := "warning"
			if findings.Summary.FixCount > 0 {
				severity = "critical"
			}
			alerts = append(alerts, AlertItem{
				ID:       "ledger_doctor_findings",
				Severity: severity,
				Category: "health",
				Title:    fmt.Sprintf("%d ledger health item(s)", findings.Summary.FixCount+findings.Summary.ReviewCount),
				Detail:   fmt.Sprintf("%d fix, %d review item(s) detected by Doctor.", findings.Summary.FixCount, findings.Summary.ReviewCount),
				Href:     "/ledger?tab=health",
			})
		}
	}

	// 4. Setup & Diagnostics issues
	if config.IsNotificationEnabled("setup") {
		sc := GetSetupCheck(db)
		if !sc.AllOK {
			severity := "warning"
			if sc.HasErrors {
				severity = "critical"
			}
			failing := 0
			for _, c := range sc.Checks {
				if !c.OK {
					failing++
				}
			}
			alerts = append(alerts, AlertItem{
				ID:       "setup_diagnostics",
				Severity: severity,
				Category: "setup",
				Title:    "Setup needs attention",
				Detail:   fmt.Sprintf("%d setup check(s) require configuration.", failing),
				Href:     "/settings?section=core-setup",
			})
		}
	}

	// 5. Monthly Budget overruns & high pacing (>= 85%)
	if config.IsNotificationEnabled("budget") && config.IsFeatureEnabled("cash_flow", "budget") {
		bRes := GetCurrentBudgetAsOf(db, refDate)
		if byMonth, ok := bRes["budgetsByMonth"].(map[string]budget.Budget); ok {
			monthKey := refDate.Format("2006-01")
			if mb, exists := byMonth[monthKey]; exists {
				overCount := 0
				nearCount := 0
				threshold := decimal.NewFromFloat(0.85)
				for _, acc := range mb.Accounts {
					if !acc.Forecast.IsPositive() {
						continue
					}
					ratio := acc.Actual.Div(acc.Forecast)
					if ratio.GreaterThanOrEqual(decimal.NewFromInt(1)) {
						overCount++
					} else if ratio.GreaterThanOrEqual(threshold) {
						nearCount++
					}
				}
				if overCount > 0 || nearCount > 0 {
					severity := "info"
					if overCount > 0 {
						severity = "warning"
					}
					alerts = append(alerts, AlertItem{
						ID:       "budget_pacing",
						Severity: severity,
						Category: "budget",
						Title:    "Budget attention",
						Detail:   fmt.Sprintf("%d category(ies) over budget and %d >= 85%% of target.", overCount, nearCount),
						Href:     "/cash-flow?tab=budget",
					})
				}
			}
		}
	}

	// 6. Upcoming recurring bills / income within 7 days
	if config.IsNotificationEnabled("recurring") && config.IsFeatureEnabled("cash_flow", "recurring") {
		recPostings := query.Init(db).RecurringOnly().UntilDate(refDate).All()
		sequences := ComputeRecurringTransactionsAsOf(recPostings, refDate)
		today := utils.ToDate(refDate)
		horizon := today.AddDate(0, 0, 7)
		upcoming := 0
		for _, seq := range sequences {
			if len(seq.Transactions) == 0 || seq.Interval <= 0 {
				continue
			}
			nextDate := utils.ToDate(seq.Transactions[0].Date).AddDate(0, 0, seq.Interval)
			for !nextDate.After(today) && seq.Interval > 0 {
				nextDate = nextDate.AddDate(0, 0, seq.Interval)
			}
			if !nextDate.After(horizon) {
				upcoming++
			}
		}
		if upcoming > 0 {
			alerts = append(alerts, AlertItem{
				ID:       "upcoming_recurring",
				Severity: "info",
				Category: "recurring",
				Title:    fmt.Sprintf("%d upcoming recurring item(s)", upcoming),
				Detail:   fmt.Sprintf("%d recurring transaction(s) expected within the next 7 days.", upcoming),
				Href:     "/cash-flow?tab=recurring",
			})
		}
	}

	// 7. Credit card utilization (>30%) or bills due within 7 days
	if config.IsNotificationEnabled("credit") && config.IsFeatureEnabled("wealth", "liabilities") {
		ccRes := GetCreditCards(db)
		if cards, ok := ccRes["creditCards"].([]CreditCardSummary); ok {
			highUtil := 0
			dueSoon := 0
			today := utils.ToDate(refDate)
			soon := today.AddDate(0, 0, 7)
			utilLimit := decimal.NewFromFloat(0.30)
			for _, card := range cards {
				if card.CreditLimit.IsPositive() && card.Balance.Abs().Div(card.CreditLimit).GreaterThan(utilLimit) {
					highUtil++
				}
				for _, bill := range card.Bills {
					if bill.PaidDate == nil && bill.ClosingBalance.IsPositive() && !bill.DueDate.Before(today) && !bill.DueDate.After(soon) {
						dueSoon++
						break
					}
				}
			}
			if highUtil > 0 || dueSoon > 0 {
				alerts = append(alerts, AlertItem{
					ID:       "credit_card_attention",
					Severity: "warning",
					Category: "credit",
					Title:    "Credit card attention",
					Detail:   fmt.Sprintf("%d card(s) >30%% utilization, %d bill(s) due within 7 days.", highUtil, dueSoon),
					Href:     "/wealth?tab=liabilities",
				})
			}
		}
	}

	// 8. Pending (!) or uncategorized postings
	if config.IsNotificationEnabled("pending") {
		pendingCount := len(query.Init(db).Status("pending").UntilDate(refDate).All())
		unknownCount := len(query.Init(db).Like("Expenses:Unknown%").UntilDate(refDate).All())
		if pendingCount > 0 || unknownCount > 0 {
			alerts = append(alerts, AlertItem{
				ID:       "pending_postings",
				Severity: "info",
				Category: "triage",
				Title:    "Transactions needing review",
				Detail:   fmt.Sprintf("%d pending posting(s), %d uncategorized posting(s).", pendingCount, unknownCount),
				Href:     "/transactions",
			})
		}
	}

	// 9. Projected 90-day liquid account overdraft risk
	if config.IsNotificationEnabled("liquidity") {
		fc := GetLiquidityForecastAsOf(db, 90, refDate)
		if fc.OverdraftRisk {
			alerts = append(alerts, AlertItem{
				ID:       "liquidity_overdraft",
				Severity: "critical",
				Category: "liquidity",
				Title:    "Projected overdraft risk",
				Detail:   fmt.Sprintf("Liquid balance projected to dip to %s on %s.", fc.LowestBalance.StringFixed(0), fc.LowestBalanceDate),
				Href:     "/cash-flow",
			})
		}
	}

	sort.Slice(alerts, func(i, j int) bool {
		ri, rj := severityRank(alerts[i].Severity), severityRank(alerts[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return alerts[i].ID < alerts[j].ID
	})

	counts := AlertCounts{Total: len(alerts)}
	for _, a := range alerts {
		switch a.Severity {
		case "critical":
			counts.Critical++
		case "warning":
			counts.Warning++
		default:
			counts.Info++
		}
	}

	return AlertsResponse{
		AsOfDate: refDate.Format("2006-01-02"),
		Counts:   counts,
		Alerts:   alerts,
	}
}
