package server

import (
	"context"
	"regexp"
	"strings"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	reBeancountLotBrace = regexp.MustCompile(`\{([^}]+)\}`)
	reISODate           = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	reNumberToken       = regexp.MustCompile(`(?:^|[\s,])(\d+(?:\.\d+)?)`)
)

type explicitLotSpec struct {
	Date     *time.Time
	UnitCost *decimal.Decimal
}

type matchedLotSlice struct {
	Lot         posting.Posting
	Quantity    decimal.Decimal
	MatchMethod string // "spec_id" | "fifo"
}

// parseExplicitLotSpec extracts an optional Beancount `{cost, date}` or metadata lot hint
// (`lot_date`, `lot_cost`) from a sell posting.
func parseExplicitLotSpec(sell posting.Posting) explicitLotSpec {
	var spec explicitLotSpec

	if sell.Metadata != nil {
		if rawDate := strings.TrimSpace(sell.Metadata["lot_date"]); rawDate != "" {
			if dt, err := time.Parse("2006-01-02", rawDate); err == nil {
				spec.Date = &dt
			}
		}
		if rawCost := strings.TrimSpace(sell.Metadata["lot_cost"]); rawCost != "" {
			if d, err := decimal.NewFromString(rawCost); err == nil && d.GreaterThanOrEqual(decimal.Zero) {
				spec.UnitCost = &d
			}
		}
	}

	for _, text := range []string{sell.Note, sell.TransactionNote} {
		if text == "" {
			continue
		}
		matches := reBeancountLotBrace.FindStringSubmatch(text)
		if len(matches) < 2 {
			continue
		}
		inner := matches[1]
		if spec.Date == nil {
			if dm := reISODate.FindStringSubmatch(inner); len(dm) == 2 {
				if dt, err := time.Parse("2006-01-02", dm[1]); err == nil {
					spec.Date = &dt
				}
			}
		}
		if spec.UnitCost == nil {
			// Remove date token first so year isn't parsed as cost
			cleaned := reISODate.ReplaceAllString(inner, "")
			if nm := reNumberToken.FindStringSubmatch(cleaned); len(nm) == 2 {
				if d, err := decimal.NewFromString(nm[1]); err == nil && d.GreaterThanOrEqual(decimal.Zero) {
					spec.UnitCost = &d
				}
			}
		}
	}

	return spec
}

func lotMatchesSpec(lot posting.Posting, spec explicitLotSpec) bool {
	if spec.Date == nil && spec.UnitCost == nil {
		return false
	}
	if spec.Date != nil {
		if lot.Date.Format("2006-01-02") != spec.Date.Format("2006-01-02") {
			return false
		}
	}
	if spec.UnitCost != nil {
		diff := lot.Price().Sub(*spec.UnitCost).Abs()
		if diff.GreaterThan(decimal.NewFromFloat(0.01)) {
			return false
		}
	}
	return true
}

// matchSellAgainstLots matches sellQty against available open lots, honoring explicit
// Beancount/metadata SpecID lot hints first before falling back to FIFO.
func matchSellAgainstLots(available []posting.Posting, sell posting.Posting, sellQty decimal.Decimal) ([]matchedLotSlice, []posting.Posting) {
	spec := parseExplicitLotSpec(sell)
	matched := make([]matchedLotSlice, 0, 2)
	remaining := sellQty

	// 1. SpecID pass (if explicit lot spec present)
	if spec.Date != nil || spec.UnitCost != nil {
		for i := 0; i < len(available) && remaining.GreaterThan(decimal.Zero); {
			if !lotMatchesSpec(available[i], spec) {
				i++
				continue
			}
			lot := available[i]
			var q decimal.Decimal
			if lot.Quantity.GreaterThan(remaining) {
				lot.AddQuantity(remaining.Neg())
				q = remaining
				available[i] = lot
				remaining = decimal.Zero
			} else {
				q = lot.Quantity
				remaining = remaining.Sub(lot.Quantity)
				available = append(available[:i], available[i+1:]...)
			}
			matched = append(matched, matchedLotSlice{
				Lot:         lot,
				Quantity:    q,
				MatchMethod: "spec_id",
			})
		}
	}

	// 2. FIFO fallback for remaining quantity
	for remaining.GreaterThan(decimal.Zero) && len(available) > 0 {
		first := available[0]
		var q decimal.Decimal
		if first.Quantity.GreaterThan(remaining) {
			first.AddQuantity(remaining.Neg())
			q = remaining
			available[0] = first
			remaining = decimal.Zero
		} else {
			q = first.Quantity
			remaining = remaining.Sub(first.Quantity)
			available = available[1:]
		}
		matched = append(matched, matchedLotSlice{
			Lot:         first,
			Quantity:    q,
			MatchMethod: "fifo",
		})
	}

	return matched, available
}

