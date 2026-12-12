package server

import (
	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PostingPair struct {
	Purchase    posting.Posting      `json:"purchase"`
	Sell        posting.Posting      `json:"sell"`
	Tax         taxation.Tax         `json:"tax"`
	FXBreakdown FXCostBasisBreakdown `json:"fx_breakdown"`
	MatchMethod string               `json:"match_method,omitempty"`
}

type FYCapitalGain struct {
	Units         decimal.Decimal `json:"units"`
	PurchasePrice decimal.Decimal `json:"purchase_price"`
	SellPrice     decimal.Decimal `json:"sell_price"`
	AssetGainBase decimal.Decimal `json:"asset_gain_base"`
	FXGainBase    decimal.Decimal `json:"fx_gain_base"`
	Tax           taxation.Tax    `json:"tax"`
	PostingPairs  []PostingPair   `json:"posting_pairs"`
}

type CapitalGain struct {
	Account     string                   `json:"account"`
	TaxCategory string                   `json:"tax_category"`
	FY          map[string]FYCapitalGain `json:"fy"`
}

func GetCapitalGains(db *gorm.DB, jurisdictionOpt ...string) gin.H {
	jurisdictionRaw := ""
	if len(jurisdictionOpt) > 0 {
		jurisdictionRaw = jurisdictionOpt[0]
	}
	commodities := lo.Filter(c.All(), func(c config.Commodity, _ int) bool {
		if c.Type != config.MutualFund && c.Type != config.Stock {
			return false
		}
		switch c.TaxCategory {
		case config.Debt, config.ListedDebt, config.Equity, config.Equity65, config.Equity35, config.UnlistedEquity:
			return true
		default:
			return false
		}
	})
	if len(commodities) == 0 {
		return gin.H{"capital_gains": map[string]CapitalGain{}}
	}
	postings := query.Init(db).Like("Assets:%").Commodities(commodities).All()
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	capitalGains := lo.MapValues(byAccount, func(postings []posting.Posting, account string) CapitalGain {
		return computeCapitalGains(db, account, c.FindByName(postings[0].Commodity), postings, jurisdictionRaw)
	})
	return gin.H{"capital_gains": capitalGains}
}

func computeCapitalGains(db *gorm.DB, account string, commodity config.Commodity, postings []posting.Posting, jurisdictionOpt ...string) CapitalGain {
	jurisdictionRaw := ""
	if len(jurisdictionOpt) > 0 {
		jurisdictionRaw = jurisdictionOpt[0]
	}
	capitalGain := CapitalGain{Account: account, TaxCategory: string(commodity.TaxCategory), FY: make(map[string]FYCapitalGain)}
	var available []posting.Posting
	for _, p := range postings {
		if p.Quantity.GreaterThan(decimal.Zero) {
			available = append(available, p)
		} else {
			quantity := p.Quantity.Neg()
			totalTax := taxation.Tax{}
			purchasePrice := decimal.Zero
			assetGainBase := decimal.Zero
			fxGainBase := decimal.Zero
			postingPairs := make([]PostingPair, 0)
			var matched []matchedLotSlice
			matched, available = matchSellAgainstLots(available, p, quantity)
			for _, ms := range matched {
				first := ms.Lot
				q := ms.Quantity
				pairCost := q.Mul(first.Price())
				pairProceeds := q.Mul(p.Price())
				purchasePrice = purchasePrice.Add(pairCost)
				tax := taxation.Calculate(db, q, commodity, first.Price(), first.Date, p.Price(), p.Date)
				totalTax = taxation.Add(totalTax, tax)
				fxBreakdown := decomposeMultiCurrencyGain(db, commodity.Name, first.Date, p.Date, pairCost, pairProceeds)
				assetGainBase = assetGainBase.Add(fxBreakdown.AssetGainBase)
				fxGainBase = fxGainBase.Add(fxBreakdown.FXGainBase)
				postingPair := PostingPair{Purchase: first.WithQuantity(q), Sell: p.WithQuantity(q.Neg()), Tax: tax, FXBreakdown: fxBreakdown, MatchMethod: ms.MatchMethod}
				postingPairs = append(postingPairs, postingPair)
			}
			fy := utils.FY(p.Date)
			if jurisdictionRaw != "" {
				fy = formatJurisdictionFY(resolveJurisdiction(jurisdictionRaw), p.Date)
			}
			fyCapitalGain := capitalGain.FY[fy]
			fyCapitalGain.Tax = taxation.Add(fyCapitalGain.Tax, totalTax)
			fyCapitalGain.Units = fyCapitalGain.Units.Add(p.Quantity.Neg())
			fyCapitalGain.PurchasePrice = fyCapitalGain.PurchasePrice.Add(purchasePrice)
			fyCapitalGain.SellPrice = fyCapitalGain.SellPrice.Add(p.Amount.Neg())
			fyCapitalGain.AssetGainBase = fyCapitalGain.AssetGainBase.Add(assetGainBase)
			fyCapitalGain.FXGainBase = fyCapitalGain.FXGainBase.Add(fxGainBase)
			fyCapitalGain.PostingPairs = append(fyCapitalGain.PostingPairs, postingPairs...)

			capitalGain.FY[fy] = fyCapitalGain

		}
	}

	return capitalGain
}
