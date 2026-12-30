package server

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/ananthakumaran/paisa/internal/xirr"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// BenchmarkPoint represents a single date's portfolio vs. simulated benchmark market value.
type BenchmarkPoint struct {
	Date           time.Time       `json:"date"`
	PortfolioValue decimal.Decimal `json:"portfolio_value"`
	BenchmarkValue decimal.Decimal `json:"benchmark_value"`
}

// BenchmarkComparison holds Public Market Equivalent (PME) metrics against a benchmark commodity.
type BenchmarkComparison struct {
	Benchmark      string           `json:"benchmark"`
	BenchmarkXIRR  decimal.Decimal  `json:"benchmark_xirr"`
	Alpha          decimal.Decimal  `json:"alpha"`
	BenchmarkValue decimal.Decimal  `json:"benchmark_value"`
	Timeline       []BenchmarkPoint `json:"timeline,omitempty"`
}

// RiskMetrics captures portfolio/holding risk-adjusted performance derived from the daily TWR wealth index.
type RiskMetrics struct {
	MaxDrawdownPct decimal.Decimal  `json:"max_drawdown_pct"`
	RecoveryDays   int              `json:"recovery_days"`
	InDrawdown     bool             `json:"in_drawdown"`
	VolatilityPct  decimal.Decimal  `json:"volatility_pct"`
	SharpeRatio    decimal.Decimal  `json:"sharpe_ratio"`
	SortinoRatio   decimal.Decimal  `json:"sortino_ratio"`
	Rolling1YPct   *decimal.Decimal `json:"rolling_1y_pct,omitempty"`
	Rolling3YPct   *decimal.Decimal `json:"rolling_3y_pct,omitempty"`
	Rolling5YPct   *decimal.Decimal `json:"rolling_5y_pct,omitempty"`
}

// MonthlyReturnYear holds compounded TWR percentages by calendar month (1..12) and full-year YTD.
type MonthlyReturnYear struct {
	Year   int             `json:"year"`
	Months map[int]float64 `json:"months"`
	YTD    float64         `json:"ytd"`
}

// PerformanceWaterfallPeriod represents a portfolio valuation bridge over a reporting period:
// StartingValue + NetFlows + PriceGain = EndingValue, with FX and Cash Income attribution.
type PerformanceWaterfallPeriod struct {
	Period        string          `json:"period"`
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date"`
	StartingValue decimal.Decimal `json:"starting_value"`
	Contributions decimal.Decimal `json:"contributions"`
	Withdrawals   decimal.Decimal `json:"withdrawals"`
	NetFlows      decimal.Decimal `json:"net_flows"`
	MarketGain    decimal.Decimal `json:"market_gain"`
	FXGain        decimal.Decimal `json:"fx_gain"`
	PriceGain     decimal.Decimal `json:"price_gain"`
	Income        decimal.Decimal `json:"income"`
	TotalReturn   decimal.Decimal `json:"total_return"`
	EndingValue   decimal.Decimal `json:"ending_value"`
}

type waterfallIncomeItem struct {
	Date   time.Time
	Amount decimal.Decimal
}

