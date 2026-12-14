package server

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type MaturityItem struct {
	Name          string          `json:"name"`
	Kind          string          `json:"kind"` // "maturity" | "lock_in"
	Date          string          `json:"date"`
	DaysRemaining int             `json:"days_remaining"`
	Status        string          `json:"status"` // "matured" | "maturing_soon" | "active"
	Balance       decimal.Decimal `json:"balance"`
	InterestRate  decimal.Decimal `json:"interest_rate"`
}

type FeeDragItem struct {
	Commodity    string          `json:"commodity"`
	MarketValue  decimal.Decimal `json:"market_value"`
	ExpenseRatio decimal.Decimal `json:"expense_ratio"`
	AnnualFee    decimal.Decimal `json:"annual_fee"`
}

type MaturityAndFeesResponse struct {
	MaturityLadder      []MaturityItem  `json:"maturity_ladder"`
	FeeDragItems        []FeeDragItem   `json:"fee_drag_items"`
	TotalAnnualFee      decimal.Decimal `json:"total_annual_fee"`
	WeightedAvgTER      decimal.Decimal `json:"weighted_avg_ter"`
	IdleCashBalance     decimal.Decimal `json:"idle_cash_balance"`
	EstIdleCashDragYr   decimal.Decimal `json:"est_idle_cash_drag_yr"`
	TTMPassiveIncome    decimal.Decimal `json:"ttm_passive_income"`
	InvestedCostBasis   decimal.Decimal `json:"invested_cost_basis"`
	PassiveYieldOnCost  decimal.Decimal `json:"passive_yield_on_cost"`
	PassiveCurrentYield decimal.Decimal `json:"passive_current_yield"`
}

