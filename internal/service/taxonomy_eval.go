package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// TaxonomyHolding represents an active non-zero (account, commodity) position.
type TaxonomyHolding struct {
	Account      string          `json:"account"`
	Commodity    string          `json:"commodity"`
	Units        decimal.Decimal `json:"units"`
	CostAmount   decimal.Decimal `json:"cost_amount"`
	MarketAmount decimal.Decimal `json:"market_amount"`
}

// TaxonomyAssignedHolding describes a holding's weighted contribution to a category.
type TaxonomyAssignedHolding struct {
	Account             string          `json:"account"`
	Commodity           string          `json:"commodity"`
	CostAmount          decimal.Decimal `json:"cost_amount"`
	MarketAmount        decimal.Decimal `json:"market_amount"`
	WeightPct           float64         `json:"weight_pct"`
	AllocatedCostAmount decimal.Decimal `json:"allocated_cost_amount"`
	AllocatedAmount     decimal.Decimal `json:"allocated_amount"`
}

// TaxonomyUnclassifiedItem represents a holding that is unassigned or <100% classified.
type TaxonomyUnclassifiedItem struct {
	Account          string          `json:"account"`
	Commodity        string          `json:"commodity"`
	MarketAmount     decimal.Decimal `json:"market_amount"`
	AssignedPct      float64         `json:"assigned_pct"`
	UnassignedPct    float64         `json:"unassigned_pct"`
	UnassignedAmount decimal.Decimal `json:"unassigned_amount"`
}

// TaxonomyWarning flags over-assigned holdings (>100%) or sibling target mismatches.
type TaxonomyWarning struct {
	Kind       string  `json:"kind"`
	Message    string  `json:"message"`
	Account    string  `json:"account,omitempty"`
	Commodity  string  `json:"commodity,omitempty"`
	CategoryID string  `json:"category_id,omitempty"`
	TotalPct   float64 `json:"total_pct,omitempty"`
}

// EvaluatedCategory is a single node in an evaluated taxonomy tree.
type EvaluatedCategory struct {
	ID                 string                    `json:"id"`
	Name               string                    `json:"name"`
	Color              string                    `json:"color"`
	TargetPct          *float64                  `json:"target_pct,omitempty"`
	EffectiveTargetPct float64                   `json:"effective_target_pct"`
	DirectAmount       decimal.Decimal           `json:"direct_amount"`
	TotalAmount        decimal.Decimal           `json:"total_amount"`
	DirectCostAmount   decimal.Decimal           `json:"direct_cost_amount"`
	TotalCostAmount    decimal.Decimal           `json:"total_cost_amount"`
	GainAmount         decimal.Decimal           `json:"gain_amount"`
	ReturnPct          *float64                  `json:"return_pct,omitempty"`
	ActualPctTotal     float64                   `json:"actual_pct_total"`
	ActualPctParent    float64                   `json:"actual_pct_parent"`
	DriftPct           float64                   `json:"drift_pct"`
	AssignedHoldings   []TaxonomyAssignedHolding `json:"assigned_holdings,omitempty"`
	Children           []EvaluatedCategory       `json:"children,omitempty"`
}

// TaxonomyTimelinePoint holds top-level category market values for a single date.
type TaxonomyTimelinePoint struct {
	Date         string                     `json:"date"`
	Categories   map[string]decimal.Decimal `json:"categories"`
	Unclassified decimal.Decimal            `json:"unclassified"`
}

// TaxonomyEvaluation is the complete evaluated result of a taxonomy as of a date.
type TaxonomyEvaluation struct {
	TaxonomyID         string                     `json:"taxonomy_id"`
	TaxonomyName       string                     `json:"taxonomy_name"`
	AsOfDate           string                     `json:"as_of_date"`
	TotalPortfolio     decimal.Decimal            `json:"total_portfolio"`
	ClassifiedAmount   decimal.Decimal            `json:"classified_amount"`
	UnclassifiedAmount decimal.Decimal            `json:"unclassified_amount"`
	Categories         []EvaluatedCategory        `json:"categories"`
	Unclassified       []TaxonomyUnclassifiedItem `json:"unclassified"`
	Warnings           []TaxonomyWarning          `json:"warnings"`
	Timeline           []TaxonomyTimelinePoint    `json:"timeline"`
}

type categoryAssignmentRef struct {
	CategoryID string
	Assignment config.TaxonomyAssignmentConfig
}