// computePerformanceWaterfalls computes valuation-bridge waterfalls for standard reporting periods
// up to asOfDate from a daily portfolio Networth timeline and non-reinvested income postings.
func computePerformanceWaterfalls(
	timeline []Networth,
	incomeItems []waterfallIncomeItem,
	asOfDate time.Time,
) []PerformanceWaterfallPeriod {
	if len(timeline) == 0 {
		return nil
	}

	firstPt := timeline[0]
	endPt := timeline[len(timeline)-1]
	endDate := utils.ToDate(endPt.Date)
	firstDate := utils.ToDate(firstPt.Date)

	sumIncomeAfter := func(afterDate *time.Time) decimal.Decimal {
		total := decimal.Zero
		for _, item := range incomeItems {
			d := utils.ToDate(item.Date)
			if d.After(endDate) {
				continue
			}
			if afterDate != nil && !d.After(*afterDate) {
				continue
			}
			total = total.Add(item.Amount)
		}
		return total
	}

	findPointOnOrBefore := func(target time.Time) *Networth {
		var best *Networth
		for i := range timeline {
			d := utils.ToDate(timeline[i].Date)
			if d.After(target) {
				break
			}
			best = &timeline[i]
		}
		return best
	}

	type periodSpec struct {
		label  string
		cutoff time.Time
		isAll  bool
	}

	specs := []periodSpec{
		{label: "1M", cutoff: endDate.AddDate(0, -1, 0)},
		{label: "3M", cutoff: endDate.AddDate(0, -3, 0)},
		{label: "6M", cutoff: endDate.AddDate(0, -6, 0)},
		{label: "YTD", cutoff: time.Date(endDate.Year(), 1, 1, 0, 0, 0, 0, endDate.Location()).AddDate(0, 0, -1)},
		{label: "1Y", cutoff: endDate.AddDate(-1, 0, 0)},
		{label: "3Y", cutoff: endDate.AddDate(-3, 0, 0)},
		{label: "5Y", cutoff: endDate.AddDate(-5, 0, 0)},
		{label: "ALL", isAll: true},
	}

	out := make([]PerformanceWaterfallPeriod, 0, len(specs))
	for _, spec := range specs {
		if spec.isAll {
			netFlows := endPt.NetInvestmentAmount
			priceGain := endPt.BalanceAmount.Sub(netFlows)
			income := sumIncomeAfter(nil)
			out = append(out, PerformanceWaterfallPeriod{
				Period:        "ALL",
				StartDate:     firstDate.Format("2006-01-02"),
				EndDate:       endDate.Format("2006-01-02"),
				StartingValue: decimal.Zero,
				Contributions: endPt.InvestmentAmount,
				Withdrawals:   endPt.WithdrawalAmount,
				NetFlows:      netFlows,
				MarketGain:    endPt.InvestmentReturn,
				FXGain:        endPt.FXImpact,
				PriceGain:     priceGain,
				Income:        income,
				TotalReturn:   priceGain.Add(income),
				EndingValue:   endPt.BalanceAmount,
			})
			continue
		}

		// Skip lookback presets that predate the portfolio (except YTD, which always makes sense).
		if spec.label != "YTD" && firstDate.After(spec.cutoff) {
			continue
		}

		startPt := findPointOnOrBefore(spec.cutoff)
		if startPt == nil {
			// Portfolio started within this YTD year -> start from 0 on firstDate.
			netFlows := endPt.NetInvestmentAmount
			priceGain := endPt.BalanceAmount.Sub(netFlows)
			income := sumIncomeAfter(nil)
			out = append(out, PerformanceWaterfallPeriod{
				Period:        spec.label,
				StartDate:     firstDate.Format("2006-01-02"),
				EndDate:       endDate.Format("2006-01-02"),
				StartingValue: decimal.Zero,
				Contributions: endPt.InvestmentAmount,
				Withdrawals:   endPt.WithdrawalAmount,
				NetFlows:      netFlows,
				MarketGain:    endPt.InvestmentReturn,
				FXGain:        endPt.FXImpact,
				PriceGain:     priceGain,
				Income:        income,
				TotalReturn:   priceGain.Add(income),
				EndingValue:   endPt.BalanceAmount,
			})
			continue
		}

		startDate := utils.ToDate(startPt.Date)
		netFlows := endPt.NetInvestmentAmount.Sub(startPt.NetInvestmentAmount)
		priceGain := endPt.BalanceAmount.Sub(startPt.BalanceAmount).Sub(netFlows)
		income := sumIncomeAfter(&startDate)
		out = append(out, PerformanceWaterfallPeriod{
			Period:        spec.label,
			StartDate:     startDate.Format("2006-01-02"),
			EndDate:       endDate.Format("2006-01-02"),
			StartingValue: startPt.BalanceAmount,
			Contributions: endPt.InvestmentAmount.Sub(startPt.InvestmentAmount),
			Withdrawals:   endPt.WithdrawalAmount.Sub(startPt.WithdrawalAmount),
			NetFlows:      netFlows,
			MarketGain:    endPt.InvestmentReturn.Sub(startPt.InvestmentReturn),
			FXGain:        endPt.FXImpact.Sub(startPt.FXImpact),
			PriceGain:     priceGain,
			Income:        income,
			TotalReturn:   priceGain.Add(income),
			EndingValue:   endPt.BalanceAmount,
		})
	}
	return out
}

