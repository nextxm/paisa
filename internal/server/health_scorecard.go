package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/projection/dna"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type HealthSignal struct {
	Metric string `json:"metric"`
	Value  string `json:"value"`
	Status string `json:"status"` // "strong" | "watch" | "action"
	Note   string `json:"note"`
}

type FinancialHealthScorecard struct {
	AsOfDate                    string          `json:"as_of_date"`
	HealthScore                 int             `json:"health_score"`
	TotalNetworth               decimal.Decimal `json:"total_networth"`
	InvestableNetworth          decimal.Decimal `json:"investable_networth"`
	LiquidAssets                decimal.Decimal `json:"liquid_assets"`
	InvestableAssets            decimal.Decimal `json:"investable_assets"`
	IlliquidAssets              decimal.Decimal `json:"illiquid_assets"`
	TotalLiabilities            decimal.Decimal `json:"total_liabilities"`
	AnnualIncome                decimal.Decimal `json:"annual_income"`
	AnnualEssentialExpenses     decimal.Decimal `json:"annual_essential_expenses"`
	AnnualDiscretionaryExpenses decimal.Decimal `json:"annual_discretionary_expenses"`
	MonthlyEssentialExpenses    decimal.Decimal `json:"monthly_essential_expenses"`
	EmergencyFundMonths         decimal.Decimal `json:"emergency_fund_months"`
	NeedsPct                    decimal.Decimal `json:"needs_pct"`
	WantsPct                    decimal.Decimal `json:"wants_pct"`
	SavingsPct                  decimal.Decimal `json:"savings_pct"`
	DebtToIncomePct             decimal.Decimal `json:"debt_to_income_pct"`
	DebtToAssetPct              decimal.Decimal `json:"debt_to_asset_pct"`
	LiquidityRatioPct           decimal.Decimal `json:"liquidity_ratio_pct"`
	LifestyleCreepPct           decimal.Decimal `json:"lifestyle_creep_pct"`
	TTMPassiveIncome            decimal.Decimal `json:"ttm_passive_income"`
	PassiveIncomeCoveragePct    decimal.Decimal `json:"passive_income_coverage_pct"`
	InvestableFIRETarget        decimal.Decimal `json:"investable_fire_target"`
	InvestableFIREProgressPct   decimal.Decimal `json:"investable_fire_progress_pct"`
	Signals                     []HealthSignal  `json:"signals"`
}

