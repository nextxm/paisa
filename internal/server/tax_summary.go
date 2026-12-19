package server

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type AdvanceTaxInstallment struct {
	Label            string          `json:"label"`
	DueDate          string          `json:"due_date"`
	CumulativePct    int             `json:"cumulative_pct"`
	CumulativeTarget decimal.Decimal `json:"cumulative_target"`
	PaidByDueDate    decimal.Decimal `json:"paid_by_due_date"`
	Shortfall        decimal.Decimal `json:"shortfall"`
	Status           string          `json:"status"` // "paid" | "due_soon" | "overdue" | "upcoming"
}

type TaxBucketProgress struct {
	Name           string          `json:"name"`
	Code           string          `json:"code"`
	AnnualLimit    decimal.Decimal `json:"annual_limit"`
	Contributed    decimal.Decimal `json:"contributed"`
	Remaining      decimal.Decimal `json:"remaining"`
	UtilizationPct decimal.Decimal `json:"utilization_pct"`
	AutoDetected   bool            `json:"auto_detected"`
}

type IndiaRegimeComparison struct {
	OrdinaryIncome      decimal.Decimal `json:"ordinary_income"`
	OldRegimeDeductions decimal.Decimal `json:"old_regime_deductions"`
	NewRegimeTax        decimal.Decimal `json:"new_regime_tax"`
	OldRegimeTax        decimal.Decimal `json:"old_regime_tax"`
	RecommendedRegime   string          `json:"recommended_regime"` // "new" | "old"
	TaxSavings          decimal.Decimal `json:"tax_savings"`
	BreakevenDeductions decimal.Decimal `json:"breakeven_deductions"`
}

type TaxPlanningSummary struct {
	FY                        string                  `json:"fy"`
	AvailableFYs              []string                `json:"available_fys"`
	FYStartDate               string                  `json:"fy_start_date"`
	FYEndDate                 string                  `json:"fy_end_date"`
	OtherOrdinaryIncome       decimal.Decimal         `json:"other_ordinary_income"`
	DividendAndInterestIncome decimal.Decimal         `json:"dividend_and_interest_income"`
	RealizedNetSTCG           decimal.Decimal         `json:"realized_net_stcg"`
	RealizedNetTaxableLTCG    decimal.Decimal         `json:"realized_net_taxable_ltcg"`
	EstimatedCapitalGainsTax  decimal.Decimal         `json:"estimated_capital_gains_tax"`
	EstimatedOrdinaryTax      decimal.Decimal         `json:"estimated_ordinary_tax"`
	TotalEstimatedTax         decimal.Decimal         `json:"total_estimated_tax"`
	TaxAlreadyPaid            decimal.Decimal         `json:"tax_already_paid"`
	EstimatedBalanceDue       decimal.Decimal         `json:"estimated_balance_due"`
	RegimeComparison          IndiaRegimeComparison   `json:"regime_comparison"`
	AdvanceTaxSchedule        []AdvanceTaxInstallment `json:"advance_tax_schedule"`
	Buckets                   []TaxBucketProgress     `json:"buckets"`
}

// parseIndiaFYWindow parses "YYYY-YY" (e.g. "2026-27") into April 1 start and March 31 end.
func parseIndiaFYWindow(fy string, fallbackDate time.Time) (string, time.Time, time.Time) {
	loc := config.TimeZone()
	trimmed := strings.TrimSpace(fy)
	if len(trimmed) >= 4 {
		if startYear, err := strconv.Atoi(trimmed[:4]); err == nil && startYear >= 1970 && startYear <= 2200 {
			start := time.Date(startYear, time.April, 1, 0, 0, 0, 0, loc)
			end := time.Date(startYear+1, time.March, 31, 23, 59, 59, 0, loc)
			return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100), start, end
		}
	}
	fyLabel := formatJurisdictionFY(JurisdictionIN, fallbackDate)
	startYear, _ := strconv.Atoi(fyLabel[:4])
	start := time.Date(startYear, time.April, 1, 0, 0, 0, 0, loc)
	end := time.Date(startYear+1, time.March, 31, 23, 59, 59, 0, loc)
	return fyLabel, start, end
}