// EvaluateTaxonomy evaluates tax against Assets:% postings up to asOfDate.
func EvaluateTaxonomy(db *gorm.DB, tax config.TaxonomyConfig, asOfDate time.Time, includeClosed bool) TaxonomyEvaluation {
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	endOfAsOf := utils.EndOfDay(asOfDate)

	inactiveAccounts := make(map[string]bool)
	if !includeClosed {
		for _, acc := range config.GetConfig().Accounts {
			if acc.Inactive {
				inactiveAccounts[acc.Name] = true
			}
		}
	}

	if len(inactiveAccounts) > 0 {
		filtered := make([]posting.Posting, 0, len(postings))
		for _, p := range postings {
			if !inactiveAccounts[p.Account] {
				filtered = append(filtered, p)
			}
		}
		postings = filtered
	}

	for i := range postings {
		postings[i].MarketAmount = GetMarketPrice(db, postings[i], endOfAsOf)
	}

	holdings := aggregateTaxonomyHoldings(postings)
	return EvaluateTaxonomyFromHoldings(db, tax, holdings, postings, asOfDate)
}

// EvaluateTaxonomyFromHoldings evaluates a taxonomy from pre-computed holdings (exported for unit tests).
func EvaluateTaxonomyFromHoldings(
	db *gorm.DB,
	tax config.TaxonomyConfig,
	holdings []TaxonomyHolding,
	postings []posting.Posting,
	asOfDate time.Time,
) TaxonomyEvaluation {
	refs := collectAssignmentRefs(tax.Categories)

	totalPortfolio := decimal.Zero
	for _, h := range holdings {
		totalPortfolio = totalPortfolio.Add(h.MarketAmount)
	}

	directAmounts := make(map[string]decimal.Decimal)
	directCostAmounts := make(map[string]decimal.Decimal)
	assignedByCat := make(map[string][]TaxonomyAssignedHolding)
	unclassified := make([]TaxonomyUnclassifiedItem, 0)
	warnings := make([]TaxonomyWarning, 0)
	classifiedTotal := decimal.Zero
	unclassifiedTotal := decimal.Zero

	hundred := decimal.NewFromInt(100)

	for _, h := range holdings {
		matched := resolveHoldingAssignments(h, refs)
		var totalWeight float64
		for _, m := range matched {
			if m.Assignment.Weight <= 0 {
				continue
			}
			totalWeight += m.Assignment.Weight
			wDec := decimal.NewFromFloat(m.Assignment.Weight)
			alloc := h.MarketAmount.Mul(wDec).Div(hundred)
			allocCost := h.CostAmount.Mul(wDec).Div(hundred)
			directAmounts[m.CategoryID] = directAmounts[m.CategoryID].Add(alloc)
			directCostAmounts[m.CategoryID] = directCostAmounts[m.CategoryID].Add(allocCost)
			assignedByCat[m.CategoryID] = append(assignedByCat[m.CategoryID], TaxonomyAssignedHolding{
				Account:             h.Account,
				Commodity:           h.Commodity,
				CostAmount:          h.CostAmount,
				MarketAmount:        h.MarketAmount,
				WeightPct:           m.Assignment.Weight,
				AllocatedCostAmount: allocCost,
				AllocatedAmount:     alloc,
			})
		}

		if totalWeight > 100.0001 {
			warnings = append(warnings, TaxonomyWarning{
				Kind:      "over_assigned",
				Message:   fmt.Sprintf("%s (%s) is assigned %.1f%% (>100%%)", h.Commodity, h.Account, totalWeight),
				Account:   h.Account,
				Commodity: h.Commodity,
				TotalPct:  totalWeight,
			})
		}

		effectiveClassifiedPct := totalWeight
		if effectiveClassifiedPct > 100 {
			effectiveClassifiedPct = 100
		}
		classifiedTotal = classifiedTotal.Add(h.MarketAmount.Mul(decimal.NewFromFloat(effectiveClassifiedPct)).Div(hundred))

		if totalWeight < 99.9999 {
			remPct := 100 - totalWeight
			remAmt := h.MarketAmount.Mul(decimal.NewFromFloat(remPct)).Div(hundred)
			unclassifiedTotal = unclassifiedTotal.Add(remAmt)
			unclassified = append(unclassified, TaxonomyUnclassifiedItem{
				Account:          h.Account,
				Commodity:        h.Commodity,
				MarketAmount:     h.MarketAmount,
				AssignedPct:      totalWeight,
				UnassignedPct:    remPct,
				UnassignedAmount: remAmt,
			})
		}
	}

	sort.Slice(unclassified, func(i, j int) bool {
		return unclassified[i].UnassignedAmount.GreaterThan(unclassified[j].UnassignedAmount)
	})

	evalCats := buildEvaluatedTree(tax.Categories, directAmounts, directCostAmounts, assignedByCat, totalPortfolio, nil, &warnings, "")

	// Recompute parent-relative percentages now that root totals are known.
	for i := range evalCats {
		if totalPortfolio.GreaterThan(decimal.Zero) {
			evalCats[i].ActualPctParent, _ = evalCats[i].TotalAmount.Mul(hundred).Div(totalPortfolio).Float64()
		}
		assignChildParentPcts(evalCats[i].Children, evalCats[i].TotalAmount)
	}

	timeline := computeTaxonomyTimeline(db, postings, refs, tax.Categories, asOfDate)

	return TaxonomyEvaluation{
		TaxonomyID:         tax.ID,
		TaxonomyName:       tax.Name,
		AsOfDate:           asOfDate.Format("2006-01-02"),
		TotalPortfolio:     totalPortfolio,
		ClassifiedAmount:   classifiedTotal,
		UnclassifiedAmount: unclassifiedTotal,
		Categories:         evalCats,
		Unclassified:       unclassified,
		Warnings:           warnings,
		Timeline:           timeline,
	}
}

