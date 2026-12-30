package xirr

import (
	"math"
	"sort"
	"time"

	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
)

func daysBetween(start, end time.Time) float64 {
	const millisecondsPerDay = 1000 * 60 * 60 * 24
	millisBetween := end.Sub(start).Milliseconds()
	return float64(millisBetween) / millisecondsPerDay
}

type Transaction struct {
	Years  float64
	Amount float64
}

type Cashflow struct {
	Date   time.Time
	Amount float64
}

func npv(transactions []Transaction, rate float64) (float64, float64, bool) {
	if 1.0+rate <= 0 {
		return 0, 0, false
	}
	fxs := 0.0
	dfxs := 0.0
	for _, tx := range transactions {
		denom := math.Pow(1.0+rate, tx.Years)
		if denom == 0 || math.IsNaN(denom) || math.IsInf(denom, 0) {
			return 0, 0, false
		}
		fx := tx.Amount / denom
		dfx := (-tx.Years * tx.Amount) / (denom * (1.0 + rate))
		fxs += fx
		dfxs += dfx
	}
	if math.IsNaN(fxs) || math.IsInf(fxs, 0) || math.IsNaN(dfxs) || math.IsInf(dfxs, 0) {
		return 0, 0, false
	}
	return fxs, dfxs, true
}

func newtonXIRR(transactions []Transaction, initialGuess float64) (float64, bool) {
	x := initialGuess
	const MAX_TRIES = 100
	const EPSILON = 1.0e-6

	for tries := 0; tries < MAX_TRIES; tries++ {
		fxs, dfxs, ok := npv(transactions, x)
		if !ok || dfxs == 0 {
			return 0, false
		}

		xNew := x - fxs/dfxs
		if math.IsNaN(xNew) || math.IsInf(xNew, 0) || xNew <= -1.0 {
			return 0, false
		}
		epsilon := math.Abs(xNew - x)
		if epsilon <= EPSILON {
			if fNew, _, okNew := npv(transactions, xNew); okNew && math.Abs(fNew) <= 1.0e-4 {
				return xNew, true
			}
		}
		x = xNew
	}
	return 0, false
}

func bisectionXIRR(transactions []Transaction) (float64, bool) {
	allZero := true
	for _, tx := range transactions {
		if tx.Amount != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return 0, false
	}

	grid := []float64{-0.99, -0.9, -0.5, -0.2, 0.0, 0.25, 0.5, 1.0, 2.0, 5.0, 10.0, 25.0, 50.0, 100.0}
	for i := 0; i < len(grid)-1; i++ {
		lo, hi := grid[i], grid[i+1]
		fLo, _, okLo := npv(transactions, lo)
		fHi, _, okHi := npv(transactions, hi)
		if !okLo || !okHi {
			continue
		}
		if fLo == 0 {
			return lo, true
		}
		if fHi == 0 {
			return hi, true
		}
		if (fLo < 0 && fHi > 0) || (fLo > 0 && fHi < 0) {
			for iter := 0; iter < 100; iter++ {
				mid := (lo + hi) / 2.0
				fMid, _, okMid := npv(transactions, mid)
				if !okMid {
					break
				}
				if math.Abs(fMid) <= 1.0e-7 || (hi-lo)/2.0 <= 1.0e-7 {
					return mid, true
				}
				if (fLo < 0 && fMid < 0) || (fLo > 0 && fMid > 0) {
					lo, fLo = mid, fMid
				} else {
					hi = mid
				}
			}
			return (lo + hi) / 2.0, true
		}
	}
	return 0, false
}

// calculateXIRRWithConvergence is like calculateXIRR but also returns whether
// the Newton-Raphson iteration converged.  False means the algorithm exhausted
// all initial guesses without reaching the required epsilon.
func calculateXIRRWithConvergence(transactions []Transaction, initialGuess float64) (float64, bool) {
	if len(transactions) < 2 {
		return 0, false
	}

	hasPos, hasNeg := false, false
	allSameDay := true
	firstYears := transactions[0].Years
	sum := 0.0
	for _, tx := range transactions {
		if tx.Amount > 0 {
			hasPos = true
		} else if tx.Amount < 0 {
			hasNeg = true
		}
		if tx.Years != firstYears {
			allSameDay = false
		}
		sum += tx.Amount
	}
	if !hasPos || !hasNeg {
		return 0, false
	}
	if allSameDay {
		if math.Abs(sum) <= 1.0e-9 {
			return 0, true
		}
		return 0, false
	}

	if x, ok := newtonXIRR(transactions, initialGuess); ok {
		return x, true
	}

	guess := -0.99
	for guess < 1.0 {
		if x, ok := newtonXIRR(transactions, guess); ok {
			return x, true
		}
		guess += 0.01
	}

	for _, highGuess := range []float64{1.5, 2.0, 3.0, 5.0, 10.0, 20.0, 50.0} {
		if x, ok := newtonXIRR(transactions, highGuess); ok {
			return x, true
		}
	}

	if x, ok := bisectionXIRR(transactions); ok {
		return x, true
	}

	log.Warn("XIRR didn't converge")
	return 0, false
}

func calculateXIRR(transactions []Transaction, initialGuess float64) float64 {
	x, _ := calculateXIRRWithConvergence(transactions, initialGuess)
	return x
}

func buildTransactions(cashflows []Cashflow) []Transaction {
	sorted := make([]Cashflow, len(cashflows))
	copy(sorted, cashflows)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date.Before(sorted[j].Date) })
	return lo.Map(sorted, func(cf Cashflow, _ int) Transaction {
		return Transaction{
			Years:  daysBetween(sorted[0].Date, cf.Date) / 365,
			Amount: cf.Amount,
		}
	})
}

func XIRR(cashflows []Cashflow) decimal.Decimal {
	if len(cashflows) == 0 {
		return decimal.Zero
	}

	transactions := buildTransactions(cashflows)
	return decimal.NewFromFloat(calculateXIRR(transactions, 0.1) * 100).Round(2)
}

// XIRRWithConvergence computes the same result as [XIRR] but also reports
// whether the Newton-Raphson iteration converged.  The second return value is
// false when the algorithm exhausted all initial guesses without satisfying the
// epsilon condition; in that case the returned decimal is 0.
//
// Use this variant when you need to distinguish "XIRR is genuinely zero" from
// "the solver failed to converge".  The plain [XIRR] function silently returns
// 0 in the non-convergence case after logging a warning.
func XIRRWithConvergence(cashflows []Cashflow) (decimal.Decimal, bool) {
	if len(cashflows) == 0 {
		return decimal.Zero, true
	}

	transactions := buildTransactions(cashflows)
	x, ok := calculateXIRRWithConvergence(transactions, 0.1)
	return decimal.NewFromFloat(x * 100).Round(2), ok
}
