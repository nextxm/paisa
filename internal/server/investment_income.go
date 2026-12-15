package server

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type InvestmentIncomeHolding struct {
	Type           string                     `json:"type"`
	Holding        string                     `json:"holding"`
	Postings       []posting.Posting          `json:"postings"`
	TotalIncome    decimal.Decimal            `json:"total_income"`
	TTMIncome      decimal.Decimal            `json:"ttm_income"`
	TTMYield       decimal.Decimal            `json:"ttm_yield"`
	CurrentBalance decimal.Decimal            `json:"current_balance"`
	YearlyIncome   map[string]decimal.Decimal `json:"yearly_income"`
}

type InvestmentIncomeTimelinePoint struct {
	Date         time.Time       `json:"date"`
	Dividend     decimal.Decimal `json:"dividend"`
	Interest     decimal.Decimal `json:"interest"`
	Distribution decimal.Decimal `json:"distribution"`
	Total        decimal.Decimal `json:"total"`
}

func investmentIncomeLikePatterns() []string {
	return []string{
		"Income:Dividend%",
		"Income:Interest%",
		"Income:Distribution%",
		"Income:Distributions%",
	}
}

func investmentIncomeKind(account string) (string, bool) {
	switch {
	case strings.HasPrefix(account, "Income:Dividend"):
		return "Dividend", true
	case strings.HasPrefix(account, "Income:Interest"):
		return "Interest", true
	case strings.HasPrefix(account, "Income:Distribution"), strings.HasPrefix(account, "Income:Distributions"):
		return "Distribution", true
	default:
		return "", false
	}
}

func investmentIncomeHoldingAccount(account string) string {
	parts := strings.Split(account, ":")
	if len(parts) < 3 {
		return account
	}
	holdingPath := strings.Join(parts[2:], ":")
	if holdingPath == "" {
		return account
	}
	if strings.HasPrefix(holdingPath, "Assets:") {
		return holdingPath
	}
	return "Assets:" + holdingPath
}

func isInvestmentIncomePosting(p posting.Posting) bool {
	_, ok := investmentIncomeKind(p.Account)
	return ok
}

func trailing12MonthsStart(asOfDate time.Time) time.Time {
	return utils.BeginningOfMonth(asOfDate).AddDate(0, -11, 0)
}

func computeInvestmentIncomeAmount(postings []posting.Posting) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal { return p.Amount.Neg() })
}

func computeInvestmentIncomeByHolding(db *gorm.DB, asOfDate time.Time) []InvestmentIncomeHolding {
	patterns := investmentIncomeLikePatterns()
	incomes := query.Init(db).UntilDate(asOfDate).Like(patterns...).All()
	if len(incomes) == 0 {
		return []InvestmentIncomeHolding{}
	}

	ttmStart := trailing12MonthsStart(asOfDate)
	currentBalances := map[string]decimal.Decimal{}

	grouped := map[string][]posting.Posting{}
	for _, income := range incomes {
		kind, ok := investmentIncomeKind(income.Account)
		if !ok {
			continue
		}
		holding := investmentIncomeHoldingAccount(income.Account)
		key := kind + "|" + holding
		grouped[key] = append(grouped[key], income)
	}

	keys := utils.SortedKeys(grouped)

	holdingsToFetch := []string{}
	for _, key := range keys {
		holding := strings.SplitN(key, "|", 2)[1]
		if _, found := currentBalances[holding]; !found {
			holdingsToFetch = append(holdingsToFetch, holding)
			currentBalances[holding] = decimal.Zero // initialize
		}
	}

	if len(holdingsToFetch) > 0 {
		assetPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").NotAccountPrefix("Assets:Checking").All()
		activeHoldingsMap := make(map[string][]posting.Posting)
		for _, p := range assetPostings {
			if utils.IsCheckingAccount(p.Account) || utils.IsInactiveAccount(p.Account) {
				continue
			}
			activeHoldingsMap[p.Account] = append(activeHoldingsMap[p.Account], p)
		}
		activeHoldings := utils.SortedKeys(activeHoldingsMap)

		for _, h := range holdingsToFetch {
			resolved := h
			if _, ok := activeHoldingsMap[h]; !ok {
				bestPrefix := ""
				for _, cand := range activeHoldings {
					if strings.HasPrefix(h, cand+":") && len(cand) > len(bestPrefix) {
						bestPrefix = cand
					}
				}
				if bestPrefix != "" {
					resolved = bestPrefix
				} else if strings.HasPrefix(h, "Assets:") {
					suffix := ":" + strings.TrimPrefix(h, "Assets:")
					var suffixMatches []string
					for _, cand := range activeHoldings {
						if strings.HasSuffix(cand, suffix) {
							suffixMatches = append(suffixMatches, cand)
						}
					}
					if len(suffixMatches) == 1 {
						resolved = suffixMatches[0]
					}
				}
			}
			var ps []posting.Posting
			for _, cand := range activeHoldings {
				if cand == resolved || strings.HasPrefix(cand, resolved+":") {
					ps = append(ps, activeHoldingsMap[cand]...)
				}
			}
			if len(ps) > 0 {
				networth := computeNetworthAsOf(db, ps, asOfDate)
				currentBalances[h] = networth.BalanceAmount
			}
		}
	}

	result := make([]InvestmentIncomeHolding, 0, len(keys))
	for _, key := range keys {
		parts := strings.SplitN(key, "|", 2)
		kind, holding := parts[0], parts[1]
		incomePostings := grouped[key]
		totalIncome := computeInvestmentIncomeAmount(incomePostings)

		ttmPostings := make([]posting.Posting, 0, len(incomePostings))
		for _, p := range incomePostings {
			if !p.Date.Before(ttmStart) {
				ttmPostings = append(ttmPostings, p)
			}
		}
		ttmIncome := computeInvestmentIncomeAmount(ttmPostings)

		balance := currentBalances[holding]

		ttmYield := decimal.Zero
		if balance.GreaterThan(decimal.Zero) {
			ttmYield = ttmIncome.Div(balance).Mul(decimal.NewFromInt(100))
		}

		yearlyIncome := map[string]decimal.Decimal{}
		for _, p := range incomePostings {
			year := p.Date.Format("2006")
			yearlyIncome[year] = yearlyIncome[year].Add(p.Amount.Neg())
		}

		result = append(result, InvestmentIncomeHolding{
			Type:           kind,
			Holding:        holding,
			Postings:       incomePostings,
			TotalIncome:    totalIncome,
			TTMIncome:      ttmIncome,
			TTMYield:       ttmYield,
			CurrentBalance: balance,
			YearlyIncome:   yearlyIncome,
		})
	}
	return result
}

