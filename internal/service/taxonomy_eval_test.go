package service

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fPtr(v float64) *float64 {
	return &v
}

func TestEvaluateTaxonomyFromHoldings_SpecificitySplitsAndWarnings(t *testing.T) {
	tax := config.TaxonomyConfig{
		ID:   "asset_classes",
		Name: "Asset Classes",
		Categories: []config.TaxonomyCategoryConfig{
			{
				ID:     "equities",
				Name:   "Equities",
				Color:  "#3b82f6",
				Target: fPtr(70),
				Children: []config.TaxonomyCategoryConfig{
					{
						ID:     "eq_dom",
						Name:   "Domestic",
						Color:  "#60a5fa",
						Target: fPtr(52.5),
						Assignments: []config.TaxonomyAssignmentConfig{
							// Commodity-level rule: NIFTYBEES -> 100% Domestic
							{Commodity: "NIFTYBEES", Weight: 100},
							// Holding-level override: Kuvera NIFTYBEES -> 60% Domestic (overrides commodity rule)
							{Account: "Assets:MF:Kuvera", Commodity: "NIFTYBEES", Weight: 60},
							// Partial assignment: HYBRID -> 65% Domestic (35% left unclassified)
							{Commodity: "HYBRID", Weight: 65},
						},
					},
					{
						ID:     "eq_intl",
						Name:   "International",
						Color:  "#2563eb",
						Target: fPtr(17.5),
						Assignments: []config.TaxonomyAssignmentConfig{
							{Account: "Assets:MF:Kuvera", Commodity: "NIFTYBEES", Weight: 40},
						},
					},
				},
			},
			{
				ID:     "debt",
				Name:   "Debt",
				Color:  "#10b981",
				Target: fPtr(30),
				Assignments: []config.TaxonomyAssignmentConfig{
					// Account-prefix rule
					{Account: "Assets:Retirement:*", Weight: 100},
				},
			},
		},
	}

	holdings := []TaxonomyHolding{
		{Account: "Assets:Brokerage:Zerodha", Commodity: "NIFTYBEES", Units: decimal.NewFromInt(10), MarketAmount: decimal.NewFromInt(1000)},
		{Account: "Assets:MF:Kuvera", Commodity: "NIFTYBEES", Units: decimal.NewFromInt(10), MarketAmount: decimal.NewFromInt(1000)},
		{Account: "Assets:MF:Kuvera", Commodity: "HYBRID", Units: decimal.NewFromInt(10), MarketAmount: decimal.NewFromInt(1000)},
		{Account: "Assets:Retirement:PPF", Commodity: "INR", Units: decimal.NewFromInt(1000), MarketAmount: decimal.NewFromInt(1000)},
		{Account: "Assets:Bank:HDFC", Commodity: "INR", Units: decimal.NewFromInt(1000), MarketAmount: decimal.NewFromInt(1000)},
	}

	eval := EvaluateTaxonomyFromHoldings(nil, tax, holdings, nil, time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))

	assert.Equal(t, "5000", eval.TotalPortfolio.String())
	// eq_dom = 1000 (Zerodha NIFTYBEES) + 600 (Kuvera NIFTYBEES) + 650 (HYBRID) = 2250
	// eq_intl = 400 (Kuvera NIFTYBEES)
	// equities = 2250 + 400 = 2650
	// debt = 1000 (PPF)
	// unclassified = 350 (HYBRID 35%) + 1000 (HDFC 100%) = 1350
	require.Len(t, eval.Categories, 2)
	eq := eval.Categories[0]
	debt := eval.Categories[1]
	assert.Equal(t, "2650", eq.TotalAmount.String())
	assert.Equal(t, "2250", eq.Children[0].TotalAmount.String())
	assert.Equal(t, "400", eq.Children[1].TotalAmount.String())
	assert.Equal(t, "1000", debt.TotalAmount.String())

	// Effective target for eq_dom = 70% * 75% = 52.5%
	assert.InDelta(t, 52.5, eq.Children[0].EffectiveTargetPct, 0.01)
	assert.InDelta(t, 53.0, eq.ActualPctTotal, 0.01)
	assert.InDelta(t, 400.0/2650.0*100.0, eq.Children[1].ActualPctParent, 0.01)

	assert.Equal(t, "3650", eval.ClassifiedAmount.String())
	assert.Equal(t, "1350", eval.UnclassifiedAmount.String())
	require.Len(t, eval.Unclassified, 2)
	assert.Equal(t, "Assets:Bank:HDFC", eval.Unclassified[0].Account)
	assert.Equal(t, 100.0, eval.Unclassified[0].UnassignedPct)
	assert.Equal(t, "HYBRID", eval.Unclassified[1].Commodity)
	assert.Equal(t, 35.0, eval.Unclassified[1].UnassignedPct)
	assert.Empty(t, eval.Warnings)
}

