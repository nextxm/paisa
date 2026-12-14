package server

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ReportNetworthSummary summarizes net worth at the start and end of a report period.
type ReportNetworthSummary struct {
	Start     decimal.Decimal `json:"start"`
	End       decimal.Decimal `json:"end"`
	Change    decimal.Decimal `json:"change"`
	ChangePct decimal.Decimal `json:"change_pct"`
}

// ReportCategoryTotal represents an aggregated amount for an account or category.
type ReportCategoryTotal struct {
	Category string          `json:"category"`
	Amount   decimal.Decimal `json:"amount"`
}

// ReportCashFlowSummary summarizes income, expenses, savings, and top categories for a period.
type ReportCashFlowSummary struct {
	Income         decimal.Decimal       `json:"income"`
	Expenses       decimal.Decimal       `json:"expenses"`
	Tax            decimal.Decimal       `json:"tax"`
	Investment     decimal.Decimal       `json:"investment"`
	Liabilities    decimal.Decimal       `json:"liabilities"`
	NetSavings     decimal.Decimal       `json:"net_savings"`
	SavingsRatePct decimal.Decimal       `json:"savings_rate_pct"`
	TopExpenses    []ReportCategoryTotal `json:"top_expenses"`
	TopIncome      []ReportCategoryTotal `json:"top_income"`
}

// ReportTaxSummary summarizes tax expenses and realized capital gains within a report period.
type ReportTaxSummary struct {
	TaxExpenses         decimal.Decimal `json:"tax_expenses"`
	RealizedSTCG        decimal.Decimal `json:"realized_stcg"`
	RealizedLTCG        decimal.Decimal `json:"realized_ltcg"`
	TaxableCapitalGains decimal.Decimal `json:"taxable_capital_gains"`
}

// ReportSummary is the consolidated payload returned by GET /api/report/summary.
type ReportSummary struct {
	Period   string                `json:"period"`
	From     string                `json:"from"`
	To       string                `json:"to"`
	Currency string                `json:"currency"`
	Networth ReportNetworthSummary `json:"networth"`
	CashFlow ReportCashFlowSummary `json:"cash_flow"`
	Tax      ReportTaxSummary      `json:"tax"`
}

func parseReportRange(c *gin.Context) (period string, from time.Time, to time.Time, ok bool) {
	loc := config.TimeZone()
	rawFrom := strings.TrimSpace(c.Query("from"))
	rawTo := strings.TrimSpace(c.Query("to"))
	rawPeriod := strings.TrimSpace(c.Query("period"))

	if rawFrom != "" || rawTo != "" {
		if rawFrom == "" || rawTo == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "both from and to are required when specifying a custom range")
			return "", time.Time{}, time.Time{}, false
		}
		f, err1 := time.ParseInLocation("2006-01-02", rawFrom, loc)
		t, err2 := time.ParseInLocation("2006-01-02", rawTo, loc)
		if err1 != nil || err2 != nil || t.Before(f) {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid from/to range, expected YYYY-MM-DD with from <= to")
			return "", time.Time{}, time.Time{}, false
		}
		return rawFrom + " to " + rawTo, utils.ToDate(f), utils.EndOfDay(t), true
	}

	if rawPeriod == "" {
		now := utils.Now()
		rawPeriod = now.Format("2006-01")
	}

	if len(rawPeriod) == 7 {
		m, err := time.ParseInLocation("2006-01", rawPeriod, loc)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid period, expected YYYY-MM or YYYY")
			return "", time.Time{}, time.Time{}, false
		}
		return rawPeriod, utils.BeginningOfMonth(m), utils.EndOfDay(utils.EndOfMonth(m)), true
	}

	if len(rawPeriod) == 4 {
		y, err := time.ParseInLocation("2006", rawPeriod, loc)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid period, expected YYYY-MM or YYYY")
			return "", time.Time{}, time.Time{}, false
		}
		start := time.Date(y.Year(), time.January, 1, 0, 0, 0, 0, loc)
		end := utils.EndOfDay(time.Date(y.Year(), time.December, 31, 0, 0, 0, 0, loc))
		return rawPeriod, start, end, true
	}

	RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid period, expected YYYY-MM or YYYY")
	return "", time.Time{}, time.Time{}, false
}

func networthBalanceAt(db *gorm.DB, asOfDate time.Time) decimal.Decimal {
	today := utils.ToDate(utils.Now())
	if asOfDate.After(today) {
		asOfDate = today
	}
	postings := query.Init(db).Like("Assets:%", "Income:CapitalGains:%", "Liabilities:%").UntilDate(asOfDate).All()
	if len(postings) == 0 {
		return decimal.Zero
	}
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	return computeNetworthAsOf(db, postings, asOfDate).BalanceAmount
}

