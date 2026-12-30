package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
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
	MatchMethod           string          `json:"match_method,omitempty"` // "spec_id" | "fifo"
	WashSaleRisk          bool            `json:"wash_sale_risk,omitempty"`
	Tax                   taxation.Tax    `json:"tax"`
}

type TaxLotInsight struct {
	Kind        string          `json:"kind"` // "approaching_ltcg" | "tax_loss_harvest" | "tax_gain_harvest" | "wash_sale_warning"
	Severity    string          `json:"severity"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Account     string          `json:"account"`
	Commodity   string          `json:"commodity"`
	Units       decimal.Decimal `json:"units"`
	Gain        decimal.Decimal `json:"gain"`
	DaysToLTCG  int             `json:"days_to_ltcg,omitempty"`
}

type TaxHarvestAnalysis struct {
	ActiveFY                  string          `json:"active_fy"`
	LTCGExemptionLimit        decimal.Decimal `json:"ltcg_exemption_limit"`
	LTCGExemptionUsed         decimal.Decimal `json:"ltcg_exemption_used"`
	LTCGExemptionRemaining    decimal.Decimal `json:"ltcg_exemption_remaining"`
	HarvestableUnrealizedLTCG decimal.Decimal `json:"harvestable_unrealized_ltcg"`
	RecommendedGainHarvest    decimal.Decimal `json:"recommended_gain_harvest"`
	GrossRealizedSTCG         decimal.Decimal `json:"gross_realized_stcg"`
	GrossRealizedSTCL         decimal.Decimal `json:"gross_realized_stcl"`
	GrossRealizedLTCG         decimal.Decimal `json:"gross_realized_ltcg"`
	GrossRealizedLTCL         decimal.Decimal `json:"gross_realized_ltcl"`
	CarryForwardSTCL          decimal.Decimal `json:"carry_forward_stcl"`
	CarryForwardLTCL          decimal.Decimal `json:"carry_forward_ltcl"`
	SetOffApplied             decimal.Decimal `json:"set_off_applied"`
	NetSTCG                   decimal.Decimal `json:"net_stcg"`
	NetLTCG                   decimal.Decimal `json:"net_ltcg"`
	NetTaxableLTCG            decimal.Decimal `json:"net_taxable_ltcg"`
	UnusedSTCLCarryForward    decimal.Decimal `json:"unused_stcl_carry_forward"`
	UnusedLTCLCarryForward    decimal.Decimal `json:"unused_ltcl_carry_forward"`
	WashSaleWindowDays        int             `json:"wash_sale_window_days"`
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
	GainHarvestCount        int             `json:"gain_harvest_count"`
	WashSaleWarningCount    int             `json:"wash_sale_warning_count"`
}

type TaxLotsResponse struct {
	Jurisdiction  TaxJurisdiction      `json:"jurisdiction"`
	Jurisdictions []JurisdictionPreset `json:"jurisdictions"`
	AvailableFYs  []string             `json:"available_fys"`
	SelectedFY    string               `json:"selected_fy"`
	Summary       TaxLotsSummary       `json:"summary"`
	Harvest       TaxHarvestAnalysis   `json:"harvest"`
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
	return resolveJurisdictionWithConfig(raw, config.GetConfig())
}

func resolveJurisdictionWithConfig(raw string, cfg config.Config) TaxJurisdiction {
	candidates := []string{raw, cfg.Tax.Jurisdiction}
	for _, candidate := range candidates {
		switch strings.ToUpper(strings.TrimSpace(candidate)) {
		case "IN":
			return JurisdictionIN
		case "US":
			return JurisdictionUS
		case "UK":
			return JurisdictionUK
		case "AU":
			return JurisdictionAU
		}
	}
	curr := strings.ToUpper(cfg.DefaultCurrency)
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

func resolveAnnualLTCGExemption(jurisdiction TaxJurisdiction, taxCfg config.TaxConfig, activeFY string) decimal.Decimal {
	if taxCfg.AnnualLTCGExemption != nil {
		if *taxCfg.AnnualLTCGExemption <= 0 {
			return decimal.Zero
		}
		return decimal.NewFromFloat(*taxCfg.AnnualLTCGExemption)
	}
	switch jurisdiction {
	case JurisdictionIN:
		// Sec 112A exemption was ₹1,00,000 before FY 2024-25 and raised to ₹1,25,000 from FY 2024-25 onwards.
		if len(activeFY) >= 4 {
			if startYear, err := strconv.Atoi(activeFY[:4]); err == nil && startYear < 2024 {
				return decimal.NewFromInt(100000)
			}
		}
		return decimal.NewFromInt(125000) // India Section 112A annual LTCG exemption
	case JurisdictionUK:
		return decimal.NewFromInt(3000) // UK annual CGT allowance
	default:
		return decimal.Zero
	}
}

func resolveWashSaleWindowDays(jurisdiction TaxJurisdiction, taxCfg config.TaxConfig) int {
	if taxCfg.WashSaleWindowDays != nil {
		if *taxCfg.WashSaleWindowDays < 0 {
			return 0
		}
		return *taxCfg.WashSaleWindowDays
	}
	switch jurisdiction {
	case JurisdictionUS, JurisdictionUK:
		return 30
	default:
		return 0
	}
}

func hasBuyWithinWindow(buyDates []time.Time, refDate time.Time, windowDays int, excludeDate *time.Time) bool {
	if windowDays <= 0 || len(buyDates) == 0 {
		return false
	}
	for _, d := range buyDates {
		if excludeDate != nil && d.Equal(*excludeDate) {
			continue
		}
		diff := int(refDate.Sub(d).Hours() / 24)
		if diff < 0 {
			diff = -diff
		}
		if diff <= windowDays {
			return true
		}
	}
	return false
}

func isLTCGExemptionEligible(jurisdiction TaxJurisdiction, taxCategory string) bool {
	if jurisdiction != JurisdictionIN {
		return true
	}
	switch config.TaxCategoryType(strings.ToLower(strings.TrimSpace(taxCategory))) {
	case "", config.Equity, config.Equity65:
		return true
	default:
		return false
	}
}

func parseFYStartYear(fy string) (int, bool) {
	trimmed := strings.TrimSpace(fy)
	trimmed = strings.TrimPrefix(strings.ToUpper(trimmed), "FY")
	trimmed = strings.TrimSpace(trimmed)
	if len(trimmed) < 4 {
		return 0, false
	}
	y, err := strconv.Atoi(trimmed[:4])
	if err != nil || y < 1900 || y > 2200 {
		return 0, false
	}
	return y, true
}

// computeTaxHarvestAnalysis applies India-first STCL/LTCL set-off rules (Sec 70/71/74),
// carry-forward loss absorption, and annual LTCG exemption headroom for activeFY.
func computeTaxHarvestAnalysis(
	jurisdiction TaxJurisdiction,
	activeFY string,
	lots []TaxLotEntry,
	taxCfg config.TaxConfig,
) TaxHarvestAnalysis {
	exemptionLimit := resolveAnnualLTCGExemption(jurisdiction, taxCfg, activeFY)
	washWindow := resolveWashSaleWindowDays(jurisdiction, taxCfg)

	out := TaxHarvestAnalysis{
		ActiveFY:           activeFY,
		LTCGExemptionLimit: exemptionLimit,
		WashSaleWindowDays: washWindow,
	}

	exemptibleRealizedLTCG := decimal.Zero
	for _, lot := range lots {
		if lot.Status == "unrealized" {
			if (lot.Term == "LTCG" || lot.Term == "LONG") && lot.Gain.GreaterThan(decimal.Zero) && isLTCGExemptionEligible(jurisdiction, lot.TaxCategory) {
				out.HarvestableUnrealizedLTCG = out.HarvestableUnrealizedLTCG.Add(lot.Gain)
			}
			continue
		}
		if lot.FY != activeFY {
			continue
		}
		isLong := lot.Term == "LTCG" || lot.Term == "LONG"
		taxableGain := lot.Tax.Taxable
		if lot.Tax.Gain.IsZero() && !lot.Gain.IsZero() {
			taxableGain = lot.Gain
		}
		if isLong {
			if taxableGain.GreaterThanOrEqual(decimal.Zero) {
				out.GrossRealizedLTCG = out.GrossRealizedLTCG.Add(taxableGain)
				if isLTCGExemptionEligible(jurisdiction, lot.TaxCategory) {
					exemptibleRealizedLTCG = exemptibleRealizedLTCG.Add(taxableGain)
				}
			} else {
				out.GrossRealizedLTCL = out.GrossRealizedLTCL.Add(taxableGain.Abs())
			}
		} else {
			if taxableGain.GreaterThanOrEqual(decimal.Zero) {
				out.GrossRealizedSTCG = out.GrossRealizedSTCG.Add(taxableGain)
			} else {
				out.GrossRealizedSTCL = out.GrossRealizedSTCL.Add(taxableGain.Abs())
			}
		}
	}

	activeYear, hasActiveYear := parseFYStartYear(activeFY)
	for _, cf := range taxCfg.CarryForwardLosses {
		fy := strings.TrimSpace(cf.FY)
		if fy == "" {
			continue
		}
		if cfYear, ok := parseFYStartYear(fy); ok && hasActiveYear {
			if cfYear >= activeYear {
				continue
			}
			// India Sec 74 allows carrying forward capital losses for up to 8 assessment years
			if jurisdiction == JurisdictionIN && activeYear-cfYear > 8 {
				continue
			}
		} else if fy >= activeFY {
			continue
		}
		if cf.STCL > 0 {
			out.CarryForwardSTCL = out.CarryForwardSTCL.Add(decimal.NewFromFloat(cf.STCL))
		}
		if cf.LTCL > 0 {
			out.CarryForwardLTCL = out.CarryForwardLTCL.Add(decimal.NewFromFloat(cf.LTCL))
		}
	}

	// Set-off rules:
	// 1. Total STCL (current + carry-forward) offsets STCG first, then remaining STCL offsets LTCG.
	// 2. Total LTCL (current + carry-forward) offsets remaining LTCG only.
	availSTCL := out.GrossRealizedSTCL.Add(out.CarryForwardSTCL)
	availLTCL := out.GrossRealizedLTCL.Add(out.CarryForwardLTCL)

	netSTCG := out.GrossRealizedSTCG
	netLTCG := out.GrossRealizedLTCG
	setOff := decimal.Zero

	if availSTCL.GreaterThan(decimal.Zero) && netSTCG.GreaterThan(decimal.Zero) {
		used := decimal.Min(availSTCL, netSTCG)
		netSTCG = netSTCG.Sub(used)
		availSTCL = availSTCL.Sub(used)
		setOff = setOff.Add(used)
	}
	if availSTCL.GreaterThan(decimal.Zero) && netLTCG.GreaterThan(decimal.Zero) {
		used := decimal.Min(availSTCL, netLTCG)
		netLTCG = netLTCG.Sub(used)
		availSTCL = availSTCL.Sub(used)
		setOff = setOff.Add(used)
	}
	if availLTCL.GreaterThan(decimal.Zero) && netLTCG.GreaterThan(decimal.Zero) {
		used := decimal.Min(availLTCL, netLTCG)
		netLTCG = netLTCG.Sub(used)
		availLTCL = availLTCL.Sub(used)
		setOff = setOff.Add(used)
	}

	out.SetOffApplied = setOff
	out.NetSTCG = netSTCG
	out.NetLTCG = netLTCG
	out.UnusedSTCLCarryForward = availSTCL
	out.UnusedLTCLCarryForward = availLTCL

	if exemptionLimit.GreaterThan(decimal.Zero) {
		// Only Sec 112A-eligible equity LTCG (capped by netLTCG after loss set-off) can absorb the exemption
		eligibleNetLTCG := decimal.Min(netLTCG, exemptibleRealizedLTCG)
		out.LTCGExemptionUsed = decimal.Min(eligibleNetLTCG, exemptionLimit)
		out.LTCGExemptionRemaining = exemptionLimit.Sub(out.LTCGExemptionUsed)
		out.NetTaxableLTCG = netLTCG.Sub(out.LTCGExemptionUsed)
		if out.NetTaxableLTCG.IsNegative() {
			out.NetTaxableLTCG = decimal.Zero
		}
		out.RecommendedGainHarvest = decimal.Min(out.LTCGExemptionRemaining, out.HarvestableUnrealizedLTCG)
	} else {
		out.NetTaxableLTCG = netLTCG
	}

	return out
}

func GetTaxLots(db *gorm.DB, jurisdictionRaw, fyFilter string, asOfDate time.Time) TaxLotsResponse {
	jurisdiction := resolveJurisdiction(jurisdictionRaw)
	presets := getJurisdictionPresets()
	taxCfg := config.GetConfig().Tax
	washSaleWindow := resolveWashSaleWindowDays(jurisdiction, taxCfg)

	assets := query.Init(db).Like("Assets:%").UntilDate(asOfDate).All()
	posting_tag.EnrichPostings(db, assets)
	buyDatesByCommodity := make(map[string][]time.Time)
	for _, p := range assets {
		if p.Quantity.GreaterThan(decimal.Zero) && !service.IsStockSplit(db, p) {
			buyDatesByCommodity[p.Commodity] = append(buyDatesByCommodity[p.Commodity], p.Date)
		}
	}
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
		cgByTx := loadCapitalGainsByTx(db, ps)
		splitRatios := collectSplitTxRatios(db, ps)
		appliedSplits := make(map[string]bool)

		var available []posting.Posting
		for _, p := range ps {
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
				continue
			}

			// Realized sell matched via SpecID (if explicit lot hint) or FIFO fallback
			sellQty := p.Quantity.Neg()
			sellUnitPrice := resolveSellUnitPrice(p, cgByTx)
			if len(cgByTx[p.TransactionID]) == 0 && sellUnitPrice.IsZero() && !sellQty.IsZero() && !p.Amount.IsZero() {
				sellUnitPrice = p.Amount.Abs().Div(sellQty)
			}

			var matchedSlices []matchedLotSlice
			matchedSlices, available = matchSellAgainstLots(available, p, sellQty)
			for lotIdx, ms := range matchedSlices {
				first := ms.Lot
				q := ms.Quantity
				unitCost := first.Price()
				costBasis := unitCost.Mul(q)
				proceeds := sellUnitPrice.Mul(q)
				gain := proceeds.Sub(costBasis)
				holdingDays := int(p.Date.Sub(first.Date).Hours() / 24)
				if holdingDays < 0 {
					holdingDays = 0
				}
				tax := taxation.Calculate(db, q, commCfg, unitCost, first.Date, sellUnitPrice, p.Date)
				term := classifyLotTermFor(commCfg.TaxCategory, first.Date, p.Date, tax, holdingDays)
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
				washRisk := gain.IsNegative() && hasBuyWithinWindow(buyDatesByCommodity[key.Commodity], p.Date, washSaleWindow, &first.Date)
				lots = append(lots, TaxLotEntry{
					ID:                    fmt.Sprintf("realized:%d:%d:%d", first.ID, p.ID, lotIdx+1),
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
					MatchMethod:           ms.MatchMethod,
					WashSaleRisk:          washRisk,
					Tax:                   tax,
				})
				if washRisk {
					insights = append(insights, TaxLotInsight{
						Kind:        "wash_sale_warning",
						Severity:    "warning",
						Title:       fmt.Sprintf("Potential wash sale on %s", key.Commodity),
						Description: fmt.Sprintf("Realized loss of %s on %s has another purchase of %s within ±%d days.", gain.StringFixed(2), p.Date.Format("2006-01-02"), key.Commodity, washSaleWindow),
						Account:     key.Account,
						Commodity:   key.Commodity,
						Units:       q,
						Gain:        gain,
					})
				}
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
			term := classifyLotTermFor(commCfg.TaxCategory, lot.Date, asOfDate, tax, holdingDays)
			if jurisdiction != JurisdictionIN {
				if holdingDays >= thresholdDays {
					term = "LTCG"
				} else {
					term = "STCG"
				}
			}
			if term == "SLAB" {
				daysToLTCG = 0
			}

			fx := decomposeMultiCurrencyGain(db, key.Commodity, lot.Date, asOfDate, costBasis, marketValue)
			openWashRisk := gain.LessThan(decimal.NewFromInt(-100)) && hasBuyWithinWindow(buyDatesByCommodity[key.Commodity], asOfDate, washSaleWindow, &lot.Date)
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
				WashSaleRisk:          openWashRisk,
				Tax:                   tax,
			})

			if term != "SLAB" && daysToLTCG > 0 && daysToLTCG <= 60 && gain.GreaterThan(decimal.Zero) {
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
				if openWashRisk {
					insights = append(insights, TaxLotInsight{
						Kind:        "wash_sale_warning",
						Severity:    "warning",
						Title:       fmt.Sprintf("Wash-sale window active on %s", key.Commodity),
						Description: fmt.Sprintf("A purchase of %s occurred within the last %d days; harvesting a loss now may trigger a wash-sale disallowance.", key.Commodity, washSaleWindow),
						Account:     key.Account,
						Commodity:   key.Commodity,
						Units:       lot.Quantity,
						Gain:        gain,
					})
				}
			}
		}
	}

	availableFYs := lo.Keys(fySet)
	sort.Sort(sort.Reverse(sort.StringSlice(availableFYs)))

	activeFY := fyFilter
	if activeFY == "" {
		activeFY = formatJurisdictionFY(jurisdiction, asOfDate)
	}
	isCurrentOrFutureFY := activeFY >= formatJurisdictionFY(jurisdiction, asOfDate)
	harvest := computeTaxHarvestAnalysis(jurisdiction, activeFY, lots, taxCfg)

	if isCurrentOrFutureFY && harvest.LTCGExemptionRemaining.GreaterThan(decimal.Zero) {
		remaining := harvest.LTCGExemptionRemaining
		for _, lot := range lots {
			if remaining.LessThanOrEqual(decimal.Zero) {
				break
			}
			if lot.Status == "unrealized" && (lot.Term == "LTCG" || lot.Term == "LONG") && lot.Gain.GreaterThan(decimal.NewFromInt(100)) && isLTCGExemptionEligible(jurisdiction, lot.TaxCategory) {
				harvestAmt := decimal.Min(lot.Gain, remaining)
				insights = append(insights, TaxLotInsight{
					Kind:        "tax_gain_harvest",
					Severity:    "opportunity",
					Title:       fmt.Sprintf("Tax-gain harvest candidate: %s", lot.Commodity),
					Description: fmt.Sprintf("Realize up to %s of tax-free LTCG from %s (%s) within your remaining %s FY exemption to step up cost basis.", harvestAmt.StringFixed(2), lot.Account, lot.PurchaseDate.Format("2006-01-02"), activeFY),
					Account:     lot.Account,
					Commodity:   lot.Commodity,
					Units:       lot.Units,
					Gain:        harvestAmt,
				})
				remaining = remaining.Sub(harvestAmt)
			}
		}
	}

	var summary TaxLotsSummary
	for _, lot := range lots {
		if lot.WashSaleRisk {
			summary.WashSaleWarningCount++
		}
		if lot.Status == "unrealized" {
			summary.TotalOpenLots++
			summary.OpenCostBasis = summary.OpenCostBasis.Add(lot.CostBasis)
			summary.OpenMarketValue = summary.OpenMarketValue.Add(lot.ProceedsOrValue)
			summary.UnrealizedGain = summary.UnrealizedGain.Add(lot.Gain)
			summary.UnrealizedAssetGainBase = summary.UnrealizedAssetGainBase.Add(lot.AssetGainBase)
			summary.UnrealizedFXGainBase = summary.UnrealizedFXGainBase.Add(lot.FXGainBase)
			if lot.Term == "LTCG" || lot.Term == "LONG" {
				summary.UnrealizedLTCG = summary.UnrealizedLTCG.Add(lot.Gain)
				if isCurrentOrFutureFY && lot.Gain.GreaterThan(decimal.NewFromInt(100)) && harvest.LTCGExemptionRemaining.GreaterThan(decimal.Zero) && isLTCGExemptionEligible(jurisdiction, lot.TaxCategory) {
					summary.GainHarvestCount++
				}
			} else {
				summary.UnrealizedSTCG = summary.UnrealizedSTCG.Add(lot.Gain)
			}
			if lot.Term != "SLAB" && lot.DaysToLTCG > 0 && lot.DaysToLTCG <= 60 && lot.Gain.GreaterThan(decimal.Zero) {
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
		Harvest:       harvest,
		Lots:          lots,
		Insights:      insights,
	}
}
