package service

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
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
						Target: fPtr(75),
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
						Target: fPtr(25),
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
