package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeTWR_IgnoresExternalCashflowTiming(t *testing.T) {
	d0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)

	// Day 0: deposit 100, value 100
	// Day 1: +50% return (value 150), then +150 deposit -> Balance 300, NetInvestment 250
	// Day 2: +10% return -> Balance 330, NetInvestment 250
	// True TWR = (1.5 * 1.1 - 1) * 100 = 65.00%
	timeline := []Networth{
		{Date: d0, BalanceAmount: decimal.NewFromInt(100), NetInvestmentAmount: decimal.NewFromInt(100)},
		{Date: d1, BalanceAmount: decimal.NewFromInt(300), NetInvestmentAmount: decimal.NewFromInt(250)},
		{Date: d2, BalanceAmount: decimal.NewFromInt(330), NetInvestmentAmount: decimal.NewFromInt(250)},
	}

	twr := computeTWR(timeline)
	assert.True(t, twr.Equal(decimal.NewFromFloat(65)), "expected TWR 65, got %s", twr)
}

func TestGainAnalytics_BenchmarkPMEAndTWR(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: FUND_A
    type: mutualfund
    price:
      provider: in-mfapi
      code: "100001"
  - name: NIFTY50
    type: stock
    price:
      provider: com-yahoo
      code: "^NSEI"
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "FUND_A", Date: d1, Value: decimal.NewFromInt(100), QuoteCommodity: "INR"},
		{CommodityName: "FUND_A", Date: d2, Value: decimal.NewFromInt(125), QuoteCommodity: "INR"},
		{CommodityName: "NIFTY50", Date: d1, Value: decimal.NewFromInt(20000), QuoteCommodity: "INR"},
		{CommodityName: "NIFTY50", Date: d2, Value: decimal.NewFromInt(22000), QuoteCommodity: "INR"},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "tx1",
			Date:          d1,
			Account:       "Assets:Equity:FundA",
			Commodity:     "FUND_A",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(1000),
		},
		{
			TransactionID: "tx1",
			Date:          d1,
			Account:       "Assets:Checking",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(-1000),
			Amount:        decimal.NewFromInt(-1000),
		},
	}).Error)

	gin.SetMode(gin.TestMode)
	router := Build(db, false)

	// 1. Portfolio /api/gain?benchmark=NIFTY50&as_of_date=2025-01-01
	req := httptest.NewRequest(http.MethodGet, "/api/gain?benchmark=NIFTY50&as_of_date=2025-01-01", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		GainBreakdown []struct {
			Account   string `json:"account"`
			XIRR      string `json:"xirr"`
			TWR       string `json:"twr"`
			Benchmark *struct {
				Benchmark      string `json:"benchmark"`
				BenchmarkXIRR  string `json:"benchmark_xirr"`
				Alpha          string `json:"alpha"`
				BenchmarkValue string `json:"benchmark_value"`
			} `json:"benchmark"`
		} `json:"gain_breakdown"`
		PortfolioBenchmark *struct {
			Benchmark      string `json:"benchmark"`
			BenchmarkXIRR  string `json:"benchmark_xirr"`
			Alpha          string `json:"alpha"`
			BenchmarkValue string `json:"benchmark_value"`
		} `json:"portfolio_benchmark"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.GainBreakdown, 1)
	g := resp.GainBreakdown[0]
	require.NotNil(t, g.Benchmark)
	assert.Equal(t, "NIFTY50", g.Benchmark.Benchmark)
	// 1000 invested in NIFTY50 at 20000 -> 0.05 units -> worth 1100 at 22000 (+10% vs +25% fund)
	assert.Equal(t, "1100", g.Benchmark.BenchmarkValue)
	assert.NotNil(t, resp.PortfolioBenchmark)

	// 2. Account drilldown /api/gain/Assets:Equity:FundA?benchmark=NIFTY50&as_of_date=2025-01-01 includes timeline
	reqAcc := httptest.NewRequest(http.MethodGet, "/api/gain/Assets:Equity:FundA?benchmark=NIFTY50&as_of_date=2025-01-01", nil)
	wAcc := httptest.NewRecorder()
	router.ServeHTTP(wAcc, reqAcc)
	require.Equal(t, http.StatusOK, wAcc.Code)

	var accResp struct {
		GainTimelineBreakdown struct {
			TWR       string `json:"twr"`
			Benchmark *struct {
				Timeline []BenchmarkPoint `json:"timeline"`
			} `json:"benchmark"`
		} `json:"gain_timeline_breakdown"`
	}
	require.NoError(t, json.Unmarshal(wAcc.Body.Bytes(), &accResp))
	require.NotNil(t, accResp.GainTimelineBreakdown.Benchmark)
	require.NotEmpty(t, accResp.GainTimelineBreakdown.Benchmark.Timeline)
}

func TestGetGainExcludesCheckingAndInactiveAccounts(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
checking_accounts:
  - Assets:Checking
  - Assets:Bank:*
inactive_accounts:
  - "regex:^Assets:Old:"
  - Assets:Legacy:*
accounts:
  - name: Assets:Equity:Closed
    inactive: true
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{TransactionID: "tx1", Date: d1, Account: "Assets:Equity:Active", Commodity: "INR", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(1000)},
		{TransactionID: "tx2", Date: d1, Account: "Assets:Bank:HDFC", Commodity: "INR", Quantity: decimal.NewFromInt(5000), Amount: decimal.NewFromInt(5000)},
		{TransactionID: "tx3", Date: d1, Account: "Assets:Old:Broker", Commodity: "INR", Quantity: decimal.NewFromInt(200), Amount: decimal.NewFromInt(200)},
		{TransactionID: "tx4", Date: d1, Account: "Assets:Equity:Closed", Commodity: "INR", Quantity: decimal.NewFromInt(300), Amount: decimal.NewFromInt(300)},
		{TransactionID: "tx5", Date: d1, Account: "Assets:Legacy:FD", Commodity: "INR", Quantity: decimal.NewFromInt(400), Amount: decimal.NewFromInt(400)},
	}).Error)

	gin.SetMode(gin.TestMode)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodGet, "/api/gain?as_of_date=2025-01-01", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		GainBreakdown []struct {
			Account string `json:"account"`
		} `json:"gain_breakdown"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.GainBreakdown, 1)
	assert.Equal(t, "Assets:Equity:Active", resp.GainBreakdown[0].Account)
}

