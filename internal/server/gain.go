package server

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Gain struct {
	Account           string               `json:"account"`
	Networth          Networth             `json:"networth"`
	XIRR              decimal.Decimal      `json:"xirr"`
	AssetXIRR         decimal.Decimal      `json:"asset_xirr"`
	AssetCurrency     string               `json:"asset_currency,omitempty"`
	TWR               decimal.Decimal      `json:"twr"`
	Postings          []posting.Posting    `json:"postings"`
	IncomeReceived    decimal.Decimal      `json:"income_received"`
	PriceAppreciation decimal.Decimal      `json:"price_appreciation"`
	AssetReturn       decimal.Decimal      `json:"asset_return"`
	FXReturn          decimal.Decimal      `json:"fx_return"`
	TotalReturn       decimal.Decimal      `json:"total_return"`
	TTMYield          decimal.Decimal      `json:"ttm_yield"`
	Benchmark         *BenchmarkComparison `json:"benchmark,omitempty"`
	Risk              *RiskMetrics         `json:"risk,omitempty"`
}

type AccountGain struct {
	Account           string               `json:"account"`
	NetworthTimeline  []Networth           `json:"networthTimeline"`
	XIRR              decimal.Decimal      `json:"xirr"`
	AssetXIRR         decimal.Decimal      `json:"asset_xirr"`
	AssetCurrency     string               `json:"asset_currency,omitempty"`
	TWR               decimal.Decimal      `json:"twr"`
	Postings          []posting.Posting    `json:"postings"`
	IncomeReceived    decimal.Decimal      `json:"income_received"`
	PriceAppreciation decimal.Decimal      `json:"price_appreciation"`
	AssetReturn       decimal.Decimal      `json:"asset_return"`
	FXReturn          decimal.Decimal      `json:"fx_return"`
	TotalReturn       decimal.Decimal      `json:"total_return"`
	TTMYield          decimal.Decimal      `json:"ttm_yield"`
	Benchmark         *BenchmarkComparison `json:"benchmark,omitempty"`
	Risk              *RiskMetrics         `json:"risk,omitempty"`
}

func GetGain(db *gorm.DB) gin.H {
	return GetGainAsOf(db, utils.ToDate(utils.Now()))
}

