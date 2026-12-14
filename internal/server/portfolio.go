package server

import (
	"strings"

	"github.com/samber/lo"
	"github.com/shopspring/decimal"

	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/portfolio"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PortfolioDimension struct {
	Group      string
	GroupFn    func(CommodityBreakdown) string
	SubGroup   string
	SubGroupFn func(CommodityBreakdown) string
	FilterFn   func(CommodityBreakdown, int) bool
}

type CommodityBreakdown struct {
	ParentCommodityID string          `json:"parent_commodity_id"`
	CommodityName     string          `json:"commodity_name"`
	SecurityName      string          `json:"security_name"`
	SecurityRating    string          `json:"security_rating"`
	SecurityIndustry  string          `json:"security_industry"`
	Percentage        decimal.Decimal `json:"percentage"`
	SecurityID        string          `json:"security_id"`
	SecurityType      string          `json:"security_type"`
	Amount            decimal.Decimal `json:"amount"`
}

type PortfolioAggregate struct {
	Group      string               `json:"group"`
	SubGroup   string               `json:"sub_group"`
	ID         string               `json:"id"`
	Percentage decimal.Decimal      `json:"percentage"`
	Amount     decimal.Decimal      `json:"amount"`
	Breakdowns []CommodityBreakdown `json:"breakdowns"`
}

type ConcentrationWarning struct {
	Kind       string          `json:"kind"`     // "single_issuer" | "sector" | "top5"
	Severity   string          `json:"severity"` // "warning" | "info"
	Name       string          `json:"name"`
	Percentage decimal.Decimal `json:"percentage"`
	Message    string          `json:"message"`
}

type AssetLocationSummary struct {
	Wrapper      string          `json:"wrapper"` // "taxable" | "tax_deferred" | "tax_exempt"
	Label        string          `json:"label"`
	Amount       decimal.Decimal `json:"amount"`
	Percentage   decimal.Decimal `json:"percentage"`
	AccountCount int             `json:"account_count"`
}

type PortfolioAllocationGroups struct {
	Commomdities          []string               `json:"commodities"`
	NameAndSecurityType   []PortfolioAggregate   `json:"name_and_security_type"`
	SecurityType          []PortfolioAggregate   `json:"security_type"`
	Rating                []PortfolioAggregate   `json:"rating"`
	Industry              []PortfolioAggregate   `json:"industry"`
	ConcentrationWarnings []ConcentrationWarning `json:"concentration_warnings"`
	AssetLocation         []AssetLocationSummary `json:"asset_location"`
}

func GetPortfolioAllocation(db *gorm.DB) gin.H {
	return GetPortfolioAllocationAsOf(db, utils.ToDate(utils.Now()))
}

func GetPortfolioAllocationAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	groups := GetAccountPortfolioAllocationAsOf(db, "Assets", asOfDate)
	return gin.H{
		"commodities":            groups.Commomdities,
		"name_and_security_type": groups.NameAndSecurityType,
		"security_type":          groups.SecurityType,
		"rating":                 groups.Rating,
		"industry":               groups.Industry,
		"concentration_warnings": groups.ConcentrationWarnings,
		"asset_location":         groups.AssetLocation,
	}
}

func GetAccountPortfolioAllocation(db *gorm.DB, account string) PortfolioAllocationGroups {
	return GetAccountPortfolioAllocationAsOf(db, account, utils.ToDate(utils.Now()))
}

