package drawdown

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type DrawdownBucket struct {
	Name                string                 `json:"name"`
	Accounts            []string               `json:"accounts"`
	AccountGlob         string                 `json:"account_glob"`
	TaxCategory         config.TaxCategoryType `json:"tax_category"`
	OverrideTaxCategory config.TaxCategoryType `json:"override_tax_category"`
	HoldingPeriodMonths int                    `json:"holding_period_months"`
}

type Recommendation struct {
	Account             string                 `json:"account"`
	Commodity           string                 `json:"commodity"`
	TaxCategory         config.TaxCategoryType `json:"tax_category"`
	Units               decimal.Decimal        `json:"units"`
	Amount              decimal.Decimal        `json:"amount"`
	EstimatedTax        taxation.Tax           `json:"estimated_tax"`
	HoldingPeriodDays   int                    `json:"holding_period_days"`
	HoldingPeriodMonths int                    `json:"holding_period_months"`
	PurchaseDate        time.Time              `json:"purchase_date"`
	CurrentUnitPrice    decimal.Decimal        `json:"current_unit_price"`
	EffectiveTaxRate    decimal.Decimal        `json:"effective_tax_rate"`
}

type Analysis struct {
	RequestedAmount   decimal.Decimal  `json:"requested_amount"`
	Recommended       decimal.Decimal  `json:"recommended_amount"`
	RemainingAmount   decimal.Decimal  `json:"remaining_amount"`
	TotalEstimatedTax taxation.Tax     `json:"total_estimated_tax"`
	Recommendations   []Recommendation `json:"recommendations"`
}

type AssetAccount struct {
	Account     string                 `json:"account"`
	TaxCategory config.TaxCategoryType `json:"tax_category"`
}

func Analyze(db *gorm.DB, amount decimal.Decimal, buckets []DrawdownBucket) Analysis {
	analysis := Analysis{
		RequestedAmount: amount,
		RemainingAmount: amount,
		Recommendations: []Recommendation{},
	}
	if !amount.GreaterThan(decimal.Zero) {
		return analysis
	}

	availableLots := collectAvailableLots(db, buckets)
	remaining := amount
	totalTax := taxation.Tax{}
	recommended := decimal.Zero

	for _, lot := range availableLots {
		if !remaining.GreaterThan(decimal.Zero) {
			break
		}

		currentValue := lot.CurrentUnitPrice.Mul(lot.Posting.Quantity)
		if !currentValue.GreaterThan(decimal.Zero) {
			continue
		}

		quantity := lot.Posting.Quantity
		amountToUse := currentValue
		if currentValue.GreaterThan(remaining) {
			quantity = remaining.Div(lot.CurrentUnitPrice)
			amountToUse = remaining
		}

		tax := taxation.EstimateSale(db, lot.Posting, lot.Commodity, quantity, lot.CurrentUnitPrice, lot.PriceDate)
		recommendation := Recommendation{
			Account:             lot.Posting.Account,
			Commodity:           lot.Posting.Commodity,
			TaxCategory:         lot.Commodity.TaxCategory,
			Units:               quantity,
			Amount:              amountToUse.Round(2),
			EstimatedTax:        tax,
			HoldingPeriodDays:   int(lot.PriceDate.Sub(lot.Posting.Date).Hours() / 24),
			HoldingPeriodMonths: monthsBetween(lot.Posting.Date, lot.PriceDate),
			PurchaseDate:        lot.Posting.Date,
			CurrentUnitPrice:    lot.CurrentUnitPrice,
			EffectiveTaxRate:    effectiveTaxRate(tax, amountToUse),
		}

		analysis.Recommendations = append(analysis.Recommendations, recommendation)
		totalTax = taxation.Add(totalTax, tax)
		recommended = recommended.Add(amountToUse)
		remaining = remaining.Sub(amountToUse)
	}

	analysis.Recommended = recommended.Round(2)
	if remaining.GreaterThan(decimal.Zero) {
		analysis.RemainingAmount = remaining.Round(2)
	} else {
		analysis.RemainingAmount = decimal.Zero
	}
	analysis.TotalEstimatedTax = totalTax
	return analysis
}

type availableLot struct {
	Posting          posting.Posting
	Commodity        config.Commodity
	CurrentUnitPrice decimal.Decimal
	PriceDate        time.Time
	SortTaxRate      decimal.Decimal
	SortTaxAmount    decimal.Decimal
	HoldingDays      int
	BucketIndex      int
}

func AvailableAssetAccounts(db *gorm.DB) []string {
	assets := AvailableAssetMetadata(db)
	accounts := make([]string, 0, len(assets))
	for _, asset := range assets {
		accounts = append(accounts, asset.Account)
	}
	return accounts
}

