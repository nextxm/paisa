package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetTaxLots_UnifiedRealizedUnrealizedAndCountdown(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	// Buy 100 units on 2025-07-15 (335 days before 2026-06-15 -> 30d to 365d LTCG!)
	buy1 := posting.Posting{
		ID:        1,
		Account:   "Assets:Stocks:TCS",
		Commodity: "TCS",
		Quantity:  decimal.NewFromInt(100),
		Amount:    decimal.NewFromInt(100000),
		Date:      time.Date(2025, 7, 15, 0, 0, 0, 0, time.UTC),
	}
	// Sell 40 units on 2026-04-10 (realized in IN FY 2026-27, US TY 2026)
	sell1 := posting.Posting{
		ID:        2,
		Account:   "Assets:Stocks:TCS",
		Commodity: "TCS",
		Quantity:  decimal.NewFromInt(-40),
		Amount:    decimal.NewFromInt(-48000),
		Date:      time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC),
	}
	// Buy 20 units at high price -> unrealized loss candidate
	buyLoss := posting.Posting{
		ID:        3,
		Account:   "Assets:Stocks:LOSER",
		Commodity: "LOSER",
		Quantity:  decimal.NewFromInt(20),
		Amount:    decimal.NewFromInt(20000),
		Date:      time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
	}

	require.NoError(t, db.Create(&buy1).Error)
	require.NoError(t, db.Create(&sell1).Error)
	require.NoError(t, db.Create(&buyLoss).Error)

	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "TCS",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(1300),
		Date:           asOf,
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "LOSER",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(700),
		Date:           asOf,
	}).Error)
	cache.Clear()

	resIN := GetTaxLots(db, "IN", "", asOf)
	assert.Equal(t, JurisdictionIN, resIN.Jurisdiction)
	assert.Equal(t, 2, resIN.Summary.TotalOpenLots)
	assert.Equal(t, 1, resIN.Summary.TotalRealizedLots)
	assert.Equal(t, 1, resIN.Summary.ApproachingLTCGCount)
	assert.Equal(t, 1, resIN.Summary.LossHarvestCount)
	assert.Contains(t, resIN.AvailableFYs, "2026-27")

	// Verify countdown on open TCS lot (60 units remaining)
	var tcsOpen *TaxLotEntry
	for i := range resIN.Lots {
		if resIN.Lots[i].Status == "unrealized" && resIN.Lots[i].Commodity == "TCS" {
			tcsOpen = &resIN.Lots[i]
			break
		}
	}
	require.NotNil(t, tcsOpen)
	assert.Equal(t, 335, tcsOpen.HoldingDays)
	assert.Equal(t, 30, tcsOpen.DaysToLTCG)
	assert.True(t, tcsOpen.Units.Equal(decimal.NewFromInt(60)))

	// Verify US jurisdiction uses calendar year FY and 366d threshold
	resUS := GetTaxLots(db, "US", "2026", asOf)
	assert.Equal(t, JurisdictionUS, resUS.Jurisdiction)
	assert.Contains(t, resUS.AvailableFYs, "2026")
	assert.Equal(t, 1, resUS.Summary.TotalRealizedLots)
}