func TestGetGainMatchesFlexibleIncomeAccounts(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
checking_accounts:
  - Assets:Checking
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{TransactionID: "buy1", Date: d1, Account: "Assets:Equity:AAPL", Commodity: "INR", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(1000)},
		{TransactionID: "buy2", Date: d1, Account: "Assets:Debt:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(2000), Amount: decimal.NewFromInt(2000)},
		// Short-form Income:Dividend:AAPL (suffix match)
		{TransactionID: "div1", Date: d2, Account: "Income:Dividend:AAPL", Commodity: "INR", Quantity: decimal.NewFromInt(-50), Amount: decimal.NewFromInt(-50)},
		{TransactionID: "div1", Date: d2, Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(50), Amount: decimal.NewFromInt(50)},
		// Sub-account Income:Interest:Debt:PPF:FY24 (prefix match)
		{TransactionID: "int1", Date: d2, Account: "Income:Interest:Debt:PPF:FY24", Commodity: "INR", Quantity: decimal.NewFromInt(-100), Amount: decimal.NewFromInt(-100)},
		{TransactionID: "int1", Date: d2, Account: "Assets:Debt:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100)},
	}).Error)

	gin.SetMode(gin.TestMode)
	router := Build(db, false)

	req := httptest.NewRequest(http.MethodGet, "/api/gain?as_of_date=2025-01-01", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		GainBreakdown []struct {
			Account        string `json:"account"`
			IncomeReceived string `json:"income_received"`
			TTMYield       string `json:"ttm_yield"`
		} `json:"gain_breakdown"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	byAcc := map[string]struct {
		income string
		yield  string
	}{}
	for _, g := range resp.GainBreakdown {
		byAcc[g.Account] = struct {
			income string
			yield  string
		}{g.IncomeReceived, g.TTMYield}
	}
	assert.Equal(t, "50", byAcc["Assets:Equity:AAPL"].income)
	assert.Equal(t, "5", byAcc["Assets:Equity:AAPL"].yield)
	assert.Equal(t, "100", byAcc["Assets:Debt:PPF"].income)
}

func TestGetGain_ReinvestedInterestNotDoubleCounted(t *testing.T) {
	loadTestConfig(t, false)
	db := openTestDB(t)
	service.ClearInterestCache()
	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]posting.Posting{
		{TransactionID: "buy1", Date: d1, Account: "Assets:Debt:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(1000)},
		{TransactionID: "int1", Date: d2, Account: "Income:Interest:Debt:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(-100), Amount: decimal.NewFromInt(-100)},
		{TransactionID: "int1", Date: d2, Account: "Assets:Debt:PPF", Commodity: "INR", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100)},
	}).Error)

	resp := GetGainAsOf(db, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	gains := resp["gain_breakdown"].([]Gain)
	require.Len(t, gains, 1)
	assert.True(t, gains[0].IncomeReceived.Equal(decimal.NewFromInt(100)))
	assert.True(t, gains[0].PriceAppreciation.Equal(decimal.NewFromInt(100)))
	// TotalReturn must be 100, not 200 (reinvested interest is already in PriceAppreciation)
	assert.True(t, gains[0].TotalReturn.Equal(decimal.NewFromInt(100)), "expected TotalReturn 100, got %s", gains[0].TotalReturn)
}

func TestGetGain_QuantityAndAssetCurrencyXIRR(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
commodities:
  - name: AAPL
    type: stock
    price:
      provider: com-yahoo
      code: AAPL
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "USD", QuoteCommodity: "INR", Date: d1, Value: decimal.NewFromInt(80)},
		{CommodityName: "USD", QuoteCommodity: "INR", Date: d2, Value: decimal.NewFromInt(85)},
		{CommodityName: "AAPL", QuoteCommodity: "USD", Date: d1, Value: decimal.NewFromInt(100)},
		{CommodityName: "AAPL", QuoteCommodity: "USD", Date: d2, Value: decimal.NewFromInt(120)},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "buy-aapl",
			Date:          d1,
			Account:       "Assets:Equity:AAPL",
			Commodity:     "AAPL",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(80000),
		},
		{
			TransactionID: "buy-aapl",
			Date:          d1,
			Account:       "Assets:Checking",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(-80000),
			Amount:        decimal.NewFromInt(-80000),
		},
	}).Error)

	resp := GetGainAsOf(db, d2)
	gains := resp["gain_breakdown"].([]Gain)
	require.Len(t, gains, 1)

	g := gains[0]
	assert.True(t, g.Networth.BalanceUnits.Equal(decimal.NewFromInt(10)), "expected 10 units, got %s", g.Networth.BalanceUnits)
	assert.Equal(t, "USD", g.AssetCurrency)
	// USD return: $1000 -> $1200 over 366 days (~19.94%)
	// INR return: 80000 -> 102000 over 366 days (~27.42%)
	assert.True(t, g.AssetXIRR.GreaterThan(decimal.NewFromFloat(19)) && g.AssetXIRR.LessThan(decimal.NewFromFloat(21)),
		"expected USD XIRR ~20%%, got %s", g.AssetXIRR)
	assert.True(t, g.XIRR.GreaterThan(g.AssetXIRR),
		"expected INR XIRR (%s) > USD XIRR (%s) when USD appreciates vs INR", g.XIRR, g.AssetXIRR)

	require.NotNil(t, g.AssetValues)
	assert.True(t, g.AssetValues.InvestmentAmount.Equal(decimal.NewFromInt(1000)), "expected USD invested 1000, got %s", g.AssetValues.InvestmentAmount)
	assert.True(t, g.AssetValues.MarketAmount.Equal(decimal.NewFromInt(1200)), "expected USD market 1200, got %s", g.AssetValues.MarketAmount)
	assert.True(t, g.AssetValues.AssetReturn.Equal(decimal.NewFromInt(200)), "expected USD return 200, got %s", g.AssetValues.AssetReturn)
	assert.True(t, g.AssetValues.TotalReturn.Equal(decimal.NewFromInt(200)), "expected USD total return 200, got %s", g.AssetValues.TotalReturn)

	accResp := GetAccountGain(db, "Assets:Equity:AAPL", d2)
	accGain := accResp["gain_timeline_breakdown"].(AccountGain)
	require.NotNil(t, accGain.AssetValues)
	assert.True(t, accGain.AssetValues.MarketAmount.Equal(decimal.NewFromInt(1200)))
	lots := accResp["lots"].([]HoldingLot)
	require.Len(t, lots, 1)
	require.NotNil(t, lots[0].AssetCostBasis)
	require.NotNil(t, lots[0].AssetMarketValue)
	assert.True(t, lots[0].AssetCostBasis.Equal(decimal.NewFromInt(1000)))
	assert.True(t, lots[0].AssetMarketValue.Equal(decimal.NewFromInt(1200)))
}

func TestGetGain_ClosedPositionWithoutPriceHistory(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
`), ""))
	db := openTestDB(t)

	d1 := time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2014, 12, 17, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)

	// Only FX rates exist; no prices for DBSENHI itself.
	require.NoError(t, db.Create(&[]price.Price{
		{CommodityName: "SGD", QuoteCommodity: "INR", Date: d1, Value: decimal.NewFromInt(48)},
		{CommodityName: "SGD", QuoteCommodity: "INR", Date: d2, Value: decimal.NewFromInt(50)},
	}).Error)

	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "buy-dbs",
			Date:          d1,
			Account:       "Assets:MF:DBSENHI",
			Commodity:     "DBSENHI",
			Quantity:      decimal.NewFromInt(100),
			Amount:        decimal.NewFromInt(4800), // 100 SGD @ 48 INR
		},
		{
			TransactionID: "sell-dbs",
			Date:          d2,
			Account:       "Assets:MF:DBSENHI",
			Commodity:     "DBSENHI",
			Quantity:      decimal.NewFromInt(-100),
			Amount:        decimal.NewFromInt(-5000), // cost 100 SGD @ 50 INR
		},
		{
			TransactionID: "sell-dbs",
			Date:          d2,
			Account:       "Income:CapitalGains:MF:DBSENHI",
			Commodity:     "SGD",
			Quantity:      decimal.NewFromInt(-5),
			Amount:        decimal.NewFromInt(-250), // +5 SGD gain @ 50 INR
		},
	}).Error)

	resp := GetGainAsOf(db, asOf)
	gains := resp["gain_breakdown"].([]Gain)
	require.Len(t, gains, 1)

	g := gains[0]
	assert.True(t, g.Networth.BalanceUnits.IsZero(), "expected 0 units, got %s", g.Networth.BalanceUnits)
	assert.True(t, g.Networth.BalanceAmount.IsZero(), "expected 0 market value for closed position without price history, got %s", g.Networth.BalanceAmount)
	assert.Equal(t, "SGD", g.AssetCurrency)
	assert.True(t, g.XIRR.GreaterThan(decimal.Zero), "expected positive INR XIRR, got %s", g.XIRR)
	assert.True(t, g.AssetXIRR.GreaterThan(decimal.Zero), "expected positive SGD XIRR, got %s", g.AssetXIRR)

	require.NotNil(t, g.AssetValues)
	assert.True(t, g.AssetValues.MarketAmount.IsZero(), "expected 0 SGD market value, got %s", g.AssetValues.MarketAmount)
	assert.True(t, g.AssetValues.TotalReturn.Equal(decimal.NewFromInt(5)), "expected 5 SGD total return, got %s", g.AssetValues.TotalReturn)

	cfs := service.BuildXIRRCashflowsAt(db, g.Postings, asOf)
	require.NotEmpty(t, cfs)
	assert.Equal(t, 0.0, cfs[len(cfs)-1].Amount, "expected 0 terminal cashflow for closed position")

	assetCfs := service.BuildXIRRCashflowsInCurrencyAt(db, g.Postings, "SGD", asOf)
	require.NotEmpty(t, assetCfs)
	assert.Equal(t, 0.0, assetCfs[len(assetCfs)-1].Amount, "expected 0 terminal SGD cashflow for closed position")
}

