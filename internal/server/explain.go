package server

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/ananthakumaran/paisa/internal/xirr"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ExplainRate documents an FX rate applied during a metric computation.
type ExplainRate struct {
	Base    string          `json:"base"`
	Quote   string          `json:"quote"`
	Rate    decimal.Decimal `json:"rate"`
	Date    time.Time       `json:"date"`
	Derived bool            `json:"derived"`
}

// ExplainStep represents a single intermediate or component value in a calculation audit.
type ExplainStep struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
}

// ExplainCashflow represents a dated cashflow entry used in XIRR or PME calculations.
type ExplainCashflow struct {
	Date   time.Time       `json:"date"`
	Amount decimal.Decimal `json:"amount"`
	Kind   string          `json:"kind"`
	Note   string          `json:"note,omitempty"`
}

// ExplainResponse is the structured "Show Your Work" audit payload for a metric.
type ExplainResponse struct {
	Metric         string            `json:"metric"`
	Title          string            `json:"title"`
	FormattedValue string            `json:"formatted_value"`
	Formula        string            `json:"formula"`
	FormulaNotes   string            `json:"formula_notes,omitempty"`
	WindowStart    *time.Time        `json:"window_start,omitempty"`
	WindowEnd      time.Time         `json:"window_end"`
	Currency       string            `json:"currency"`
	Steps          []ExplainStep     `json:"steps"`
	FXRates        []ExplainRate     `json:"fx_rates,omitempty"`
	Cashflows      []ExplainCashflow `json:"cashflows,omitempty"`
}

func collectExplainFXRates(db *gorm.DB, postings []posting.Posting, asOfDate time.Time, reportCurrency string) []ExplainRate {
	defaultCurrency := config.DefaultCurrency()
	seen := make(map[string]bool)
	var rates []ExplainRate

	addPair := func(base, quote string, date time.Time) {
		if base == "" || quote == "" || base == quote {
			return
		}
		key := base + "->" + quote
		if seen[key] {
			return
		}
		if fx, ok := service.GetFXRate(db, base, quote, date); ok {
			seen[key] = true
			rates = append(rates, ExplainRate{
				Base:    base,
				Quote:   quote,
				Rate:    fx.Rate.Round(6),
				Date:    fx.Date,
				Derived: fx.Derived,
			})
		}
	}

	for _, p := range postings {
		denom := commodityDenominationCurrency(db, p.Commodity, asOfDate)
		if denom != "" && denom != defaultCurrency {
			addPair(denom, defaultCurrency, asOfDate)
		}
	}
	if reportCurrency != "" && reportCurrency != defaultCurrency {
		addPair(defaultCurrency, reportCurrency, asOfDate)
	}

	sort.Slice(rates, func(i, j int) bool {
		if rates[i].Base != rates[j].Base {
			return rates[i].Base < rates[j].Base
		}
		return rates[i].Quote < rates[j].Quote
	})
	return rates
}

func loadExplainPostings(db *gorm.DB, scope, account string, asOfDate time.Time) ([]posting.Posting, string) {
	if account != "" {
		capitalGainsAccount := strings.Replace(account, "Assets", "Income:CapitalGains", 1)
		ps := query.Init(db).UntilDate(asOfDate).AccountPrefix(account, capitalGainsAccount).All()
		sort.Slice(ps, func(i, j int) bool {
			if ps[i].Date.Equal(ps[j].Date) {
				return ps[i].Amount.GreaterThan(ps[j].Amount)
			}
			return ps[i].Date.Before(ps[j].Date)
		})
		return service.PopulateMarketPriceAt(db, ps, asOfDate), account
	}
	if scope == "portfolio" {
		ps := query.Init(db).UntilDate(asOfDate).Like("Assets:%", "Income:CapitalGains:%").NotAccountPrefix("Assets:Checking").All()
		ps = lo.Filter(ps, func(p posting.Posting, _ int) bool {
			acc := p.Account
			if service.IsCapitalGains(p) {
				acc = service.CapitalGainsSourceAccount(p.Account)
			}
			return !utils.IsCheckingAccount(acc) && !utils.IsInactiveAccount(acc)
		})
		return service.PopulateMarketPriceAt(db, ps, asOfDate), "Investment Portfolio"
	}
	ps := query.Init(db).Like("Assets:%", "Income:CapitalGains:%", "Liabilities:%").UntilDate(asOfDate).All()
	return service.PopulateMarketPriceAt(db, ps, asOfDate), "All Assets & Liabilities"
}

