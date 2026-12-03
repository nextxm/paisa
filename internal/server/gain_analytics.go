package server

import (
	"math"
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

// computeTWR computes the Time-Weighted Return (percentage) from a daily Networth timeline
// by linking daily sub-period returns adjusted for external cashflows.
// For horizons >= 1 year it returns the annualized TWR %; for shorter horizons, cumulative TWR %.
func computeTWR(timeline []Networth) decimal.Decimal {
	if len(timeline) < 2 {
		return decimal.Zero
	}

	twrFactor := 1.0
	var activeStart time.Time
	hasSubPeriod := false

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
		hasSubPeriod = true
	}

	if !hasSubPeriod {
		return decimal.Zero
	}

	cumReturn := twrFactor - 1.0
	endDate := timeline[len(timeline)-1].Date
	years := endDate.Sub(activeStart).Hours() / (24.0 * 365.25)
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

	for _, p := range postings {
		if service.IsCapitalGains(p) || service.IsInvestmentIncome(p) || service.IsStockSplit(db, p) {
			continue
		}
		if service.IsInterest(db, p) || service.IsInterestRepayment(db, p) {
			continue
		}
		flowAmt := service.GetMarketPrice(db, p, p.Date)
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
