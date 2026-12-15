package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchSellAgainstLots_SpecIDThenFIFO(t *testing.T) {
	lot1 := posting.Posting{
		ID:       1,
		Date:     time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC),
		Quantity: decimal.NewFromInt(10),
		Amount:   decimal.NewFromInt(1000), // 100/unit
	}
	lot2 := posting.Posting{
		ID:       2,
		Date:     time.Date(2025, 2, 15, 0, 0, 0, 0, time.UTC),
		Quantity: decimal.NewFromInt(10),
		Amount:   decimal.NewFromInt(1500), // 150/unit
	}

	// Sell 15 units targeting lot2 via Beancount {150.00 INR, 2025-02-15}
	sell := posting.Posting{
		ID:       3,
		Date:     time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		Quantity: decimal.NewFromInt(-15),
		Amount:   decimal.NewFromInt(-2700),
		Note:     "{150.00 INR, 2025-02-15}",
	}

	matched, rem := matchSellAgainstLots([]posting.Posting{lot1, lot2}, sell, decimal.NewFromInt(15))
	require.Len(t, matched, 2)
	assert.Equal(t, "spec_id", matched[0].MatchMethod)
	assert.Equal(t, uint(2), matched[0].Lot.ID)
	assert.True(t, matched[0].Quantity.Equal(decimal.NewFromInt(10)))

	// Remaining 5 units fall back to FIFO (lot1)
	assert.Equal(t, "fifo", matched[1].MatchMethod)
	assert.Equal(t, uint(1), matched[1].Lot.ID)
	assert.True(t, matched[1].Quantity.Equal(decimal.NewFromInt(5)))

	require.Len(t, rem, 1)
	assert.Equal(t, uint(1), rem[0].ID)
	assert.True(t, rem[0].Quantity.Equal(decimal.NewFromInt(5)))
}

