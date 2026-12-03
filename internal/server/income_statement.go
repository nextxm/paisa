package server

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type IncomeStatement struct {
	StartingBalance decimal.Decimal            `json:"startingBalance"`
	EndingBalance   decimal.Decimal            `json:"endingBalance"`
	Date            time.Time                  `json:"date"`
	Income          map[string]decimal.Decimal `json:"income"`
	Interest        map[string]decimal.Decimal `json:"interest"`
	Equity          map[string]decimal.Decimal `json:"equity"`
	Pnl             map[string]decimal.Decimal `json:"pnl"`
	Liabilities     map[string]decimal.Decimal `json:"liabilities"`
	Tax             map[string]decimal.Decimal `json:"tax"`
	Expenses        map[string]decimal.Decimal `json:"expenses"`
	Reconciliation  map[string]decimal.Decimal `json:"reconciliation,omitempty"`
}

func GetIncomeStatement(db *gorm.DB) gin.H {
	return GetIncomeStatementAsOf(db, utils.ToDate(utils.Now()))
}

func GetIncomeStatementAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	postings := query.Init(db).UntilDate(asOfDate).All()
	statements := computeStatementAsOf(db, postings, asOfDate)
	return gin.H{"yearly": statements}
}

// networthAt computes the total net worth (assets at market value + liabilities
// at book value, with liabilities being naturally negative) from all postings
// on or before `date`.  This mirrors the Networth page so that startingBalance
// and endingBalance always agree with the Networth page values.
//
// For currency (default-currency) postings: p.Quantity == p.Amount, and
// GetPrice returns quantity as-is, so cash accounts sum correctly.
// For non-currency postings: units are accumulated and priced at `date`.
// Liability accounts have negative amounts/quantities in ledger double-entry,
// so their contribution is naturally a negative number that reduces net worth.
func valueBalanceSheetQuantities(db *gorm.DB, quantities map[string]map[string]decimal.Decimal, date time.Time) decimal.Decimal {
	today := utils.EndOfToday()
	if date.After(today) {
		date = today
	}
	total := decimal.Zero
	for _, commodities := range quantities {
		for commodity, qty := range commodities {
			if qty.IsZero() {
				continue
			}
			// GetPrice returns qty for currencies, market value for others.
			// Liabilities have negative quantities, so they naturally reduce
			// total — no special-casing needed.
			total = total.Add(service.GetPrice(db, commodity, qty, date))
		}
	}
	return total
}

func advanceBalanceSheet(
	quantities map[string]map[string]decimal.Decimal,
	sortedPostings []posting.Posting,
	idx int,
	upTo time.Time,
) int {
	today := utils.EndOfToday()
	if upTo.After(today) {
		upTo = today
	}
	endOfDay := utils.EndOfDay(upTo)

	for idx < len(sortedPostings) && !sortedPostings[idx].Date.After(endOfDay) {
		p := sortedPostings[idx]
		idx++
		if quantities[p.Account] == nil {
			quantities[p.Account] = make(map[string]decimal.Decimal)
		}
		quantities[p.Account][p.Commodity] = quantities[p.Account][p.Commodity].Add(p.Quantity)
	}
	return idx
}

func computeStatement(db *gorm.DB, postings []posting.Posting) map[string]IncomeStatement {
	return computeStatementAsOf(db, postings, utils.ToDate(utils.Now()))
}