func TestEvaluateTaxonomyFromHoldings_OverAssignedAndTargetMismatchWarnings(t *testing.T) {
	tax := config.TaxonomyConfig{
		ID:   "warn_test",
		Name: "Warnings",
		Categories: []config.TaxonomyCategoryConfig{
			{
				ID:     "a",
				Name:   "A",
				Target: fPtr(60),
				Assignments: []config.TaxonomyAssignmentConfig{
					{Commodity: "XYZ", Weight: 70},
				},
			},
			{
				ID:     "b",
				Name:   "B",
				Target: fPtr(20), // Sum = 80% != 100%
				Assignments: []config.TaxonomyAssignmentConfig{
					{Commodity: "XYZ", Weight: 50}, // Total = 120% > 100%
				},
			},
		},
	}

	holdings := []TaxonomyHolding{
		{Account: "Assets:Brokerage", Commodity: "XYZ", Units: decimal.NewFromInt(1), MarketAmount: decimal.NewFromInt(1000)},
	}

	eval := EvaluateTaxonomyFromHoldings(nil, tax, holdings, nil, time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))
	require.Len(t, eval.Warnings, 2)
	assert.Equal(t, "over_assigned", eval.Warnings[0].Kind)
	assert.Equal(t, "target_sum_mismatch", eval.Warnings[1].Kind)
	assert.Equal(t, "1000", eval.ClassifiedAmount.String())
	assert.Equal(t, "0", eval.UnclassifiedAmount.String())
}

func TestEvaluateTaxonomyFromHoldings_PerformanceMetricsAndFIFO(t *testing.T) {
	tax := config.TaxonomyConfig{
		ID:   "perf_test",
		Name: "Performance",
		Categories: []config.TaxonomyCategoryConfig{
			{
				ID:   "equities",
				Name: "Equities",
				Children: []config.TaxonomyCategoryConfig{
					{
						ID:   "winners",
						Name: "Winners",
						Assignments: []config.TaxonomyAssignmentConfig{
							{Commodity: "WIN", Weight: 60},
						},
					},
					{
						ID:   "mixed",
						Name: "Mixed",
						Assignments: []config.TaxonomyAssignmentConfig{
							{Commodity: "WIN", Weight: 40},
							{Commodity: "LOSE", Weight: 100},
						},
					},
				},
			},
			{
				ID:   "zerocost",
				Name: "Zero Cost",
				Assignments: []config.TaxonomyAssignmentConfig{
					{Commodity: "GIFT", Weight: 100},
				},
			},
		},
	}

	holdings := []TaxonomyHolding{
		{
			Account:      "Assets:Brokerage",
			Commodity:    "WIN",
			Units:        decimal.NewFromInt(10),
			CostAmount:   decimal.NewFromInt(800),
			MarketAmount: decimal.NewFromInt(1000),
		},
		{
			Account:      "Assets:Brokerage",
			Commodity:    "LOSE",
			Units:        decimal.NewFromInt(10),
			CostAmount:   decimal.NewFromInt(1200),
			MarketAmount: decimal.NewFromInt(1000),
		},
		{
			Account:      "Assets:Brokerage",
			Commodity:    "GIFT",
			Units:        decimal.NewFromInt(5),
			CostAmount:   decimal.Zero,
			MarketAmount: decimal.NewFromInt(500),
		},
	}

	eval := EvaluateTaxonomyFromHoldings(nil, tax, holdings, nil, time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))
	require.Len(t, eval.Categories, 2)

	eq := eval.Categories[0]
	// Equities total cost = 800 + 1200 = 2000; market = 1000 + 1000 = 2000 -> 0% return
	assert.Equal(t, "2000", eq.TotalCostAmount.String())
	assert.Equal(t, "0", eq.GainAmount.String())
	require.NotNil(t, eq.ReturnPct)
	assert.InDelta(t, 0.0, *eq.ReturnPct, 0.01)

	winners := eq.Children[0]
	// 60% of WIN: cost = 480, market = 600 -> gain = 120 (+25%)
	assert.Equal(t, "480", winners.TotalCostAmount.String())
	assert.Equal(t, "120", winners.GainAmount.String())
	require.NotNil(t, winners.ReturnPct)
	assert.InDelta(t, 25.0, *winners.ReturnPct, 0.01)

	mixed := eq.Children[1]
	// 40% of WIN (cost 320, mkt 400) + 100% of LOSE (cost 1200, mkt 1000) -> cost 1520, mkt 1400, gain -120 (-7.89%)
	assert.Equal(t, "1520", mixed.TotalCostAmount.String())
	assert.Equal(t, "-120", mixed.GainAmount.String())
	require.NotNil(t, mixed.ReturnPct)
	assert.InDelta(t, -7.89, *mixed.ReturnPct, 0.05)

	zeroCost := eval.Categories[1]
	assert.Nil(t, zeroCost.ReturnPct)

	// Verify FIFO cost basis on partial sell
	postings := []posting.Posting{
		{
			ID:           1,
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "ABC",
			Quantity:     decimal.NewFromInt(10),
			Amount:       decimal.NewFromInt(1000),
			MarketAmount: decimal.NewFromInt(1500),
		},
		{
			ID:           2,
			Date:         time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "ABC",
			Quantity:     decimal.NewFromInt(10),
			Amount:       decimal.NewFromInt(1200),
			MarketAmount: decimal.NewFromInt(1500),
		},
		{
			ID:           3,
			Date:         time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "ABC",
			Quantity:     decimal.NewFromInt(-10),
			Amount:       decimal.NewFromInt(-1500),
			MarketAmount: decimal.NewFromInt(-1500),
		},
	}
	agg := aggregateTaxonomyHoldings(postings)
	require.Len(t, agg, 1)
	assert.Equal(t, "10", agg[0].Units.String())
	assert.Equal(t, "1200", agg[0].CostAmount.String())
	assert.Equal(t, "1500", agg[0].MarketAmount.String())
}