func GetAccountPortfolioAllocationAsOf(db *gorm.DB, account string, asOfDate time.Time) PortfolioAllocationGroups {
	commoditieCodes := portfolio.GetAllParentCommodityIDs(db)
	commodities := lo.Map(commoditieCodes, func(code string, _ int) config.Commodity { return commodity.FindByCode(code) })
	var postings []posting.Posting
	if len(commodities) > 0 {
		postings = query.Init(db).UntilDate(asOfDate).AccountPrefix(account).Commodities(commodities).All()
		postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	}
	byCommodity := lo.GroupBy(postings, func(p posting.Posting) string { return p.Commodity })

	supportedCommodities := lo.Keys(byCommodity)

	cbs := lo.FlatMap(lo.Keys(byCommodity), func(commodity string, _ int) []CommodityBreakdown {
		ps := byCommodity[commodity]
		balance := accounting.CurrentBalance(ps)
		if balance.LessThanOrEqual(decimal.NewFromFloat(0.0001)) {
			supportedCommodities = lo.Without(supportedCommodities, commodity)
			return []CommodityBreakdown{}
		}
		return computePortfolioAggregate(db, commodity, balance)
	})

	// Merge direct Stock holdings into the unified look-through breakdown
	mfNameSet := make(map[string]bool, len(supportedCommodities))
	for _, name := range supportedCommodities {
		mfNameSet[name] = true
	}
	directStockComms := lo.Filter(commodity.All(), func(c config.Commodity, _ int) bool {
		return c.Type == config.Stock && !mfNameSet[c.Name]
	})
	if len(directStockComms) > 0 {
		stockPostings := query.Init(db).UntilDate(asOfDate).AccountPrefix(account).Commodities(directStockComms).All()
		stockPostings = service.PopulateMarketPriceAt(db, stockPostings, asOfDate)
		stockByComm := lo.GroupBy(stockPostings, func(p posting.Posting) string { return p.Commodity })
		for commName, ps := range stockByComm {
			balance := accounting.CurrentBalance(ps)
			if balance.LessThanOrEqual(decimal.NewFromFloat(0.0001)) {
				continue
			}
			supportedCommodities = append(supportedCommodities, commName)
			cbs = append(cbs, CommodityBreakdown{
				ParentCommodityID: commName,
				CommodityName:     commName,
				SecurityName:      commName,
				SecurityIndustry:  "Direct Equity",
				SecurityType:      "equity",
				Percentage:        decimal.NewFromInt(100),
				Amount:            balance,
			})
		}
	}
	sort.Strings(supportedCommodities)

	nameAndSecType := rollupPortfolioAggregate(PortfolioDimension{
		FilterFn: func(c CommodityBreakdown, _ int) bool {
			return true
		},
		Group: "SecurityName",
		GroupFn: func(c CommodityBreakdown) string {
			return c.SecurityName
		},
		SubGroup: "SecurityType",
		SubGroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityType)
		}}, cbs)

	secType := rollupPortfolioAggregate(PortfolioDimension{
		FilterFn: func(c CommodityBreakdown, _ int) bool {
			return true
		},
		Group: "SecurityType",
		GroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityType)
		},
		SubGroup: "SecurityType",
		SubGroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityType)
		}}, cbs)

	rating := rollupPortfolioAggregate(PortfolioDimension{
		FilterFn: func(c CommodityBreakdown, _ int) bool {
			return c.SecurityType == "debt"
		},
		Group: "Rating",
		GroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityRating)
		},
		SubGroup: "Rating",
		SubGroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityRating)
		}}, cbs)

	industry := rollupPortfolioAggregate(PortfolioDimension{
		FilterFn: func(c CommodityBreakdown, _ int) bool {
			return c.SecurityType == "equity"
		},
		Group: "Industry",
		GroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityIndustry)
		},
		SubGroup: "Industry",
		SubGroupFn: func(c CommodityBreakdown) string {
			return orUnknown(c.SecurityIndustry)
		}}, cbs)

	warnings := evaluateConcentrationWarnings(nameAndSecType, industry)
	assetLoc := computeAssetLocation(db, account, asOfDate)

	return PortfolioAllocationGroups{
		Commomdities:          supportedCommodities,
		NameAndSecurityType:   nameAndSecType,
		SecurityType:          secType,
		Rating:                rating,
		Industry:              industry,
		ConcentrationWarnings: warnings,
		AssetLocation:         assetLoc,
	}
}

