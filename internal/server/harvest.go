package server

import (
	"fmt"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type HarvestBreakdown struct {
	Units             decimal.Decimal `json:"units"`
	PurchaseDate      time.Time       `json:"purchase_date"`
	PurchasePrice     decimal.Decimal `json:"purchase_price"`
	CurrentPrice      decimal.Decimal `json:"current_price"`
	PurchaseUnitPrice decimal.Decimal `json:"purchase_unit_price"`
	Tax               taxation.Tax    `json:"tax"`
}

type Harvestable struct {
	Account               string             `json:"account"`
	TaxCategory           string             `json:"tax_category"`
	TotalUnits            decimal.Decimal    `json:"total_units"`
	HarvestableUnits      decimal.Decimal    `json:"harvestable_units"`
	UnrealizedGain        decimal.Decimal    `json:"unrealized_gain"`
	TaxableUnrealizedGain decimal.Decimal    `json:"taxable_unrealized_gain"`
	HarvestBreakdown      []HarvestBreakdown `json:"harvest_breakdown"`
	CurrentUnitPrice      decimal.Decimal    `json:"current_unit_price"`
	CurrentUnitDate       time.Time          `json:"current_unit_date"`
}

func GetHarvest(db *gorm.DB, asOfOpt ...time.Time) gin.H {
	commodities := lo.Filter(c.All(), func(c config.Commodity, _ int) bool {
		return c.Harvest > 0
	})
	if len(commodities) == 0 {
		return gin.H{"harvestables": map[string]Harvestable{}}
	}
	asOf := utils.EndOfToday()
	q := query.Init(db).Like("Assets:%").Commodities(commodities)
	if len(asOfOpt) > 0 && !asOfOpt[0].IsZero() {
		asOf = utils.EndOfDay(asOfOpt[0])
		q = q.UntilDate(asOf)
	}
	postings := q.All()
	posting_tag.EnrichPostings(db, postings)
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	harvestables := make(map[string]Harvestable, len(byAccount))
	for account, accountPostings := range byAccount {
		byComm := lo.GroupBy(accountPostings, func(p posting.Posting) string { return p.Commodity })
		commNames := lo.Keys(byComm)
		sort.Strings(commNames)
		for _, commName := range commNames {
			key := account
			if len(commNames) > 1 {
				key = fmt.Sprintf("%s (%s)", account, commName)
			}
			harvestables[key] = computeHarvestable(db, key, c.FindByName(commName), byComm[commName], asOf)
		}
	}
	return gin.H{"harvestables": harvestables}
}

func computeHarvestable(db *gorm.DB, account string, commodity config.Commodity, postings []posting.Posting, asOf time.Time) Harvestable {
	sorted := make([]posting.Posting, len(postings))
	copy(sorted, postings)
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
		if p.Quantity.IsZero() {
			continue
		}
		if p.Quantity.GreaterThan(decimal.Zero) {
			available = append(available, p)
		} else {
			_, available = matchSellAgainstLots(available, p, p.Quantity.Neg())
		}
	}

	currentPrice := service.GetUnitPrice(db, commodity.Name, asOf)

	harvestable := Harvestable{Account: account, TaxCategory: string(commodity.TaxCategory), HarvestBreakdown: []HarvestBreakdown{}, CurrentUnitPrice: currentPrice.Value, CurrentUnitDate: currentPrice.Date}
	cutoff := asOf.AddDate(0, 0, -commodity.Harvest)
	for _, p := range available {
		harvestable.TotalUnits = harvestable.TotalUnits.Add(p.Quantity)
		if p.Date.Before(cutoff) {
			tax := taxation.Calculate(db, p.Quantity, commodity, p.Price(), p.Date, currentPrice.Value, asOf)
			harvestable.HarvestableUnits = harvestable.HarvestableUnits.Add(p.Quantity)
			harvestable.UnrealizedGain = harvestable.UnrealizedGain.Add(tax.Gain)
			harvestable.TaxableUnrealizedGain = harvestable.TaxableUnrealizedGain.Add(tax.Taxable)
			harvestable.HarvestBreakdown = append(harvestable.HarvestBreakdown, HarvestBreakdown{
				Units:             p.Quantity,
				PurchaseDate:      p.Date,
				PurchasePrice:     p.Amount,
				CurrentPrice:      currentPrice.Value.Mul(p.Quantity),
				PurchaseUnitPrice: p.Price(),
				Tax:               tax,
			})
		}
	}
	return harvestable
}