// computeIndiaNewRegimeTax computes FY 2025-26/2026-27 New Tax Regime slab tax (with up to ₹75k salaried std deduction & 4% cess).
func computeIndiaNewRegimeTax(grossOrdinary decimal.Decimal, salaryIncomeOpt ...decimal.Decimal) decimal.Decimal {
	return computeIndiaNewRegimeTaxForFY(grossOrdinary, 2025, salaryIncomeOpt...)
}

// computeIndiaNewRegimeTaxForFY computes India New Tax Regime slab tax for the given FY start year.
func computeIndiaNewRegimeTaxForFY(grossOrdinary decimal.Decimal, fyStartYear int, salaryIncomeOpt ...decimal.Decimal) decimal.Decimal {
	type slab struct {
		limit int64
		rate  float64
	}

	stdDedCap := decimal.NewFromInt(75000)
	rebateLimit := decimal.NewFromInt(1200000)
	slabs := []slab{
		{400000, 0.00},
		{800000, 0.05},
		{1200000, 0.10},
		{1600000, 0.15},
		{2000000, 0.20},
		{2400000, 0.25},
		{1<<62 - 1, 0.30},
	}
	if fyStartYear <= 2023 {
		stdDedCap = decimal.NewFromInt(50000)
		rebateLimit = decimal.NewFromInt(700000)
		slabs = []slab{
			{300000, 0.00},
			{600000, 0.05},
			{900000, 0.10},
			{1200000, 0.15},
			{1500000, 0.20},
			{1<<62 - 1, 0.30},
		}
	} else if fyStartYear == 2024 {
		stdDedCap = decimal.NewFromInt(75000)
		rebateLimit = decimal.NewFromInt(700000)
		slabs = []slab{
			{300000, 0.00},
			{700000, 0.05},
			{1000000, 0.10},
			{1200000, 0.15},
			{1500000, 0.20},
			{1<<62 - 1, 0.30},
		}
	}

	stdDed := stdDedCap
	if len(salaryIncomeOpt) > 0 {
		sal := salaryIncomeOpt[0]
		if sal.IsNegative() {
			sal = decimal.Zero
		}
		stdDed = decimal.Min(sal, stdDedCap)
	}
	taxable := grossOrdinary.Sub(stdDed)
	if !taxable.GreaterThan(decimal.Zero) {
		return decimal.Zero
	}
	// Sec 87A rebate
	if taxable.LessThanOrEqual(rebateLimit) {
		return decimal.Zero
	}

	tax := decimal.Zero
	prev := decimal.Zero
	for _, s := range slabs {
		upper := decimal.NewFromInt(s.limit)
		if taxable.LessThanOrEqual(prev) {
			break
		}
		chunk := decimal.Min(taxable, upper).Sub(prev)
		if chunk.GreaterThan(decimal.Zero) && s.rate > 0 {
			tax = tax.Add(chunk.Mul(decimal.NewFromFloat(s.rate)))
		}
		prev = upper
	}
	// Sec 87A marginal relief: tax before cess cannot exceed income over ₹12L
	excessOverRebate := taxable.Sub(rebateLimit)
	if tax.GreaterThan(excessOverRebate) {
		tax = excessOverRebate
	}
	// 4% Health & Education Cess
	return tax.Mul(decimal.NewFromFloat(1.04)).Round(2)
}