func TestComputeTaxHarvestAnalysis_IndiaExemptionAndLossSetOff(t *testing.T) {
	lots := []TaxLotEntry{
		// Realized in FY 2026-27
		{Status: "realized", FY: "2026-27", Term: "LTCG", Gain: decimal.NewFromInt(200000)},
		{Status: "realized", FY: "2026-27", Term: "STCG", Gain: decimal.NewFromInt(30000)},
		{Status: "realized", FY: "2026-27", Term: "STCG", Gain: decimal.NewFromInt(-50000)}, // 50k STCL: offsets 30k STCG + 20k LTCG
		{Status: "realized", FY: "2026-27", Term: "LTCG", Gain: decimal.NewFromInt(-10000)}, // 10k LTCL: offsets LTCG
		// Unrealized open LTCG lot
		{Status: "unrealized", FY: "2026-27", Term: "LTCG", Gain: decimal.NewFromInt(80000)},
	}
	cfg := config.TaxConfig{
		CarryForwardLosses: []config.TaxCarryForwardLoss{
			{FY: "2025-26", STCL: 0, LTCL: 30000}, // prior FY LTCL offsets LTCG
			{FY: "2026-27", STCL: 99999},          // same FY ignored as carry-forward
		},
	}

	h := computeTaxHarvestAnalysis(JurisdictionIN, "2026-27", lots, cfg)
	assert.Equal(t, "2026-27", h.ActiveFY)
	assert.True(t, h.LTCGExemptionLimit.Equal(decimal.NewFromInt(125000)))
	// Gross STCG 30k offset by 30k of 50k STCL -> NetSTCG = 0, remaining STCL = 20k
	// Gross LTCG 200k offset by 20k STCL + 10k current LTCL + 30k CF LTCL = 60k -> NetLTCG = 140k
	assert.True(t, h.NetSTCG.IsZero())
	assert.True(t, h.NetLTCG.Equal(decimal.NewFromInt(140000)))
	assert.True(t, h.SetOffApplied.Equal(decimal.NewFromInt(90000)))
	// 125k exemption used, 15k net taxable LTCG, 0 remaining headroom
	assert.True(t, h.LTCGExemptionUsed.Equal(decimal.NewFromInt(125000)))
	assert.True(t, h.LTCGExemptionRemaining.IsZero())
	assert.True(t, h.NetTaxableLTCG.Equal(decimal.NewFromInt(15000)))
	assert.True(t, h.RecommendedGainHarvest.IsZero())
}

func TestGetTaxLots_IndiaGainHarvestAndUSWashSale(t *testing.T) {
	db := openTestDB(t)
	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	// Long-term gain lot (held > 365 days)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        10,
		Account:   "Assets:Stocks:INFY",
		Commodity: "INFY",
		Quantity:  decimal.NewFromInt(100),
		Amount:    decimal.NewFromInt(100000),
		Date:      time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "INFY",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(1500), // 50k unrealized LTCG
		Date:           asOf,
	}).Error)

	// Wash sale scenario for US: sell at a loss on May 20, rebuy on May 25 (5 days apart)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        11,
		Account:   "Assets:Stocks:WASH",
		Commodity: "WASH",
		Quantity:  decimal.NewFromInt(10),
		Amount:    decimal.NewFromInt(10000),
		Date:      time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        12,
		Account:   "Assets:Stocks:WASH",
		Commodity: "WASH",
		Quantity:  decimal.NewFromInt(-10),
		Amount:    decimal.NewFromInt(-7000), // -3000 realized loss
		Date:      time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        13,
		Account:   "Assets:Stocks:WASH",
		Commodity: "WASH",
		Quantity:  decimal.NewFromInt(10),
		Amount:    decimal.NewFromInt(7200), // rebuy within 30d
		Date:      time.Date(2026, 5, 25, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "WASH",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(700),
		Date:           asOf,
	}).Error)

	resIN := GetTaxLots(db, "IN", "2026-27", asOf)
	assert.True(t, resIN.Harvest.LTCGExemptionRemaining.Equal(decimal.NewFromInt(125000)))
	assert.True(t, resIN.Harvest.RecommendedGainHarvest.Equal(decimal.NewFromInt(50000)))
	assert.Equal(t, 1, resIN.Summary.GainHarvestCount)
	assert.Equal(t, 0, resIN.Summary.WashSaleWarningCount)

	resUS := GetTaxLots(db, "US", "2026", asOf)
	assert.Equal(t, 30, resUS.Harvest.WashSaleWindowDays)
	assert.GreaterOrEqual(t, resUS.Summary.WashSaleWarningCount, 1)
}

