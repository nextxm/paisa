package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type TaxJurisdiction string

const (
	JurisdictionIN TaxJurisdiction = "IN"
	JurisdictionUS TaxJurisdiction = "US"
	JurisdictionUK TaxJurisdiction = "UK"
	JurisdictionAU TaxJurisdiction = "AU"
)

type JurisdictionPreset struct {
	Code            TaxJurisdiction `json:"code"`
	Name            string          `json:"name"`
	FYLabel         string          `json:"fy_label"`
	DefaultLTCGDays int             `json:"default_ltcg_days"`
	Notes           string          `json:"notes"`
}

type TaxLotEntry struct {
	ID                    string          `json:"id"`
	Status                string          `json:"status"` // "unrealized" | "realized"
	Account               string          `json:"account"`
	Commodity             string          `json:"commodity"`
	TaxCategory           string          `json:"tax_category"`
	PurchaseDate          time.Time       `json:"purchase_date"`
	SellDate              *time.Time      `json:"sell_date,omitempty"`
	FY                    string          `json:"fy"`
	HoldingDays           int             `json:"holding_days"`
	LTCGThresholdDays     int             `json:"ltcg_threshold_days"`
	DaysToLTCG            int             `json:"days_to_ltcg"`
	LTCGEligibleDate      time.Time       `json:"ltcg_eligible_date"`
	Term                  string          `json:"term"`
	Units                 decimal.Decimal `json:"units"`
	PurchaseUnitPrice     decimal.Decimal `json:"purchase_unit_price"`
	CostBasis             decimal.Decimal `json:"cost_basis"`
	CurrentUnitPrice      decimal.Decimal `json:"current_unit_price"`
	ProceedsOrValue       decimal.Decimal `json:"proceeds_or_value"`
	Gain                  decimal.Decimal `json:"gain"`
	BaseCurrency          string          `json:"base_currency,omitempty"`
	SourceCurrency        string          `json:"source_currency,omitempty"`
	IsMultiCurrency       bool            `json:"is_multi_currency"`
	BuyFXRate             decimal.Decimal `json:"buy_fx_rate,omitempty"`
	SellFXRate            decimal.Decimal `json:"sell_fx_rate,omitempty"`
	SourceCostBasis       decimal.Decimal `json:"source_cost_basis,omitempty"`
	SourceProceedsOrValue decimal.Decimal `json:"source_proceeds_or_value,omitempty"`
	SourceGain            decimal.Decimal `json:"source_gain,omitempty"`
	AssetGainBase         decimal.Decimal `json:"asset_gain_base"`
	FXGainBase            decimal.Decimal `json:"fx_gain_base"`
	Tax                   taxation.Tax    `json:"tax"`
}

