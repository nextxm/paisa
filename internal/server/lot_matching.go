package server

import (
	"regexp"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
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
			if d, err := decimal.NewFromString(rawCost); err == nil && d.GreaterThan(decimal.Zero) {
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
				if d, err := decimal.NewFromString(nm[1]); err == nil && d.GreaterThan(decimal.Zero) {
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