func TestComputeTaxHarvestAnalysis_ExemptionOnlyEquityAnd8YearCarryForward(t *testing.T) {
	lots := []TaxLotEntry{
		// Realized Debt LTCG should NOT consume India Sec 112A ₹1.25L equity exemption
		{Status: "realized", FY: "2026-27", Term: "LTCG", TaxCategory: "debt", Gain: decimal.NewFromInt(100000)},
		// Unrealized Debt LTCG should NOT count as Sec 112A gain harvest candidate
		{Status: "unrealized", FY: "2026-27", Term: "LTCG", TaxCategory: "debt", Gain: decimal.NewFromInt(90000)},
		// Unrealized Equity LTCG DOES qualify
		{Status: "unrealized", FY: "2026-27", Term: "LTCG", TaxCategory: "equity", Gain: decimal.NewFromInt(40000)},
	}
	cfg := config.TaxConfig{
		CarryForwardLosses: []config.TaxCarryForwardLoss{
			{FY: "2017-18", LTCL: 50000}, // > 8 years old (2026 - 2017 = 9) -> expired under Sec 74
			{FY: "2024-25", LTCL: 20000}, // valid carry-forward
		},
	}

	h := computeTaxHarvestAnalysis(JurisdictionIN, "2026-27", lots, cfg)
	assert.True(t, h.CarryForwardLTCL.Equal(decimal.NewFromInt(20000)))
	assert.True(t, h.NetLTCG.Equal(decimal.NewFromInt(80000)))
	assert.True(t, h.LTCGExemptionUsed.IsZero())
	assert.True(t, h.LTCGExemptionRemaining.Equal(decimal.NewFromInt(125000)))
	assert.True(t, h.NetTaxableLTCG.Equal(decimal.NewFromInt(80000)))
	assert.True(t, h.HarvestableUnrealizedLTCG.Equal(decimal.NewFromInt(40000)))
	assert.True(t, h.RecommendedGainHarvest.Equal(decimal.NewFromInt(40000)))
}

func TestResolveAnnualLTCGExemption_ByFY_AndPastFYHarvestSuppression(t *testing.T) {
	// Pre-FY24-25 India Sec 112A exemption was ₹1,00,000; FY24-25+ is ₹1,25,000
	assert.True(t, resolveAnnualLTCGExemption(JurisdictionIN, config.TaxConfig{}, "2023-24").Equal(decimal.NewFromInt(100000)))
	assert.True(t, resolveAnnualLTCGExemption(JurisdictionIN, config.TaxConfig{}, "2024-25").Equal(decimal.NewFromInt(125000)))

	// Past FY filter should suppress tax-gain harvest recommendations
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: INFY
    type: stock
    tax_category: equity
    price:
      provider: com-yahoo
      code: INFY.NS
`), ""))
	db := openTestDB(t)
	cache.Clear()
	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		ID: 1, Account: "Assets:Stocks:INFY", Commodity: "INFY",
		Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100000),
		Date: time.Date(2023, 1, 10, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName: "INFY", QuoteCommodity: "INR", Value: decimal.NewFromInt(1500), Date: asOf,
	}).Error)

	pastRes := GetTaxLots(db, "IN", "2024-25", asOf)
	assert.Equal(t, 0, pastRes.Summary.GainHarvestCount)
	for _, ins := range pastRes.Insights {
		assert.NotEqual(t, "tax_gain_harvest", ins.Kind)
	}
}

func TestNetFYCapitalGainsTax_LossOffset(t *testing.T) {
	comm := config.Commodity{Name: "INFY", TaxCategory: config.Equity}
	buyST := posting.Posting{Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)}
	sellST := posting.Posting{Date: time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)}
	buyLT := posting.Posting{Date: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)}
	sellLT := posting.Posting{Date: time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)}

	// Realized STCL of -30,000 offsets LTCG of +100,000, leaving 70,000 taxable LTCG -> 70,000 * 12.5% = 8,750
	tax := netFYCapitalGainsTax(comm, []PostingPair{
		{Purchase: buyST, Sell: sellST, Tax: taxation.Tax{Gain: decimal.NewFromInt(-30000), Taxable: decimal.NewFromInt(-30000)}},
		{Purchase: buyLT, Sell: sellLT, Tax: taxation.Tax{Gain: decimal.NewFromInt(100000), Taxable: decimal.NewFromInt(100000), LongTerm: decimal.NewFromInt(12500)}},
	})
	assert.True(t, tax.LongTerm.Equal(decimal.NewFromInt(8750)), "expected 8750 LTCG tax after STCL offset, got %s", tax.LongTerm)
	assert.True(t, tax.ShortTerm.IsZero())
}

func TestResolveJurisdiction_ConfigFallback(t *testing.T) {
	cfg := config.Config{DefaultCurrency: "INR"}
	cfg.Tax.Jurisdiction = "US"

	assert.Equal(t, JurisdictionUS, resolveJurisdictionWithConfig("", cfg))
	assert.Equal(t, JurisdictionUK, resolveJurisdictionWithConfig("UK", cfg))

	cfg.Tax.Jurisdiction = ""
	cfg.DefaultCurrency = "GBP"
	assert.Equal(t, JurisdictionUK, resolveJurisdictionWithConfig("", cfg))
}