type TaxLotInsight struct {
	Kind        string          `json:"kind"` // "approaching_ltcg" | "tax_loss_harvest"
	Severity    string          `json:"severity"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Account     string          `json:"account"`
	Commodity   string          `json:"commodity"`
	Units       decimal.Decimal `json:"units"`
	Gain        decimal.Decimal `json:"gain"`
	DaysToLTCG  int             `json:"days_to_ltcg,omitempty"`
}

type TaxLotsSummary struct {
	UnrealizedGain          decimal.Decimal `json:"unrealized_gain"`
	UnrealizedLTCG          decimal.Decimal `json:"unrealized_ltcg"`
	UnrealizedSTCG          decimal.Decimal `json:"unrealized_stcg"`
	RealizedGain            decimal.Decimal `json:"realized_gain"`
	RealizedLTCG            decimal.Decimal `json:"realized_ltcg"`
	RealizedSTCG            decimal.Decimal `json:"realized_stcg"`
	RealizedAssetGainBase   decimal.Decimal `json:"realized_asset_gain_base"`
	RealizedFXGainBase      decimal.Decimal `json:"realized_fx_gain_base"`
	UnrealizedAssetGainBase decimal.Decimal `json:"unrealized_asset_gain_base"`
	UnrealizedFXGainBase    decimal.Decimal `json:"unrealized_fx_gain_base"`
	OpenCostBasis           decimal.Decimal `json:"open_cost_basis"`
	OpenMarketValue         decimal.Decimal `json:"open_market_value"`
	TotalOpenLots           int             `json:"total_open_lots"`
	TotalRealizedLots       int             `json:"total_realized_lots"`
	ApproachingLTCGCount    int             `json:"approaching_ltcg_count"`
	LossHarvestCount        int             `json:"loss_harvest_count"`
}

type TaxLotsResponse struct {
	Jurisdiction  TaxJurisdiction      `json:"jurisdiction"`
	Jurisdictions []JurisdictionPreset `json:"jurisdictions"`
	AvailableFYs  []string             `json:"available_fys"`
	SelectedFY    string               `json:"selected_fy"`
	Summary       TaxLotsSummary       `json:"summary"`
	Lots          []TaxLotEntry        `json:"lots"`
	Insights      []TaxLotInsight      `json:"insights"`
}

func getJurisdictionPresets() []JurisdictionPreset {
	return []JurisdictionPreset{
		{
			Code:            JurisdictionIN,
			Name:            "India (Apr–Mar)",
			FYLabel:         "FY YYYY-YY",
			DefaultLTCGDays: 365,
			Notes:           "Equity/Equity MF: 12m (365d); Debt/Unlisted: 24m (730d).",
		},
		{
			Code:            JurisdictionUS,
			Name:            "United States (Jan–Dec)",
			FYLabel:         "TY YYYY",
			DefaultLTCGDays: 366,
			Notes:           "Long-term capital gains apply after holding > 1 year (366+ days).",
		},
		{
			Code:            JurisdictionUK,
			Name:            "United Kingdom (Apr 6–Apr 5)",
			FYLabel:         "TY YYYY/YY",
			DefaultLTCGDays: 365,
			Notes:           "UK tax year runs 6 April to 5 April.",
		},
		{
			Code:            JurisdictionAU,
			Name:            "Australia (Jul–Jun)",
			FYLabel:         "FY YYYY-YY",
			DefaultLTCGDays: 365,
			Notes:           "50% CGT discount typically applies after 12 months (365+ days).",
		},
	}
}

func resolveJurisdiction(raw string) TaxJurisdiction {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "IN":
		return JurisdictionIN
	case "US":
		return JurisdictionUS
	case "UK":
		return JurisdictionUK
	case "AU":
		return JurisdictionAU
	}
	curr := strings.ToUpper(config.GetConfig().DefaultCurrency)
	switch curr {
	case "USD":
		return JurisdictionUS
	case "GBP":
		return JurisdictionUK
	case "AUD":
		return JurisdictionAU
	default:
		return JurisdictionIN
	}
}

func formatJurisdictionFY(jurisdiction TaxJurisdiction, date time.Time) string {
	y := date.Year()
	m := date.Month()
	d := date.Day()
	switch jurisdiction {
	case JurisdictionUS:
		return fmt.Sprintf("%d", y)
	case JurisdictionUK:
		// Tax year starts April 6
		startYear := y
		if m < time.April || (m == time.April && d < 6) {
			startYear = y - 1
		}
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100)
	case JurisdictionAU:
		// FY starts July 1
		startYear := y
		if m < time.July {
			startYear = y - 1
		}
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100)
	default: // JurisdictionIN: Apr 1 - Mar 31
		startYear := y
		if m < time.April {
			startYear = y - 1
		}
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100)
	}
}

func ltcgThresholdDaysFor(jurisdiction TaxJurisdiction, category config.TaxCategoryType) int {
	if jurisdiction == JurisdictionIN {
		switch category {
		case config.Debt, config.Equity35, config.UnlistedEquity:
			return 730
		default:
			return 365
		}
	}
	if jurisdiction == JurisdictionUS {
		return 366
	}
	return 365
}

func GetTaxLots(db *gorm.DB, jurisdictionRaw, fyFilter string, asOfDate time.Time) TaxLotsResponse {
	jurisdiction := resolveJurisdiction(jurisdictionRaw)
	presets := getJurisdictionPresets()

	assets := query.Init(db).Like("Assets:%").UntilDate(asOfDate).All()
	grouped := lo.GroupBy(assets, func(p posting.Posting) accountCommodityKey {
		return accountCommodityKey{Account: p.Account, Commodity: p.Commodity}
	})

	keys := make([]accountCommodityKey, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Account != keys[j].Account {
			return keys[i].Account < keys[j].Account
		}
		return keys[i].Commodity < keys[j].Commodity
	})

	lots := make([]TaxLotEntry, 0)
	insights := make([]TaxLotInsight, 0)
	fySet := make(map[string]bool)

	for _, key := range keys {
		ps := grouped[key]
		if !isInvestmentLotCandidate(key.Commodity, ps) {
			continue
		}
		sort.SliceStable(ps, func(i, j int) bool {
			if !ps[i].Date.Equal(ps[j].Date) {
				return ps[i].Date.Before(ps[j].Date)
			}
			return ps[i].ID < ps[j].ID
		})

		commCfg := c.FindByName(key.Commodity)
		thresholdDays := ltcgThresholdDaysFor(jurisdiction, commCfg.TaxCategory)
		currentPrice := service.GetUnitPrice(db, key.Commodity, asOfDate)

		var available []posting.Posting
		for _, p := range ps {
			if p.Quantity.IsZero() {
				continue
			}
			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
				continue
			}

			// Realized sell matched FIFO
			sellQty := p.Quantity.Neg()
			sellUnitPrice := p.Price()
			if sellUnitPrice.IsZero() && !sellQty.IsZero() && !p.Amount.IsZero() {
				sellUnitPrice = p.Amount.Abs().Div(sellQty)
			}

			lotIdx := 0
			for sellQty.GreaterThan(decimal.Zero) && len(available) > 0 {
				first := available[0]
				var q decimal.Decimal
				if first.Quantity.GreaterThan(sellQty) {
					first.AddQuantity(sellQty.Neg())
					q = sellQty
					available[0] = first
					sellQty = decimal.Zero
				} else {
					q = first.Quantity
					sellQty = sellQty.Sub(first.Quantity)
					available = available[1:]
				}

				lotIdx++
				unitCost := first.Price()
				costBasis := unitCost.Mul(q)
				proceeds := sellUnitPrice.Mul(q)
				gain := proceeds.Sub(costBasis)
				holdingDays := int(p.Date.Sub(first.Date).Hours() / 24)
				if holdingDays < 0 {
					holdingDays = 0
				}
				tax := taxation.Calculate(db, q, commCfg, unitCost, first.Date, sellUnitPrice, p.Date)
				term := classifyLotTerm(tax, holdingDays)
				if jurisdiction != JurisdictionIN {
					if holdingDays >= thresholdDays {
						term = "LTCG"
					} else {
						term = "STCG"
					}
				}
				fy := formatJurisdictionFY(jurisdiction, p.Date)
				fySet[fy] = true

				if fyFilter != "" && fy != fyFilter {
					continue
				}

				sellDateCopy := p.Date
				fx := decomposeMultiCurrencyGain(db, key.Commodity, first.Date, p.Date, costBasis, proceeds)
				lots = append(lots, TaxLotEntry{
					ID:                    fmt.Sprintf("realized:%d:%d:%d", first.ID, p.ID, lotIdx),
					Status:                "realized",
					Account:               key.Account,
					Commodity:             key.Commodity,
					TaxCategory:           string(commCfg.TaxCategory),
					PurchaseDate:          first.Date,
					SellDate:              &sellDateCopy,
					FY:                    fy,
					HoldingDays:           holdingDays,
					LTCGThresholdDays:     thresholdDays,
					DaysToLTCG:            0,
					LTCGEligibleDate:      first.Date.AddDate(0, 0, thresholdDays),
					Term:                  term,
					Units:                 q,
					PurchaseUnitPrice:     unitCost,
					CostBasis:             costBasis,
					CurrentUnitPrice:      sellUnitPrice,
					ProceedsOrValue:       proceeds,
					Gain:                  gain,
					BaseCurrency:          fx.BaseCurrency,
					SourceCurrency:        fx.SourceCurrency,
					IsMultiCurrency:       fx.IsMultiCurrency,
					BuyFXRate:             fx.BuyFXRate,
					SellFXRate:            fx.SellFXRate,
					SourceCostBasis:       fx.SourceCostBasis,
					SourceProceedsOrValue: fx.SourceProceedsOrValue,
					SourceGain:            fx.SourceGain,
					AssetGainBase:         fx.AssetGainBase,
					FXGainBase:            fx.FXGainBase,
					Tax:                   tax,
				})
			}
		}

		// Remaining unrealized (open) lots
		for idx, lot := range available {
			if lot.Quantity.LessThanOrEqual(decimal.Zero) {
				continue
			}
			unitCost := lot.Price()
			costBasis := lot.Amount
			if costBasis.IsZero() && !unitCost.IsZero() {
				costBasis = unitCost.Mul(lot.Quantity)
			}
			marketValue := currentPrice.Value.Mul(lot.Quantity)
			gain := marketValue.Sub(costBasis)
			holdingDays := int(asOfDate.Sub(lot.Date).Hours() / 24)
			if holdingDays < 0 {
				holdingDays = 0
			}
			daysToLTCG := thresholdDays - holdingDays
			if daysToLTCG < 0 {
				daysToLTCG = 0
			}
			tax := taxation.Calculate(db, lot.Quantity, commCfg, unitCost, lot.Date, currentPrice.Value, asOfDate)
			term := classifyLotTerm(tax, holdingDays)
			if jurisdiction != JurisdictionIN {
				if holdingDays >= thresholdDays {
					term = "LTCG"
				} else {
					term = "STCG"
				}
			}

			fx := decomposeMultiCurrencyGain(db, key.Commodity, lot.Date, asOfDate, costBasis, marketValue)
			lots = append(lots, TaxLotEntry{
				ID:                    fmt.Sprintf("open:%d:%d", lot.ID, idx),
				Status:                "unrealized",
				Account:               key.Account,
				Commodity:             key.Commodity,
				TaxCategory:           string(commCfg.TaxCategory),
				PurchaseDate:          lot.Date,
				FY:                    formatJurisdictionFY(jurisdiction, asOfDate),
				HoldingDays:           holdingDays,
				LTCGThresholdDays:     thresholdDays,
				DaysToLTCG:            daysToLTCG,
				LTCGEligibleDate:      lot.Date.AddDate(0, 0, thresholdDays),
				Term:                  term,
				Units:                 lot.Quantity,
				PurchaseUnitPrice:     unitCost,
				CostBasis:             costBasis,
				CurrentUnitPrice:      currentPrice.Value,
				ProceedsOrValue:       marketValue,
				Gain:                  gain,
				BaseCurrency:          fx.BaseCurrency,
				SourceCurrency:        fx.SourceCurrency,
				IsMultiCurrency:       fx.IsMultiCurrency,
				BuyFXRate:             fx.BuyFXRate,
				SellFXRate:            fx.SellFXRate,
				SourceCostBasis:       fx.SourceCostBasis,
				SourceProceedsOrValue: fx.SourceProceedsOrValue,
				SourceGain:            fx.SourceGain,
				AssetGainBase:         fx.AssetGainBase,
				FXGainBase:            fx.FXGainBase,
				Tax:                   tax,
			})

			if daysToLTCG > 0 && daysToLTCG <= 60 && gain.GreaterThan(decimal.Zero) {
				insights = append(insights, TaxLotInsight{
					Kind:        "approaching_ltcg",
					Severity:    "info",
					Title:       fmt.Sprintf("%s reaches LTCG in %d days", key.Commodity, daysToLTCG),
					Description: fmt.Sprintf("Holding %s units in %s (unrealized gain %s) — waiting %d days qualifies for long-term tax treatment.", lot.Quantity.StringFixed(2), key.Account, gain.StringFixed(2), daysToLTCG),
					Account:     key.Account,
					Commodity:   key.Commodity,
					Units:       lot.Quantity,
					Gain:        gain,
					DaysToLTCG:  daysToLTCG,
				})
			} else if gain.LessThan(decimal.NewFromInt(-100)) {
				insights = append(insights, TaxLotInsight{
					Kind:        "tax_loss_harvest",
					Severity:    "opportunity",
					Title:       fmt.Sprintf("Tax-loss harvest candidate: %s", key.Commodity),
					Description: fmt.Sprintf("Lot purchased %s in %s has an unrealized loss of %s that can offset realized capital gains.", lot.Date.Format("2006-01-02"), key.Account, gain.StringFixed(2)),
					Account:     key.Account,
					Commodity:   key.Commodity,
					Units:       lot.Quantity,
					Gain:        gain,
				})
			}
		}
	}

	availableFYs := lo.Keys(fySet)
	sort.Sort(sort.Reverse(sort.StringSlice(availableFYs)))

	var summary TaxLotsSummary
	for _, lot := range lots {
		if lot.Status == "unrealized" {
			summary.TotalOpenLots++
			summary.OpenCostBasis = summary.OpenCostBasis.Add(lot.CostBasis)
			summary.OpenMarketValue = summary.OpenMarketValue.Add(lot.ProceedsOrValue)
			summary.UnrealizedGain = summary.UnrealizedGain.Add(lot.Gain)
			summary.UnrealizedAssetGainBase = summary.UnrealizedAssetGainBase.Add(lot.AssetGainBase)
			summary.UnrealizedFXGainBase = summary.UnrealizedFXGainBase.Add(lot.FXGainBase)
			if lot.Term == "LTCG" || lot.Term == "LONG" {
				summary.UnrealizedLTCG = summary.UnrealizedLTCG.Add(lot.Gain)
			} else {
				summary.UnrealizedSTCG = summary.UnrealizedSTCG.Add(lot.Gain)
			}
			if lot.DaysToLTCG > 0 && lot.DaysToLTCG <= 60 && lot.Gain.GreaterThan(decimal.Zero) {
				summary.ApproachingLTCGCount++
			}
			if lot.Gain.LessThan(decimal.NewFromInt(-100)) {
				summary.LossHarvestCount++
			}
		} else {
			summary.TotalRealizedLots++
			summary.RealizedGain = summary.RealizedGain.Add(lot.Gain)
			summary.RealizedAssetGainBase = summary.RealizedAssetGainBase.Add(lot.AssetGainBase)
			summary.RealizedFXGainBase = summary.RealizedFXGainBase.Add(lot.FXGainBase)
			if lot.Term == "LTCG" || lot.Term == "LONG" {
				summary.RealizedLTCG = summary.RealizedLTCG.Add(lot.Gain)
			} else {
				summary.RealizedSTCG = summary.RealizedSTCG.Add(lot.Gain)
			}
		}
	}

	return TaxLotsResponse{
		Jurisdiction:  jurisdiction,
		Jurisdictions: presets,
		AvailableFYs:  availableFYs,
		SelectedFY:    fyFilter,
		Summary:       summary,
		Lots:          lots,
		Insights:      insights,
	}
}
