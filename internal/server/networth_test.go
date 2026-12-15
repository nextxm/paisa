package server

import (
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeNetworthTimeline_FXDecomposition(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	seedPricesIntoDB(t, db, []price.Price{
		{
			CommodityType:  config.Unknown,
			CommodityID:    "USD",
			CommodityName:  "USD",
			QuoteCommodity: "INR",
			Date:           mustParseDate("2024-01-01"),
			Value:          decimal.NewFromInt(80),
			Source:         "journal",
		},
		{
			CommodityType:  config.Unknown,
			CommodityID:    "USD",
			CommodityName:  "USD",
			QuoteCommodity: "INR",
			Date:           mustParseDate("2024-01-02"),
			Value:          decimal.NewFromInt(90),
			Source:         "journal",
		},
		{
			CommodityType:  config.Unknown,
			CommodityID:    "AAPL",
			CommodityName:  "AAPL",
			QuoteCommodity: "USD",
			Date:           mustParseDate("2024-01-01"),
			Value:          decimal.NewFromInt(100),
			Source:         "journal",
		},
		{
			CommodityType:  config.Unknown,
			CommodityID:    "AAPL",
			CommodityName:  "AAPL",
			QuoteCommodity: "USD",
			Date:           mustParseDate("2024-01-02"),
			Value:          decimal.NewFromInt(110),
			Source:         "journal",
		},
	})
	service.ClearPriceCache()
	service.ClearRateCache()

	timeline := computeNetworthTimeline(db, []posting.Posting{
		{
			Date:      mustParseDate("2024-01-01"),
			Account:   "Assets:Investments:US",
			Commodity: "AAPL",
			Quantity:  decimal.NewFromInt(1),
			Amount:    decimal.NewFromInt(8000),
		},
	}, false, mustParseDate("2024-01-02"))

	require.Len(t, timeline, 2)
	current := timeline[1]

	assert.True(t, current.Contribution.Equal(decimal.NewFromInt(8000)))
	assert.True(t, current.GainAmount.Equal(decimal.NewFromInt(1900)))
	assert.True(t, current.FXImpact.Equal(decimal.NewFromInt(1000)))
	assert.True(t, current.InvestmentReturn.Equal(decimal.NewFromInt(900)))
	assert.True(
		t,
		current.Contribution.Add(current.InvestmentReturn).Add(current.FXImpact).Equal(current.BalanceAmount),
	)
}

func TestComputeCurrencyExposure_GroupsByDenomination(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	seedPricesIntoDB(t, db, []price.Price{
		{
			CommodityType:  config.Unknown,
			CommodityID:    "USD",
			CommodityName:  "USD",
			QuoteCommodity: "INR",
			Date:           mustParseDate("2024-01-02"),
			Value:          decimal.NewFromInt(90),
			Source:         "journal",
		},
		{
			CommodityType:  config.Unknown,
			CommodityID:    "AAPL",
			CommodityName:  "AAPL",
			QuoteCommodity: "USD",
			Date:           mustParseDate("2024-01-02"),
			Value:          decimal.NewFromInt(110),
			Source:         "journal",
		},
	})
	service.ClearPriceCache()
	service.ClearRateCache()

	postings := []posting.Posting{
		{
			Date:      mustParseDate("2024-01-01"),
			Account:   "Assets:Checking:INR",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(5000),
			Amount:    decimal.NewFromInt(5000),
		},
		{
			Date:      mustParseDate("2024-01-01"),
			Account:   "Assets:Checking:USD",
			Commodity: "USD",
			Quantity:  decimal.NewFromInt(100),
			Amount:    decimal.NewFromInt(8000),
		},
		{
			Date:      mustParseDate("2024-01-01"),
			Account:   "Assets:Investments:US",
			Commodity: "AAPL",
			Quantity:  decimal.NewFromInt(1),
			Amount:    decimal.NewFromInt(8000),
		},
	}

	exposures := computeCurrencyExposure(db, postings, mustParseDate("2024-01-02"))
	require.Len(t, exposures, 2)

	byCurrency := map[string]decimal.Decimal{}
	total := decimal.Zero
	for _, exposure := range exposures {
		byCurrency[exposure.Currency] = exposure.Amount
		total = total.Add(exposure.Amount)
	}

	assert.True(t, byCurrency["USD"].GreaterThan(decimal.Zero))
	assert.True(t, byCurrency["INR"].GreaterThan(decimal.Zero))
	assert.True(t, total.Equal(decimal.NewFromInt(23900)))

	totalPct := exposures[0].Percentage.Add(exposures[1].Percentage)
	assert.InDelta(t, 100, mustFloat(totalPct), 0.00001)
}

func mustFloat(d decimal.Decimal) float64 {
	f, _ := d.Float64()
	return f
}

func TestComputeNetworth_MatchesTimeline(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)

	d1 := mustParseDate("2024-01-01")
	d2 := mustParseDate("2024-01-05")
	d3 := mustParseDate("2024-01-10")

	postings := []posting.Posting{
		{
			Date:      d1,
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(50000),
			Amount:    decimal.NewFromInt(50000),
		},
		{
			Date:      d2,
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(-10000),
			Amount:    decimal.NewFromInt(-10000),
		},
		{
			Date:      d3,
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(5000),
			Amount:    decimal.NewFromInt(5000),
		},
	}

	direct := computeNetworthDirect(db, postings, d3)
	timeline := computeNetworthTimeline(db, postings, false, d3)
	require.NotEmpty(t, timeline)
	last := timeline[len(timeline)-1]

	assert.Equal(t, last.Date, direct.Date, "Date must match")
	assert.True(t, direct.InvestmentAmount.Equal(last.InvestmentAmount), "InvestmentAmount must match")
	assert.True(t, direct.WithdrawalAmount.Equal(last.WithdrawalAmount), "WithdrawalAmount must match")
	assert.True(t, direct.BalanceAmount.Equal(last.BalanceAmount), "BalanceAmount must match")
	assert.True(t, direct.GainAmount.Equal(last.GainAmount), "GainAmount must match")
	assert.True(t, direct.Contribution.Equal(last.Contribution), "Contribution must match")
	assert.True(t, direct.InvestmentReturn.Equal(last.InvestmentReturn), "InvestmentReturn must match")
	assert.True(t, direct.FXImpact.Equal(last.FXImpact), "FXImpact must match")

	// Verify zero-balance case preserves the early-break date of the final posting
	postingsZero := []posting.Posting{
		{
			Date:      d1,
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(10000),
			Amount:    decimal.NewFromInt(10000),
		},
		{
			Date:      d2,
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(-10000),
			Amount:    decimal.NewFromInt(-10000),
		},
	}
	directZero := computeNetworthDirect(db, postingsZero, d3)
	timelineZero := computeNetworthTimeline(db, postingsZero, false, d3)
	require.NotEmpty(t, timelineZero)
	lastZero := timelineZero[len(timelineZero)-1]
	assert.Equal(t, lastZero.Date, directZero.Date, "Zero-balance Date must match early-break timeline date")
}

