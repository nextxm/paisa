package server

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type DebtAccountInfo struct {
	Account        string          `json:"account"`
	Balance        decimal.Decimal `json:"balance"`
	InterestRate   decimal.Decimal `json:"interest_rate"`
	MinPayment     decimal.Decimal `json:"min_payment"`
	EstimatedTerms bool            `json:"estimated_terms"`
}

type PayoffStrategySummary struct {
	Strategy                string          `json:"strategy"` // "baseline" | "avalanche" | "snowball"
	MonthsToPayoff          int             `json:"months_to_payoff"`
	PayoffDate              string          `json:"payoff_date"`
	TotalInterest           decimal.Decimal `json:"total_interest"`
	InterestSavedVsBaseline decimal.Decimal `json:"interest_saved_vs_baseline"`
	MonthsSavedVsBaseline   int             `json:"months_saved_vs_baseline"`
	PayoffOrder             []string        `json:"payoff_order"`
}

type PrepayVsInvestComparison struct {
	HighestLoanAPR       decimal.Decimal `json:"highest_loan_apr"`
	ExpectedInvestReturn decimal.Decimal `json:"expected_invest_return"`
	PostTaxInvestReturn  decimal.Decimal `json:"post_tax_invest_return"`
	Recommendation       string          `json:"recommendation"` // "prepay" | "invest" | "balanced"
	Rationale            string          `json:"rationale"`
}

type CreditCardUtilizationAlert struct {
	Account         string          `json:"account"`
	Balance         decimal.Decimal `json:"balance"`
	CreditLimit     decimal.Decimal `json:"credit_limit"`
	UtilizationPct  decimal.Decimal `json:"utilization_pct"`
	HighUtilization bool            `json:"high_utilization"`
}

type DebtPayoffResponse struct {
	AsOfDate              string                       `json:"as_of_date"`
	ExtraMonthlyPayment   decimal.Decimal              `json:"extra_monthly_payment"`
	TotalDebt             decimal.Decimal              `json:"total_debt"`
	TotalMinMonthly       decimal.Decimal              `json:"total_min_monthly"`
	Debts                 []DebtAccountInfo            `json:"debts"`
	Baseline              PayoffStrategySummary        `json:"baseline"`
	Avalanche             PayoffStrategySummary        `json:"avalanche"`
	Snowball              PayoffStrategySummary        `json:"snowball"`
	PrepayVsInvest        *PrepayVsInvestComparison    `json:"prepay_vs_invest,omitempty"`
	CreditCardUtilization []CreditCardUtilizationAlert `json:"credit_card_utilization"`
}

