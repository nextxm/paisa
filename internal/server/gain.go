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

type AssetCurrencyMetrics struct {
	InvestmentAmount  decimal.Decimal `json:"investmentAmount"`
	WithdrawalAmount  decimal.Decimal `json:"withdrawalAmount"`
	MarketAmount      decimal.Decimal `json:"marketAmount"`
	GainAmount        decimal.Decimal `json:"gainAmount"`
	PriceAppreciation decimal.Decimal `json:"price_appreciation"`
	AssetReturn       decimal.Decimal `json:"asset_return"`
	IncomeReceived    decimal.Decimal `json:"income_received"`
	TotalReturn       decimal.Decimal `json:"total_return"`
	TTMYield          decimal.Decimal `json:"ttm_yield"`
	TWR               decimal.Decimal `json:"twr"`
}

type Gain struct {
	Account           string                `json:"account"`
	Networth          Networth              `json:"networth"`
	XIRR              decimal.Decimal       `json:"xirr"`
	AssetXIRR         decimal.Decimal       `json:"asset_xirr"`
	AssetCurrency     string                `json:"asset_currency,omitempty"`
	AssetValues       *AssetCurrencyMetrics `json:"asset_values,omitempty"`
	TWR               decimal.Decimal       `json:"twr"`
	Postings          []posting.Posting     `json:"postings"`
	IncomeReceived    decimal.Decimal       `json:"income_received"`
	PriceAppreciation decimal.Decimal       `json:"price_appreciation"`
	AssetReturn       decimal.Decimal       `json:"asset_return"`
	FXReturn          decimal.Decimal       `json:"fx_return"`
	TotalReturn       decimal.Decimal       `json:"total_return"`
	TTMYield          decimal.Decimal       `json:"ttm_yield"`
	Benchmark         *BenchmarkComparison  `json:"benchmark,omitempty"`
	Risk              *RiskMetrics          `json:"risk,omitempty"`
}

type AccountGain struct {
	Account           string                `json:"account"`
	NetworthTimeline  []Networth            `json:"networthTimeline"`
	XIRR              decimal.Decimal       `json:"xirr"`
	AssetXIRR         decimal.Decimal       `json:"asset_xirr"`
	AssetCurrency     string                `json:"asset_currency,omitempty"`
	AssetValues       *AssetCurrencyMetrics `json:"asset_values,omitempty"`
	TWR               decimal.Decimal       `json:"twr"`
	Postings          []posting.Posting     `json:"postings"`
	IncomeReceived    decimal.Decimal       `json:"income_received"`
	PriceAppreciation decimal.Decimal       `json:"price_appreciation"`
	AssetReturn       decimal.Decimal       `json:"asset_return"`
	FXReturn          decimal.Decimal       `json:"fx_return"`
	TotalReturn       decimal.Decimal       `json:"total_return"`
	TTMYield          decimal.Decimal       `json:"ttm_yield"`
	Benchmark         *BenchmarkComparison  `json:"benchmark,omitempty"`
	Risk              *RiskMetrics          `json:"risk,omitempty"`
}

func GetGain(db *gorm.DB) gin.H {
	return GetGainAsOf(db, utils.ToDate(utils.Now()))
}

func GetGainAsOf(db *gorm.DB, asOfDate time.Time, benchmarkOpt ...string) gin.H {
	return GetGainForRange(db, asOfDate, nil, benchmarkOpt...)
}

// GetGainForRange computes portfolio and per-account gains up to asOfDate, optionally
// including a period-sliced summary starting at startDate.
func GetGainForRange(db *gorm.DB, asOfDate time.Time, startDate *time.Time, benchmarkOpt ...string) gin.H {
	return GetGainWithCurrency(db, asOfDate, startDate, "", benchmarkOpt...)
}