func GetGainAsOf(db *gorm.DB, asOfDate time.Time, benchmarkOpt ...string) gin.H {
	benchmark := ""
	if len(benchmarkOpt) > 0 {
		benchmark = strings.TrimSpace(benchmarkOpt[0])
	}
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%", "Income:CapitalGains:%").NotAccountPrefix("Assets:Checking").All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string {
		if service.IsCapitalGains(p) {
			return service.CapitalGainsSourceAccount(p.Account)
		}
		return p.Account
	})
	var gains []Gain
	var includedPostings []posting.Posting

	type incomeSums struct {
		total      decimal.Decimal
		ttm        decimal.Decimal
		reinvested decimal.Decimal
	}
	resolveAllIncome := func(holdingMap map[string][]posting.Posting) map[string]incomeSums {
		incomePostings := query.Init(db).UntilDate(asOfDate).Like(investmentIncomeLikePatterns()...).All()
		ttmStart := trailing12MonthsStart(asOfDate)
		incomeByAccount := make(map[string]incomeSums)
		activeHoldings := make([]string, 0, len(holdingMap))
		for _, acc := range utils.SortedKeys(holdingMap) {
			if utils.IsCheckingAccount(acc) || utils.IsInactiveAccount(acc) {
				continue
			}
			activeHoldings = append(activeHoldings, acc)
		}
		txHoldings := make(map[string][]string)
		interestTxAccounts := make(map[string]map[string]bool)
		for _, acc := range activeHoldings {
			for _, p := range holdingMap[acc] {
				if p.TransactionID != "" {
					txHoldings[p.TransactionID] = append(txHoldings[p.TransactionID], acc)
					if (service.IsInterest(db, p) || service.IsInterestRepayment(db, p)) && p.Amount.GreaterThan(decimal.Zero) {
						if interestTxAccounts[acc] == nil {
							interestTxAccounts[acc] = make(map[string]bool)
						}
						interestTxAccounts[acc][p.TransactionID] = true
					}
				}
			}
		}
		resolveIncomeHolding := func(p posting.Posting) string {
			mapped := investmentIncomeHoldingAccount(p.Account)
			if _, ok := holdingMap[mapped]; ok {
				return mapped
			}
			// Match sub-accounts under a holding (e.g. Income:Dividend:Equity:AAPL:2024 -> Assets:Equity:AAPL)
			bestPrefix := ""
			for _, h := range activeHoldings {
				if strings.HasPrefix(mapped, h+":") && len(h) > len(bestPrefix) {
					bestPrefix = h
				}
			}
			if bestPrefix != "" {
				return bestPrefix
			}
			// Match unique suffix (e.g. Income:Dividend:AAPL -> Assets:Equity:AAPL)
			if strings.HasPrefix(mapped, "Assets:") {
				suffix := ":" + strings.TrimPrefix(mapped, "Assets:")
				var suffixMatches []string
				for _, h := range activeHoldings {
					if strings.HasSuffix(h, suffix) {
						suffixMatches = append(suffixMatches, h)
					}
				}
				if len(suffixMatches) == 1 {
					return suffixMatches[0]
				}
			}
			// Fallback for generic Income:Dividend / Income:Interest in the same transaction as a single holding
			if len(strings.Split(p.Account, ":")) < 3 && p.TransactionID != "" {
				candidates := lo.Uniq(txHoldings[p.TransactionID])
				if len(candidates) == 1 {
					return candidates[0]
				}
			}
			return mapped
		}
		for _, p := range incomePostings {
			acc := resolveIncomeHolding(p)
			amount := p.Amount.Neg()
			sums := incomeByAccount[acc]
			sums.total = sums.total.Add(amount)
			if !p.Date.Before(ttmStart) {
				sums.ttm = sums.ttm.Add(amount)
			}
			if p.TransactionID != "" && interestTxAccounts[acc][p.TransactionID] {
				sums.reinvested = sums.reinvested.Add(amount)
			}
			incomeByAccount[acc] = sums
		}
		return incomeByAccount
	}
	incomeByAccount := resolveAllIncome(byAccount)

	for _, account := range utils.SortedKeys(byAccount) {
		if utils.IsCheckingAccount(account) || utils.IsInactiveAccount(account) {
			continue
		}
		ps := byAccount[account]
		includedPostings = append(includedPostings, ps...)
		timeline := computeNetworthTimeline(db, ps, true, asOfDate)
		networth := Networth{}
		if len(timeline) > 0 {
			networth = timeline[len(timeline)-1]
		} else {
			networth = computeNetworthAsOf(db, ps, asOfDate)
		}
		sums := incomeByAccount[account]
		incomeReceived, ttmIncome, reinvestedIncome := sums.total, sums.ttm, sums.reinvested
		ttmYield := decimal.Zero
		if networth.BalanceAmount.GreaterThan(decimal.Zero) {
			ttmYield = ttmIncome.Div(networth.BalanceAmount).Mul(decimal.NewFromInt(100))
		}
		priceAppreciation := networth.GainAmount
		// Reinvested interest is already included in networth.GainAmount; avoid double counting it in TotalReturn.
		totalReturn := priceAppreciation.Add(incomeReceived.Sub(reinvestedIncome))
		xirrVal := service.XIRRAsOf(db, ps, asOfDate)
		assetCurrency := service.AssetCurrency(db, ps, asOfDate)
		assetXIRR := xirrVal
		if assetCurrency != "" && assetCurrency != config.DefaultCurrency() {
			assetXIRR = service.XIRRInCurrencyAsOf(db, ps, assetCurrency, asOfDate)
		}
		twrVal := computeTWR(timeline)
		riskMetrics := computeRiskMetrics(timeline, 6.0)
		var benchComp *BenchmarkComparison
		if benchmark != "" {
			benchComp = computeBenchmarkPME(db, ps, xirrVal, timeline, benchmark, asOfDate, false)
		}
		gains = append(gains, Gain{
			Account:           account,
			XIRR:              xirrVal,
			AssetXIRR:         assetXIRR,
			AssetCurrency:     assetCurrency,
			TWR:               twrVal,
			Networth:          networth,
			Postings:          ps,
			IncomeReceived:    incomeReceived,
			PriceAppreciation: priceAppreciation,
			AssetReturn:       networth.InvestmentReturn,
			FXReturn:          networth.FXImpact,
			TotalReturn:       totalReturn,
			TTMYield:          ttmYield,
			Benchmark:         benchComp,
			Risk:              riskMetrics,
		})
	}

	res := gin.H{"gain_breakdown": gains}
	if len(includedPostings) > 0 {
		sort.SliceStable(includedPostings, func(i, j int) bool {
			if !includedPostings[i].Date.Equal(includedPostings[j].Date) {
				return includedPostings[i].Date.Before(includedPostings[j].Date)
			}
			return includedPostings[i].ID < includedPostings[j].ID
		})
		portfolioTimeline := computeNetworthTimeline(db, includedPostings, false, asOfDate)
		if pRisk := computeRiskMetrics(portfolioTimeline, 6.0); pRisk != nil {
			res["portfolio_risk"] = pRisk
		}
		if benchmark != "" {
			portfolioXIRR := service.XIRRAsOf(db, includedPostings, asOfDate)
			if pBench := computeBenchmarkPME(db, includedPostings, portfolioXIRR, portfolioTimeline, benchmark, asOfDate, false); pBench != nil {
				res["portfolio_benchmark"] = pBench
			}
		}
	}
	return res
}

