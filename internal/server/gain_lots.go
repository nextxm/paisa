package server

import (
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type HoldingLot struct {
	Commodity              string           `json:"commodity"`
	PurchaseDate           time.Time        `json:"purchase_date"`
	HoldingDays            int              `json:"holding_days"`
	Term                   string           `json:"term"`
	Units                  decimal.Decimal  `json:"units"`
	PurchaseUnitPrice      decimal.Decimal  `json:"purchase_unit_price"`
	CostBasis              decimal.Decimal  `json:"cost_basis"`
	CurrentUnitPrice       decimal.Decimal  `json:"current_unit_price"`
	MarketValue            decimal.Decimal  `json:"market_value"`
	AssetPurchaseUnitPrice *decimal.Decimal `json:"asset_purchase_unit_price,omitempty"`
	AssetCostBasis         *decimal.Decimal `json:"asset_cost_basis,omitempty"`
	AssetCurrentUnitPrice  *decimal.Decimal `json:"asset_current_unit_price,omitempty"`
	AssetMarketValue       *decimal.Decimal `json:"asset_market_value,omitempty"`
	Tax                    taxation.Tax     `json:"tax"`
	TaxCategory            string           `json:"tax_category"`
}

func classifyLotTermFor(category config.TaxCategoryType, purchaseDate, sellDate time.Time, tax taxation.Tax, holdingDays int) string {
	if term := taxation.ClassifyTerm(category, purchaseDate, sellDate); term != "" {
		return term
	}
	return classifyLotTerm(tax, holdingDays)
}

func classifyLotTerm(tax taxation.Tax, holdingDays int) string {
	if !tax.LongTerm.IsZero() {
		return "LTCG"
	}
	if !tax.ShortTerm.IsZero() {
		return "STCG"
	}
	if !tax.Slab.IsZero() {
		return "SLAB"
	}
	if holdingDays >= 365 {
		return "LONG"
	}
	return "SHORT"
}

// computeHoldingLots computes remaining open FIFO lots and unrealized tax breakdown
// for the given account's postings as of asOfDate.
func computeHoldingLots(db *gorm.DB, account string, postings []posting.Posting, asOfDate time.Time) []HoldingLot {
	assetPostings := lo.Filter(postings, func(p posting.Posting, _ int) bool {
		return p.Account == account && !p.Quantity.IsZero()
	})
	if len(assetPostings) == 0 {
		return []HoldingLot{}
	}

	byCommodity := lo.GroupBy(assetPostings, func(p posting.Posting) string {
		return p.Commodity
	})

	dc := config.DefaultCurrency()
	assetCurrency := service.AssetCurrency(db, postings, asOfDate)
	hasForeignAssetCurrency := assetCurrency != "" && assetCurrency != dc

	lots := make([]HoldingLot, 0)
	for commodityName, commPostings := range byCommodity {
		sorted := make([]posting.Posting, len(commPostings))
		copy(sorted, commPostings)
		sort.SliceStable(sorted, func(i, j int) bool {
			if !sorted[i].Date.Equal(sorted[j].Date) {
				return sorted[i].Date.Before(sorted[j].Date)
			}
			return sorted[i].ID < sorted[j].ID
		})
		splitRatios := collectSplitTxRatios(db, sorted)
		appliedSplits := make(map[string]bool)
		var available []posting.Posting
		for _, p := range sorted {
			if ratio, isSplit := splitRatios[p.TransactionID]; isSplit {
				if !appliedSplits[p.TransactionID] {
					available = applySplitToLots(available, ratio)
					appliedSplits[p.TransactionID] = true
				}
				continue
			}
			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				_, available = matchSellAgainstLots(available, p, p.Quantity.Neg())
			}
		}
		if len(available) == 0 {
			continue
		}
		commodity := c.FindByName(commodityName)
		currentPrice := service.GetUnitPrice(db, commodityName, asOfDate)

		for _, lot := range available {
			if lot.Quantity.LessThanOrEqual(decimal.Zero) {
				continue
			}
			unitCost := lot.Price()
			costBasis := lot.Amount
			if costBasis.IsZero() && !unitCost.IsZero() {
				costBasis = unitCost.Mul(lot.Quantity)
			}
			marketValue := currentPrice.Value.Mul(lot.Quantity)
			tax := taxation.Calculate(db, lot.Quantity, commodity, unitCost, lot.Date, currentPrice.Value, asOfDate)
			holdingDays := int(asOfDate.Sub(lot.Date).Hours() / 24)
			if holdingDays < 0 {
				holdingDays = 0
			}

			var assetUnitCostPtr, assetCostBasisPtr, assetCurPricePtr, assetMarketValPtr *decimal.Decimal
			if hasForeignAssetCurrency {
				assetUnitCost := unitCost
				assetCostBasis := costBasis
				if commodityName == assetCurrency {
					assetUnitCost = decimal.NewFromInt(1)
					assetCostBasis = lot.Quantity
				} else if rate, ok := service.GetRate(db, assetCurrency, dc, lot.Date); ok && rate.GreaterThan(decimal.Zero) {
					assetUnitCost = unitCost.Div(rate)
					assetCostBasis = costBasis.Div(rate)
				} else if nativePrice, nativeQuote, ok := service.GetNativeUnitPrice(db, commodityName, lot.Date); ok && nativeQuote == assetCurrency && !nativePrice.IsZero() {
					assetUnitCost = nativePrice
					assetCostBasis = nativePrice.Mul(lot.Quantity)
				}
				assetCurPrice := currentPrice.Value
				assetMarketVal := marketValue
				if commodityName == assetCurrency {
					assetCurPrice = decimal.NewFromInt(1)
					assetMarketVal = lot.Quantity
				} else if nativePrice, nativeQuote, ok := service.GetNativeUnitPrice(db, commodityName, asOfDate); ok && nativeQuote == assetCurrency && !nativePrice.IsZero() {
					assetCurPrice = nativePrice
					assetMarketVal = nativePrice.Mul(lot.Quantity)
				} else if rate, ok := service.GetRate(db, assetCurrency, dc, asOfDate); ok && rate.GreaterThan(decimal.Zero) {
					assetCurPrice = currentPrice.Value.Div(rate)
					assetMarketVal = marketValue.Div(rate)
				}
				assetUnitCostPtr = &assetUnitCost
				assetCostBasisPtr = &assetCostBasis
				assetCurPricePtr = &assetCurPrice
				assetMarketValPtr = &assetMarketVal
			}

			lots = append(lots, HoldingLot{
				Commodity:              commodityName,
				PurchaseDate:           lot.Date,
				HoldingDays:            holdingDays,
				Term:                   classifyLotTermFor(commodity.TaxCategory, lot.Date, asOfDate, tax, holdingDays),
				Units:                  lot.Quantity,
				PurchaseUnitPrice:      unitCost,
				CostBasis:              costBasis,
				CurrentUnitPrice:       currentPrice.Value,
				MarketValue:            marketValue,
				AssetPurchaseUnitPrice: assetUnitCostPtr,
				AssetCostBasis:         assetCostBasisPtr,
				AssetCurrentUnitPrice:  assetCurPricePtr,
				AssetMarketValue:       assetMarketValPtr,
				Tax:                    tax,
				TaxCategory:            string(commodity.TaxCategory),
			})
		}
	}

	return lots
}