// computeMonthlyReturnsHeatmap aggregates daily cashflow-adjusted TWR sub-returns
// into a Year x Month (1..12) + YTD matrix, sorted descending by year.
func computeMonthlyReturnsHeatmap(timeline []Networth) []MonthlyReturnYear {
	if len(timeline) < 2 {
		return nil
	}

	type yearBucket struct {
		monthFactors map[int]float64
		ytdFactor    float64
	}
	byYear := make(map[int]*yearBucket)

	for i := 1; i < len(timeline); i++ {
		prev := timeline[i-1]
		curr := timeline[i]
		prevVal := prev.BalanceAmount.InexactFloat64()
		if prevVal <= 0 {
			continue
		}
		currVal := curr.BalanceAmount.InexactFloat64()
		netFlow := curr.NetInvestmentAmount.Sub(prev.NetInvestmentAmount).InexactFloat64()
		subReturn := (currVal - netFlow - prevVal) / prevVal
		if 1.0+subReturn <= 0 || math.IsNaN(subReturn) || math.IsInf(subReturn, 0) {
			continue
		}

		yr := curr.Date.Year()
		mo := int(curr.Date.Month())
		b, ok := byYear[yr]
		if !ok {
			b = &yearBucket{
				monthFactors: make(map[int]float64),
				ytdFactor:    1.0,
			}
			byYear[yr] = b
		}
		if _, exists := b.monthFactors[mo]; !exists {
			b.monthFactors[mo] = 1.0
		}
		b.monthFactors[mo] *= 1.0 + subReturn
		b.ytdFactor *= 1.0 + subReturn
	}

	if len(byYear) == 0 {
		return nil
	}

	years := make([]int, 0, len(byYear))
	for yr := range byYear {
		years = append(years, yr)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))

	out := make([]MonthlyReturnYear, 0, len(years))
	for _, yr := range years {
		b := byYear[yr]
		months := make(map[int]float64, len(b.monthFactors))
		for mo, factor := range b.monthFactors {
			months[mo] = math.Round((factor-1.0)*10000) / 100
		}
		out = append(out, MonthlyReturnYear{
			Year:   yr,
			Months: months,
			YTD:    math.Round((b.ytdFactor-1.0)*10000) / 100,
		})
	}
	return out
}

// PortfolioPeriodSummary holds period-sliced TWR and valuation bridge for a [startDate, endDate] range.
type PortfolioPeriodSummary struct {
	StartDate string                     `json:"start_date"`
	EndDate   string                     `json:"end_date"`
	TWR       float64                    `json:"twr"`
	Waterfall PerformanceWaterfallPeriod `json:"waterfall"`
}