func GetAccountGain(db *gorm.DB, account string, asOfDate time.Time, benchmarkOpt ...string) gin.H {
	benchmark := ""
	if len(benchmarkOpt) > 0 {
		benchmark = strings.TrimSpace(benchmarkOpt[0])
	}
	capitalGainsAccount := strings.Replace(account, "Assets", "Income:CapitalGains", 1)
	postings := query.Init(db).UntilDate(asOfDate).AccountPrefix(account, capitalGainsAccount).All()
	sort.Slice(postings, func(i, j int) bool {
		if postings[i].Date.Equal(postings[j].Date) {
			return postings[i].Amount.GreaterThan(postings[j].Amount)
		}
		return postings[i].Date.Before(postings[j].Date)
	})
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	networthTimeline := computeNetworthTimeline(db, postings, accounting.IsLeafAccount(db, account), asOfDate)
	networth := Networth{}
	if len(networthTimeline) > 0 {
		networth = networthTimeline[len(networthTimeline)-1]
	}
	incomeReceived, ttmIncome, reinvestedIncome := computeInvestmentIncomeForAccount(db, account, asOfDate)
	ttmYield := decimal.Zero
	if networth.BalanceAmount.GreaterThan(decimal.Zero) {
		ttmYield = ttmIncome.Div(networth.BalanceAmount).Mul(decimal.NewFromInt(100))
	}
	priceAppreciation := networth.GainAmount
	totalReturn := priceAppreciation.Add(incomeReceived.Sub(reinvestedIncome))
	xirrVal := service.XIRRAsOf(db, postings, asOfDate)
	assetCurrency := service.AssetCurrency(db, postings, asOfDate)
	assetXIRR := xirrVal
	if assetCurrency != "" && assetCurrency != config.DefaultCurrency() {
		assetXIRR = service.XIRRInCurrencyAsOf(db, postings, assetCurrency, asOfDate)
	}
	twrVal := computeTWR(networthTimeline)
	riskMetrics := computeRiskMetrics(networthTimeline, 6.0)
	var benchComp *BenchmarkComparison
	if benchmark != "" {
		benchComp = computeBenchmarkPME(db, postings, xirrVal, networthTimeline, benchmark, asOfDate, true)
	}
	gain := AccountGain{
		Account:           account,
		XIRR:              xirrVal,
		AssetXIRR:         assetXIRR,
		AssetCurrency:     assetCurrency,
		TWR:               twrVal,
		NetworthTimeline:  networthTimeline,
		Postings:          postings,
		IncomeReceived:    incomeReceived,
		PriceAppreciation: priceAppreciation,
		AssetReturn:       networth.InvestmentReturn,
		FXReturn:          networth.FXImpact,
		TotalReturn:       totalReturn,
		TTMYield:          ttmYield,
		Benchmark:         benchComp,
		Risk:              riskMetrics,
	}

	commodities := lo.Uniq(lo.Map(postings, func(p posting.Posting, _ int) string { return p.Commodity }))
	var portfolio_groups PortfolioAllocationGroups
	portfolio_groups = GetAccountPortfolioAllocationAsOf(db, account, asOfDate)
	if !(len(commodities) > 0 && len(portfolio_groups.Commomdities) == len(commodities)) {
		portfolio_groups = PortfolioAllocationGroups{Commomdities: []string{}, NameAndSecurityType: []PortfolioAggregate{}, SecurityType: []PortfolioAggregate{}, Rating: []PortfolioAggregate{}, Industry: []PortfolioAggregate{}}
	}

	assetBreakdown := assets.ComputeBreakdownAt(db, postings, false, account, asOfDate)
	lots := computeHoldingLots(db, account, postings, asOfDate)

	return gin.H{
		"gain_timeline_breakdown": gain,
		"portfolio_allocation":    portfolio_groups,
		"asset_breakdown":         assetBreakdown,
		"lots":                    lots,
	}
}