func aggregateTaxonomyHoldings(postings []posting.Posting) []TaxonomyHolding {
	type key struct {
		account   string
		commodity string
	}
	grouped := make(map[key][]posting.Posting)
	for _, p := range postings {
		k := key{account: p.Account, commodity: p.Commodity}
		grouped[k] = append(grouped[k], p)
	}

	dust := decimal.NewFromFloat(0.0001)
	holdings := make([]TaxonomyHolding, 0, len(grouped))
	for k, ps := range grouped {
		units := decimal.Zero
		mkt := decimal.Zero
		for _, p := range ps {
			units = units.Add(p.Quantity)
			mkt = mkt.Add(p.MarketAmount)
		}
		if units.Abs().LessThanOrEqual(dust) || mkt.LessThanOrEqual(dust) {
			continue
		}
		holdings = append(holdings, TaxonomyHolding{
			Account:      k.account,
			Commodity:    k.commodity,
			Units:        units,
			CostAmount:   computeHoldingCostBasis(ps),
			MarketAmount: mkt,
		})
	}
	sort.Slice(holdings, func(i, j int) bool {
		if holdings[i].Account != holdings[j].Account {
			return holdings[i].Account < holdings[j].Account
		}
		return holdings[i].Commodity < holdings[j].Commodity
	})
	return holdings
}

func computeHoldingCostBasis(postings []posting.Posting) decimal.Decimal {
	if len(postings) == 0 {
		return decimal.Zero
	}
	sorted := make([]posting.Posting, len(postings))
	copy(sorted, postings)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Date.Equal(sorted[j].Date) {
			return sorted[i].Date.Before(sorted[j].Date)
		}
		return sorted[i].ID < sorted[j].ID
	})

	var available []posting.Posting
	for _, p := range sorted {
		if utils.IsCurrency(p.Commodity) {
			if p.Amount.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				amount := p.Amount.Neg()
				for amount.GreaterThan(decimal.Zero) && len(available) > 0 {
					first := available[0]
					if first.Amount.GreaterThan(amount) {
						first.AddAmount(amount.Neg())
						available[0] = first
						amount = decimal.Zero
					} else {
						amount = amount.Sub(first.Amount)
						available = available[1:]
					}
				}
			}
		} else {
			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				quantity := p.Quantity.Neg()
				for quantity.GreaterThan(decimal.Zero) && len(available) > 0 {
					first := available[0]
					if first.Quantity.GreaterThan(quantity) {
						first.AddQuantity(quantity.Neg())
						available[0] = first
						quantity = decimal.Zero
					} else {
						quantity = quantity.Sub(first.Quantity)
						available = available[1:]
					}
				}
			}
		}
	}

	cost := decimal.Zero
	for _, p := range available {
		cost = cost.Add(p.Amount)
	}
	return cost
}