// computePeriodSummary computes a period-sliced waterfall and TWR for [startDate, endDate].
func computePeriodSummary(
	timeline []Networth,
	incomeItems []waterfallIncomeItem,
	startDate, endDate time.Time,
) *PortfolioPeriodSummary {
	if len(timeline) == 0 {
		return nil
	}
	sDate := utils.ToDate(startDate)
	eDate := utils.ToDate(endDate)
	if sDate.After(eDate) {
		return nil
	}

	endPt := timeline[len(timeline)-1]
	firstDate := utils.ToDate(timeline[0].Date)

	// Find last point strictly before sDate (or on sDate if that's the anchor)
	cutoff := sDate.AddDate(0, 0, -1)
	var startPt *Networth
	for i := range timeline {
		d := utils.ToDate(timeline[i].Date)
		if d.After(cutoff) {
			break
		}
		startPt = &timeline[i]
	}

	sumIncomeInRange := func(afterDate *time.Time) decimal.Decimal {
		total := decimal.Zero
		for _, item := range incomeItems {
			d := utils.ToDate(item.Date)
			if d.After(eDate) {
				continue
			}
			if afterDate != nil && !d.After(*afterDate) {
				continue
			}
			total = total.Add(item.Amount)
		}
		return total
	}

	var wf PerformanceWaterfallPeriod
	if startPt == nil {
		netFlows := endPt.NetInvestmentAmount
		priceGain := endPt.BalanceAmount.Sub(netFlows)
		income := sumIncomeInRange(nil)
		wf = PerformanceWaterfallPeriod{
			Period:        "CUSTOM",
			StartDate:     firstDate.Format("2006-01-02"),
			EndDate:       eDate.Format("2006-01-02"),
			StartingValue: decimal.Zero,
			Contributions: endPt.InvestmentAmount,
			Withdrawals:   endPt.WithdrawalAmount,
			NetFlows:      netFlows,
			MarketGain:    endPt.InvestmentReturn,
			FXGain:        endPt.FXImpact,
			PriceGain:     priceGain,
			Income:        income,
			TotalReturn:   priceGain.Add(income),
			EndingValue:   endPt.BalanceAmount,
		}
	} else {
		ptDate := utils.ToDate(startPt.Date)
		netFlows := endPt.NetInvestmentAmount.Sub(startPt.NetInvestmentAmount)
		priceGain := endPt.BalanceAmount.Sub(startPt.BalanceAmount).Sub(netFlows)
		income := sumIncomeInRange(&ptDate)
		wf = PerformanceWaterfallPeriod{
			Period:        "CUSTOM",
			StartDate:     sDate.Format("2006-01-02"),
			EndDate:       eDate.Format("2006-01-02"),
			StartingValue: startPt.BalanceAmount,
			Contributions: endPt.InvestmentAmount.Sub(startPt.InvestmentAmount),
			Withdrawals:   endPt.WithdrawalAmount.Sub(startPt.WithdrawalAmount),
			NetFlows:      netFlows,
			MarketGain:    endPt.InvestmentReturn.Sub(startPt.InvestmentReturn),
			FXGain:        endPt.FXImpact.Sub(startPt.FXImpact),
			PriceGain:     priceGain,
			Income:        income,
			TotalReturn:   priceGain.Add(income),
			EndingValue:   endPt.BalanceAmount,
		}
	}

	// Compound TWR across days in [sDate, eDate]
	idx := 1.0
	for i := 1; i < len(timeline); i++ {
		prev := timeline[i-1]
		curr := timeline[i]
		currDate := utils.ToDate(curr.Date)
		if currDate.Before(sDate) || currDate.After(eDate) {
			continue
		}
		prevVal := prev.BalanceAmount.InexactFloat64()
		if prevVal <= 0 {
			continue
		}
		currVal := curr.BalanceAmount.InexactFloat64()
		netFlow := curr.NetInvestmentAmount.Sub(prev.NetInvestmentAmount).InexactFloat64()
		subReturn := (currVal - netFlow - prevVal) / prevVal
		if 1.0+subReturn <= 0 || math.IsNaN(subReturn) || math.IsInf(subReturn, 0) {
			continue
		}
		idx *= 1.0 + subReturn
	}
	twrPct := math.Round((idx-1.0)*10000) / 100

	return &PortfolioPeriodSummary{
		StartDate: wf.StartDate,
		EndDate:   wf.EndDate,
		TWR:       twrPct,
		Waterfall: wf,
	}
}