func computePortfolioAggregate(db *gorm.DB, commodityName string, total decimal.Decimal) []CommodityBreakdown {
	commodity := commodity.FindByName(commodityName)
	portfolios := portfolio.GetPortfolios(db, commodity.Price.Code)
	return lo.Map(portfolios, func(p portfolio.Portfolio, _ int) CommodityBreakdown {
		amount := (total.Mul(p.Percentage)).Div(decimal.NewFromInt(100))
		return CommodityBreakdown{
			SecurityName:      p.SecurityName,
			CommodityName:     commodity.Name,
			ParentCommodityID: p.ParentCommodityID,
			Amount:            amount,
			SecurityID:        p.SecurityID,
			SecurityRating:    p.SecurityRating,
			SecurityIndustry:  p.SecurityIndustry,
			SecurityType:      p.SecurityType}
	})
}

func mergeBreakdowns(cbs []CommodityBreakdown) []CommodityBreakdown {
	grouped := lo.GroupBy(cbs, func(c CommodityBreakdown) string {
		return c.CommodityName
	})

	return lo.Map(lo.Keys(grouped), func(key string, _ int) CommodityBreakdown {
		bs := grouped[key]
		return CommodityBreakdown{
			SecurityName:      bs[0].SecurityName,
			CommodityName:     bs[0].CommodityName,
			ParentCommodityID: bs[0].ParentCommodityID,
			Amount:            utils.SumBy(bs, func(b CommodityBreakdown) decimal.Decimal { return b.Amount }),
			SecurityID:        strings.Join(lo.Map(bs, func(b CommodityBreakdown, _ int) string { return b.SecurityID }), ","),
			SecurityRating:    bs[0].SecurityRating,
			SecurityIndustry:  bs[0].SecurityIndustry,
			SecurityType:      bs[0].SecurityType}
	})
}

func rollupPortfolioAggregate(dimension PortfolioDimension, cbs []CommodityBreakdown) []PortfolioAggregate {
	cbs = lo.Filter(cbs, dimension.FilterFn)
	total := utils.SumBy(cbs, func(b CommodityBreakdown) decimal.Decimal { return b.Amount })
	grouped := lo.GroupBy(cbs, func(c CommodityBreakdown) string {
		return strings.Join([]string{dimension.GroupFn(c), dimension.SubGroupFn(c)}, ":")
	})
	pas := lo.Map(lo.Keys(grouped), func(key string, _ int) PortfolioAggregate {
		breakdowns := mergeBreakdowns(grouped[key])
		portfolioTotal := utils.SumBy(breakdowns, func(b CommodityBreakdown) decimal.Decimal { return b.Amount })
		breakdowns = lo.Map(breakdowns, func(breakdown CommodityBreakdown, _ int) CommodityBreakdown {
			if !portfolioTotal.IsZero() {
				breakdown.Percentage = (breakdown.Amount.Div(portfolioTotal)).Mul(decimal.NewFromInt(100))
			} else {
				breakdown.Percentage = decimal.Zero
			}
			return breakdown
		})
		totalPercentage := decimal.Zero
		if !total.IsZero() {
			totalPercentage = (portfolioTotal.Div(total)).Mul(decimal.NewFromInt(100))
		}
		return PortfolioAggregate{Group: dimension.GroupFn(breakdowns[0]), SubGroup: dimension.SubGroupFn(breakdowns[0]), ID: key, Amount: portfolioTotal, Percentage: totalPercentage, Breakdowns: breakdowns}
	})

	sort.Slice(pas, func(i, j int) bool { return pas[i].Percentage.GreaterThan(pas[j].Percentage) })
	return pas

}

func orUnknown(str string) string {
	if str == "" {
		return "unknown"
	}
	return str
}