func GetMaturityAndFeesAsOf(db *gorm.DB, asOfDate time.Time) MaturityAndFeesResponse {
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)

	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	byCommodity := lo.GroupBy(postings, func(p posting.Posting) string { return p.Commodity })

	cfg := config.GetConfig()
	maturityItems := make([]MaturityItem, 0)

	asOfDay := time.Date(asOfDate.Year(), asOfDate.Month(), asOfDate.Day(), 0, 0, 0, 0, time.UTC)

	addDateItem := func(name, kind, rawDate string, bal decimal.Decimal, rate float64) {
		trimmed := strings.TrimSpace(rawDate)
		if trimmed == "" {
			return
		}
		dt, err := time.Parse("2006-01-02", trimmed)
		if err != nil {
			return
		}
		days := int(dt.Sub(asOfDay).Hours() / 24)
		status := "active"
		if days <= 0 {
			status = "matured"
		} else if days <= 60 {
			status = "maturing_soon"
		}
		maturityItems = append(maturityItems, MaturityItem{
			Name:          name,
			Kind:          kind,
			Date:          dt.Format("2006-01-02"),
			DaysRemaining: days,
			Status:        status,
			Balance:       bal.Round(2),
			InterestRate:  decimal.NewFromFloat(rate).Round(2),
		})
	}

	// Account-level maturity / lock-in dates
	for _, accCfg := range cfg.Accounts {
		if accCfg.MaturityDate == "" && accCfg.LockInUntil == "" {
			continue
		}
		bal := decimal.Zero
		for acc, ps := range byAccount {
			if acc == accCfg.Name || utils.MatchAccount(acc, accCfg.Name) {
				bal = bal.Add(accounting.CurrentBalance(ps))
			}
		}
		if accCfg.MaturityDate != "" {
			addDateItem(accCfg.Name, "maturity", accCfg.MaturityDate, bal, accCfg.InterestRate)
		}
		if accCfg.LockInUntil != "" {
			addDateItem(accCfg.Name, "lock_in", accCfg.LockInUntil, bal, accCfg.InterestRate)
		}
	}

	// Commodity-level maturity / lock-in dates & TER fee drag
	feeItems := make([]FeeDragItem, 0)
	totalAnnualFee := decimal.Zero
	feeCoveredMV := decimal.Zero

	for _, commCfg := range commodity.All() {
		ps := byCommodity[commCfg.Name]
		bal := accounting.CurrentBalance(ps)
		if !bal.GreaterThan(decimal.Zero) {
			continue
		}
		if commCfg.MaturityDate != "" {
			addDateItem(commCfg.Name, "maturity", commCfg.MaturityDate, bal, commCfg.InterestRate)
		}
		if commCfg.LockInUntil != "" {
			addDateItem(commCfg.Name, "lock_in", commCfg.LockInUntil, bal, commCfg.InterestRate)
		}
		if commCfg.ExpenseRatio > 0 {
			ter := decimal.NewFromFloat(commCfg.ExpenseRatio)
			fee := bal.Mul(ter).Div(decimal.NewFromInt(100)).Round(2)
			feeItems = append(feeItems, FeeDragItem{
				Commodity:    commCfg.Name,
				MarketValue:  bal.Round(2),
				ExpenseRatio: ter.Round(2),
				AnnualFee:    fee,
			})
			totalAnnualFee = totalAnnualFee.Add(fee)
			feeCoveredMV = feeCoveredMV.Add(bal)
		}
	}

	sort.Slice(maturityItems, func(i, j int) bool {
		return maturityItems[i].Date < maturityItems[j].Date
	})
	sort.Slice(feeItems, func(i, j int) bool {
		return feeItems[i].AnnualFee.GreaterThan(feeItems[j].AnnualFee)
	})

	weightedTER := decimal.Zero
	if feeCoveredMV.GreaterThan(decimal.Zero) {
		weightedTER = totalAnnualFee.Div(feeCoveredMV).Mul(decimal.NewFromInt(100)).Round(2)
	}

	// Idle cash drag (checking / savings accounts earning ~3% vs 6.5% liquid fund = 3.5% spread)
	idleCash := decimal.Zero
	investedCost := decimal.Zero
	investedMV := decimal.Zero
	for acc, ps := range byAccount {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		bal := accounting.CurrentBalance(ps)
		if !bal.GreaterThan(decimal.Zero) {
			continue
		}
		if utils.IsCheckingAccount(acc) {
			idleCash = idleCash.Add(bal)
		} else {
			investedMV = investedMV.Add(bal)
			cost := accounting.CostBalance(ps)
			if cost.GreaterThan(decimal.Zero) {
				investedCost = investedCost.Add(cost)
			}
		}
	}
	estCashDrag := idleCash.Mul(decimal.NewFromFloat(0.035)).Round(2)

	// Passive income (TTM dividend + interest + distribution + rental) & Yield on Cost
	ttmStart := trailing12MonthsStart(asOfDate)
	passivePatterns := append(investmentIncomeLikePatterns(), "Income:Rental%")
	passivePostings := query.Init(db).
		Like(passivePatterns...).
		Where("date >= ? AND date <= ?", ttmStart, asOfDate).
		All()
	ttmPassive := decimal.Zero
	for _, p := range passivePostings {
		amt := p.Amount.Neg()
		if amt.GreaterThan(decimal.Zero) {
			ttmPassive = ttmPassive.Add(amt)
		}
	}

	yoc := decimal.Zero
	if investedCost.GreaterThan(decimal.Zero) {
		yoc = ttmPassive.Div(investedCost).Mul(decimal.NewFromInt(100)).Round(2)
	}
	currYield := decimal.Zero
	if investedMV.GreaterThan(decimal.Zero) {
		currYield = ttmPassive.Div(investedMV).Mul(decimal.NewFromInt(100)).Round(2)
	}

	return MaturityAndFeesResponse{
		MaturityLadder:      maturityItems,
		FeeDragItems:        feeItems,
		TotalAnnualFee:      totalAnnualFee.Round(2),
		WeightedAvgTER:      weightedTER,
		IdleCashBalance:     idleCash.Round(2),
		EstIdleCashDragYr:   estCashDrag,
		TTMPassiveIncome:    ttmPassive.Round(2),
		InvestedCostBasis:   investedCost.Round(2),
		PassiveYieldOnCost:  yoc,
		PassiveCurrentYield: currYield,
	}
}