func TestComputeFXImpactForCommodity_ExitDayLiquidation(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
currencies:
  - USD
`), ""))
	db := openTestDB(t)
	d1 := mustParseDate("2025-01-01")
	d2 := mustParseDate("2025-01-02")
	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "USD", QuoteCommodity: "INR", Value: decimal.NewFromInt(80), Date: d1},
		{CommodityName: "USD", QuoteCommodity: "INR", Value: decimal.NewFromInt(85), Date: d2},
	}).Error)

	fxState := map[string]networthFXState{}
	// Day 1: hold 100 USD at rate 80
	imp1 := computeFXImpactForCommodity(db, "USD", networthRunningSum{balanceUnits: decimal.NewFromInt(100)}, utils.EndOfDay(d1), fxState)
	assert.True(t, imp1.IsZero())
	// Day 2: liquidate to 0 USD when rate moved to 85 -> exit-day FX impact = 100 * (85 - 80) = 500
	imp2 := computeFXImpactForCommodity(db, "USD", networthRunningSum{balanceUnits: decimal.Zero}, utils.EndOfDay(d2), fxState)
	assert.True(t, imp2.Equal(decimal.NewFromInt(500)), "expected exit-day FX impact 500, got %s", imp2)
	_, stillTracked := fxState["USD"]
	assert.False(t, stillTracked)
}