func formatExplainDecimal(d decimal.Decimal) string {
	return d.Round(2).StringFixed(2)
}

func formatExplainPct(d decimal.Decimal) string {
	val := d.Round(2)
	if val.GreaterThan(decimal.Zero) {
		return "+" + val.StringFixed(2) + "%"
	}
	return val.StringFixed(2) + "%"
}

func buildExplainCashflows(cfs []xirr.Cashflow, maxRows int) ([]ExplainCashflow, bool) {
	nonZero := make([]ExplainCashflow, 0, len(cfs))
	for i, cf := range cfs {
		amt := decimal.NewFromFloat(cf.Amount).Round(2)
		if amt.IsZero() && i < len(cfs)-1 {
			continue
		}
		kind := "outflow"
		note := "Capital invested"
		if i == len(cfs)-1 {
			kind = "terminal"
			note = "Terminal market value as of window end"
		} else if amt.GreaterThan(decimal.Zero) {
			kind = "inflow"
			note = "Withdrawal / distribution"
		}
		nonZero = append(nonZero, ExplainCashflow{
			Date:   cf.Date,
			Amount: amt,
			Kind:   kind,
			Note:   note,
		})
	}
	sort.Slice(nonZero, func(i, j int) bool {
		return nonZero[i].Date.Before(nonZero[j].Date)
	})
	truncated := false
	if maxRows > 0 && len(nonZero) > maxRows {
		// Keep earliest 10 and most recent (maxRows - 10) so both endpoints are visible.
		head := nonZero[:10]
		tail := nonZero[len(nonZero)-(maxRows-10):]
		combined := make([]ExplainCashflow, 0, maxRows)
		combined = append(combined, head...)
		combined = append(combined, tail...)
		nonZero = combined
		truncated = true
	}
	return nonZero, truncated
}

func explainNetworth(db *gorm.DB, asOfDate time.Time, reportCurrency string) ExplainResponse {
	postings, scopeLabel := loadExplainPostings(db, "networth", "", asOfDate)
	nw := computeNetworthAsOf(db, postings, asOfDate)
	currency := config.DefaultCurrency()
	if reportCurrency != "" && reportCurrency != currency {
		if rate, ok := service.GetRate(db, currency, reportCurrency, nw.Date); ok {
			nw.InvestmentAmount = nw.InvestmentAmount.Mul(rate)
			nw.WithdrawalAmount = nw.WithdrawalAmount.Mul(rate)
			nw.GainAmount = nw.GainAmount.Mul(rate)
			nw.Contribution = nw.Contribution.Mul(rate)
			nw.InvestmentReturn = nw.InvestmentReturn.Mul(rate)
			nw.FXImpact = nw.FXImpact.Mul(rate)
			nw.BalanceAmount = nw.BalanceAmount.Mul(rate)
			nw.NetInvestmentAmount = nw.NetInvestmentAmount.Mul(rate)
			currency = reportCurrency
		}
	}

	var windowStart *time.Time
	if len(postings) > 0 {
		t := postings[0].Date
		windowStart = &t
	}

	return ExplainResponse{
		Metric:         "networth",
		Title:          "Net Worth (" + scopeLabel + ")",
		FormattedValue: formatExplainDecimal(nw.BalanceAmount) + " " + currency,
		Formula:        "Net Worth = Market Value (Assets - Liabilities) = Net Investment + Investment Return + FX Impact",
		FormulaNotes:   "Each holding is valued at its latest unit price on or before the as-of date, converted to reporting currency.",
		WindowStart:    windowStart,
		WindowEnd:      asOfDate,
		Currency:       currency,
		Steps: []ExplainStep{
			{Label: "Total Net Worth", Value: formatExplainDecimal(nw.BalanceAmount) + " " + currency},
			{Label: "Gross Invested", Value: formatExplainDecimal(nw.InvestmentAmount) + " " + currency},
			{Label: "Withdrawals & Income", Value: formatExplainDecimal(nw.WithdrawalAmount) + " " + currency},
			{Label: "Net Investment", Value: formatExplainDecimal(nw.NetInvestmentAmount) + " " + currency, Detail: "Gross Invested - Withdrawals"},
			{Label: "Total Gain", Value: formatExplainDecimal(nw.GainAmount) + " " + currency, Detail: "Net Worth - Net Investment"},
			{Label: "Investment Return (Local)", Value: formatExplainDecimal(nw.InvestmentReturn) + " " + currency},
			{Label: "FX Impact", Value: formatExplainDecimal(nw.FXImpact) + " " + currency},
		},
		FXRates: collectExplainFXRates(db, postings, asOfDate, reportCurrency),
	}
}

