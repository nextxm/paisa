package server

import (
	"fmt"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/utils"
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

	// 1. 90-day checking liquidity overdraft risk
	if config.IsFeatureEnabled("cash_flow", "cashflow") {
		lf := GetLiquidityForecastAsOf(db, 90, refDate)
		if lf.OverdraftRisk {
			alerts = append(alerts, AlertItem{
				ID:       "liquidity_overdraft",
				Severity: "critical",
				Category: "liquidity",
				Title:    "Projected checking balance shortfall",
				Detail:   fmt.Sprintf("Lowest projected balance %s on %s.", lf.LowestBalance.StringFixed(0), lf.LowestBalanceDate),
				Href:     "/cash-flow?tab=cashflow",
			})
		}
	}

	// 2. Credit card utilization > 30%
	if config.IsFeatureEnabled("wealth", "liabilities") {
		dp := GetDebtPayoffAsOf(db, 0, 12, refDate)
		for _, cc := range dp.CreditCardUtilization {
			if cc.HighUtilization {
				alerts = append(alerts, AlertItem{
					ID:       "cc_high_utilization_" + cc.Account,
					Severity: "warning",
					Category: "credit",
					Title:    fmt.Sprintf("High credit utilization (%s%%)", cc.UtilizationPct.StringFixed(0)),
					Detail:   fmt.Sprintf("%s is above the 30%% utilization threshold.", cc.Account),
					Href:     "/wealth?tab=liabilities",
				})
			}
		}
	}

	// 3. Fixed-income maturity / lock-in events
	if config.IsFeatureEnabled("wealth", "income") {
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

	// 6. Price sync errors / stale prices
	if config.IsFeatureEnabled("market_data", "prices") {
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

	// 7. Ledger Doctor findings
	if config.IsFeatureEnabled("ledger", "health") {
		findings := GetUnifiedFindings(db)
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