// computeIndiaOldRegimeTax computes India Old Tax Regime slab tax (with up to ₹50k salaried std deduction + deductions & 4% cess).
func computeIndiaOldRegimeTax(grossOrdinary, deductions decimal.Decimal, salaryIncomeOpt ...decimal.Decimal) decimal.Decimal {
	stdDedCap := decimal.NewFromInt(50000)
	stdDed := stdDedCap
	if len(salaryIncomeOpt) > 0 {
		sal := salaryIncomeOpt[0]
		if sal.IsNegative() {
			sal = decimal.Zero
		}
		stdDed = decimal.Min(sal, stdDedCap)
	}
	taxable := grossOrdinary.Sub(stdDed).Sub(deductions)
	if !taxable.GreaterThan(decimal.Zero) {
		return decimal.Zero
	}
	// Sec 87A rebate under Old Regime: taxable <= ₹5L -> zero tax
	if taxable.LessThanOrEqual(decimal.NewFromInt(500000)) {
		return decimal.Zero
	}

	type slab struct {
		limit int64
		rate  float64
	}
	slabs := []slab{
		{250000, 0.00},
		{500000, 0.05},
		{1000000, 0.20},
		{1<<62 - 1, 0.30},
	}

	tax := decimal.Zero
	prev := decimal.Zero
	for _, s := range slabs {
		upper := decimal.NewFromInt(s.limit)
		if taxable.LessThanOrEqual(prev) {
			break
		}
		chunk := decimal.Min(taxable, upper).Sub(prev)
		if chunk.GreaterThan(decimal.Zero) && s.rate > 0 {
			tax = tax.Add(chunk.Mul(decimal.NewFromFloat(s.rate)))
		}
		prev = upper
	}
	return tax.Mul(decimal.NewFromFloat(1.04)).Round(2)
}

func computeIndiaRegimeComparison(ordinaryIncome, deductions decimal.Decimal, salaryIncomeOpt ...decimal.Decimal) IndiaRegimeComparison {
	return computeIndiaRegimeComparisonForFY(ordinaryIncome, deductions, 2025, salaryIncomeOpt...)
}

func computeIndiaRegimeComparisonForFY(ordinaryIncome, deductions decimal.Decimal, fyStartYear int, salaryIncomeOpt ...decimal.Decimal) IndiaRegimeComparison {
	newTax := computeIndiaNewRegimeTaxForFY(ordinaryIncome, fyStartYear, salaryIncomeOpt...)
	oldTax := computeIndiaOldRegimeTax(ordinaryIncome, deductions, salaryIncomeOpt...)

	rec := "new"
	savings := oldTax.Sub(newTax)
	if oldTax.LessThan(newTax) {
		rec = "old"
		savings = newTax.Sub(oldTax)
	}

	// Binary search approximate total deductions required for Old Regime <= New Regime
	breakeven := decimal.Zero
	if oldTax.GreaterThan(newTax) && ordinaryIncome.GreaterThan(decimal.Zero) {
		lo := decimal.Zero
		hi := ordinaryIncome
		for i := 0; i < 24; i++ {
			mid := lo.Add(hi).Div(decimal.NewFromInt(2))
			if computeIndiaOldRegimeTax(ordinaryIncome, mid, salaryIncomeOpt...).LessThanOrEqual(newTax) {
				hi = mid
			} else {
				lo = mid
			}
		}
		breakeven = hi.Round(0)
	}

	return IndiaRegimeComparison{
		OrdinaryIncome:      ordinaryIncome.Round(2),
		OldRegimeDeductions: deductions.Round(2),
		NewRegimeTax:        newTax,
		OldRegimeTax:        oldTax,
		RecommendedRegime:   rec,
		TaxSavings:          savings.Round(2),
		BreakevenDeductions: breakeven,
	}
}

func defaultIndiaTaxBuckets() []config.TaxBucket {
	return []config.TaxBucket{
		{
			Name:        "Section 80C (PPF / ELSS / EPF)",
			Code:        "80C",
			AnnualLimit: 150000,
			Accounts:    []string{"*PPF*", "*ELSS*", "*EPF*", "*80C*"},
		},
		{
			Name:        "Section 80CCD(1B) (NPS)",
			Code:        "80CCD(1B)",
			AnnualLimit: 50000,
			Accounts:    []string{"*NPS*"},
		},
		{
			Name:        "Section 80D (Health Insurance)",
			Code:        "80D",
			AnnualLimit: 25000,
			Accounts:    []string{"Expenses:*Health*Insurance*", "Expenses:*Medical*Insurance*", "*80D*"},
		},
	}
}

func matchesAnyPattern(account string, patterns []string) bool {
	lowerAcc := strings.ToLower(account)
	for _, pat := range patterns {
		p := strings.TrimSpace(pat)
		if p == "" {
			continue
		}
		if utils.MatchAccount(account, p) || utils.MatchAccount(lowerAcc, strings.ToLower(p)) {
			return true
		}
	}
	return false
}