func collectAssignmentRefs(cats []config.TaxonomyCategoryConfig) []categoryAssignmentRef {
	var refs []categoryAssignmentRef
	for _, c := range cats {
		for _, a := range c.Assignments {
			refs = append(refs, categoryAssignmentRef{CategoryID: c.ID, Assignment: a})
		}
		refs = append(refs, collectAssignmentRefs(c.Children)...)
	}
	return refs
}

// resolveHoldingAssignments applies specificity order: holding > commodity > longest account prefix.
func resolveHoldingAssignments(h TaxonomyHolding, refs []categoryAssignmentRef) []categoryAssignmentRef {
	var holdingMatches []categoryAssignmentRef
	var commodityMatches []categoryAssignmentRef
	var accountMatches []categoryAssignmentRef
	longestPrefix := 0

	for _, r := range refs {
		acc := strings.TrimSpace(r.Assignment.Account)
		comm := strings.TrimSpace(r.Assignment.Commodity)
		switch {
		case acc != "" && comm != "":
			if acc == h.Account && comm == h.Commodity {
				holdingMatches = append(holdingMatches, r)
			}
		case acc == "" && comm != "":
			if comm == h.Commodity {
				commodityMatches = append(commodityMatches, r)
			}
		case acc != "" && comm == "":
			prefix := strings.TrimSuffix(acc, "*")
			isMatch := acc == h.Account || (strings.HasSuffix(acc, "*") && strings.HasPrefix(h.Account, prefix)) || strings.HasPrefix(h.Account, acc+":")
			if isMatch {
				if len(prefix) > longestPrefix {
					longestPrefix = len(prefix)
					accountMatches = []categoryAssignmentRef{r}
				} else if len(prefix) == longestPrefix {
					accountMatches = append(accountMatches, r)
				}
			}
		}
	}

	if len(holdingMatches) > 0 {
		return holdingMatches
	}
	if len(commodityMatches) > 0 {
		return commodityMatches
	}
	return accountMatches
}

func buildEvaluatedTree(
	cats []config.TaxonomyCategoryConfig,
	directAmounts map[string]decimal.Decimal,
	directCostAmounts map[string]decimal.Decimal,
	assignedByCat map[string][]TaxonomyAssignedHolding,
	totalPortfolio decimal.Decimal,
	parentTargetPct *float64,
	warnings *[]TaxonomyWarning,
	parentID string,
) []EvaluatedCategory {
	out := make([]EvaluatedCategory, 0, len(cats))
	hundred := decimal.NewFromInt(100)

	var siblingTargetSum float64
	hasAnyTarget := false
	for _, c := range cats {
		if c.Target != nil {
			hasAnyTarget = true
			siblingTargetSum += *c.Target
		}
	}
	expectedSum := 100.0
	if parentID != "" && parentTargetPct != nil {
		expectedSum = *parentTargetPct
	}
	if hasAnyTarget && (parentID == "" || parentTargetPct != nil) && (siblingTargetSum < expectedSum-0.1 || siblingTargetSum > expectedSum+0.1) {
		*warnings = append(*warnings, TaxonomyWarning{
			Kind:       "target_sum_mismatch",
			Message:    fmt.Sprintf("Targets sum to %.1f%% instead of %.1f%%", siblingTargetSum, expectedSum),
			CategoryID: parentID,
			TotalPct:   siblingTargetSum,
		})
	}

	for _, c := range cats {
		effTarget := 0.0
		if c.Target != nil {
			effTarget = *c.Target
		}
		children := buildEvaluatedTree(c.Children, directAmounts, directCostAmounts, assignedByCat, totalPortfolio, c.Target, warnings, c.ID)
		direct := directAmounts[c.ID]
		total := direct
		directCost := directCostAmounts[c.ID]
		totalCost := directCost
		for _, ch := range children {
			total = total.Add(ch.TotalAmount)
			totalCost = totalCost.Add(ch.TotalCostAmount)
		}
		var actualPctTotal float64
		if totalPortfolio.GreaterThan(decimal.Zero) {
			actualPctTotal, _ = total.Mul(hundred).Div(totalPortfolio).Float64()
		}
		gainAmount := decimal.Zero
		var returnPct *float64
		if totalCost.GreaterThan(decimal.Zero) {
			gainAmount = total.Sub(totalCost)
			rp, _ := gainAmount.Mul(hundred).Div(totalCost).Float64()
			returnPct = &rp
		}

		out = append(out, EvaluatedCategory{
			ID:                 c.ID,
			Name:               c.Name,
			Color:              c.Color,
			TargetPct:          c.Target,
			EffectiveTargetPct: effTarget,
			DirectAmount:       direct,
			TotalAmount:        total,
			DirectCostAmount:   directCost,
			TotalCostAmount:    totalCost,
			GainAmount:         gainAmount,
			ReturnPct:          returnPct,
			ActualPctTotal:     actualPctTotal,
			DriftPct:           actualPctTotal - effTarget,
			AssignedHoldings:   assignedByCat[c.ID],
			Children:           children,
		})
	}
	return out
}