func sortedCategoryTotals(m map[string]decimal.Decimal, limit int) []ReportCategoryTotal {
	out := make([]ReportCategoryTotal, 0, len(m))
	for k, v := range m {
		if v.IsZero() {
			continue
		}
		out = append(out, ReportCategoryTotal{Category: k, Amount: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount.Equal(out[j].Amount) {
			return out[i].Category < out[j].Category
		}
		return out[i].Amount.GreaterThan(out[j].Amount)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ComputeReportSummary aggregates net worth, cash flow, top categories, and tax figures for [from, to].
func ComputeReportSummary(db *gorm.DB, period string, from time.Time, to time.Time) ReportSummary {
	startSnapshotDate := utils.ToDate(from.AddDate(0, 0, -1))
	endSnapshotDate := utils.ToDate(to)

	nwStart := networthBalanceAt(db, startSnapshotDate)
	nwEnd := networthBalanceAt(db, endSnapshotDate)
	nwChange := nwEnd.Sub(nwStart)
	nwChangePct := decimal.Zero
	if !nwStart.IsZero() {
		nwChangePct = nwChange.Div(nwStart.Abs()).Mul(decimal.NewFromInt(100)).Round(2)
	}

	conf := config.GetConfig()
	checkingAccounts := conf.CheckingAccounts
	periodPostings := query.Init(db).NotInactive().Where("date >= ? AND date <= ?", from, to).All()

	var sums cashFlowMonthlySums
	expenseByCat := make(map[string]decimal.Decimal)
	incomeByCat := make(map[string]decimal.Decimal)

	for _, p := range periodPostings {
		accumulateCashFlowBucket(&sums, p.Account, p.Amount, checkingAccounts)
		if strings.HasPrefix(p.Account, "Expenses:") && !isAccountPrefix(p.Account, "Expenses:Tax") {
			cat := expenseCategory(p.Account)
			expenseByCat[cat] = expenseByCat[cat].Add(p.Amount)
		} else if strings.HasPrefix(p.Account, "Income:") {
			cat := expenseCategory(p.Account)
			incomeByCat[cat] = incomeByCat[cat].Add(p.Amount.Neg())
		}
	}

	income := sums.income.Neg()
	netSavings := income.Sub(sums.expenses).Sub(sums.tax)
	savingsRatePct := decimal.Zero
	if income.GreaterThan(decimal.Zero) {
		savingsRatePct = netSavings.Div(income).Mul(decimal.NewFromInt(100)).Round(2)
	}

	// Realized capital gains for sales within [from, to]
	stcg := decimal.Zero
	ltcg := decimal.Zero
	cgTax := decimal.Zero
	eligibleCommodities := lo.Filter(commodity.All(), func(c config.Commodity, _ int) bool {
		if c.Type != config.MutualFund && c.Type != config.Stock {
			return false
		}
		switch c.TaxCategory {
		case config.Debt, config.ListedDebt, config.Equity, config.Equity65, config.Equity35, config.UnlistedEquity:
			return true
		default:
			return false
		}
	})
	if len(eligibleCommodities) > 0 {
		assetPostings := query.Init(db).Like("Assets:%").Commodities(eligibleCommodities).UntilDate(endSnapshotDate).All()
		byAccComm := lo.GroupBy(assetPostings, func(p posting.Posting) accountCommodityKey {
			return accountCommodityKey{Account: p.Account, Commodity: p.Commodity}
		})
		for key, ps := range byAccComm {
			cg := computeCapitalGains(db, key.Account, commodity.FindByName(key.Commodity), ps)
			for _, fy := range cg.FY {
				for _, pair := range fy.PostingPairs {
					if !pair.Sell.Date.Before(from) && !pair.Sell.Date.After(to) {
						stcg = stcg.Add(pair.Tax.ShortTerm)
						ltcg = ltcg.Add(pair.Tax.LongTerm)
						cgTax = cgTax.Add(pair.Tax.Taxable)
					}
				}
			}
		}
	}

	return ReportSummary{
		Period:   period,
		From:     from.Format("2006-01-02"),
		To:       to.Format("2006-01-02"),
		Currency: config.DefaultCurrency(),
		Networth: ReportNetworthSummary{
			Start:     nwStart,
			End:       nwEnd,
			Change:    nwChange,
			ChangePct: nwChangePct,
		},
		CashFlow: ReportCashFlowSummary{
			Income:         income,
			Expenses:       sums.expenses,
			Tax:            sums.tax,
			Investment:     sums.investment,
			Liabilities:    sums.liabilities.Neg(),
			NetSavings:     netSavings,
			SavingsRatePct: savingsRatePct,
			TopExpenses:    sortedCategoryTotals(expenseByCat, 10),
			TopIncome:      sortedCategoryTotals(incomeByCat, 10),
		},
		Tax: ReportTaxSummary{
			TaxExpenses:         sums.tax,
			RealizedSTCG:        stcg,
			RealizedLTCG:        ltcg,
			TaxableCapitalGains: cgTax,
		},
	}
}

// GetReportSummaryHandler handles GET /api/report/summary.
func GetReportSummaryHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		period, from, to, ok := parseReportRange(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return ComputeReportSummary(requestDB, period, from, to)
		})
	}
}