func simulateDebtPayoff(debts []DebtAccountInfo, extraMonthly float64, strategy string, asOfDate time.Time) PayoffStrategySummary {
	if len(debts) == 0 {
		return PayoffStrategySummary{
			Strategy:    strategy,
			PayoffDate:  asOfDate.Format("2006-01-02"),
			PayoffOrder: []string{},
		}
	}

	type simDebt struct {
		account string
		bal     float64
		apr     float64
		minPay  float64
		paidOff bool
	}

	items := make([]simDebt, len(debts))
	for i, d := range debts {
		items[i] = simDebt{
			account: d.Account,
			bal:     d.Balance.InexactFloat64(),
			apr:     d.InterestRate.InexactFloat64(),
			minPay:  d.MinPayment.InexactFloat64(),
		}
	}

	order := make([]string, 0, len(items))
	totalInterest := 0.0
	months := 0
	const maxMonths = 360

	for months < maxMonths {
		remaining := 0.0
		for _, it := range items {
			if !it.paidOff {
				remaining += it.bal
			}
		}
		if remaining <= 0.01 {
			break
		}
		months++

		// 1. Accrue monthly interest and apply minimum payments
		freedMin := 0.0
		for i := range items {
			if items[i].paidOff {
				freedMin += items[i].minPay
				continue
			}
			interest := items[i].bal * (items[i].apr / 100.0 / 12.0)
			totalInterest += interest
			items[i].bal += interest

			pay := math.Min(items[i].bal, items[i].minPay)
			items[i].bal -= pay
			if items[i].bal <= 0.01 {
				items[i].bal = 0
				items[i].paidOff = true
				freedMin += math.Max(0, items[i].minPay-pay)
				order = append(order, items[i].account)
			}
		}

		// 2. Apply extra payment (plus snowballed freed minimums for avalanche/snowball)
		pool := extraMonthly
		if strategy == "avalanche" || strategy == "snowball" {
			pool += freedMin
		}
		if pool <= 0.01 {
			continue
		}

		// Sort active debt indices by strategy priority
		activeIdx := make([]int, 0, len(items))
		for i := range items {
			if !items[i].paidOff && items[i].bal > 0.01 {
				activeIdx = append(activeIdx, i)
			}
		}
		sort.Slice(activeIdx, func(a, b int) bool {
			ia, ib := activeIdx[a], activeIdx[b]
			if strategy == "snowball" {
				if items[ia].bal != items[ib].bal {
					return items[ia].bal < items[ib].bal
				}
				return items[ia].apr > items[ib].apr
			}
			// avalanche (default): highest APR first
			if items[ia].apr != items[ib].apr {
				return items[ia].apr > items[ib].apr
			}
			return items[ia].bal < items[ib].bal
		})

		for _, idx := range activeIdx {
			if pool <= 0.01 {
				break
			}
			pay := math.Min(items[idx].bal, pool)
			items[idx].bal -= pay
			pool -= pay
			if items[idx].bal <= 0.01 {
				items[idx].bal = 0
				items[idx].paidOff = true
				order = append(order, items[idx].account)
			}
		}
	}

	remaining := 0.0
	for _, it := range items {
		if !it.paidOff {
			remaining += it.bal
		}
	}
	payoffDate := asOfDate.AddDate(0, months, 0).Format("2006-01-02")
	if months >= maxMonths && remaining > 0.01 {
		months = -1
		payoffDate = ""
	}
	return PayoffStrategySummary{
		Strategy:       strategy,
		MonthsToPayoff: months,
		PayoffDate:     payoffDate,
		TotalInterest:  decimal.NewFromFloat(totalInterest).Round(2),
		PayoffOrder:    order,
	}
}