func TestEnrichRebalancePlanWithTax_PrefersLowerTaxLots(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: NIFTY
    type: mutualfund
    tax_category: equity
    price:
      provider: in-mfapi
      code: "120716"
allocation_targets:
  - name: Equity
    target: 50
    accounts: ["Assets:Equity:*"]
  - name: Debt
    target: 50
    accounts: ["Assets:Debt:*"]
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "NIFTY",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(200),
		Date:           asOf,
	}).Error)

	// Two equity lots: one LTCG (bought 2024-01-01 at 100 -> 12.5% tax), one STCG (bought 2026-01-01 at 100 -> 20% tax)
	postings := []posting.Posting{
		{
			ID:           1,
			Account:      "Assets:Equity:Nifty",
			Commodity:    "NIFTY",
			Quantity:     decimal.NewFromInt(500),
			Amount:       decimal.NewFromInt(50000),
			MarketAmount: decimal.NewFromInt(100000),
			Date:         time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			ID:           2,
			Account:      "Assets:Equity:Nifty",
			Commodity:    "NIFTY",
			Quantity:     decimal.NewFromInt(500),
			Amount:       decimal.NewFromInt(50000),
			MarketAmount: decimal.NewFromInt(100000),
			Date:         time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			ID:           3,
			Account:      "Assets:Debt:Liquid",
			Commodity:    "INR",
			Quantity:     decimal.NewFromInt(100000),
			Amount:       decimal.NewFromInt(100000),
			MarketAmount: decimal.NewFromInt(100000),
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	targets := computeAllocationTargets(db, postings)
	plan := ComputeRebalancePlan(targets, decimal.Zero, "full_rebalance")
	enriched := EnrichRebalancePlanWithTax(db, plan, targets, postings, asOf)

	// Equity is 200k / 300k (66.7%), target 50% (150k) -> SELL 50k
	// Tax-optimal selection sells half of the LTCG lot (25k gain * 12.5% = 3125) instead of STCG (25k * 20% = 5000)
	require.True(t, enriched.TotalEstimatedTax.Equal(decimal.NewFromInt(3125)), "expected 3125 LTCG tax, got %s", enriched.TotalEstimatedTax)
	var eqItem *RebalanceItem
	for i := range enriched.Items {
		if enriched.Items[i].Name == "Equity" {
			eqItem = &enriched.Items[i]
		}
	}
	require.NotNil(t, eqItem)
	assert.Equal(t, "SELL", eqItem.Action)
	assert.True(t, eqItem.EstimatedTax.Equal(decimal.NewFromInt(3125)))
	assert.True(t, eqItem.TaxDragPct.Equal(decimal.NewFromFloat(6.25)))
}

func TestLotMatching_CostBasisSaleProceedsAndStockSplit(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: ACME
    type: stock
    tax_category: equity
    price:
      provider: com-yahoo
      code: ACME
`), ""))
	db := openTestDB(t)
	cache.Clear()

	buyDate := time.Date(2023, 1, 10, 0, 0, 0, 0, time.UTC)
	splitDate := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	sellDate := time.Date(2025, 1, 20, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]posting.Posting{
		// Buy 10 ACME @ 100 INR = 1000 INR
		{ID: 1, TransactionID: "tx-buy", Date: buyDate, Account: "Assets:Stocks:ACME", Commodity: "ACME", Quantity: decimal.NewFromInt(10), Amount: decimal.NewFromInt(1000)},
		// 2:1 Stock split -> -10 ACME, +20 ACME in same transaction
		{ID: 2, TransactionID: "tx-split", Date: splitDate, Account: "Assets:Stocks:ACME", Commodity: "ACME", Quantity: decimal.NewFromInt(-10), Amount: decimal.NewFromInt(-1000)},
		{ID: 3, TransactionID: "tx-split", Date: splitDate, Account: "Assets:Stocks:ACME", Commodity: "ACME", Quantity: decimal.NewFromInt(20), Amount: decimal.NewFromInt(1000)},
		// Beancount/Ledger {cost} sell of 10 post-split shares (cost = 500, proceeds = 800, gain = -300)
		{ID: 4, TransactionID: "tx-sell", Date: sellDate, Account: "Assets:Stocks:ACME", Commodity: "ACME", Quantity: decimal.NewFromInt(-10), Amount: decimal.NewFromInt(-500)},
		{ID: 5, TransactionID: "tx-sell", Date: sellDate, Account: "Income:CapitalGains:Stocks:ACME", Commodity: "INR", Quantity: decimal.NewFromInt(-300), Amount: decimal.NewFromInt(-300)},
	}).Error)

	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "ACME",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(90),
		Date:           sellDate,
	}).Error)

	res := GetTaxLots(db, "IN", "", sellDate)
	require.Equal(t, 1, res.Summary.TotalRealizedLots, "split should not create realized lots")
	require.Equal(t, 1, res.Summary.TotalOpenLots, "10 post-split shares should remain open")

	var realized, open *TaxLotEntry
	for i := range res.Lots {
		if res.Lots[i].Status == "realized" {
			realized = &res.Lots[i]
		} else {
			open = &res.Lots[i]
		}
	}
	require.NotNil(t, realized)
	require.NotNil(t, open)

	// Realized lot: 10 units, cost 500, proceeds 800, gain 300, LTCG from original buyDate (2023-01-10)
	assert.Equal(t, "2023-01-10", realized.PurchaseDate.Format("2006-01-02"))
	assert.Equal(t, "LTCG", realized.Term)
	assert.True(t, realized.CostBasis.Equal(decimal.NewFromInt(500)))
	assert.True(t, realized.ProceedsOrValue.Equal(decimal.NewFromInt(800)), "expected 800 proceeds, got %s", realized.ProceedsOrValue)
	assert.True(t, realized.Gain.Equal(decimal.NewFromInt(300)), "expected 300 gain, got %s", realized.Gain)

	// Open lot: 10 units, cost 500, original buyDate preserved
	assert.Equal(t, "2023-01-10", open.PurchaseDate.Format("2006-01-02"))
	assert.True(t, open.Units.Equal(decimal.NewFromInt(10)))
	assert.True(t, open.CostBasis.Equal(decimal.NewFromInt(500)))
}