// computeRiskMetrics computes Max Drawdown, Volatility, Sharpe/Sortino ratios, and 1Y/3Y/5Y rolling returns
// from a daily cashflow-adjusted Networth timeline.
func computeRiskMetrics(timeline []Networth, riskFreeRatePct float64) *RiskMetrics {
	if len(timeline) < 3 {
		return nil
	}

	type wealthPoint struct {
		date  time.Time
		index float64
	}
	wealth := make([]wealthPoint, 0, len(timeline))
	dailyReturns := make([]float64, 0, len(timeline))
	idx := 1.0
	started := false

	for i := 1; i < len(timeline); i++ {
		prev := timeline[i-1]
		curr := timeline[i]
		prevVal := prev.BalanceAmount.InexactFloat64()
		if prevVal <= 0 {
			continue
		}
		if !started {
			wealth = append(wealth, wealthPoint{date: prev.Date, index: 1.0})
			started = true
		}
		currVal := curr.BalanceAmount.InexactFloat64()
		netFlow := curr.NetInvestmentAmount.Sub(prev.NetInvestmentAmount).InexactFloat64()
		subReturn := (currVal - netFlow - prevVal) / prevVal
		if 1.0+subReturn <= 0 || math.IsNaN(subReturn) || math.IsInf(subReturn, 0) {
			continue
		}
		idx *= 1.0 + subReturn
		dailyReturns = append(dailyReturns, subReturn)
		wealth = append(wealth, wealthPoint{date: curr.Date, index: idx})
	}

	if len(dailyReturns) < 2 || len(wealth) < 2 {
		return nil
	}

	// Max Drawdown & Recovery Duration
	peak := wealth[0].index
	peakDate := wealth[0].date
	maxDD := 0.0
	maxDDRecoveryDays := 0
	inPeakDD := false
	maxDDPeakDate := peakDate

	for _, wp := range wealth {
		if wp.index >= peak {
			if inPeakDD {
				maxDDRecoveryDays = int(wp.date.Sub(maxDDPeakDate).Hours() / 24)
				inPeakDD = false
			}
			peak = wp.index
			peakDate = wp.date
		} else {
			dd := (wp.index - peak) / peak // negative
			if dd < maxDD {
				maxDD = dd
				maxDDPeakDate = peakDate
				maxDDRecoveryDays = 0
				inPeakDD = true
			}
		}
	}
	currentlyInDrawdown := wealth[len(wealth)-1].index < peak

	// Volatility, Sharpe & Sortino
	n := float64(len(dailyReturns))
	mean := 0.0
	for _, r := range dailyReturns {
		mean += r
	}
	mean /= n

	varSum := 0.0
	downsideSum := 0.0
	rfDaily := (riskFreeRatePct / 100.0) / 365.0
	for _, r := range dailyReturns {
		diff := r - mean
		varSum += diff * diff
		if r < rfDaily {
			d := r - rfDaily
			downsideSum += d * d
		}
	}
	dailyVol := math.Sqrt(varSum / (n - 1.0))
	annVol := dailyVol * math.Sqrt(365.0) * 100.0
	annDownside := math.Sqrt(downsideSum/n) * math.Sqrt(365.0) * 100.0

	totalDays := wealth[len(wealth)-1].date.Sub(wealth[0].date).Hours() / 24.0
	annReturn := 0.0
	if totalDays > 0 && idx > 0 {
		years := totalDays / 365.25
		if years >= 0.25 {
			annReturn = (math.Pow(idx, 1.0/years) - 1.0) * 100.0
		} else {
			annReturn = (idx - 1.0) * 100.0
		}
	}

	sharpe := 0.0
	if annVol > 0.0001 {
		sharpe = (annReturn - riskFreeRatePct) / annVol
	}
	sortino := 0.0
	if annDownside > 0.0001 {
		sortino = (annReturn - riskFreeRatePct) / annDownside
	}

	// Trailing Rolling Returns (1Y, 3Y, 5Y)
	last := wealth[len(wealth)-1]
	calcRolling := func(years int) *decimal.Decimal {
		targetDate := last.date.AddDate(-years, 0, 0)
		if wealth[0].date.After(targetDate.AddDate(0, 0, 10)) {
			return nil
		}
		// Find point closest to targetDate
		bestIdx := -1
		for i := len(wealth) - 1; i >= 0; i-- {
			if !wealth[i].date.After(targetDate) {
				bestIdx = i
				break
			}
		}
		if bestIdx < 0 || wealth[bestIdx].index <= 0 {
			return nil
		}
		ratio := last.index / wealth[bestIdx].index
		if ratio <= 0 {
			return nil
		}
		var pct float64
		if years == 1 {
			pct = (ratio - 1.0) * 100.0
		} else {
			pct = (math.Pow(ratio, 1.0/float64(years)) - 1.0) * 100.0
		}
		if math.IsNaN(pct) || math.IsInf(pct, 0) {
			return nil
		}
		d := decimal.NewFromFloat(pct).Round(2)
		return &d
	}

	safeDec := func(v float64) decimal.Decimal {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return decimal.Zero
		}
		return decimal.NewFromFloat(v).Round(2)
	}

	return &RiskMetrics{
		MaxDrawdownPct: safeDec(maxDD * 100.0),
		RecoveryDays:   maxDDRecoveryDays,
		InDrawdown:     currentlyInDrawdown,
		VolatilityPct:  safeDec(annVol),
		SharpeRatio:    safeDec(sharpe),
		SortinoRatio:   safeDec(sortino),
		Rolling1YPct:   calcRolling(1),
		Rolling3YPct:   calcRolling(3),
		Rolling5YPct:   calcRolling(5),
	}
}