// GetGainWithCurrency computes portfolio and per-account gains up to asOfDate, optionally
// re-denominated into reportCurrency and including a period-sliced summary starting at startDate.
func GetGainWithCurrency(db *gorm.DB, asOfDate time.Time, startDate *time.Time, reportCurrency string, benchmarkOpt ...string) gin.H {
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
		postings   []posting.Posting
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
			sums.postings = append(sums.postings, p)
			incomeByAccount[acc] = sums
		}
		return incomeByAccount
	}
	incomeByAccount := resolveAllIncome(byAccount)
	var waterfallIncome []waterfallIncomeItem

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
		reinvestedTxs := interestTxSet(db, ps)
		for _, ip := range sums.postings {
			if ip.TransactionID != "" && reinvestedTxs[ip.TransactionID] {
				continue
			}
			waterfallIncome = append(waterfallIncome, waterfallIncomeItem{
				Date:   ip.Date,
				Amount: ip.Amount.Neg(),
			})
		}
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
		var assetValues *AssetCurrencyMetrics
		if assetCurrency != "" && assetCurrency != config.DefaultCurrency() {
			assetXIRR = service.XIRRInCurrencyAsOf(db, ps, assetCurrency, asOfDate)
			reinvestedTxs := interestTxSet(db, ps)
			assetValues = computeAssetCurrencyMetrics(db, ps, assetCurrency, asOfDate, sums.postings, func(p posting.Posting) bool {
				return p.TransactionID != "" && reinvestedTxs[p.TransactionID]
			})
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
			AssetValues:       assetValues,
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
		if monthlyReturns := computeMonthlyReturnsHeatmap(portfolioTimeline); len(monthlyReturns) > 0 {
			res["portfolio_monthly_returns"] = monthlyReturns
		}
		if waterfalls := computePerformanceWaterfalls(portfolioTimeline, waterfallIncome, asOfDate); len(waterfalls) > 0 {
			res["portfolio_waterfalls"] = waterfalls
		}
		if startDate != nil {
			if pSummary := computePeriodSummary(portfolioTimeline, waterfallIncome, *startDate, asOfDate); pSummary != nil {
				res["period_summary"] = pSummary
			}
		}
		if benchmark != "" {
			portfolioXIRR := service.XIRRAsOf(db, includedPostings, asOfDate)
			if pBench := computeBenchmarkPME(db, includedPostings, portfolioXIRR, portfolioTimeline, benchmark, asOfDate, false); pBench != nil {
				res["portfolio_benchmark"] = pBench
			}
		}
	}
	if targetCurr := strings.TrimSpace(reportCurrency); targetCurr != "" && targetCurr != config.DefaultCurrency() {
		if rate, ok := service.GetRate(db, targetCurr, config.DefaultCurrency(), utils.EndOfDay(asOfDate)); ok && rate.GreaterThan(decimal.Zero) {
			res["report_currency"] = targetCurr
			for i := range gains {
				gains[i].Networth.InvestmentAmount = gains[i].Networth.InvestmentAmount.Div(rate).Round(2)
				gains[i].Networth.WithdrawalAmount = gains[i].Networth.WithdrawalAmount.Div(rate).Round(2)
				gains[i].Networth.NetInvestmentAmount = gains[i].Networth.NetInvestmentAmount.Div(rate).Round(2)
				gains[i].Networth.BalanceAmount = gains[i].Networth.BalanceAmount.Div(rate).Round(2)
				gains[i].Networth.GainAmount = gains[i].Networth.GainAmount.Div(rate).Round(2)
				gains[i].Networth.InvestmentReturn = gains[i].Networth.InvestmentReturn.Div(rate).Round(2)
				gains[i].Networth.FXImpact = gains[i].Networth.FXImpact.Div(rate).Round(2)
				gains[i].IncomeReceived = gains[i].IncomeReceived.Div(rate).Round(2)
				gains[i].PriceAppreciation = gains[i].PriceAppreciation.Div(rate).Round(2)
				gains[i].AssetReturn = gains[i].AssetReturn.Div(rate).Round(2)
				gains[i].FXReturn = gains[i].FXReturn.Div(rate).Round(2)
				gains[i].TotalReturn = gains[i].TotalReturn.Div(rate).Round(2)
			}
			res["gain_breakdown"] = gains
			if wfs, ok := res["portfolio_waterfalls"].([]PerformanceWaterfallPeriod); ok {
				for i := range wfs {
					wfs[i] = scaleWaterfallByRate(wfs[i], rate)
				}
				res["portfolio_waterfalls"] = wfs
			}
			if ps, ok := res["period_summary"].(*PortfolioPeriodSummary); ok && ps != nil {
				ps.Waterfall = scaleWaterfallByRate(ps.Waterfall, rate)
			}
		}
	}
	return res
}