func GetFinancialHealthScorecardAsOf(db *gorm.DB, asOfDate time.Time) FinancialHealthScorecard {
	// 1. Assets & Liabilities breakdown as of asOfDate
	balPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%", "Liabilities:%").All()
	balPostings = service.PopulateMarketPriceAt(db, balPostings, asOfDate)
	byAcc := lo.GroupBy(balPostings, func(p posting.Posting) string { return p.Account })

	liquidAssets := decimal.Zero
	investableAssets := decimal.Zero
	illiquidAssets := decimal.Zero
	totalLiabilities := decimal.Zero

	for acc, ps := range byAcc {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		bal := accounting.CurrentBalance(ps)
		if strings.HasPrefix(acc, "Liabilities:") {
			// Liabilities are negative in double-entry; store magnitude as positive
			if bal.IsNegative() {
				totalLiabilities = totalLiabilities.Add(bal.Abs())
			}
			continue
		}
		if !bal.GreaterThan(decimal.Zero) {
			continue
		}
		switch config.ClassifyAccountLiquidity(acc) {
		case "liquid":
			liquidAssets = liquidAssets.Add(bal)
		case "primary_residence", "illiquid":
			illiquidAssets = illiquidAssets.Add(bal)
		default:
			investableAssets = investableAssets.Add(bal)
		}
	}

	totalAssets := liquidAssets.Add(investableAssets).Add(illiquidAssets)
	totalNW := totalAssets.Sub(totalLiabilities)
	investableNW := liquidAssets.Add(investableAssets).Sub(totalLiabilities)

	// 2. Trailing 12-month Income, Essential vs Discretionary Expenses, Passive Income
	ttmStart := trailing12MonthsStart(asOfDate)
	ttmPostings := query.Init(db).Where("date >= ? AND date <= ?", ttmStart, utils.EndOfDay(asOfDate)).All()

	annualIncome := decimal.Zero
	annualTax := decimal.Zero
	annualEssential := decimal.Zero
	annualDiscretionary := decimal.Zero
	ttmPassive := decimal.Zero

	for _, p := range ttmPostings {
		if strings.HasPrefix(p.Account, "Income:CapitalGains") {
			continue
		}
		if strings.HasPrefix(p.Account, "Income:") {
			amt := p.Amount.Neg()
			if amt.GreaterThan(decimal.Zero) {
				annualIncome = annualIncome.Add(amt)
				if strings.HasPrefix(p.Account, "Income:Dividend") ||
					strings.HasPrefix(p.Account, "Income:Interest") ||
					strings.HasPrefix(p.Account, "Income:Distribution") ||
					strings.HasPrefix(p.Account, "Income:Rental") {
					ttmPassive = ttmPassive.Add(amt)
				}
			}
			continue
		}
		if strings.HasPrefix(p.Account, "Expenses:Tax") {
			annualTax = annualTax.Add(p.Amount)
			continue
		}
		if strings.HasPrefix(p.Account, "Expenses:") {
			if config.ClassifyExpenseAccount(p.Account) == "essential" {
				annualEssential = annualEssential.Add(p.Amount)
			} else {
				annualDiscretionary = annualDiscretionary.Add(p.Amount)
			}
		}
	}

	if annualEssential.IsNegative() {
		annualEssential = decimal.Zero
	}
	if annualDiscretionary.IsNegative() {
		annualDiscretionary = decimal.Zero
	}

	annualTotalExp := annualEssential.Add(annualDiscretionary)
	monthlyEssential := annualEssential.Div(decimal.NewFromInt(12))
	if monthlyEssential.IsZero() && annualTotalExp.GreaterThan(decimal.Zero) {
		monthlyEssential = annualTotalExp.Div(decimal.NewFromInt(12))
	}

	emergencyMonths := decimal.Zero
	if monthlyEssential.GreaterThan(decimal.Zero) {
		emergencyMonths = liquidAssets.Div(monthlyEssential).Round(1)
	}

	if annualTax.IsNegative() {
		annualTax = decimal.Zero
	}
	needsPct := decimal.Zero
	wantsPct := decimal.Zero
	savingsPct := decimal.Zero
	if annualIncome.GreaterThan(decimal.Zero) {
		needsPct = annualEssential.Div(annualIncome).Mul(decimal.NewFromInt(100)).Round(1)
		wantsPct = annualDiscretionary.Div(annualIncome).Mul(decimal.NewFromInt(100)).Round(1)
		afterTaxIncome := annualIncome.Sub(annualTax)
		if afterTaxIncome.GreaterThan(decimal.Zero) {
			netSav := afterTaxIncome.Sub(annualTotalExp)
			if netSav.IsNegative() {
				netSav = decimal.Zero
			}
			savingsPct = netSav.Div(afterTaxIncome).Mul(decimal.NewFromInt(100)).Round(1)
		}
	}

	dtiPct := decimal.Zero
	if annualIncome.GreaterThan(decimal.Zero) {
		dtiPct = totalLiabilities.Div(annualIncome).Mul(decimal.NewFromInt(100)).Round(1)
	}
	debtToAssetPct := decimal.Zero
	if totalAssets.GreaterThan(decimal.Zero) {
		debtToAssetPct = totalLiabilities.Div(totalAssets).Mul(decimal.NewFromInt(100)).Round(1)
	} else if totalLiabilities.GreaterThan(decimal.Zero) {
		debtToAssetPct = decimal.NewFromInt(100)
	}
	liquidityRatioPct := decimal.Zero
	if totalAssets.GreaterThan(decimal.Zero) {
		liquidityRatioPct = liquidAssets.Add(investableAssets).Div(totalAssets).Mul(decimal.NewFromInt(100)).Round(1)
	}

	passiveCoveragePct := decimal.Zero
	denomEssential := annualEssential
	if denomEssential.IsZero() {
		denomEssential = annualTotalExp
	}
	if denomEssential.GreaterThan(decimal.Zero) {
		passiveCoveragePct = ttmPassive.Div(denomEssential).Mul(decimal.NewFromInt(100)).Round(1)
	}

	fireTarget := annualTotalExp.Mul(decimal.NewFromInt(25)) // 4% SWR baseline
	fireProgress := decimal.Zero
	if fireTarget.GreaterThan(decimal.Zero) && investableNW.GreaterThan(decimal.Zero) {
		fireProgress = investableNW.Div(fireTarget).Mul(decimal.NewFromInt(100)).Round(1)
	}

	profile := dna.ExtractProfileAsOf(db, asOfDate)
	lifestyleCreep := profile.ExpenseGrowthRate.Sub(profile.IncomeGrowthRate).Round(1)

	// Composite Health Score (0–100) + Actionable Signals
	score := 0
	signals := make([]HealthSignal, 0, 5)

	// Signal 1: Emergency Fund Runway (25 pts)
	emFloat := emergencyMonths.InexactFloat64()
	if emFloat >= 6 {
		score += 25
		signals = append(signals, HealthSignal{Metric: "Emergency Runway", Value: fmt.Sprintf("%.1f mo", emFloat), Status: "strong", Note: "Covers 6+ months of essential expenses."})
	} else if emFloat >= 3 {
		score += 15
		signals = append(signals, HealthSignal{Metric: "Emergency Runway", Value: fmt.Sprintf("%.1f mo", emFloat), Status: "watch", Note: "Build liquid buffer toward 6 months of essentials."})
	} else {
		score += 5
		signals = append(signals, HealthSignal{Metric: "Emergency Runway", Value: fmt.Sprintf("%.1f mo", emFloat), Status: "action", Note: "Below 3 months of essential expenses — prioritize liquid reserves."})
	}

	// Signal 2: Savings Rate (25 pts)
	savFloat := savingsPct.InexactFloat64()
	if savFloat >= 30 {
		score += 25
		signals = append(signals, HealthSignal{Metric: "Savings Rate", Value: fmt.Sprintf("%.1f%%", savFloat), Status: "strong", Note: "Exceeds 30% wealth-building benchmark."})
	} else if savFloat >= 20 {
		score += 18
		signals = append(signals, HealthSignal{Metric: "Savings Rate", Value: fmt.Sprintf("%.1f%%", savFloat), Status: "watch", Note: "Meets 50/30/20 baseline; pushing to 30%+ accelerates FI."})
	} else {
		score += 8
		signals = append(signals, HealthSignal{Metric: "Savings Rate", Value: fmt.Sprintf("%.1f%%", savFloat), Status: "action", Note: "Below 20% — review discretionary wants."})
	}

	// Signal 3: Debt-to-Asset Ratio (25 pts)
	dtaFloat := debtToAssetPct.InexactFloat64()
	if dtaFloat <= 20 {
		score += 25
		signals = append(signals, HealthSignal{Metric: "Debt-to-Asset", Value: fmt.Sprintf("%.1f%%", dtaFloat), Status: "strong", Note: "Low leverage keeps balance sheet resilient."})
	} else if dtaFloat <= 45 {
		score += 15
		signals = append(signals, HealthSignal{Metric: "Debt-to-Asset", Value: fmt.Sprintf("%.1f%%", dtaFloat), Status: "watch", Note: "Moderate leverage; track high-APR debt payoff."})
	} else {
		score += 5
		signals = append(signals, HealthSignal{Metric: "Debt-to-Asset", Value: fmt.Sprintf("%.1f%%", dtaFloat), Status: "action", Note: "High debt load relative to total assets."})
	}

	// Signal 4: Liquidity & Investable Share (25 pts)
	liqFloat := liquidityRatioPct.InexactFloat64()
	if liqFloat >= 60 {
		score += 25
		signals = append(signals, HealthSignal{Metric: "Investable Share", Value: fmt.Sprintf("%.1f%%", liqFloat), Status: "strong", Note: "Majority of wealth is liquid or investable."})
	} else if liqFloat >= 35 {
		score += 16
		signals = append(signals, HealthSignal{Metric: "Investable Share", Value: fmt.Sprintf("%.1f%%", liqFloat), Status: "watch", Note: "Significant illiquid/real-estate share; base FIRE on investable NW."})
	} else {
		score += 8
		signals = append(signals, HealthSignal{Metric: "Investable Share", Value: fmt.Sprintf("%.1f%%", liqFloat), Status: "action", Note: "Heavy illiquid concentration limits cashflow flexibility."})
	}

	return FinancialHealthScorecard{
		AsOfDate:                    asOfDate.Format("2006-01-02"),
		HealthScore:                 score,
		TotalNetworth:               totalNW.Round(2),
		InvestableNetworth:          investableNW.Round(2),
		LiquidAssets:                liquidAssets.Round(2),
		InvestableAssets:            investableAssets.Round(2),
		IlliquidAssets:              illiquidAssets.Round(2),
		TotalLiabilities:            totalLiabilities.Round(2),
		AnnualIncome:                annualIncome.Round(2),
		AnnualEssentialExpenses:     annualEssential.Round(2),
		AnnualDiscretionaryExpenses: annualDiscretionary.Round(2),
		MonthlyEssentialExpenses:    monthlyEssential.Round(2),
		EmergencyFundMonths:         emergencyMonths,
		NeedsPct:                    needsPct,
		WantsPct:                    wantsPct,
		SavingsPct:                  savingsPct,
		DebtToIncomePct:             dtiPct,
		DebtToAssetPct:              debtToAssetPct,
		LiquidityRatioPct:           liquidityRatioPct,
		LifestyleCreepPct:           lifestyleCreep,
		TTMPassiveIncome:            ttmPassive.Round(2),
		PassiveIncomeCoveragePct:    passiveCoveragePct,
		InvestableFIRETarget:        fireTarget.Round(2),
		InvestableFIREProgressPct:   fireProgress,
		Signals:                     signals,
	}
}