func explainXIRR(db *gorm.DB, scope, account string, asOfDate time.Time, assetCurrencyMode bool) ExplainResponse {
	postings, scopeLabel := loadExplainPostings(db, scope, account, asOfDate)
	currency := config.DefaultCurrency()
	metric := "xirr"
	title := "XIRR (" + scopeLabel + ")"
	var xirrVal decimal.Decimal
	var cfs []xirr.Cashflow

	if assetCurrencyMode {
		assetCurr := service.AssetCurrency(db, postings, asOfDate)
		if assetCurr != "" && assetCurr != currency {
			currency = assetCurr
			metric = "asset_xirr"
			title = "Asset XIRR (" + scopeLabel + " · " + currency + ")"
			xirrVal = service.XIRRInCurrencyAsOf(db, postings, currency, asOfDate)
			cfs = service.BuildXIRRCashflowsInCurrencyAt(db, postings, currency, asOfDate)
		} else {
			xirrVal = service.XIRRAsOf(db, postings, asOfDate)
			cfs = service.BuildXIRRCashflowsAt(db, postings, asOfDate)
		}
	} else {
		xirrVal = service.XIRRAsOf(db, postings, asOfDate)
		cfs = service.BuildXIRRCashflowsAt(db, postings, asOfDate)
	}
	rows, truncated := buildExplainCashflows(cfs, 60)

	var windowStart *time.Time
	if len(rows) > 0 {
		t := rows[0].Date
		windowStart = &t
	}

	totalOutflows := decimal.Zero
	totalInflows := decimal.Zero
	terminalVal := decimal.Zero
	for i, cf := range cfs {
		amt := decimal.NewFromFloat(cf.Amount)
		if i == len(cfs)-1 {
			terminalVal = amt
		} else if amt.LessThan(decimal.Zero) {
			totalOutflows = totalOutflows.Add(amt.Neg())
		} else {
			totalInflows = totalInflows.Add(amt)
		}
	}

	notes := "Solved via Newton-Raphson on dated external cashflows (negative = capital invested, positive = withdrawals & terminal market value as of window end)."
	if truncated {
		notes += " Showing earliest 10 and most recent 50 non-zero cashflows."
	}

	return ExplainResponse{
		Metric:         metric,
		Title:          title,
		FormattedValue: formatExplainPct(xirrVal),
		Formula:        "Σ [ CF_i / (1 + XIRR)^((d_i - d_0) / 365) ] = 0",
		FormulaNotes:   notes,
		WindowStart:    windowStart,
		WindowEnd:      asOfDate,
		Currency:       currency,
		Steps: []ExplainStep{
			{Label: "Annualized XIRR", Value: formatExplainPct(xirrVal)},
			{Label: "Cashflow Count", Value: fmt.Sprintf("%d", len(cfs))},
			{Label: "Total Capital Invested", Value: formatExplainDecimal(totalOutflows) + " " + currency},
			{Label: "Total Withdrawals", Value: formatExplainDecimal(totalInflows) + " " + currency},
			{Label: "Terminal Market Value", Value: formatExplainDecimal(terminalVal) + " " + currency},
		},
		FXRates:   collectExplainFXRates(db, postings, asOfDate, currency),
		Cashflows: rows,
	}
}