func assignChildParentPcts(children []EvaluatedCategory, parentTotal decimal.Decimal) {
	hundred := decimal.NewFromInt(100)
	for i := range children {
		if parentTotal.GreaterThan(decimal.Zero) {
			children[i].ActualPctParent, _ = children[i].TotalAmount.Mul(hundred).Div(parentTotal).Float64()
		}
		assignChildParentPcts(children[i].Children, children[i].TotalAmount)
	}
}

func computeTaxonomyTimeline(
	db *gorm.DB,
	postings []posting.Posting,
	refs []categoryAssignmentRef,
	roots []config.TaxonomyCategoryConfig,
	asOfDate time.Time,
) []TaxonomyTimelinePoint {
	if db == nil || len(postings) == 0 || len(roots) == 0 {
		return []TaxonomyTimelinePoint{}
	}

	// Map every category ID to its top-level root ID for timeline rollup.
	catToRoot := make(map[string]string)
	var indexRoots func(rootID string, cats []config.TaxonomyCategoryConfig)
	indexRoots = func(rootID string, cats []config.TaxonomyCategoryConfig) {
		for _, c := range cats {
			catToRoot[c.ID] = rootID
			indexRoots(rootID, c.Children)
		}
	}
	for _, r := range roots {
		catToRoot[r.ID] = r.ID
		indexRoots(r.ID, r.Children)
	}

	// Build up to 12 monthly checkpoints ending at asOfDate.
	endDate := utils.ToDate(asOfDate)
	firstDate := utils.ToDate(postings[0].Date)
	var checkpoints []time.Time
	for i := 11; i >= 0; i-- {
		cp := endDate.AddDate(0, -i, 0)
		if !cp.Before(firstDate) {
			checkpoints = append(checkpoints, cp)
		}
	}
	if len(checkpoints) == 0 {
		checkpoints = []time.Time{endDate}
	}

	type runningSum struct {
		units decimal.Decimal
		cost  decimal.Decimal
	}
	acc := make(map[string]map[string]runningSum)
	pIdx := 0
	hundred := decimal.NewFromInt(100)
	dust := decimal.NewFromFloat(0.0001)
	timeline := make([]TaxonomyTimelinePoint, 0, len(checkpoints))

	for _, cp := range checkpoints {
		for pIdx < len(postings) && !utils.ToDate(postings[pIdx].Date).After(cp) {
			p := postings[pIdx]
			pIdx++
			if acc[p.Account] == nil {
				acc[p.Account] = make(map[string]runningSum)
			}
			rs := acc[p.Account][p.Commodity]
			rs.units = rs.units.Add(p.Quantity)
			rs.cost = rs.cost.Add(p.Amount)
			acc[p.Account][p.Commodity] = rs
		}

		dayPrices := make(map[string]price.Price)
		catTotals := make(map[string]decimal.Decimal, len(roots))
		for _, r := range roots {
			catTotals[r.ID] = decimal.Zero
		}
		unclassified := decimal.Zero

		for account, byComm := range acc {
			for commodity, rs := range byComm {
				if rs.units.Abs().LessThanOrEqual(dust) {
					continue
				}
				var mkt decimal.Decimal
				if utils.IsCurrency(commodity) {
					mkt = rs.cost
				} else {
					up, ok := dayPrices[commodity]
					if !ok {
						up = GetUnitPrice(db, commodity, cp)
						dayPrices[commodity] = up
					}
					if !up.Value.Equal(decimal.Zero) {
						mkt = rs.units.Mul(up.Value)
					} else {
						mkt = rs.cost
					}
				}
				if mkt.LessThanOrEqual(dust) {
					continue
				}

				h := TaxonomyHolding{Account: account, Commodity: commodity, Units: rs.units, MarketAmount: mkt}
				matched := resolveHoldingAssignments(h, refs)
				var wSum float64
				for _, m := range matched {
					if m.Assignment.Weight <= 0 {
						continue
					}
					wSum += m.Assignment.Weight
					rootID := catToRoot[m.CategoryID]
					catTotals[rootID] = catTotals[rootID].Add(mkt.Mul(decimal.NewFromFloat(m.Assignment.Weight)).Div(hundred))
				}
				if wSum < 99.9999 {
					unclassified = unclassified.Add(mkt.Mul(decimal.NewFromFloat(100 - wSum)).Div(hundred))
				}
			}
		}

		timeline = append(timeline, TaxonomyTimelinePoint{
			Date:         cp.Format("2006-01-02"),
			Categories:   catTotals,
			Unclassified: unclassified,
		})
	}

	return timeline
}