func evaluateConcentrationWarnings(securities, industries []PortfolioAggregate) []ConcentrationWarning {
	warnings := make([]ConcentrationWarning, 0)
	ten := decimal.NewFromInt(10)
	fifteen := decimal.NewFromInt(15)
	twentyFive := decimal.NewFromInt(25)

	for _, sec := range securities {
		if sec.Percentage.GreaterThanOrEqual(ten) {
			sev := "info"
			if sec.Percentage.GreaterThanOrEqual(fifteen) {
				sev = "warning"
			}
			warnings = append(warnings, ConcentrationWarning{
				Kind:       "single_issuer",
				Severity:   sev,
				Name:       sec.Group,
				Percentage: sec.Percentage.Round(2),
				Message:    sec.Group + " accounts for " + sec.Percentage.StringFixed(1) + "% of look-through holdings (threshold: 10%).",
			})
		}
	}

	for _, ind := range industries {
		if strings.EqualFold(ind.Group, "unknown") || strings.EqualFold(ind.Group, "Direct Equity") {
			continue
		}
		if ind.Percentage.GreaterThanOrEqual(twentyFive) {
			warnings = append(warnings, ConcentrationWarning{
				Kind:       "sector",
				Severity:   "warning",
				Name:       ind.Group,
				Percentage: ind.Percentage.Round(2),
				Message:    ind.Group + " sector accounts for " + ind.Percentage.StringFixed(1) + "% of equity exposure (threshold: 25%).",
			})
		}
	}

	if len(securities) >= 5 {
		top5 := decimal.Zero
		for i := 0; i < 5; i++ {
			top5 = top5.Add(securities[i].Percentage)
		}
		if top5.GreaterThanOrEqual(decimal.NewFromInt(50)) {
			warnings = append(warnings, ConcentrationWarning{
				Kind:       "top5",
				Severity:   "info",
				Name:       "Top 5 Holdings",
				Percentage: top5.Round(2),
				Message:    "Top 5 holdings represent " + top5.StringFixed(1) + "% of total look-through exposure.",
			})
		}
	}

	return warnings
}

func resolveAccountTaxWrapper(account string) string {
	for _, cfg := range config.GetConfig().Accounts {
		if cfg.TaxWrapper == "" {
			continue
		}
		if cfg.Name == account || utils.MatchAccount(account, cfg.Name) {
			return cfg.TaxWrapper
		}
	}
	lower := strings.ToLower(account)
	if strings.Contains(lower, "ppf") || strings.Contains(lower, "roth") || strings.Contains(lower, ":isa") || strings.Contains(lower, "ssy") {
		return "tax_exempt"
	}
	if strings.Contains(lower, "epf") || strings.Contains(lower, "nps") || strings.Contains(lower, "401k") || strings.Contains(lower, ":ira") || strings.Contains(lower, "super") {
		return "tax_deferred"
	}
	return "taxable"
}

func computeAssetLocation(db *gorm.DB, accountPrefix string, asOfDate time.Time) []AssetLocationSummary {
	allPostings := query.Init(db).UntilDate(asOfDate).AccountPrefix(accountPrefix).All()
	if len(allPostings) == 0 {
		return []AssetLocationSummary{}
	}
	allPostings = service.PopulateMarketPriceAt(db, allPostings, asOfDate)
	byAcc := lo.GroupBy(allPostings, func(p posting.Posting) string { return p.Account })

	totals := map[string]decimal.Decimal{
		"taxable":      decimal.Zero,
		"tax_deferred": decimal.Zero,
		"tax_exempt":   decimal.Zero,
	}
	counts := map[string]int{}
	grandTotal := decimal.Zero

	for acc, ps := range byAcc {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		bal := accounting.CurrentBalance(ps)
		if !bal.GreaterThan(decimal.Zero) {
			continue
		}
		w := resolveAccountTaxWrapper(acc)
		totals[w] = totals[w].Add(bal)
		counts[w]++
		grandTotal = grandTotal.Add(bal)
	}

	if !grandTotal.GreaterThan(decimal.Zero) {
		return []AssetLocationSummary{}
	}

	order := []struct {
		key   string
		label string
	}{
		{"taxable", "Taxable"},
		{"tax_deferred", "Tax-Deferred (EPF / NPS / 401k)"},
		{"tax_exempt", "Tax-Exempt (PPF / Roth / ISA)"},
	}
	res := make([]AssetLocationSummary, 0, len(order))
	for _, o := range order {
		amt := totals[o.key]
		if amt.IsZero() && counts[o.key] == 0 {
			continue
		}
		pct := amt.Div(grandTotal).Mul(decimal.NewFromInt(100)).Round(1)
		res = append(res, AssetLocationSummary{
			Wrapper:      o.key,
			Label:        o.label,
			Amount:       amt.Round(2),
			Percentage:   pct,
			AccountCount: counts[o.key],
		})
	}
	return res
}