func computeInvestmentIncomeTimeline(holdings []InvestmentIncomeHolding) []InvestmentIncomeTimelinePoint {
	type timelineTotals struct {
		dividend     decimal.Decimal
		interest     decimal.Decimal
		distribution decimal.Decimal
	}

	monthTotals := map[string]timelineTotals{}
	for _, holding := range holdings {
		for _, p := range holding.Postings {
			month := p.Date.Format("2006-01")
			value := p.Amount.Neg()
			current := monthTotals[month]
			switch holding.Type {
			case "Dividend":
				current.dividend = current.dividend.Add(value)
			case "Interest":
				current.interest = current.interest.Add(value)
			default:
				current.distribution = current.distribution.Add(value)
			}
			monthTotals[month] = current
		}
	}

	months := utils.SortedKeys(monthTotals)
	timeline := make([]InvestmentIncomeTimelinePoint, 0, len(months))
	for _, month := range months {
		date, err := time.Parse("2006-01", month)
		if err != nil {
			continue
		}
		monthData := monthTotals[month]
		total := monthData.dividend.Add(monthData.interest).Add(monthData.distribution)
		timeline = append(timeline, InvestmentIncomeTimelinePoint{
			Date:         date,
			Dividend:     monthData.dividend,
			Interest:     monthData.interest,
			Distribution: monthData.distribution,
			Total:        total,
		})
	}

	sort.Slice(timeline, func(i, j int) bool {
		return timeline[i].Date.Before(timeline[j].Date)
	})
	return timeline
}

func summarizeTTMInvestmentIncome(holdings []InvestmentIncomeHolding) (decimal.Decimal, decimal.Decimal, decimal.Decimal) {
	var ttmDividend, ttmInterest, ttmDistribution decimal.Decimal
	for _, h := range holdings {
		switch h.Type {
		case "Dividend":
			ttmDividend = ttmDividend.Add(h.TTMIncome)
		case "Interest":
			ttmInterest = ttmInterest.Add(h.TTMIncome)
		default:
			ttmDistribution = ttmDistribution.Add(h.TTMIncome)
		}
	}
	return ttmDividend, ttmInterest, ttmDistribution
}

// GetInvestmentIncomeSummary returns compact TTM dividend and interest totals for the dashboard.
func GetInvestmentIncomeSummary(db *gorm.DB, asOfDate time.Time) gin.H {
	holdings := computeInvestmentIncomeByHolding(db, asOfDate)
	ttmDividend, ttmInterest, _ := summarizeTTMInvestmentIncome(holdings)
	return gin.H{
		"ttm_dividend": ttmDividend,
		"ttm_interest": ttmInterest,
	}
}

func GetInvestmentIncome(db *gorm.DB, asOfDate time.Time) gin.H {
	holdings := computeInvestmentIncomeByHolding(db, asOfDate)
	timeline := computeInvestmentIncomeTimeline(holdings)
	ttmTotal := utils.SumBy(holdings, func(h InvestmentIncomeHolding) decimal.Decimal {
		return h.TTMIncome
	})

	ttmDividend, ttmInterest, ttmDistribution := summarizeTTMInvestmentIncome(holdings)

	byType := map[string][]InvestmentIncomeHolding{
		"Dividend":     {},
		"Interest":     {},
		"Distribution": {},
	}
	for _, holding := range holdings {
		byType[holding.Type] = append(byType[holding.Type], holding)
	}

	return gin.H{
		"income_by_type":   byType,
		"holdings":         holdings,
		"timeline":         timeline,
		"ttm_total":        ttmTotal,
		"ttm_dividend":     ttmDividend,
		"ttm_interest":     ttmInterest,
		"ttm_distribution": ttmDistribution,
	}
}