func TestComputeMonthlyReturnsHeatmap(t *testing.T) {
	assert.Nil(t, computeMonthlyReturnsHeatmap(nil))

	timeline := []Networth{
		{
			Date:                time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			BalanceAmount:       decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
		},
		{
			// Jan 2025: +10% (1000 -> 1100, 0 flow)
			Date:                time.Date(2025, 1, 31, 0, 0, 0, 0, time.UTC),
			BalanceAmount:       decimal.NewFromInt(1100),
			NetInvestmentAmount: decimal.NewFromInt(1000),
		},
		{
			// Feb 2025: +500 inflow, ending 1540 -> (1540 - 500 - 1100) / 1100 = -60 / 1100 = -5.45%
			Date:                time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC),
			BalanceAmount:       decimal.NewFromInt(1540),
			NetInvestmentAmount: decimal.NewFromInt(1500),
		},
		{
			// Jan 2026: +5% (1540 -> 1617, 0 flow)
			Date:                time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			BalanceAmount:       decimal.NewFromInt(1617),
			NetInvestmentAmount: decimal.NewFromInt(1500),
		},
	}

	rows := computeMonthlyReturnsHeatmap(timeline)
	require.Len(t, rows, 2)

	// Sorted descending by year: 2026 first, then 2025
	assert.Equal(t, 2026, rows[0].Year)
	assert.InDelta(t, 5.0, rows[0].Months[1], 0.01)
	assert.InDelta(t, 5.0, rows[0].YTD, 0.01)

	assert.Equal(t, 2025, rows[1].Year)
	assert.InDelta(t, 10.0, rows[1].Months[1], 0.01)
	assert.InDelta(t, -5.45, rows[1].Months[2], 0.01)
	// Compounded 2025 YTD: 1.10 * (1 - 60/1100) - 1 = 1.10 * 0.9454545 - 1 = +4.0%
	assert.InDelta(t, 4.0, rows[1].YTD, 0.02)
}