func matchesAnyTag(postingTags []string, bucketTags []string) bool {
	if len(postingTags) == 0 || len(bucketTags) == 0 {
		return false
	}
	for _, bt := range bucketTags {
		want := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(bt)), "#")
		if want == "" {
			continue
		}
		for _, pt := range postingTags {
			got := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(pt)), "#")
			if got == want {
				return true
			}
		}
	}
	return false
}

func GetTaxPlanningSummary(db *gorm.DB, fyRaw string, asOfDate time.Time) TaxPlanningSummary {
	fy, fyStart, fyEnd := parseIndiaFYWindow(fyRaw, asOfDate)
	effectiveEnd := fyEnd
	if asOfDate.Before(effectiveEnd) {
		effectiveEnd = asOfDate
	}

	// Capital gains & available FYs from TaxLots engine (India-first)
	taxLots := GetTaxLots(db, string(JurisdictionIN), fy, effectiveEnd)
	fySet := map[string]bool{fy: true, formatJurisdictionFY(JurisdictionIN, asOfDate): true}
	for _, f := range taxLots.AvailableFYs {
		fySet[f] = true
	}

	// Collect all FYs that have any postings up to asOfDate so historical FYs appear in selector
	allDates, _ := dbutil.Queries(db).ListDistinctPostingDatesUntil(context.Background(), dbutil.NullTime(asOfDate))
	for _, dt := range allDates {
		if dt.Valid && !dt.Time.IsZero() {
			fySet[formatJurisdictionFY(JurisdictionIN, dt.Time)] = true
		}
	}

	// Pull all FY postings up to effectiveEnd
	fyPostings := query.Init(db).DateRange(fyStart, effectiveEnd).All()
	posting_tag.EnrichPostings(db, fyPostings)

	availableFYs := make([]string, 0, len(fySet))
	for f := range fySet {
		availableFYs = append(availableFYs, f)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(availableFYs)))

	taxCfg := config.GetConfig().Tax
	taxPaidPatterns := taxCfg.TaxPaidAccounts
	if len(taxPaidPatterns) == 0 {
		taxPaidPatterns = []string{"Expenses:Tax:*", "Expenses:Taxes:*"}
	}

	dividendAndInterest := decimal.Zero
	otherOrdinary := decimal.Zero
	salaryIncome := decimal.Zero
	taxPaidTotal := decimal.Zero
	var taxPaidPostings []posting.Posting

	for _, p := range fyPostings {
		if strings.HasPrefix(p.Account, "Income:CapitalGains") {
			continue
		}
		if strings.HasPrefix(p.Account, "Income:Dividend") ||
			strings.HasPrefix(p.Account, "Income:Interest") ||
			strings.HasPrefix(p.Account, "Income:Distribution") {
			lowerAcc := strings.ToLower(p.Account)
			if strings.Contains(lowerAcc, "ppf") || strings.Contains(lowerAcc, "epf") || strings.Contains(lowerAcc, "ssy") {
				continue
			}
			dividendAndInterest = dividendAndInterest.Add(p.Amount.Neg())
			continue
		}
		if strings.HasPrefix(p.Account, "Income:") {
			amt := p.Amount.Neg()
			otherOrdinary = otherOrdinary.Add(amt)
			lowerAcc := strings.ToLower(p.Account)
			if strings.HasPrefix(lowerAcc, "income:salary") ||
				strings.HasPrefix(lowerAcc, "income:salaries") ||
				strings.HasPrefix(lowerAcc, "income:employment") ||
				strings.HasPrefix(lowerAcc, "income:payroll") {
				salaryIncome = salaryIncome.Add(amt)
			}
			continue
		}
		if matchesAnyPattern(p.Account, taxPaidPatterns) {
			taxPaidTotal = taxPaidTotal.Add(p.Amount)
			taxPaidPostings = append(taxPaidPostings, p)
		}
	}

	if dividendAndInterest.IsNegative() {
		dividendAndInterest = decimal.Zero
	}
	if otherOrdinary.IsNegative() {
		otherOrdinary = decimal.Zero
	}
	if salaryIncome.IsNegative() {
		salaryIncome = decimal.Zero
	}
	if taxPaidTotal.IsNegative() {
		taxPaidTotal = decimal.Zero
	}

	// Evaluate deduction / contribution buckets
	bucketsCfg := taxCfg.Buckets
	autoDetected := false
	if len(bucketsCfg) == 0 {
		bucketsCfg = defaultIndiaTaxBuckets()
		autoDetected = true
	}

	buckets := make([]TaxBucketProgress, 0, len(bucketsCfg))
	totalOldDeductions := decimal.Zero
	for _, b := range bucketsCfg {
		limit := decimal.NewFromFloat(b.AnnualLimit)
		contributed := decimal.Zero
		for _, p := range fyPostings {
			if p.Amount.GreaterThan(decimal.Zero) &&
				!service.IsInterest(db, p) &&
				(matchesAnyPattern(p.Account, b.Accounts) || matchesAnyTag(p.Tags, b.Tags)) {
				contributed = contributed.Add(p.Amount)
			}
		}
		remaining := limit.Sub(contributed)
		if remaining.IsNegative() {
			remaining = decimal.Zero
		}
		utilPct := decimal.Zero
		if limit.GreaterThan(decimal.Zero) {
			utilPct = contributed.Div(limit).Mul(decimal.NewFromInt(100)).Round(1)
			if utilPct.GreaterThan(decimal.NewFromInt(100)) {
				utilPct = decimal.NewFromInt(100)
			}
		}
		eligible := decimal.Min(contributed, limit)
		totalOldDeductions = totalOldDeductions.Add(eligible)

		buckets = append(buckets, TaxBucketProgress{
			Name:           b.Name,
			Code:           b.Code,
			AnnualLimit:    limit.Round(2),
			Contributed:    contributed.Round(2),
			Remaining:      remaining.Round(2),
			UtilizationPct: utilPct,
			AutoDetected:   autoDetected,
		})
	}

	// Separate SLAB-taxed capital gains (e.g. post-Apr-2023 Sec 50AA debt funds) from special-rate STCG
	slabGain := decimal.Zero
	for _, lot := range taxLots.Lots {
		if lot.Status == "realized" && lot.FY == fy && lot.Term == "SLAB" && lot.Gain.GreaterThan(decimal.Zero) {
			slabGain = slabGain.Add(lot.Gain)
		}
	}
	slabNet := decimal.Min(slabGain, taxLots.Harvest.NetSTCG)
	netSTCG := taxLots.Harvest.NetSTCG.Sub(slabNet)
	netTaxableLTCG := taxLots.Harvest.NetTaxableLTCG

	ordinaryTotal := otherOrdinary.Add(dividendAndInterest).Add(slabNet)
	regime := computeIndiaRegimeComparisonForFY(ordinaryTotal, totalOldDeductions, fyStart.Year(), salaryIncome)
	estOrdinaryTax := regime.NewRegimeTax
	if regime.RecommendedRegime == "old" {
		estOrdinaryTax = regime.OldRegimeTax
	}

	// India capital gains tax: derive effective tax from realized lot tax amounts (handles pre/post Jul 23 2024 split and pre-FY24 20% non-equity LTCG) after loss set-off & Sec 112A exemption, + 4% cess.
	posSTCG := decimal.Zero
	rawSTCGTax := decimal.Zero
	posLTCG := decimal.Zero
	rawLTCGTax := decimal.Zero
	for _, lot := range taxLots.Lots {
		if lot.Status != "realized" || lot.FY != fy || !lot.Gain.GreaterThan(decimal.Zero) {
			continue
		}
		switch lot.Term {
		case "STCG":
			posSTCG = posSTCG.Add(lot.Gain)
			rawSTCGTax = rawSTCGTax.Add(lot.Tax.ShortTerm)
		case "LTCG", "LONG":
			posLTCG = posLTCG.Add(lot.Gain)
			rawLTCGTax = rawLTCGTax.Add(lot.Tax.LongTerm)
		}
	}
	stcgRate, ltcgRate := 0.20, 0.125
	if fyStart.Year() < 2024 {
		stcgRate, ltcgRate = 0.15, 0.10
	}
	stcgTax := decimal.Zero
	if netSTCG.GreaterThan(decimal.Zero) {
		if posSTCG.GreaterThan(decimal.Zero) && rawSTCGTax.GreaterThan(decimal.Zero) {
			stcgTax = rawSTCGTax.Mul(decimal.Min(decimal.NewFromInt(1), netSTCG.Div(posSTCG)))
		} else {
			stcgTax = netSTCG.Mul(decimal.NewFromFloat(stcgRate))
		}
	}
	ltcgTax := decimal.Zero
	if netTaxableLTCG.GreaterThan(decimal.Zero) {
		if posLTCG.GreaterThan(decimal.Zero) && rawLTCGTax.GreaterThan(decimal.Zero) {
			ltcgTax = rawLTCGTax.Mul(decimal.Min(decimal.NewFromInt(1), netTaxableLTCG.Div(posLTCG)))
		} else {
			ltcgTax = netTaxableLTCG.Mul(decimal.NewFromFloat(ltcgRate))
		}
	}
	cgTaxBase := stcgTax.Add(ltcgTax)
	estCGTax := cgTaxBase.Mul(decimal.NewFromFloat(1.04)).Round(2)

	totalEstTax := estOrdinaryTax.Add(estCGTax).Round(2)
	balanceDue := totalEstTax.Sub(taxPaidTotal)
	if balanceDue.IsNegative() {
		balanceDue = decimal.Zero
	}

	// Build India quarterly Advance Tax schedule (Jun 15: 15%, Sep 15: 45%, Dec 15: 75%, Mar 15: 100%)
	loc := config.TimeZone()
	startYear := fyStart.Year()
	quarters := []struct {
		label string
		date  time.Time
		pct   int
	}{
		{"Q1 (15%)", time.Date(startYear, time.June, 15, 23, 59, 59, 0, loc), 15},
		{"Q2 (45%)", time.Date(startYear, time.September, 15, 23, 59, 59, 0, loc), 45},
		{"Q3 (75%)", time.Date(startYear, time.December, 15, 23, 59, 59, 0, loc), 75},
		{"Q4 (100%)", time.Date(startYear+1, time.March, 15, 23, 59, 59, 0, loc), 100},
	}

	schedule := make([]AdvanceTaxInstallment, 0, len(quarters))
	for _, q := range quarters {
		target := totalEstTax.Mul(decimal.NewFromInt(int64(q.pct))).Div(decimal.NewFromInt(100)).Round(2)
		paidByDue := decimal.Zero
		for _, p := range taxPaidPostings {
			if !p.Date.After(q.date) {
				paidByDue = paidByDue.Add(p.Amount)
			}
		}
		shortfall := target.Sub(paidByDue)
		if shortfall.IsNegative() {
			shortfall = decimal.Zero
		}
		status := "upcoming"
		if shortfall.IsZero() {
			status = "paid"
		} else if asOfDate.After(q.date) {
			status = "overdue"
		} else if int(q.date.Sub(asOfDate).Hours()/24) <= 21 {
			status = "due_soon"
		}
		schedule = append(schedule, AdvanceTaxInstallment{
			Label:            q.label,
			DueDate:          q.date.Format("2006-01-02"),
			CumulativePct:    q.pct,
			CumulativeTarget: target,
			PaidByDueDate:    paidByDue.Round(2),
			Shortfall:        shortfall.Round(2),
			Status:           status,
		})
	}

	return TaxPlanningSummary{
		FY:                        fy,
		AvailableFYs:              availableFYs,
		FYStartDate:               fyStart.Format("2006-01-02"),
		FYEndDate:                 fyEnd.Format("2006-01-02"),
		OtherOrdinaryIncome:       otherOrdinary.Round(2),
		DividendAndInterestIncome: dividendAndInterest.Round(2),
		RealizedNetSTCG:           netSTCG.Round(2),
		RealizedNetTaxableLTCG:    netTaxableLTCG.Round(2),
		EstimatedCapitalGainsTax:  estCGTax,
		EstimatedOrdinaryTax:      estOrdinaryTax,
		TotalEstimatedTax:         totalEstTax,
		TaxAlreadyPaid:            taxPaidTotal.Round(2),
		EstimatedBalanceDue:       balanceDue.Round(2),
		RegimeComparison:          regime,
		AdvanceTaxSchedule:        schedule,
		Buckets:                   buckets,
	}
}