func AvailableAssetMetadata(db *gorm.DB) []AssetAccount {
	grouped := supportedAssetPostingsByAccount(db)
	assets := make([]AssetAccount, 0, len(grouped))
	seen := make(map[string]bool)
	for key, accountLots := range grouped {
		sort.SliceStable(accountLots, func(i, j int) bool {
			if !accountLots[i].Date.Equal(accountLots[j].Date) {
				return accountLots[i].Date.Before(accountLots[j].Date)
			}
			return accountLots[i].ID < accountLots[j].ID
		})
		fifo := accounting.FIFO(accountLots)
		if len(fifo) == 0 {
			continue
		}
		if seen[key.Account] {
			continue
		}
		seen[key.Account] = true
		commodity := c.FindByName(key.Commodity)
		assets = append(assets, AssetAccount{
			Account:     key.Account,
			TaxCategory: commodity.TaxCategory,
		})
	}
	sort.Slice(assets, func(i, j int) bool {
		return assets[i].Account < assets[j].Account
	})
	return assets
}

type accountCommodityKey struct {
	Account   string
	Commodity string
}

func supportedAssetPostingsByAccount(db *gorm.DB) map[accountCommodityKey][]posting.Posting {
	commodities := c.All()
	eligible := make([]config.Commodity, 0, len(commodities))
	for _, commodity := range commodities {
		if isSupportedTaxCategory(commodity.TaxCategory) {
			eligible = append(eligible, commodity)
		}
	}
	if len(eligible) == 0 {
		return map[accountCommodityKey][]posting.Posting{}
	}

	postings := query.Init(db).UntilToday().Like("Assets:%").Commodities(eligible).All()
	grouped := map[accountCommodityKey][]posting.Posting{}
	for _, p := range postings {
		if p.Quantity.IsZero() {
			continue
		}
		key := accountCommodityKey{Account: p.Account, Commodity: p.Commodity}
		grouped[key] = append(grouped[key], p)
	}

	return grouped
}

func collectAvailableLots(db *gorm.DB, buckets []DrawdownBucket) []availableLot {
	grouped := supportedAssetPostingsByAccount(db)

	priceDate := utils.EndOfToday()
	lots := []availableLot{}
	for key, accountLots := range grouped {
		sort.SliceStable(accountLots, func(i, j int) bool {
			if !accountLots[i].Date.Equal(accountLots[j].Date) {
				return accountLots[i].Date.Before(accountLots[j].Date)
			}
			return accountLots[i].ID < accountLots[j].ID
		})
		fifo := accounting.FIFO(accountLots)
		if len(fifo) == 0 {
			continue
		}
		baseCommodity := c.FindByName(key.Commodity)
		currentPrice := service.GetUnitPrice(db, baseCommodity.Name, priceDate)
		if !currentPrice.Value.GreaterThan(decimal.Zero) {
			continue
		}
		for _, lot := range fifo {
			if !lot.Quantity.GreaterThan(decimal.Zero) {
				continue
			}
			commodity := baseCommodity
			sellDate := utils.EndOfToday()
			if currentPrice.Date.After(sellDate) {
				sellDate = currentPrice.Date
			}

			bucketIndex := -1
			if len(buckets) > 0 {
				tentativeLot := availableLot{
					Posting:   lot,
					Commodity: commodity,
					PriceDate: sellDate,
				}
				bucketIndex = firstMatchingBucketIndex(tentativeLot, buckets)
				if bucketIndex < 0 {
					continue
				}
				commodity.TaxCategory = applyBucketTaxCategoryOverride(commodity.TaxCategory, buckets[bucketIndex])
			}

			tax := taxation.EstimateSale(db, lot, commodity, lot.Quantity, currentPrice.Value, sellDate)
			currentValue := currentPrice.Value.Mul(lot.Quantity)
			lots = append(lots, availableLot{
				Posting:          lot,
				Commodity:        commodity,
				CurrentUnitPrice: currentPrice.Value,
				PriceDate:        sellDate,
				SortTaxRate:      effectiveTaxRate(tax, currentValue),
				SortTaxAmount:    totalTaxAmount(tax),
				HoldingDays:      int(sellDate.Sub(lot.Date).Hours() / 24),
				BucketIndex:      bucketIndex,
			})
		}
	}

	return orderLotsByBuckets(lots, buckets)
}

func lotTaxLess(a, b availableLot) bool {
	if !a.SortTaxRate.Equal(b.SortTaxRate) {
		return a.SortTaxRate.LessThan(b.SortTaxRate)
	}
	if !a.SortTaxAmount.Equal(b.SortTaxAmount) {
		return a.SortTaxAmount.LessThan(b.SortTaxAmount)
	}
	if a.HoldingDays != b.HoldingDays {
		return a.HoldingDays > b.HoldingDays
	}
	if !a.Posting.Date.Equal(b.Posting.Date) {
		return a.Posting.Date.Before(b.Posting.Date)
	}
	if a.Posting.Account != b.Posting.Account {
		return a.Posting.Account < b.Posting.Account
	}
	return a.Posting.Commodity < b.Posting.Commodity
}