func TestComputePerformanceWaterfalls(t *testing.T) {
	assert.Nil(t, computePerformanceWaterfalls(nil, nil, time.Now()))

	timeline := []Networth{
		{
			Date:                time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
			InvestmentReturn:    decimal.Zero,
			FXImpact:            decimal.Zero,
			BalanceAmount:       decimal.NewFromInt(1000),
		},
		{
			Date:                time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
			InvestmentReturn:    decimal.NewFromInt(200),
			FXImpact:            decimal.NewFromInt(50),
			BalanceAmount:       decimal.NewFromInt(1250),
		},
		{
			Date:                time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1500),
			WithdrawalAmount:    decimal.NewFromInt(100),
			NetInvestmentAmount: decimal.NewFromInt(1400),
			InvestmentReturn:    decimal.NewFromInt(300),
			FXImpact:            decimal.NewFromInt(70),
			BalanceAmount:       decimal.NewFromInt(1770),
		},
	}

	income := []waterfallIncomeItem{
		{Date: time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC), Amount: decimal.NewFromInt(30)},
		{Date: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC), Amount: decimal.NewFromInt(20)},
	}

	asOf := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	wfs := computePerformanceWaterfalls(timeline, income, asOf)
	require.NotEmpty(t, wfs)

	byPeriod := make(map[string]PerformanceWaterfallPeriod, len(wfs))
	for _, w := range wfs {
		byPeriod[w.Period] = w
	}

	ytd, ok := byPeriod["YTD"]
	require.True(t, ok)
	// Start from 2025-12-31 (1250), net flows = +400 (500 contrib - 100 withdraw), ending = 1770 -> priceGain = 120
	assert.Equal(t, "1250", ytd.StartingValue.String())
	assert.Equal(t, "400", ytd.NetFlows.String())
	assert.Equal(t, "120", ytd.PriceGain.String())
	assert.Equal(t, "100", ytd.MarketGain.String())
	assert.Equal(t, "20", ytd.FXGain.String())
	assert.Equal(t, "20", ytd.Income.String())
	assert.Equal(t, "140", ytd.TotalReturn.String())
	assert.Equal(t, "1770", ytd.EndingValue.String())

	all, ok := byPeriod["ALL"]
	require.True(t, ok)
	assert.Equal(t, "0", all.StartingValue.String())
	assert.Equal(t, "1400", all.NetFlows.String())
	assert.Equal(t, "370", all.PriceGain.String())
	assert.Equal(t, "50", all.Income.String())
	assert.Equal(t, "420", all.TotalReturn.String())
	assert.Equal(t, "1770", all.EndingValue.String())
}

func TestComputePeriodSummary(t *testing.T) {
	timeline := []Networth{
		{
			Date:                time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
			BalanceAmount:       decimal.NewFromInt(1000),
		},
		{
			Date:                time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
			InvestmentReturn:    decimal.NewFromInt(200),
			BalanceAmount:       decimal.NewFromInt(1200),
		},
		{
			Date:                time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			InvestmentAmount:    decimal.NewFromInt(1000),
			NetInvestmentAmount: decimal.NewFromInt(1000),
			InvestmentReturn:    decimal.NewFromInt(320),
			BalanceAmount:       decimal.NewFromInt(1320),
		},
	}

	s := computePeriodSummary(timeline, nil, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	require.NotNil(t, s)
	assert.Equal(t, "2026-01-01", s.StartDate)
	assert.Equal(t, "2026-02-01", s.EndDate)
	assert.InDelta(t, 10.0, s.TWR, 0.01)
	assert.Equal(t, "1200", s.Waterfall.StartingValue.String())
	assert.Equal(t, "120", s.Waterfall.PriceGain.String())
	assert.Equal(t, "1320", s.Waterfall.EndingValue.String())
}
