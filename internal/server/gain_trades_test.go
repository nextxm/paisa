package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputePortfolioTradesFromPostings(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
checking_accounts:
  - Assets:Checking
`), ""))

	asOf := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	postings := []posting.Posting{
		// Checking / currency postings should be ignored
		{
			ID:        1,
			Date:      time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:   "Assets:Checking",
			Commodity: "INR",
			Quantity:  decimal.NewFromInt(10000),
			Amount:    decimal.NewFromInt(10000),
		},
		// Buy 10 NIFTY @ 100 = 1000
		{
			ID:        2,
			Date:      time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:   "Assets:Brokerage",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(10),
			Amount:    decimal.NewFromInt(1000),
		},
		// Buy 10 NIFTY @ 120 = 1200
		{
			ID:        3,
			Date:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
			Account:   "Assets:Brokerage",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(10),
			Amount:    decimal.NewFromInt(1200),
		},
		// Sell 15 NIFTY @ 150 = 2250 -> closes 10 from lot 1 (+500) and 5 from lot 2 (+150)
		{
			ID:        4,
			Date:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:   "Assets:Brokerage",
			Commodity: "NIFTY",
			Quantity:  decimal.NewFromInt(-15),
			Amount:    decimal.NewFromInt(-2250),
		},
	}

	res := computePortfolioTradesFromPostings(nil, postings, asOf, false)
	require.Len(t, res.Trades, 3) // 2 closed slices + 1 open remaining lot (5 units)

	assert.Equal(t, 3, res.Summary.TotalTrades)
	assert.Equal(t, 2, res.Summary.ClosedTrades)
	assert.Equal(t, 1, res.Summary.OpenTrades)
	assert.Equal(t, 2, res.Summary.WinningClosed)
	assert.InDelta(t, 100.0, res.Summary.WinRatePct, 0.01)
	assert.Equal(t, "650", res.Summary.RealizedPnL.String())

	var closedFirst *PortfolioTrade
	var openTrade *PortfolioTrade
	for i := range res.Trades {
		if res.Trades[i].Status == "closed" && res.Trades[i].EntryDate == "2025-01-01" {
			closedFirst = &res.Trades[i]
		}
		if res.Trades[i].Status == "open" {
			openTrade = &res.Trades[i]
		}
	}
	require.NotNil(t, closedFirst)
	assert.Equal(t, "10", closedFirst.Units.String())
	assert.Equal(t, "100", closedFirst.EntryPrice.String())
	assert.Equal(t, "150", closedFirst.ExitPrice.String())
	assert.Equal(t, "500", closedFirst.NetPnL.String())
	assert.InDelta(t, 50.0, closedFirst.ReturnPct, 0.01)
	assert.Equal(t, 365, closedFirst.HoldingDays)

	require.NotNil(t, openTrade)
	assert.Equal(t, "5", openTrade.Units.String())
	assert.Equal(t, "2025-06-01", openTrade.EntryDate)
	assert.Equal(t, "600", openTrade.CostBasis.String())

	filtered := filterTradesByStartDate(res, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	// Closed trades exited on 2026-01-01 (< 2026-01-15) are excluded; open trade remains.
	assert.Equal(t, 1, filtered.Summary.TotalTrades)
	assert.Equal(t, 0, filtered.Summary.ClosedTrades)
	assert.Equal(t, 1, filtered.Summary.OpenTrades)
}