// computeTWR computes the Time-Weighted Return (percentage) from a daily Networth timeline
// by linking daily sub-period returns adjusted for external cashflows.
// For horizons >= 1 year it returns the annualized TWR %; for shorter horizons, cumulative TWR %.
func computeTWR(timeline []Networth) decimal.Decimal {
	if len(timeline) < 2 {
		return decimal.Zero
	}

	twrFactor := 1.0
	activeDays := 0.0
	hasSubPeriod := false

	for i := 1; i < len(timeline); i++ {
		prev := timeline[i-1]
		curr := timeline[i]
		prevVal := prev.BalanceAmount.InexactFloat64()
		if prevVal <= 0 {
			continue
		}
		currVal := curr.BalanceAmount.InexactFloat64()
		netFlow := curr.NetInvestmentAmount.Sub(prev.NetInvestmentAmount).InexactFloat64()
		subReturn := (currVal - netFlow - prevVal) / prevVal
		if 1.0+subReturn <= 0 {
			continue
		}
		days := curr.Date.Sub(prev.Date).Hours() / 24.0
		if days < 1.0 {
			days = 1.0
		}
		activeDays += days
		twrFactor *= 1.0 + subReturn
		hasSubPeriod = true
	}

	if !hasSubPeriod {
		return decimal.Zero
	}

	cumReturn := twrFactor - 1.0
	years := activeDays / 365.25
	resultPct := cumReturn * 100.0
	if years >= 1.0 && twrFactor > 0 {
		resultPct = (math.Pow(twrFactor, 1.0/years) - 1.0) * 100.0
	}
	if math.IsNaN(resultPct) || math.IsInf(resultPct, 0) {
		return decimal.Zero
	}
	return decimal.NewFromFloat(resultPct).Round(2)
}

