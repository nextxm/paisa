package server

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SecurityOverviewItem summarizes a tracked security with 52W range, ATH drawdown,
// sparkline series, and current held units/market value.
type SecurityOverviewItem struct {
	Commodity      string    `json:"commodity"`
	Name           string    `json:"name"`
	Type           string    `json:"type,omitempty"`
	QuoteCommodity string    `json:"quote_commodity,omitempty"`
	Source         string    `json:"source,omitempty"`
	LatestPrice    float64   `json:"latest_price"`
	LatestDate     string    `json:"latest_date,omitempty"`
	Change1DPct    *float64  `json:"change_1d_pct,omitempty"`
	High52W        *float64  `json:"high_52w,omitempty"`
	Low52W         *float64  `json:"low_52w,omitempty"`
	ATH            *float64  `json:"ath,omitempty"`
	DrawdownATHPct *float64  `json:"drawdown_ath_pct,omitempty"`
	HeldUnits      float64   `json:"held_units"`
	MarketValue    float64   `json:"market_value"`
	Sparkline      []float64 `json:"sparkline,omitempty"`
}

// GetSecuritiesOverviewHandler handles GET /api/price/securities.
func GetSecuritiesOverviewHandler(db *gorm.DB, c *gin.Context) {
	asOfDate, ok := parseAsOfDate(c)
	if !ok {
		return
	}
	respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
		return GetSecuritiesOverview(requestDB, asOfDate)
	})
}

// GetSecuritiesOverview builds a master overview of all tracked securities as of asOfDate.
func GetSecuritiesOverview(db *gorm.DB, asOfDate time.Time) []SecurityOverviewItem {
	rows, err := dbutil.Queries(db).ListAllPrices(context.Background())
	if err != nil {
		return []SecurityOverviewItem{}
	}

	byComm := make(map[string][]price.Price)
	for _, r := range rows {
		p := price.FromSQLCRow(r)
		if p.Date.After(utils.EndOfDay(asOfDate)) {
			continue
		}
		byComm[p.CommodityName] = append(byComm[p.CommodityName], p)
	}

	// Aggregate active holdings per commodity
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	endOfAsOf := utils.EndOfDay(asOfDate)
	heldUnits := make(map[string]decimal.Decimal)
	heldValue := make(map[string]decimal.Decimal)
	for _, p := range postings {
		if utils.IsInactiveAccount(p.Account) || utils.IsCurrency(p.Commodity) || p.Quantity.IsZero() {
			continue
		}
		heldUnits[p.Commodity] = heldUnits[p.Commodity].Add(p.Quantity)
		mkt := service.GetMarketPrice(db, p, endOfAsOf)
		heldValue[p.Commodity] = heldValue[p.Commodity].Add(mkt)
	}

	cfgComms := make(map[string]config.Commodity)
	for _, cc := range config.GetConfig().Commodities {
		cfgComms[cc.Name] = cc
	}

	seen := make(map[string]bool)
	items := make([]SecurityOverviewItem, 0, len(byComm)+len(cfgComms))
	for comm := range byComm {
		seen[comm] = true
	}
	for comm := range cfgComms {
		seen[comm] = true
	}
	for comm := range heldUnits {
		seen[comm] = true
	}

	for comm := range seen {
		if utils.IsCurrency(comm) {
			continue
		}
		cc := cfgComms[comm]
		units, _ := heldUnits[comm].Float64()
		if math.Abs(units) < 0.0001 {
			units = 0
		}
		mkt, _ := heldValue[comm].Float64()
		if units == 0 {
			mkt = 0
		}
		item := computeSecurityOverview(comm, cc, byComm[comm], units, mkt, asOfDate)
		if item.LatestPrice > 0 || units > 0 || cc.Name != "" {
			items = append(items, item)
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].MarketValue != items[j].MarketValue {
			return items[i].MarketValue > items[j].MarketValue
		}
		return items[i].Commodity < items[j].Commodity
	})
	return items
}

func computeSecurityOverview(
	comm string,
	cc config.Commodity,
	prices []price.Price,
	heldUnits float64,
	marketVal float64,
	asOfDate time.Time,
) SecurityOverviewItem {
	name := comm
	if cc.Name != "" && len(cc.Name) > 0 {
		name = cc.Name
	}
	item := SecurityOverviewItem{
		Commodity:   comm,
		Name:        name,
		Type:        string(cc.Type),
		HeldUnits:   math.Round(heldUnits*10000) / 10000,
		MarketValue: math.Round(marketVal*100) / 100,
	}
	if len(prices) == 0 {
		return item
	}

	// Deduplicate by date (keep latest entry per date) and sort ascending
	byDate := make(map[string]price.Price, len(prices))
	for _, p := range prices {
		if p.Value.LessThanOrEqual(decimal.Zero) {
			continue
		}
		dKey := p.Date.Format("2006-01-02")
		if existing, ok := byDate[dKey]; !ok || p.ID > existing.ID {
			byDate[dKey] = p
		}
	}
	if len(byDate) == 0 {
		return item
	}

	sorted := make([]price.Price, 0, len(byDate))
	for _, p := range byDate {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Date.Before(sorted[j].Date)
	})

	latest := sorted[len(sorted)-1]
	latestVal, _ := latest.Value.Float64()
	item.LatestPrice = math.Round(latestVal*10000) / 10000
	item.LatestDate = latest.Date.Format("2006-01-02")
	item.QuoteCommodity = latest.QuoteCommodity
	item.Source = latest.Source

	if len(sorted) >= 2 {
		prevVal, _ := sorted[len(sorted)-2].Value.Float64()
		if prevVal > 0 {
			chg := math.Round(((latestVal-prevVal)/prevVal)*10000) / 100
			item.Change1DPct = &chg
		}
	}

	cutoff52W := utils.ToDate(asOfDate).AddDate(-1, 0, 0)
	ath := 0.0
	has52W := false
	high52 := 0.0
	low52 := math.MaxFloat64

	for _, p := range sorted {
		v, _ := p.Value.Float64()
		if v > ath {
			ath = v
		}
		if !utils.ToDate(p.Date).Before(cutoff52W) {
			has52W = true
			if v > high52 {
				high52 = v
			}
			if v < low52 {
				low52 = v
			}
		}
	}

	if ath > 0 {
		athR := math.Round(ath*10000) / 10000
		item.ATH = &athR
		dd := math.Round(((latestVal-ath)/ath)*10000) / 100
		item.DrawdownATHPct = &dd
	}
	if has52W && high52 > 0 {
		h52 := math.Round(high52*10000) / 10000
		l52 := math.Round(low52*10000) / 10000
		item.High52W = &h52
		item.Low52W = &l52
	}

	// Build up to 30-point sparkline over recent prices
	sparkSrc := sorted
	if len(sparkSrc) > 30 {
		step := float64(len(sparkSrc)-1) / 29.0
		sampled := make([]price.Price, 0, 30)
		for i := 0; i < 30; i++ {
			idx := int(math.Round(float64(i) * step))
			if idx >= len(sparkSrc) {
				idx = len(sparkSrc) - 1
			}
			sampled = append(sampled, sparkSrc[idx])
		}
		sparkSrc = sampled
	}
	spark := make([]float64, 0, len(sparkSrc))
	for _, p := range sparkSrc {
		v, _ := p.Value.Float64()
		spark = append(spark, math.Round(v*10000)/10000)
	}
	item.Sparkline = spark

	return item
}