// orderLotsTaxOptimalFIFO orders lots by lowest tax cost while respecting FIFO order within each (account, commodity).
func orderLotsTaxOptimalFIFO(lots []availableLot) []availableLot {
	if len(lots) <= 1 {
		return lots
	}
	type queueKey struct {
		account   string
		commodity string
	}
	queuesMap := make(map[queueKey][]availableLot)
	var keys []queueKey
	for _, lot := range lots {
		k := queueKey{account: lot.Posting.Account, commodity: lot.Posting.Commodity}
		if _, ok := queuesMap[k]; !ok {
			keys = append(keys, k)
		}
		queuesMap[k] = append(queuesMap[k], lot)
	}
	for _, k := range keys {
		q := queuesMap[k]
		sort.SliceStable(q, func(i, j int) bool {
			return q[i].Posting.Date.Before(q[j].Posting.Date)
		})
		queuesMap[k] = q
	}

	heads := make(map[queueKey]int, len(keys))
	ordered := make([]availableLot, 0, len(lots))
	for len(ordered) < len(lots) {
		var bestKey queueKey
		var bestLot availableLot
		hasBest := false
		for _, k := range keys {
			idx := heads[k]
			q := queuesMap[k]
			if idx >= len(q) {
				continue
			}
			cand := q[idx]
			if !hasBest || lotTaxLess(cand, bestLot) {
				bestKey = k
				bestLot = cand
				hasBest = true
			}
		}
		if !hasBest {
			break
		}
		ordered = append(ordered, bestLot)
		heads[bestKey]++
	}
	return ordered
}

func sortLotsByTaxCost(lots []availableLot) {
	ordered := orderLotsTaxOptimalFIFO(lots)
	copy(lots, ordered)
}

func orderLotsByBuckets(lots []availableLot, buckets []DrawdownBucket) []availableLot {
	if len(buckets) == 0 {
		return orderLotsTaxOptimalFIFO(lots)
	}

	bucketed := make([][]availableLot, len(buckets))
	for _, lot := range lots {
		if lot.BucketIndex >= 0 && lot.BucketIndex < len(buckets) {
			bucketed[lot.BucketIndex] = append(bucketed[lot.BucketIndex], lot)
		}
	}

	ordered := make([]availableLot, 0, len(lots))
	for bucketIndex := range buckets {
		ordered = append(ordered, orderLotsTaxOptimalFIFO(bucketed[bucketIndex])...)
	}

	return ordered
}

func firstMatchingBucketIndex(lot availableLot, buckets []DrawdownBucket) int {
	for index, bucket := range buckets {
		if bucketMatchesLot(lot, bucket) {
			return index
		}
	}
	return -1
}

func bucketMatchesLot(lot availableLot, bucket DrawdownBucket) bool {
	if len(bucket.Accounts) > 0 {
		if !containsAccount(bucket.Accounts, lot.Posting.Account) {
			return false
		}
	} else if bucket.AccountGlob != "" && !globMatch(lot.Posting.Account, bucket.AccountGlob) {
		return false
	}
	if bucket.TaxCategory != "" && lot.Commodity.TaxCategory != bucket.TaxCategory {
		return false
	}
	if bucket.HoldingPeriodMonths > 0 && monthsBetween(lot.Posting.Date, lot.PriceDate) < bucket.HoldingPeriodMonths {
		return false
	}
	return true
}

func applyBucketTaxCategoryOverride(category config.TaxCategoryType, bucket DrawdownBucket) config.TaxCategoryType {
	if bucket.OverrideTaxCategory != "" {
		return bucket.OverrideTaxCategory
	}
	return category
}

func effectiveTaxRate(tax taxation.Tax, amount decimal.Decimal) decimal.Decimal {
	if !amount.GreaterThan(decimal.Zero) {
		return decimal.Zero
	}
	return totalTaxAmount(tax).Div(amount)
}

var defaultSlabTaxRate = decimal.NewFromFloat(0.30)

func totalTaxAmount(tax taxation.Tax) decimal.Decimal {
	return tax.ShortTerm.Add(tax.LongTerm).Add(tax.Slab.Mul(defaultSlabTaxRate))
}

func monthsBetween(start, end time.Time) int {
	return (end.Year()-start.Year())*12 + int(end.Month()-start.Month())
}

func isSupportedTaxCategory(category config.TaxCategoryType) bool {
	return category == config.Debt || category == config.ListedDebt || category == config.Equity || category == config.Equity65 || category == config.Equity35 || category == config.UnlistedEquity
}

func globMatch(account, glob string) bool {
	if glob == "" || glob == "*" {
		return true
	}
	if strings.HasSuffix(glob, "*") {
		return strings.HasPrefix(account, strings.TrimSuffix(glob, "*"))
	}
	return account == glob
}

func containsAccount(accounts []string, account string) bool {
	for _, entry := range accounts {
		if entry == account {
			return true
		}
	}
	return false
}