func explainTWR(db *gorm.DB, scope, account string, asOfDate time.Time) ExplainResponse {
	if scope == "" && account == "" {
		scope = "portfolio"
	}
	postings, scopeLabel := loadExplainPostings(db, scope, account, asOfDate)
	isLeaf := account != "" && accounting.IsLeafAccount(db, account)
	timeline := computeNetworthTimeline(db, postings, isLeaf, asOfDate)
	twrVal := computeTWR(timeline)
	currency := config.DefaultCurrency()

	twrFactor := 1.0
	var activeStart time.Time
	subPeriods := 0
	for i := 1; i < len(timeline); i++ {
		prev := timeline[i-1]
		curr := timeline[i]
		prevVal := prev.BalanceAmount.InexactFloat64()
		if prevVal <= 0 {
			continue
		}
		if activeStart.IsZero() {
			activeStart = prev.Date
		}
		currVal := curr.BalanceAmount.InexactFloat64()
		netFlow := curr.NetInvestmentAmount.Sub(prev.NetInvestmentAmount).InexactFloat64()
		subReturn := (currVal - netFlow - prevVal) / prevVal
		if 1.0+subReturn <= 0 {
			continue
		}
		twrFactor *= 1.0 + subReturn
		subPeriods++
	}

	var windowStart *time.Time
	years := 0.0
	if !activeStart.IsZero() {
		windowStart = &activeStart
		years = timeline[len(timeline)-1].Date.Sub(activeStart).Hours() / (24.0 * 365.25)
	}
	twrPctFloat := (twrFactor - 1.0) * 100.0
	if math.IsNaN(twrPctFloat) || math.IsInf(twrPctFloat, 0) {
		twrPctFloat = 0
	}
	cumReturnPct := decimal.NewFromFloat(twrPctFloat)
	annualizedLabel := "No (cumulative < 1 year)"
	if years >= 1.0 {
		annualizedLabel = fmt.Sprintf("Yes (%.2f years)", years)
	}

	endVal := decimal.Zero
	netInv := decimal.Zero
	if len(timeline) > 0 {
		last := timeline[len(timeline)-1]
		endVal = last.BalanceAmount
		netInv = last.NetInvestmentAmount
	}

	return ExplainResponse{
		Metric:         "twr",
		Title:          "Time-Weighted Return (" + scopeLabel + ")",
		FormattedValue: formatExplainPct(twrVal),
		Formula:        "TWR = [ Π (1 + r_t) ] - 1,  r_t = (V_t - CF_t - V_{t-1}) / V_{t-1}",
		FormulaNotes:   "Daily sub-period returns are chain-linked to remove the timing impact of deposits and withdrawals. Annualized when active horizon >= 1 year.",
		WindowStart:    windowStart,
		WindowEnd:      asOfDate,
		Currency:       currency,
		Steps: []ExplainStep{
			{Label: "Reported TWR", Value: formatExplainPct(twrVal)},
			{Label: "Cumulative Return", Value: formatExplainPct(cumReturnPct)},
			{Label: "Annualized", Value: annualizedLabel},
			{Label: "Active Sub-Periods", Value: fmt.Sprintf("%d days", subPeriods)},
			{Label: "Ending Market Value", Value: formatExplainDecimal(endVal) + " " + currency},
			{Label: "Net Investment", Value: formatExplainDecimal(netInv) + " " + currency},
		},
		FXRates: collectExplainFXRates(db, postings, asOfDate, ""),
	}
}