func GetDebtPayoffAsOf(db *gorm.DB, extraMonthly, expectedInvestReturn float64, asOfDate time.Time) DebtPayoffResponse {
	if math.IsNaN(extraMonthly) || math.IsInf(extraMonthly, 0) || extraMonthly < 0 {
		extraMonthly = 0
	}
	if math.IsNaN(expectedInvestReturn) || math.IsInf(expectedInvestReturn, 0) || expectedInvestReturn <= 0 {
		expectedInvestReturn = 12.0
	}

	postings := query.Init(db).UntilDate(asOfDate).Like("Liabilities:%").All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	byAcc := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })

	cfg := config.GetConfig()
	ccLimitByAcc := make(map[string]decimal.Decimal, len(cfg.CreditCards))
	for _, cc := range cfg.CreditCards {
		if cc.CreditLimit > 0 {
			ccLimitByAcc[cc.Account] = decimal.NewFromInt(int64(cc.CreditLimit))
		}
	}

	debts := make([]DebtAccountInfo, 0)
	ccAlerts := make([]CreditCardUtilizationAlert, 0)
	totalDebt := decimal.Zero
	totalMin := decimal.Zero
	highestAPR := 0.0

	for _, acc := range utils.SortedKeys(byAcc) {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		bal := accounting.CurrentBalance(byAcc[acc])
		if !bal.IsNegative() {
			continue
		}
		owed := bal.Abs().Round(2)
		if owed.LessThan(decimal.NewFromInt(1)) {
			continue
		}

		// Credit card utilization check
		if limit, ok := ccLimitByAcc[acc]; ok && limit.GreaterThan(decimal.Zero) {
			util := owed.Div(limit).Mul(decimal.NewFromInt(100)).Round(1)
			ccAlerts = append(ccAlerts, CreditCardUtilizationAlert{
				Account:         acc,
				Balance:         owed,
				CreditLimit:     limit,
				UtilizationPct:  util,
				HighUtilization: util.GreaterThan(decimal.NewFromInt(30)),
			})
		}

		// Resolve configured APR & min payment
		var apr, minPay float64
		for _, ac := range cfg.Accounts {
			if ac.Name == acc || utils.MatchAccount(acc, ac.Name) {
				if ac.InterestRate > 0 {
					apr = ac.InterestRate
				}
				if ac.MinPayment > 0 {
					minPay = ac.MinPayment
				}
			}
		}

		estimated := false
		_, isCC := ccLimitByAcc[acc]
		if apr <= 0 {
			estimated = true
			if isCC || strings.Contains(strings.ToLower(acc), "credit") {
				apr = 36.0
			} else {
				apr = 9.0
			}
		}
		if minPay <= 0 {
			estimated = true
			owedF := owed.InexactFloat64()
			if isCC || strings.Contains(strings.ToLower(acc), "credit") {
				minPay = math.Max(owedF*0.05, 500)
			} else {
				minPay = math.Max(owedF*0.02, 1000)
			}
			// Ensure minimum payment covers at least monthly interest + 1% principal so simulation converges
			minFloor := owedF*(apr/100.0/12.0) + owedF*0.01
			if minPay < minFloor {
				minPay = minFloor
			}
		}

		if apr > highestAPR {
			highestAPR = apr
		}
		totalDebt = totalDebt.Add(owed)
		totalMin = totalMin.Add(decimal.NewFromFloat(minPay))
		debts = append(debts, DebtAccountInfo{
			Account:        acc,
			Balance:        owed,
			InterestRate:   decimal.NewFromFloat(apr).Round(2),
			MinPayment:     decimal.NewFromFloat(minPay).Round(2),
			EstimatedTerms: estimated,
		})
	}

	baseline := simulateDebtPayoff(debts, 0, "baseline", asOfDate)
	avalanche := simulateDebtPayoff(debts, extraMonthly, "avalanche", asOfDate)
	snowball := simulateDebtPayoff(debts, extraMonthly, "snowball", asOfDate)

	avalanche.InterestSavedVsBaseline = baseline.TotalInterest.Sub(avalanche.TotalInterest).Round(2)
	avalanche.MonthsSavedVsBaseline = baseline.MonthsToPayoff - avalanche.MonthsToPayoff
	snowball.InterestSavedVsBaseline = baseline.TotalInterest.Sub(snowball.TotalInterest).Round(2)
	snowball.MonthsSavedVsBaseline = baseline.MonthsToPayoff - snowball.MonthsToPayoff

	var pvi *PrepayVsInvestComparison
	if len(debts) > 0 {
		// India post-LTCG (12.5%) effective return comparison
		postTaxReturn := expectedInvestReturn * (1.0 - 0.125)
		rec := "balanced"
		rationale := fmt.Sprintf("Highest debt APR (%.1f%%) is close to expected post-tax return (%.1f%%); split surplus between prepayment and investing.", highestAPR, postTaxReturn)
		if highestAPR >= postTaxReturn+1.0 {
			rec = "prepay"
			rationale = fmt.Sprintf("Guaranteed %.1f%% tax-free savings from prepaying your highest-APR debt beats expected %.1f%% post-tax investment returns.", highestAPR, postTaxReturn)
		} else if postTaxReturn >= highestAPR+1.5 {
			rec = "invest"
			rationale = fmt.Sprintf("Expected %.1f%% post-tax return exceeds your highest loan APR (%.1f%%); investing surplus likely builds more wealth long-term.", postTaxReturn, highestAPR)
		}
		pvi = &PrepayVsInvestComparison{
			HighestLoanAPR:       decimal.NewFromFloat(highestAPR).Round(2),
			ExpectedInvestReturn: decimal.NewFromFloat(expectedInvestReturn).Round(2),
			PostTaxInvestReturn:  decimal.NewFromFloat(postTaxReturn).Round(2),
			Recommendation:       rec,
			Rationale:            rationale,
		}
	}

	return DebtPayoffResponse{
		AsOfDate:              asOfDate.Format("2006-01-02"),
		ExtraMonthlyPayment:   decimal.NewFromFloat(extraMonthly).Round(2),
		TotalDebt:             totalDebt.Round(2),
		TotalMinMonthly:       totalMin.Round(2),
		Debts:                 debts,
		Baseline:              baseline,
		Avalanche:             avalanche,
		Snowball:              snowball,
		PrepayVsInvest:        pvi,
		CreditCardUtilization: ccAlerts,
	}
}
