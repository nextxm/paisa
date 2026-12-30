package server

import (
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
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
	return GetCapitalGainsAsOf(db, jurisdictionRaw, time.Time{})
}

func GetCapitalGainsAsOf(db *gorm.DB, jurisdictionRaw string, asOfDate time.Time) gin.H {
	commodities := lo.Filter(c.All(), func(c config.Commodity, _ int) bool {
		if c.Type != config.MutualFund && c.Type != config.Stock && c.Type != config.Metal && c.Type != config.SIF {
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
	q := query.Init(db).Like("Assets:%").Commodities(commodities)
	if !asOfDate.IsZero() {
		q = q.UntilDate(utils.EndOfDay(asOfDate))
	}
	postings := q.All()
	posting_tag.EnrichPostings(db, postings)
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	capitalGains := lo.MapValues(byAccount, func(accountPostings []posting.Posting, account string) CapitalGain {
		byComm := lo.GroupBy(accountPostings, func(p posting.Posting) string { return p.Commodity })
		commNames := lo.Keys(byComm)
		sort.Strings(commNames)
		if len(commNames) == 1 {
			ps := byComm[commNames[0]]
			return computeCapitalGains(db, account, c.FindByName(commNames[0]), ps, jurisdictionRaw)
		}
		merged := CapitalGain{
			Account:     account,
			TaxCategory: string(c.FindByName(commNames[0]).TaxCategory),
			FY:          make(map[string]FYCapitalGain),
		}
		for _, commName := range commNames {
			cg := computeCapitalGains(db, account, c.FindByName(commName), byComm[commName], jurisdictionRaw)
			for fy, entry := range cg.FY {
				dst := merged.FY[fy]
				dst.Tax = taxation.Add(dst.Tax, entry.Tax)
				dst.Units = dst.Units.Add(entry.Units)
				dst.PurchasePrice = dst.PurchasePrice.Add(entry.PurchasePrice)
				dst.SellPrice = dst.SellPrice.Add(entry.SellPrice)
				dst.AssetGainBase = dst.AssetGainBase.Add(entry.AssetGainBase)
				dst.FXGainBase = dst.FXGainBase.Add(entry.FXGainBase)
				dst.PostingPairs = append(dst.PostingPairs, entry.PostingPairs...)
				merged.FY[fy] = dst
			}
		}
		return merged
	})
	return gin.H{"capital_gains": capitalGains}
}

func computeCapitalGains(db *gorm.DB, account string, commodity config.Commodity, postings []posting.Posting, jurisdictionOpt ...string) CapitalGain {
	jurisdictionRaw := ""
	if len(jurisdictionOpt) > 0 {
		jurisdictionRaw = jurisdictionOpt[0]
	}
	sorted := make([]posting.Posting, len(postings))
	copy(sorted, postings)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Date.Equal(sorted[j].Date) {
			return sorted[i].Date.Before(sorted[j].Date)
		}
		return sorted[i].ID < sorted[j].ID
	})
	capitalGain := CapitalGain{Account: account, TaxCategory: string(commodity.TaxCategory), FY: make(map[string]FYCapitalGain)}
	cgByTx := loadCapitalGainsByTx(db, sorted)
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
		if p.Quantity.IsZero() {
			continue
		}
		if p.Quantity.GreaterThan(decimal.Zero) {
			available = append(available, p)
		} else {
			quantity := p.Quantity.Neg()
			sellUnitPrice := resolveSellUnitPrice(p, cgByTx)
			totalTax := taxation.Tax{}
			purchasePrice := decimal.Zero
			matchedUnits := decimal.Zero
			matchedProceeds := decimal.Zero
			assetGainBase := decimal.Zero
			fxGainBase := decimal.Zero
			postingPairs := make([]PostingPair, 0)
			var matched []matchedLotSlice
			matched, available = matchSellAgainstLots(available, p, quantity)
			for _, ms := range matched {
				first := ms.Lot
				q := ms.Quantity
				pairCost := q.Mul(first.Price())
				pairProceeds := q.Mul(sellUnitPrice)
				matchedUnits = matchedUnits.Add(q)
				matchedProceeds = matchedProceeds.Add(pairProceeds)
				purchasePrice = purchasePrice.Add(pairCost)
				tax := taxation.Calculate(db, q, commodity, first.Price(), first.Date, sellUnitPrice, p.Date)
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
			fyCapitalGain.Units = fyCapitalGain.Units.Add(matchedUnits)
			fyCapitalGain.PurchasePrice = fyCapitalGain.PurchasePrice.Add(purchasePrice)
			fyCapitalGain.SellPrice = fyCapitalGain.SellPrice.Add(matchedProceeds)
			fyCapitalGain.AssetGainBase = fyCapitalGain.AssetGainBase.Add(assetGainBase)
			fyCapitalGain.FXGainBase = fyCapitalGain.FXGainBase.Add(fxGainBase)
			fyCapitalGain.PostingPairs = append(fyCapitalGain.PostingPairs, postingPairs...)

			capitalGain.FY[fy] = fyCapitalGain

		}
	}

	// Net losses against gains within each FY so offsetting losses reduce FY tax.
	for fy, entry := range capitalGain.FY {
		entry.Tax = netFYCapitalGainsTax(commodity, entry.PostingPairs)
		capitalGain.FY[fy] = entry
	}

	return capitalGain
}

func netFYCapitalGainsTax(commodity config.Commodity, pairs []PostingPair) taxation.Tax {
	if len(pairs) == 0 {
		return taxation.Tax{}
	}
	var grossGain, grossTaxable decimal.Decimal
	var netSTCG, netLTCG, netSlab decimal.Decimal
	var stTaxWeighted, ltTaxWeighted, stPositive, ltPositive decimal.Decimal

	for _, pair := range pairs {
		grossGain = grossGain.Add(pair.Tax.Gain)
		grossTaxable = grossTaxable.Add(pair.Tax.Taxable)
		term := taxation.ClassifyTerm(commodity.TaxCategory, pair.Purchase.Date, pair.Sell.Date)
		switch term {
		case "LTCG":
			netLTCG = netLTCG.Add(pair.Tax.Taxable)
			if pair.Tax.Taxable.GreaterThan(decimal.Zero) && pair.Tax.LongTerm.GreaterThan(decimal.Zero) {
				st := pair.Tax.Taxable
				ltPositive = ltPositive.Add(st)
				ltTaxWeighted = ltTaxWeighted.Add(pair.Tax.LongTerm)
			}
		case "SLAB":
			netSlab = netSlab.Add(pair.Tax.Taxable)
		case "STCG":
			netSTCG = netSTCG.Add(pair.Tax.Taxable)
			if pair.Tax.Taxable.GreaterThan(decimal.Zero) && pair.Tax.ShortTerm.GreaterThan(decimal.Zero) {
				stPositive = stPositive.Add(pair.Tax.Taxable)
				stTaxWeighted = stTaxWeighted.Add(pair.Tax.ShortTerm)
			}
		}
	}

	// India set-off: STCL/SLAB losses offset each other first, then LTCG; LTCL offsets LTCG only.
	if netSTCG.IsNegative() && netSlab.GreaterThan(decimal.Zero) {
		offset := decimal.Min(netSTCG.Neg(), netSlab)
		netSlab = netSlab.Sub(offset)
		netSTCG = netSTCG.Add(offset)
	}
	if netSlab.IsNegative() && netSTCG.GreaterThan(decimal.Zero) {
		offset := decimal.Min(netSlab.Neg(), netSTCG)
		netSTCG = netSTCG.Sub(offset)
		netSlab = netSlab.Add(offset)
	}
	if netSTCG.IsNegative() && netLTCG.GreaterThan(decimal.Zero) {
		offset := decimal.Min(netSTCG.Neg(), netLTCG)
		netLTCG = netLTCG.Sub(offset)
		netSTCG = netSTCG.Add(offset)
	}
	if netSlab.IsNegative() && netLTCG.GreaterThan(decimal.Zero) {
		offset := decimal.Min(netSlab.Neg(), netLTCG)
		netLTCG = netLTCG.Sub(offset)
		netSlab = netSlab.Add(offset)
	}

	var shortTermTax, longTermTax, slabTaxable decimal.Decimal
	if netSTCG.GreaterThan(decimal.Zero) && stPositive.GreaterThan(decimal.Zero) {
		shortTermTax = netSTCG.Mul(stTaxWeighted.Div(stPositive))
	}
	if netLTCG.GreaterThan(decimal.Zero) && ltPositive.GreaterThan(decimal.Zero) {
		longTermTax = netLTCG.Mul(ltTaxWeighted.Div(ltPositive))
	}
	if netSlab.GreaterThan(decimal.Zero) {
		slabTaxable = netSlab
	}
	return taxation.Tax{
		Gain:      grossGain,
		Taxable:   grossTaxable,
		ShortTerm: shortTermTax,
		LongTerm:  longTermTax,
		Slab:      slabTaxable,
	}
}