func scaleWaterfallByRate(wf PerformanceWaterfallPeriod, rate decimal.Decimal) PerformanceWaterfallPeriod {
	wf.StartingValue = wf.StartingValue.Div(rate).Round(2)
	wf.Contributions = wf.Contributions.Div(rate).Round(2)
	wf.Withdrawals = wf.Withdrawals.Div(rate).Round(2)
	wf.NetFlows = wf.NetFlows.Div(rate).Round(2)
	wf.MarketGain = wf.MarketGain.Div(rate).Round(2)
	wf.FXGain = wf.FXGain.Div(rate).Round(2)
	wf.PriceGain = wf.PriceGain.Div(rate).Round(2)
	wf.Income = wf.Income.Div(rate).Round(2)
	wf.TotalReturn = wf.TotalReturn.Div(rate).Round(2)
	wf.EndingValue = wf.EndingValue.Div(rate).Round(2)
	return wf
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
	incomeReceived, ttmIncome, reinvestedIncome, incomePostings := computeInvestmentIncomeForAccount(db, account, asOfDate)
	ttmYield := decimal.Zero
	if networth.BalanceAmount.GreaterThan(decimal.Zero) {
		ttmYield = ttmIncome.Div(networth.BalanceAmount).Mul(decimal.NewFromInt(100))
	}
	priceAppreciation := networth.GainAmount
	totalReturn := priceAppreciation.Add(incomeReceived.Sub(reinvestedIncome))
	xirrVal := service.XIRRAsOf(db, postings, asOfDate)
	assetCurrency := service.AssetCurrency(db, postings, asOfDate)
	assetXIRR := xirrVal
	var assetValues *AssetCurrencyMetrics
	if assetCurrency != "" && assetCurrency != config.DefaultCurrency() {
		assetXIRR = service.XIRRInCurrencyAsOf(db, postings, assetCurrency, asOfDate)
		reinvestedTxs := interestTxSet(db, postings)
		assetValues = computeAssetCurrencyMetrics(db, postings, assetCurrency, asOfDate, incomePostings, func(p posting.Posting) bool {
			return p.TransactionID != "" && reinvestedTxs[p.TransactionID]
		})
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
		AssetValues:       assetValues,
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

func computeInvestmentIncomeForAccount(db *gorm.DB, account string, asOfDate time.Time) (decimal.Decimal, decimal.Decimal, decimal.Decimal, []posting.Posting) {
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
	var matchedPostings []posting.Posting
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
		matchedPostings = append(matchedPostings, p)
	}
	return total, ttm, reinvested, matchedPostings
}

func interestTxSet(db *gorm.DB, ps []posting.Posting) map[string]bool {
	set := make(map[string]bool)
	for _, p := range ps {
		if p.TransactionID != "" && (service.IsInterest(db, p) || service.IsInterestRepayment(db, p)) && p.Amount.GreaterThan(decimal.Zero) {
			set[p.TransactionID] = true
		}
	}
	return set
}

func postingValueInCurrency(db *gorm.DB, p posting.Posting, date time.Time, currency string) decimal.Decimal {
	if p.Commodity == currency {
		return p.Quantity
	}
	dc := config.DefaultCurrency()
	if rate, ok := service.GetRate(db, currency, dc, date); ok && rate.GreaterThan(decimal.Zero) {
		return service.GetMarketPrice(db, p, date).Div(rate)
	}
	if nativePrice, nativeQuote, ok := service.GetNativeUnitPrice(db, p.Commodity, date); ok && nativeQuote == currency && !nativePrice.IsZero() {
		return p.Quantity.Mul(nativePrice)
	}
	return decimal.Zero
}

func computeAssetCurrencyMetrics(
	db *gorm.DB,
	ps []posting.Posting,
	assetCurrency string,
	asOfDate time.Time,
	incomePostings []posting.Posting,
	isReinvested func(posting.Posting) bool,
) *AssetCurrencyMetrics {
	if len(ps) == 0 || assetCurrency == "" {
		return nil
	}
	sorted := make([]posting.Posting, len(ps))
	copy(sorted, ps)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Date.Equal(sorted[j].Date) {
			return sorted[i].Date.Before(sorted[j].Date)
		}
		return sorted[i].ID < sorted[j].ID
	})

	type assetRunningSum struct {
		investment   decimal.Decimal
		withdrawal   decimal.Decimal
		balance      decimal.Decimal
		balanceUnits decimal.Decimal
	}
	dc := config.DefaultCurrency()
	accumulator := make(map[string]assetRunningSum)
	var timeline []Networth
	end := utils.EndOfDay(asOfDate)

	for start := sorted[0].Date; start.Before(end); start = start.AddDate(0, 0, 1) {
		dayEnd := utils.EndOfDay(start)
		for len(sorted) > 0 && !sorted[0].Date.After(dayEnd) {
			p := sorted[0]
			sorted = sorted[1:]
			rs := accumulator[p.Commodity]
			isInterest := service.IsInterest(db, p)
			isInterestRepayment := service.IsInterestRepayment(db, p)
			isStockSplit := service.IsStockSplit(db, p)
			isCapitalGains := service.IsCapitalGains(p)
			isInvestmentIncome := isInvestmentIncomePosting(p)

			if isInterest || isInterestRepayment {
				rs.balance = rs.balance.Add(postingValueInCurrency(db, p, p.Date, assetCurrency))
				if p.Commodity == assetCurrency {
					rs.balanceUnits = rs.balanceUnits.Add(p.Quantity)
				}
			} else if isCapitalGains || isInvestmentIncome {
				rs.withdrawal = rs.withdrawal.Add(postingValueInCurrency(db, p, p.Date, assetCurrency).Neg())
			} else {
				val := postingValueInCurrency(db, p, p.Date, assetCurrency)
				if p.Amount.GreaterThan(decimal.Zero) && !isStockSplit {
					rs.investment = rs.investment.Add(val)
				}
				if p.Amount.LessThan(decimal.Zero) && !isStockSplit {
					rs.withdrawal = rs.withdrawal.Add(val.Neg())
				}
				rs.balance = rs.balance.Add(val)
				rs.balanceUnits = rs.balanceUnits.Add(p.Quantity)
			}
			accumulator[p.Commodity] = rs
		}

		investment, withdrawal, balance := decimal.Zero, decimal.Zero, decimal.Zero
		for commodity, rs := range accumulator {
			investment = investment.Add(rs.investment)
			withdrawal = withdrawal.Add(rs.withdrawal)
			if commodity == assetCurrency {
				balance = balance.Add(rs.balance)
			} else if !rs.balanceUnits.IsZero() {
				if nativePrice, nativeQuote, ok := service.GetNativeUnitPrice(db, commodity, dayEnd); ok && nativeQuote == assetCurrency && !nativePrice.IsZero() {
					balance = balance.Add(rs.balanceUnits.Mul(nativePrice))
				} else if rate, ok := service.GetRate(db, assetCurrency, dc, dayEnd); ok && rate.GreaterThan(decimal.Zero) {
					price := service.GetUnitPrice(db, commodity, dayEnd)
					if !price.Value.Equal(decimal.Zero) {
						balance = balance.Add(rs.balanceUnits.Mul(price.Value).Div(rate))
					} else {
						balance = balance.Add(rs.balance)
					}
				} else {
					balance = balance.Add(rs.balance)
				}
			}
		}

		gain := balance.Add(withdrawal).Sub(investment)
		netInvestment := investment.Sub(withdrawal)
		timeline = append(timeline, Networth{
			Date:                start,
			InvestmentAmount:    investment,
			WithdrawalAmount:    withdrawal,
			GainAmount:          gain,
			Contribution:        netInvestment,
			InvestmentReturn:    gain,
			FXImpact:            decimal.Zero,
			BalanceAmount:       balance,
			NetInvestmentAmount: netInvestment,
		})
		if len(sorted) == 0 && balance.Abs().LessThan(decimal.NewFromFloat(0.01)) {
			break
		}
	}

	var latest Networth
	if len(timeline) > 0 {
		latest = timeline[len(timeline)-1]
	}

	ttmStart := trailing12MonthsStart(asOfDate)
	incomeReceived, ttmIncome, reinvestedIncome := decimal.Zero, decimal.Zero, decimal.Zero
	for _, p := range incomePostings {
		var amt decimal.Decimal
		if p.Commodity == assetCurrency {
			amt = p.Quantity.Neg()
		} else if rate, ok := service.GetRate(db, assetCurrency, dc, p.Date); ok && rate.GreaterThan(decimal.Zero) {
			amt = p.Amount.Neg().Div(rate)
		} else {
			amt = p.Amount.Neg()
		}
		incomeReceived = incomeReceived.Add(amt)
		if !p.Date.Before(ttmStart) {
			ttmIncome = ttmIncome.Add(amt)
		}
		if isReinvested != nil && isReinvested(p) {
			reinvestedIncome = reinvestedIncome.Add(amt)
		}
	}

	ttmYield := decimal.Zero
	if latest.BalanceAmount.GreaterThan(decimal.Zero) {
		ttmYield = ttmIncome.Div(latest.BalanceAmount).Mul(decimal.NewFromInt(100))
	}
	priceAppreciation := latest.GainAmount
	totalReturn := priceAppreciation.Add(incomeReceived.Sub(reinvestedIncome))

	return &AssetCurrencyMetrics{
		InvestmentAmount:  latest.InvestmentAmount,
		WithdrawalAmount:  latest.WithdrawalAmount,
		MarketAmount:      latest.BalanceAmount,
		GainAmount:        latest.GainAmount,
		PriceAppreciation: priceAppreciation,
		AssetReturn:       priceAppreciation,
		IncomeReceived:    incomeReceived,
		TotalReturn:       totalReturn,
		TTMYield:          ttmYield,
		TWR:               computeTWR(timeline),
	}
}