func explainAlpha(db *gorm.DB, scope, account, benchmark string, asOfDate time.Time) (ExplainResponse, bool) {
	if scope == "" && account == "" {
		scope = "portfolio"
	}
	postings, scopeLabel := loadExplainPostings(db, scope, account, asOfDate)
	isLeaf := account != "" && accounting.IsLeafAccount(db, account)
	timeline := computeNetworthTimeline(db, postings, isLeaf, asOfDate)
	holdingXIRR := service.XIRRAsOf(db, postings, asOfDate)
	comp := computeBenchmarkPME(db, postings, holdingXIRR, timeline, benchmark, asOfDate, false)
	if comp == nil {
		return ExplainResponse{}, false
	}

	var windowStart *time.Time
	if len(postings) > 0 {
		t := postings[0].Date
		windowStart = &t
	}
	currency := config.DefaultCurrency()
	endPrice := service.GetUnitPrice(db, benchmark, utils.EndOfDay(asOfDate)).Value

	return ExplainResponse{
		Metric:         "alpha",
		Title:          fmt.Sprintf("Alpha vs %s (%s)", comp.Benchmark, scopeLabel),
		FormattedValue: formatExplainPct(comp.Alpha),
		Formula:        "Alpha = Holding XIRR - Benchmark PME XIRR",
		FormulaNotes:   "Public Market Equivalent (PME) simulates investing the exact same dated cashflows into the benchmark commodity at historical prices.",
		WindowStart:    windowStart,
		WindowEnd:      asOfDate,
		Currency:       currency,
		Steps: []ExplainStep{
			{Label: "Alpha", Value: formatExplainPct(comp.Alpha)},
			{Label: "Holding / Portfolio XIRR", Value: formatExplainPct(holdingXIRR)},
			{Label: comp.Benchmark + " PME XIRR", Value: formatExplainPct(comp.BenchmarkXIRR)},
			{Label: "Simulated Benchmark Value", Value: formatExplainDecimal(comp.BenchmarkValue) + " " + currency},
			{Label: comp.Benchmark + " End Price", Value: formatExplainDecimal(endPrice) + " " + currency},
		},
		FXRates: collectExplainFXRates(db, postings, asOfDate, ""),
	}, true
}

// GetExplainHandler handles GET /api/explain for "Show Your Work" audit drawers.
func GetExplainHandler(db *gorm.DB, c *gin.Context) {
	metric := strings.ToLower(strings.TrimSpace(c.Query("metric")))
	if metric == "" {
		AbortWithError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "metric query parameter is required")
		return
	}
	asOfDate, ok := parseAsOfDate(c)
	if !ok {
		return
	}
	scope := strings.TrimSpace(c.Query("scope"))
	account := strings.TrimSpace(c.Query("account"))
	reportCurrency := strings.TrimSpace(c.Query("report_currency"))
	benchmark := strings.TrimSpace(c.Query("benchmark"))

	switch metric {
	case "networth":
		c.JSON(http.StatusOK, explainNetworth(db, asOfDate, reportCurrency))
	case "xirr":
		c.JSON(http.StatusOK, explainXIRR(db, scope, account, asOfDate, false))
	case "asset_xirr":
		c.JSON(http.StatusOK, explainXIRR(db, scope, account, asOfDate, true))
	case "twr":
		c.JSON(http.StatusOK, explainTWR(db, scope, account, asOfDate))
	case "alpha":
		if benchmark == "" {
			AbortWithError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "benchmark query parameter is required for alpha")
			return
		}
		res, found := explainAlpha(db, scope, account, benchmark, asOfDate)
		if !found {
			AbortWithError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "unable to compute benchmark comparison for the selected benchmark")
			return
		}
		c.JSON(http.StatusOK, res)
	default:
		AbortWithError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "unsupported metric: "+metric)
	}
}