// loadCapitalGainsByTx bulk-loads Income:CapitalGains:% postings for all
// non-empty TransactionIDs referenced by negative-quantity postings in ps.
func loadCapitalGainsByTx(db *gorm.DB, ps []posting.Posting) map[string][]posting.Posting {
	res := make(map[string][]posting.Posting)
	if db == nil {
		return res
	}
	txSet := make(map[string]bool)
	txIDs := make([]string, 0)
	for _, p := range ps {
		if p.TransactionID != "" && p.Quantity.IsNegative() && !txSet[p.TransactionID] {
			txSet[p.TransactionID] = true
			txIDs = append(txIDs, p.TransactionID)
		}
	}
	if len(txIDs) == 0 {
		return res
	}
	cgRows, err := dbutil.Queries(db).ListCapitalGainsPostingsByTxIDs(context.Background(), dbutil.JSONStringArray(txIDs))
	if err != nil {
		return res
	}
	for _, r := range cgRows {
		cg := posting.FromSQLCRow(r)
		res[cg.TransactionID] = append(res[cg.TransactionID], cg)
	}
	return res
}

// resolveSellProceeds computes total sale proceeds in base currency for a sell
// posting. For Beancount/Ledger `{cost} @ price` sales where p.Amount holds the
// lot cost basis rather than proceeds, adding the paired Income:CapitalGains
// posting(s) recovers the exact proceeds: (-cost) + (-gain) = proceeds.
func resolveSellProceeds(sell posting.Posting, cgByTx map[string][]posting.Posting) decimal.Decimal {
	baseProceeds := sell.Amount.Neg()
	if sell.TransactionID == "" || len(cgByTx) == 0 {
		return baseProceeds
	}
	cgs := cgByTx[sell.TransactionID]
	if len(cgs) == 0 {
		return baseProceeds
	}

	cgSum := decimal.Zero
	matchedExact := false
	for _, cg := range cgs {
		if service.CapitalGainsSourceAccount(cg.Account) == sell.Account {
			cgSum = cgSum.Add(cg.Amount.Neg())
			matchedExact = true
		}
	}
	if !matchedExact {
		for _, cg := range cgs {
			cgSum = cgSum.Add(cg.Amount.Neg())
		}
	}
	return baseProceeds.Add(cgSum)
}

func resolveSellUnitPrice(sell posting.Posting, cgByTx map[string][]posting.Posting) decimal.Decimal {
	qty := sell.Quantity.Abs()
	if qty.IsZero() {
		return decimal.Zero
	}
	proceeds := resolveSellProceeds(sell, cgByTx)
	if proceeds.IsZero() {
		return decimal.Zero
	}
	return proceeds.Div(qty)
}

// collectSplitTxRatios identifies stock-split transactions among ps and returns
// a map of TransactionID -> split ratio (newQty / oldQty).
func collectSplitTxRatios(db *gorm.DB, ps []posting.Posting) map[string]decimal.Decimal {
	ratios := make(map[string]decimal.Decimal)
	if db == nil {
		return ratios
	}
	byTx := make(map[string][]posting.Posting)
	for _, p := range ps {
		if p.TransactionID != "" {
			byTx[p.TransactionID] = append(byTx[p.TransactionID], p)
		}
	}
	for txID, tps := range byTx {
		if len(tps) < 2 || !service.IsStockSplit(db, tps[0]) {
			continue
		}
		oldQty := decimal.Zero
		newQty := decimal.Zero
		for _, tp := range tps {
			if tp.Quantity.IsNegative() {
				oldQty = oldQty.Add(tp.Quantity.Neg())
			} else if tp.Quantity.IsPositive() {
				newQty = newQty.Add(tp.Quantity)
			}
		}
		if oldQty.GreaterThan(decimal.Zero) && newQty.GreaterThan(decimal.Zero) {
			ratios[txID] = newQty.Div(oldQty)
		}
	}
	return ratios
}

// applySplitToLots scales the unit quantity of every open lot by ratio while
// preserving each lot's total cost basis (Amount) and original acquisition Date.
func applySplitToLots(available []posting.Posting, ratio decimal.Decimal) []posting.Posting {
	if ratio.LessThanOrEqual(decimal.Zero) {
		return available
	}
	for i := range available {
		available[i].Quantity = available[i].Quantity.Mul(ratio)
	}
	return available
}
