package service

import (
	"fmt"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/cache"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/ananthakumaran/paisa/internal/xirr"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// buildXIRRCashflows constructs the cashflow slice used by both XIRR and
// WarmXIRRCache so the two functions stay consistent.
// BuildXIRRCashflowsAt constructs the dated cashflow slice used for XIRR as of `asOfDate`.
func BuildXIRRCashflowsAt(db *gorm.DB, ps []posting.Posting, asOfDate time.Time) []xirr.Cashflow {
	return buildXIRRCashflowsAt(db, ps, asOfDate)
}

// BuildXIRRCashflowsInCurrencyAt constructs the dated cashflow slice used for XIRR in `currency` as of `asOfDate`.
func BuildXIRRCashflowsInCurrencyAt(db *gorm.DB, ps []posting.Posting, currency string, asOfDate time.Time) []xirr.Cashflow {
	dc := config.DefaultCurrency()
	if currency == "" || currency == dc {
		return buildXIRRCashflowsAt(db, ps, asOfDate)
	}
	return buildXIRRCashflowsInCurrencyAt(db, ps, currency, asOfDate)
}

func buildXIRRCashflows(db *gorm.DB, ps []posting.Posting) []xirr.Cashflow {
	return buildXIRRCashflowsAt(db, ps, utils.EndOfToday())
}

func buildXIRRCashflowsWithValue(
	db *gorm.DB,
	ps []posting.Posting,
	asOfDate time.Time,
	postingVal func(posting.Posting) decimal.Decimal,
	terminalVal func(posting.Posting) decimal.Decimal,
) []xirr.Cashflow {
	terminalDate := utils.ToDate(asOfDate)
	dc := config.DefaultCurrency()
	netUnits := make(map[string]decimal.Decimal)
	byCommodity := make(map[string]decimal.Decimal)
	for _, p := range ps {
		if IsCapitalGains(p) || IsInvestmentIncome(p) {
			continue
		}
		netUnits[p.Commodity] = netUnits[p.Commodity].Add(p.Quantity)
		byCommodity[p.Commodity] = byCommodity[p.Commodity].Add(terminalVal(p))
	}
	marketAmount := decimal.Zero
	for commodity, val := range byCommodity {
		// Closed non-default-currency positions (0 net units) have 0 terminal value,
		// even when no price entry exists in the prices table.
		if commodity != dc && netUnits[commodity].IsZero() {
			continue
		}
		marketAmount = marketAmount.Add(val)
	}
	cashflows := lo.Reverse(lo.Map(ps, func(p posting.Posting, _ int) xirr.Cashflow {
		if IsInterest(db, p) || IsInterestRepayment(db, p) {
			return xirr.Cashflow{Date: p.Date, Amount: 0}
		}
		return xirr.Cashflow{Date: p.Date, Amount: postingVal(p).Neg().Round(4).InexactFloat64()}
	}))
	cashflows = append(cashflows, xirr.Cashflow{Date: terminalDate, Amount: marketAmount.Round(4).InexactFloat64()})
	sort.SliceStable(cashflows, func(i, j int) bool {
		if !cashflows[i].Date.Equal(cashflows[j].Date) {
			return cashflows[i].Date.Before(cashflows[j].Date)
		}
		return cashflows[i].Amount < cashflows[j].Amount
	})
	return cashflows
}

func postingTerminalMarketAmount(db *gorm.DB, p posting.Posting, asOfDate time.Time) decimal.Decimal {
	if !p.MarketAmount.IsZero() {
		return p.MarketAmount
	}
	return GetMarketPrice(db, p, asOfDate)
}

func buildXIRRCashflowsAt(db *gorm.DB, ps []posting.Posting, asOfDate time.Time) []xirr.Cashflow {
	return buildXIRRCashflowsWithValue(
		db,
		ps,
		asOfDate,
		func(p posting.Posting) decimal.Decimal { return GetMarketPrice(db, p, p.Date) },
		func(p posting.Posting) decimal.Decimal { return postingTerminalMarketAmount(db, p, asOfDate) },
	)
}

func buildXIRRCashflowsInCurrencyAt(db *gorm.DB, ps []posting.Posting, currency string, asOfDate time.Time) []xirr.Cashflow {
	dc := config.DefaultCurrency()
	asOfRate, hasAsOfRate := GetRate(db, currency, dc, asOfDate)
	return buildXIRRCashflowsWithValue(
		db,
		ps,
		asOfDate,
		func(p posting.Posting) decimal.Decimal {
			if p.Commodity == currency {
				return p.Quantity
			}
			if rate, ok := GetRate(db, currency, dc, p.Date); ok && rate.GreaterThan(decimal.Zero) {
				return GetMarketPrice(db, p, p.Date).Div(rate)
			}
			if nativePrice, nativeQuote, ok := GetNativeUnitPrice(db, p.Commodity, p.Date); ok && nativeQuote == currency && !nativePrice.IsZero() {
				return p.Quantity.Mul(nativePrice)
			}
			return decimal.Zero
		},
		func(p posting.Posting) decimal.Decimal {
			if p.Commodity == currency {
				return p.Quantity
			}
			if nativePrice, nativeQuote, ok := GetNativeUnitPrice(db, p.Commodity, asOfDate); ok && nativeQuote == currency && !nativePrice.IsZero() {
				return p.Quantity.Mul(nativePrice)
			}
			if hasAsOfRate && asOfRate.GreaterThan(decimal.Zero) {
				return postingTerminalMarketAmount(db, p, asOfDate).Div(asOfRate)
			}
			return decimal.Zero
		},
	)
}

// AssetCurrency returns the common denomination currency of ps as of asOfDate,
// falling back to the configured default currency when holdings span multiple
// currencies or are denominated in the default currency.
func AssetCurrency(db *gorm.DB, ps []posting.Posting, asOfDate time.Time) string {
	dc := config.DefaultCurrency()
	currencies := make(map[string]struct{})
	incomeCurrencies := make(map[string]struct{})
	for _, p := range ps {
		if IsCapitalGains(p) || IsInvestmentIncome(p) {
			if p.Commodity != "" && p.Commodity != dc {
				if IsForeignCurrency(p.Commodity) {
					incomeCurrencies[p.Commodity] = struct{}{}
				} else if _, ok := GetRate(db, p.Commodity, dc, p.Date); ok {
					incomeCurrencies[p.Commodity] = struct{}{}
				}
			}
			continue
		}
		curr := dc
		if IsForeignCurrency(p.Commodity) {
			curr = p.Commodity
		} else if p.Commodity != "" && p.Commodity != dc {
			if _, nativeQuote, ok := GetNativeUnitPrice(db, p.Commodity, asOfDate); ok && nativeQuote != "" {
				curr = nativeQuote
			}
		}
		if curr != "" {
			currencies[curr] = struct{}{}
		}
	}
	if len(currencies) == 1 {
		for c := range currencies {
			if c != dc {
				return c
			}
		}
	}
	if len(currencies) <= 1 && len(incomeCurrencies) == 1 {
		for c := range incomeCurrencies {
			return c
		}
	}
	return dc
}

func XIRR(db *gorm.DB, ps []posting.Posting) decimal.Decimal {
	return XIRRAsOf(db, ps, utils.EndOfToday())
}

func XIRRAsOf(db *gorm.DB, ps []posting.Posting, asOfDate time.Time) decimal.Decimal {
	cashflows := buildXIRRCashflowsAt(db, ps, asOfDate)
	return cache.Lookup(db, cashflows, func() decimal.Decimal {
		return xirr.XIRR(cashflows)
	})
}

// XIRRInCurrencyAsOf computes XIRR with all cashflows and terminal market value
// expressed in currency (typically the holding's native asset currency).
func XIRRInCurrencyAsOf(db *gorm.DB, ps []posting.Posting, currency string, asOfDate time.Time) decimal.Decimal {
	dc := config.DefaultCurrency()
	if currency == "" || currency == dc {
		return XIRRAsOf(db, ps, asOfDate)
	}
	cashflows := buildXIRRCashflowsInCurrencyAt(db, ps, currency, asOfDate)
	return cache.Lookup(db, cashflows, func() decimal.Decimal {
		return xirr.XIRR(cashflows)
	})
}

func APR(db *gorm.DB, ps []posting.Posting) decimal.Decimal {
	return APRAsOf(db, ps, utils.EndOfToday())
}

func APRAsOf(db *gorm.DB, ps []posting.Posting, asOfDate time.Time) decimal.Decimal {
	terminalDate := utils.ToDate(asOfDate)
	marketAmount := utils.SumBy(ps, func(p posting.Posting) decimal.Decimal {
		return postingTerminalMarketAmount(db, p, asOfDate)
	})
	cashflows := lo.Map(ps, func(p posting.Posting, _ int) xirr.Cashflow {
		return xirr.Cashflow{Date: p.Date, Amount: GetMarketPrice(db, p, p.Date).Round(4).InexactFloat64()}
	})
	cashflows = append(cashflows, xirr.Cashflow{Date: terminalDate, Amount: marketAmount.Neg().Round(4).InexactFloat64()})
	sort.SliceStable(cashflows, func(i, j int) bool {
		if !cashflows[i].Date.Equal(cashflows[j].Date) {
			return cashflows[i].Date.Before(cashflows[j].Date)
		}
		return cashflows[i].Amount < cashflows[j].Amount
	})

	return cache.Lookup(db, cashflows, func() decimal.Decimal {
		return xirr.XIRR(cashflows)
	})
}

// WarmXIRRCache pre-computes XIRR for every investment account and stores the
// results in the SQLite computation cache so that subsequent API calls are
// served from cache rather than recomputing the expensive Newton-Raphson
// iteration on each request.
//
// It returns a (possibly empty) slice of human-readable diagnostic messages –
// one entry per account whose XIRR calculation did not converge.  Callers
// (e.g. the background sync job) can surface these as job Details so operators
// can identify data problems without having to inspect server logs.
func WarmXIRRCache(db *gorm.DB) []string {
	postings := query.Init(db).Like(
		"Assets:%",
		"Income:CapitalGains:%",
	).NotAccountPrefix("Assets:Checking").All()
	postings = PopulateMarketPrice(db, postings)

	byAccount := lo.GroupBy(postings, func(p posting.Posting) string {
		if IsCapitalGains(p) {
			return CapitalGainsSourceAccount(p.Account)
		}
		return p.Account
	})

	// Process accounts in a deterministic order so the warnings slice is stable
	// across runs.
	accounts := make([]string, 0, len(byAccount))
	for account := range byAccount {
		if utils.IsCheckingAccount(account) || utils.IsInactiveAccount(account) {
			continue
		}
		accounts = append(accounts, account)
	}
	sort.Strings(accounts)

	var warnings []string
	for _, account := range accounts {
		ps := byAccount[account]
		cashflows := buildXIRRCashflows(db, ps)

		// Use cache.Lookup with a closure so that:
		//   (a) if the result is already cached the value is returned as-is, and
		//   (b) if not yet cached we call XIRRWithConvergence so we can detect
		//       convergence failures and still populate the cache in one pass.
		var didNotConverge bool
		_ = cache.Lookup(db, cashflows, func() decimal.Decimal {
			result, ok := xirr.XIRRWithConvergence(cashflows)
			if !ok {
				didNotConverge = true
			}
			return result
		})

		if didNotConverge {
			warnings = append(warnings, fmt.Sprintf("XIRR did not converge for account: %s", account))
		}

		// Also warm native asset-currency XIRR when applicable.
		asOf := utils.EndOfToday()
		if assetCurr := AssetCurrency(db, ps, asOf); assetCurr != "" && assetCurr != config.DefaultCurrency() {
			_ = XIRRInCurrencyAsOf(db, ps, assetCurr, asOf)
		}
	}

	// Also warm portfolio-wide XIRR (used by Dashboard / Net Worth) so it hits cache on first load.
	var portfolioPostings []posting.Posting
	for _, account := range accounts {
		portfolioPostings = append(portfolioPostings, byAccount[account]...)
	}
	if len(portfolioPostings) > 0 {
		portfolioCashflows := buildXIRRCashflows(db, portfolioPostings)
		_ = cache.Lookup(db, portfolioCashflows, func() decimal.Decimal {
			return xirr.XIRR(portfolioCashflows)
		})
	}

	return warnings
}

// MarketValueInCurrencyAt computes the total market value of postings as of asOfDate
// in targetCurrency (or default currency when targetCurrency is empty/default).
func MarketValueInCurrencyAt(db *gorm.DB, ps []posting.Posting, targetCurrency string, asOfDate time.Time) decimal.Decimal {
	dc := config.DefaultCurrency()
	endOfDay := utils.EndOfDay(asOfDate)
	netUnits := make(map[string]decimal.Decimal)
	byCommodity := make(map[string]decimal.Decimal)

	var asOfRate decimal.Decimal
	var hasAsOfRate bool
	if targetCurrency != "" && targetCurrency != dc {
		asOfRate, hasAsOfRate = GetRate(db, targetCurrency, dc, endOfDay)
	}

	for _, p := range ps {
		if utils.ToDate(p.Date).After(utils.ToDate(asOfDate)) {
			continue
		}
		if IsCapitalGains(p) || IsInvestmentIncome(p) {
			continue
		}
		netUnits[p.Commodity] = netUnits[p.Commodity].Add(p.Quantity)
		var val decimal.Decimal
		if targetCurrency == "" || targetCurrency == dc {
			val = GetMarketPrice(db, p, endOfDay)
		} else if p.Commodity == targetCurrency {
			val = p.Quantity
		} else if nativePrice, nativeQuote, ok := GetNativeUnitPrice(db, p.Commodity, endOfDay); ok && nativeQuote == targetCurrency && !nativePrice.IsZero() {
			val = p.Quantity.Mul(nativePrice)
		} else if hasAsOfRate && asOfRate.GreaterThan(decimal.Zero) {
			val = GetMarketPrice(db, p, endOfDay).Div(asOfRate)
		}
		byCommodity[p.Commodity] = byCommodity[p.Commodity].Add(val)
	}

	total := decimal.Zero
	for commodity, val := range byCommodity {
		if commodity != dc && netUnits[commodity].Abs().LessThanOrEqual(decimal.NewFromFloat(0.0001)) {
			continue
		}
		total = total.Add(val)
	}
	return total
}

// XIRRForRangeAt computes annualized XIRR over [startDate, asOfDate] in targetCurrency,
// treating the portfolio/holding market value on startDate as the opening investment.
func XIRRForRangeAt(db *gorm.DB, ps []posting.Posting, startDate, asOfDate time.Time, targetCurrency string) decimal.Decimal {
	sDate := utils.ToDate(startDate)
	eDate := utils.ToDate(asOfDate)
	if !sDate.Before(eDate) || len(ps) == 0 {
		return decimal.Zero
	}

	dc := config.DefaultCurrency()
	useDefault := targetCurrency == "" || targetCurrency == dc

	var beforeOrOnStart []posting.Posting
	var inRange []posting.Posting
	for _, p := range ps {
		d := utils.ToDate(p.Date)
		if d.After(eDate) {
			continue
		}
		if !d.After(sDate) {
			beforeOrOnStart = append(beforeOrOnStart, p)
		} else {
			inRange = append(inRange, p)
		}
	}

	if len(beforeOrOnStart) == 0 {
		if len(inRange) == 0 {
			return decimal.Zero
		}
		return XIRRInCurrencyAsOf(db, inRange, targetCurrency, asOfDate)
	}

	openingVal := MarketValueInCurrencyAt(db, beforeOrOnStart, targetCurrency, sDate)
	endVal := MarketValueInCurrencyAt(db, ps, targetCurrency, eDate)

	cashflows := make([]xirr.Cashflow, 0, len(inRange)+2)
	if openingVal.GreaterThan(decimal.Zero) {
		cashflows = append(cashflows, xirr.Cashflow{
			Date:   sDate,
			Amount: openingVal.Neg().Round(4).InexactFloat64(),
		})
	}

	for _, p := range inRange {
		if IsCapitalGains(p) || IsInvestmentIncome(p) {
			continue
		}
		if IsInterest(db, p) || IsInterestRepayment(db, p) {
			continue
		}
		var flow decimal.Decimal
		if useDefault {
			flow = GetMarketPrice(db, p, p.Date)
		} else if p.Commodity == targetCurrency {
			flow = p.Quantity
		} else if rate, ok := GetRate(db, targetCurrency, dc, p.Date); ok && rate.GreaterThan(decimal.Zero) {
			flow = GetMarketPrice(db, p, p.Date).Div(rate)
		} else if nativePrice, nativeQuote, ok := GetNativeUnitPrice(db, p.Commodity, p.Date); ok && nativeQuote == targetCurrency && !nativePrice.IsZero() {
			flow = p.Quantity.Mul(nativePrice)
		}
		if !flow.IsZero() {
			cashflows = append(cashflows, xirr.Cashflow{
				Date:   utils.ToDate(p.Date),
				Amount: flow.Neg().Round(4).InexactFloat64(),
			})
		}
	}

	cashflows = append(cashflows, xirr.Cashflow{
		Date:   eDate,
		Amount: endVal.Round(4).InexactFloat64(),
	})

	if len(cashflows) < 2 {
		return decimal.Zero
	}
	res, ok := xirr.XIRRWithConvergence(cashflows)
	if !ok {
		return decimal.Zero
	}
	return res.Round(2)
}