// computeBenchmarkPME simulates investing the exact same external cashflows into `benchmark`
// using historical prices from the `prices` table, returning PME XIRR, Alpha, and optional timeline.
func computeBenchmarkPME(
	db *gorm.DB,
	postings []posting.Posting,
	holdingXIRR decimal.Decimal,
	timeline []Networth,
	benchmark string,
	asOfDate time.Time,
	includeTimeline bool,
) *BenchmarkComparison {
	bench := strings.TrimSpace(benchmark)
	if bench == "" || len(postings) == 0 {
		return nil
	}

	endOfAsOf := utils.EndOfDay(asOfDate)
	endPrice := service.GetUnitPrice(db, bench, endOfAsOf).Value
	if endPrice.LessThanOrEqual(decimal.Zero) {
		return nil
	}

	benchUnits := decimal.Zero
	cashflows := make([]xirr.Cashflow, 0, len(postings)+1)

	type datedFlow struct {
		date      time.Time
		unitDelta decimal.Decimal
	}
	flows := make([]datedFlow, 0, len(postings))

	cgByTx := loadCapitalGainsByTx(db, postings)
	for _, p := range postings {
		if service.IsCapitalGains(p) || service.IsInvestmentIncome(p) || service.IsStockSplit(db, p) {
			continue
		}
		if service.IsInterest(db, p) || service.IsInterestRepayment(db, p) {
			continue
		}
		var flowAmt decimal.Decimal
		if p.Quantity.IsNegative() && len(cgByTx[p.TransactionID]) > 0 {
			flowAmt = resolveSellProceeds(p, cgByTx).Neg()
		} else {
			flowAmt = service.GetMarketPrice(db, p, p.Date)
		}
		if flowAmt.IsZero() {
			continue
		}
		pPrice := service.GetUnitPrice(db, bench, p.Date).Value
		if pPrice.LessThanOrEqual(decimal.Zero) {
			continue
		}
		deltaUnits := flowAmt.Div(pPrice)
		benchUnits = benchUnits.Add(deltaUnits)
		flows = append(flows, datedFlow{date: p.Date, unitDelta: deltaUnits})
		cashflows = append(cashflows, xirr.Cashflow{
			Date:   p.Date,
			Amount: flowAmt.Neg().Round(4).InexactFloat64(),
		})
	}

	if len(cashflows) == 0 {
		return nil
	}

	terminalVal := benchUnits.Mul(endPrice)
	if terminalVal.IsNegative() {
		terminalVal = decimal.Zero
	}
	cashflows = append(cashflows, xirr.Cashflow{
		Date:   endOfAsOf,
		Amount: terminalVal.Round(4).InexactFloat64(),
	})

	benchXIRR := xirr.XIRR(cashflows).Round(2)
	alpha := holdingXIRR.Sub(benchXIRR).Round(2)

	var points []BenchmarkPoint
	if includeTimeline && len(timeline) > 0 {
		points = make([]BenchmarkPoint, 0, len(timeline))
		cumUnits := decimal.Zero
		flowIdx := 0
		for _, nw := range timeline {
			dayEnd := utils.EndOfDay(nw.Date)
			for flowIdx < len(flows) && !flows[flowIdx].date.After(dayEnd) {
				cumUnits = cumUnits.Add(flows[flowIdx].unitDelta)
				flowIdx++
			}
			dayPrice := service.GetUnitPrice(db, bench, dayEnd).Value
			bVal := decimal.Zero
			if dayPrice.GreaterThan(decimal.Zero) && cumUnits.GreaterThan(decimal.Zero) {
				bVal = cumUnits.Mul(dayPrice).Round(2)
			}
			points = append(points, BenchmarkPoint{
				Date:           nw.Date,
				PortfolioValue: nw.BalanceAmount.Round(2),
				BenchmarkValue: bVal,
			})
		}
	}

	return &BenchmarkComparison{
		Benchmark:      bench,
		BenchmarkXIRR:  benchXIRR,
		Alpha:          alpha,
		BenchmarkValue: terminalVal.Round(2),
		Timeline:       points,
	}
}