func computeStatementAsOf(db *gorm.DB, postings []posting.Posting, asOfDate time.Time) map[string]IncomeStatement {
	statements := make(map[string]IncomeStatement)

	grouped := utils.GroupByFY(postings)
	fys := make([]string, 0, len(grouped))
	for fy := range grouped {
		fys = append(fys, fy)
	}
	sort.Strings(fys)

	// runnings tracks the market-value-adjusted cost basis and unit count per
	// asset account across all FYs so that per-FY unrealised Pnl is accurate.
	type runningBalance struct {
		amount   decimal.Decimal            // running market-adjusted cost basis
		quantity map[string]decimal.Decimal // non-currency commodity → net units
	}
	runnings := make(map[string]runningBalance)

	// Cap the effective end of the current (in-progress) FY to asOfDate so that
	// endingBalance and the Pnl snapshot match the Networth page.
	today := utils.EndOfDay(asOfDate)

	// Pre-filter and sort Assets/Liabilities postings once so startingBalance
	// and endingBalance are computed in a single chronological pass (O(N log N))
	// rather than re-scanning all postings twice per FY.
	bsPostings := make([]posting.Posting, 0, len(postings))
	for _, p := range postings {
		category := utils.FirstName(p.Account)
		if category == "Assets" || category == "Liabilities" {
			bsPostings = append(bsPostings, p)
		}
	}
	sort.Slice(bsPostings, func(i, j int) bool {
		return bsPostings[i].Date.Before(bsPostings[j].Date)
	})
	bsQuantities := make(map[string]map[string]decimal.Decimal)
	bsIdx := 0

	for _, fy := range fys {
		incomeStatement := IncomeStatement{}
		start, end := utils.ParseFY(fy)
		if end.After(today) {
			end = today
		}
		incomeStatement.Date = start

		// startingBalance / endingBalance are always computed directly from the
		// balance sheet rather than being derived from income flows.  This makes
		// them immune to categorisation choices and sign-convention bugs, and
		// guarantees they match the Networth page.
		startDate := start.Add(-1)
		bsIdx = advanceBalanceSheet(bsQuantities, bsPostings, bsIdx, startDate)
		incomeStatement.StartingBalance = valueBalanceSheetQuantities(db, bsQuantities, startDate)

		bsIdx = advanceBalanceSheet(bsQuantities, bsPostings, bsIdx, end)
		incomeStatement.EndingBalance = valueBalanceSheetQuantities(db, bsQuantities, end)

		type categoryQuantities map[string]map[string]decimal.Decimal
		acc := struct {
			Income      categoryQuantities
			Interest    categoryQuantities
			Equity      categoryQuantities
			Liabilities categoryQuantities
			Tax         categoryQuantities
			Expenses    categoryQuantities
		}{
			Income:      make(categoryQuantities),
			Interest:    make(categoryQuantities),
			Equity:      make(categoryQuantities),
			Liabilities: make(categoryQuantities),
			Tax:         make(categoryQuantities),
			Expenses:    make(categoryQuantities),
		}

		updateAcc := func(cat categoryQuantities, account, commodity string, qty decimal.Decimal) {
			if cat[account] == nil {
				cat[account] = make(map[string]decimal.Decimal)
			}
			cat[account][commodity] = cat[account][commodity].Add(qty)
		}

		incomeStatement.Income = make(map[string]decimal.Decimal)
		incomeStatement.Interest = make(map[string]decimal.Decimal)
		incomeStatement.Equity = make(map[string]decimal.Decimal)
		incomeStatement.Pnl = make(map[string]decimal.Decimal)
		incomeStatement.Liabilities = make(map[string]decimal.Decimal)
		incomeStatement.Tax = make(map[string]decimal.Decimal)
		incomeStatement.Expenses = make(map[string]decimal.Decimal)

		endOfWindow := utils.EndOfDay(end)
		for _, p := range grouped[fy] {
			if p.Date.After(endOfWindow) {
				continue
			}
			category := utils.FirstName(p.Account)

			switch category {
			case "Income":
				if service.IsCapitalGains(p) {
					// Realised capital gains: update the cost-basis running total
					// for the source asset account so that subsequent-year
					// unrealised Pnl remains accurate.
					sourceAccount := service.CapitalGainsSourceAccount(p.Account)
					r := runnings[sourceAccount]
					if r.quantity == nil {
						r.quantity = make(map[string]decimal.Decimal)
					}
					r.amount = r.amount.Add(p.Amount)
					runnings[sourceAccount] = r
				} else if strings.HasPrefix(p.Account, "Income:Interest") {
					updateAcc(acc.Interest, p.Account, p.Commodity, p.Quantity)
				} else {
					updateAcc(acc.Income, p.Account, p.Commodity, p.Quantity)
				}
			case "Equity":
				updateAcc(acc.Equity, p.Account, p.Commodity, p.Quantity)
			case "Expenses":
				if strings.HasPrefix(p.Account, "Expenses:Tax") {
					updateAcc(acc.Tax, p.Account, p.Commodity, p.Quantity)
				} else {
					updateAcc(acc.Expenses, p.Account, p.Commodity, p.Quantity)
				}
			case "Liabilities":
				updateAcc(acc.Liabilities, p.Account, p.Commodity, p.Quantity)
			case "Assets":
				r := runnings[p.Account]
				if r.quantity == nil {
					r.quantity = make(map[string]decimal.Decimal)
				}
				if p.Commodity != config.DefaultCurrency() {
					r.amount = r.amount.Add(p.Amount)
					r.quantity[p.Commodity] = r.quantity[p.Commodity].Add(p.Quantity)
				}
				runnings[p.Account] = r
			default:
				// ignore
			}
		}

		finalizeAcc := func(target map[string]decimal.Decimal, cat categoryQuantities) {
			for account, commodities := range cat {
				for commodity, qty := range commodities {
					target[account] = target[account].Add(service.GetPrice(db, commodity, qty, end))
				}
			}
		}

		finalizeAcc(incomeStatement.Income, acc.Income)
		finalizeAcc(incomeStatement.Interest, acc.Interest)
		finalizeAcc(incomeStatement.Equity, acc.Equity)
		finalizeAcc(incomeStatement.Liabilities, acc.Liabilities)
		finalizeAcc(incomeStatement.Tax, acc.Tax)
		finalizeAcc(incomeStatement.Expenses, acc.Expenses)

		// Compute per-account unrealised Pnl: market value of currently-held
		// units at `end` minus the running cash cost-basis.
		for account, r := range runnings {
			diff := r.amount.Neg()
			for commodity, quantity := range r.quantity {
				diff = diff.Add(service.GetPrice(db, commodity, quantity, end))
			}
			incomeStatement.Pnl[account] = diff

			// Carry forward the market-value-adjusted basis into the next FY
			// so subsequent-year Pnl represents only the incremental gain.
			r.amount = r.amount.Add(diff)
			runnings[account] = r
		}

		// Strip zero-value entries (cosmetic clean-up).
		incomeTotal := sumBalance(incomeStatement.Income)
		interestTotal := sumBalance(incomeStatement.Interest)
		equityTotal := sumBalance(incomeStatement.Equity)
		pnlTotal := sumBalance(incomeStatement.Pnl)
		sumBalance(incomeStatement.Liabilities)
		taxTotal := sumBalance(incomeStatement.Tax)
		expensesTotal := sumBalance(incomeStatement.Expenses)

		actualDelta := incomeStatement.EndingBalance.Sub(incomeStatement.StartingBalance)
		explainedDelta := pnlTotal.
			Sub(incomeTotal).
			Sub(interestTotal).
			Sub(equityTotal).
			Sub(taxTotal).
			Sub(expensesTotal)
		residual := actualDelta.Sub(explainedDelta)
		if residual.Abs().GreaterThanOrEqual(decimal.NewFromInt(1)) {
			rec := make(map[string]decimal.Decimal)
			addFXTiming := func(prefix string, cat categoryQuantities, postingsInFY []posting.Posting, matchFn func(posting.Posting) bool) {
				txnAmounts := make(map[string]decimal.Decimal)
				for _, p := range postingsInFY {
					if p.Date.After(endOfWindow) || p.Commodity == config.DefaultCurrency() || !matchFn(p) {
						continue
					}
					txnAmounts[p.Account] = txnAmounts[p.Account].Add(p.Amount)
				}
				for account, commodities := range cat {
					nonDefEnd := decimal.Zero
					hasNonDefault := false
					for commodity, qty := range commodities {
						if commodity != config.DefaultCurrency() {
							hasNonDefault = true
							nonDefEnd = nonDefEnd.Add(service.GetPrice(db, commodity, qty, end))
						}
					}
					if !hasNonDefault {
						continue
					}
					diff := nonDefEnd.Sub(txnAmounts[account])
					if diff.Abs().GreaterThanOrEqual(decimal.NewFromInt(1)) {
						rec[prefix+": "+account] = diff
					}
				}
			}

			addFXTiming("FX Timing", acc.Income, grouped[fy], func(p posting.Posting) bool {
				return utils.FirstName(p.Account) == "Income" && !service.IsCapitalGains(p) && !strings.HasPrefix(p.Account, "Income:Interest")
			})
			addFXTiming("FX Timing", acc.Interest, grouped[fy], func(p posting.Posting) bool {
				return strings.HasPrefix(p.Account, "Income:Interest")
			})
			addFXTiming("FX Timing", acc.Tax, grouped[fy], func(p posting.Posting) bool {
				return strings.HasPrefix(p.Account, "Expenses:Tax")
			})
			addFXTiming("FX Timing", acc.Expenses, grouped[fy], func(p posting.Posting) bool {
				return utils.FirstName(p.Account) == "Expenses" && !strings.HasPrefix(p.Account, "Expenses:Tax")
			})
			addFXTiming("FX Timing", acc.Equity, grouped[fy], func(p posting.Posting) bool {
				return utils.FirstName(p.Account) == "Equity"
			})

			attributed := decimal.Zero
			for _, v := range rec {
				attributed = attributed.Add(v)
			}
			unattributed := residual.Sub(attributed)
			if unattributed.Abs().GreaterThanOrEqual(decimal.NewFromInt(1)) {
				rec["Unattributed / Rounding"] = unattributed
			}
			if len(rec) > 0 {
				incomeStatement.Reconciliation = rec
			}
		}

		statements[fy] = incomeStatement
	}

	return statements
}

func sumBalance(breakdown map[string]decimal.Decimal) decimal.Decimal {
	total := decimal.Zero
	for k, v := range breakdown {
		total = total.Add(v)

		if v.Equal(decimal.Zero) {
			delete(breakdown, k)
		}
	}
	return total
}