// ConvertTaxonomyEvaluationCurrency converts all monetary amounts in eval into reportCurrency
// when reportCurrency differs from the configured default currency.
func ConvertTaxonomyEvaluationCurrency(db *gorm.DB, eval TaxonomyEvaluation, reportCurrency string, asOfDate time.Time) TaxonomyEvaluation {
	target := strings.TrimSpace(reportCurrency)
	dc := config.DefaultCurrency()
	if target == "" || target == dc || db == nil {
		return eval
	}
	rate, ok := GetRate(db, target, dc, utils.EndOfDay(asOfDate))
	if !ok || !rate.GreaterThan(decimal.Zero) {
		return eval
	}

	eval.TotalPortfolio = eval.TotalPortfolio.Div(rate).Round(2)
	eval.ClassifiedAmount = eval.ClassifiedAmount.Div(rate).Round(2)
	eval.UnclassifiedAmount = eval.UnclassifiedAmount.Div(rate).Round(2)

	var convertCats func([]EvaluatedCategory) []EvaluatedCategory
	convertCats = func(cats []EvaluatedCategory) []EvaluatedCategory {
		out := make([]EvaluatedCategory, len(cats))
		for i, c := range cats {
			c.DirectAmount = c.DirectAmount.Div(rate).Round(2)
			c.TotalAmount = c.TotalAmount.Div(rate).Round(2)
			c.DirectCostAmount = c.DirectCostAmount.Div(rate).Round(2)
			c.TotalCostAmount = c.TotalCostAmount.Div(rate).Round(2)
			c.GainAmount = c.GainAmount.Div(rate).Round(2)
			if len(c.AssignedHoldings) > 0 {
				hs := make([]TaxonomyAssignedHolding, len(c.AssignedHoldings))
				for j, h := range c.AssignedHoldings {
					h.CostAmount = h.CostAmount.Div(rate).Round(2)
					h.MarketAmount = h.MarketAmount.Div(rate).Round(2)
					h.AllocatedCostAmount = h.AllocatedCostAmount.Div(rate).Round(2)
					h.AllocatedAmount = h.AllocatedAmount.Div(rate).Round(2)
					hs[j] = h
				}
				c.AssignedHoldings = hs
			}
			if len(c.Children) > 0 {
				c.Children = convertCats(c.Children)
			}
			out[i] = c
		}
		return out
	}
	eval.Categories = convertCats(eval.Categories)

	if len(eval.Unclassified) > 0 {
		uOut := make([]TaxonomyUnclassifiedItem, len(eval.Unclassified))
		for i, u := range eval.Unclassified {
			u.MarketAmount = u.MarketAmount.Div(rate).Round(2)
			u.UnassignedAmount = u.UnassignedAmount.Div(rate).Round(2)
			uOut[i] = u
		}
		eval.Unclassified = uOut
	}

	if len(eval.Timeline) > 0 {
		tOut := make([]TaxonomyTimelinePoint, len(eval.Timeline))
		for i, pt := range eval.Timeline {
			pt.Unclassified = pt.Unclassified.Div(rate).Round(2)
			cats := make(map[string]decimal.Decimal, len(pt.Categories))
			for k, v := range pt.Categories {
				cats[k] = v.Div(rate).Round(2)
			}
			pt.Categories = cats
			tOut[i] = pt
		}
		eval.Timeline = tOut
	}
	return eval
}