func computeInvestmentIncomeForAccount(db *gorm.DB, account string, asOfDate time.Time) (decimal.Decimal, decimal.Decimal, decimal.Decimal) {
	assetPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%", "Income:CapitalGains:%").NotAccountPrefix("Assets:Checking").All()
	byAccount := lo.GroupBy(assetPostings, func(p posting.Posting) string {
		if service.IsCapitalGains(p) {
			return service.CapitalGainsSourceAccount(p.Account)
		}
		return p.Account
	})
	activeHoldings := make([]string, 0, len(byAccount))
	for _, acc := range utils.SortedKeys(byAccount) {
		if utils.IsCheckingAccount(acc) || utils.IsInactiveAccount(acc) {
			continue
		}
		activeHoldings = append(activeHoldings, acc)
	}
	txHoldings := make(map[string][]string)
	interestTxForAccount := make(map[string]bool)
	for _, acc := range activeHoldings {
		for _, p := range byAccount[acc] {
			if p.TransactionID != "" {
				txHoldings[p.TransactionID] = append(txHoldings[p.TransactionID], acc)
				if acc == account && (service.IsInterest(db, p) || service.IsInterestRepayment(db, p)) && p.Amount.GreaterThan(decimal.Zero) {
					interestTxForAccount[p.TransactionID] = true
				}
			}
		}
	}

	incomePostings := query.Init(db).UntilDate(asOfDate).Like(investmentIncomeLikePatterns()...).All()
	ttmStart := trailing12MonthsStart(asOfDate)
	total := decimal.Zero
	ttm := decimal.Zero
	reinvested := decimal.Zero
	for _, p := range incomePostings {
		mapped := investmentIncomeHoldingAccount(p.Account)
		resolved := mapped
		if _, ok := byAccount[mapped]; !ok {
			bestPrefix := ""
			for _, h := range activeHoldings {
				if strings.HasPrefix(mapped, h+":") && len(h) > len(bestPrefix) {
					bestPrefix = h
				}
			}
			if bestPrefix != "" {
				resolved = bestPrefix
			} else if strings.HasPrefix(mapped, "Assets:") {
				suffix := ":" + strings.TrimPrefix(mapped, "Assets:")
				var suffixMatches []string
				for _, h := range activeHoldings {
					if strings.HasSuffix(h, suffix) {
						suffixMatches = append(suffixMatches, h)
					}
				}
				if len(suffixMatches) == 1 {
					resolved = suffixMatches[0]
				}
			}
			if resolved == mapped && len(strings.Split(p.Account, ":")) < 3 && p.TransactionID != "" {
				candidates := lo.Uniq(txHoldings[p.TransactionID])
				if len(candidates) == 1 {
					resolved = candidates[0]
				}
			}
		}
		if resolved != account {
			continue
		}
		amount := p.Amount.Neg()
		total = total.Add(amount)
		if !p.Date.Before(ttmStart) {
			ttm = ttm.Add(amount)
		}
		if p.TransactionID != "" && interestTxForAccount[p.TransactionID] {
			reinvested = reinvested.Add(amount)
		}
	}
	return total, ttm, reinvested
}
