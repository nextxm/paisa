package buckets

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimulate_CrashProtectionPreservesB3(t *testing.T) {
	holdings := []Holding{
		{ID: "Assets:Bank:Checking::INR", Account: "Assets:Bank:Checking", Commodity: "INR", Value: 2400000, AutoBucket: Bucket1, Bucket: Bucket1},
		{ID: "Assets:Debt:Bonds::INR", Account: "Assets:Debt:Bonds", Commodity: "INR", Value: 6000000, AutoBucket: Bucket2, Bucket: Bucket2},
		{ID: "Assets:Equity:Index::NIFTY", Account: "Assets:Equity:Index", Commodity: "NIFTY", Value: 30000000, AutoBucket: Bucket3, Bucket: Bucket3},
		{ID: "Assets:RealEstate:Home::HOME", Account: "Assets:RealEstate:Home", Commodity: "HOME", Value: 15000000, AutoBucket: BucketExclude, Bucket: BucketExclude},
	}

	res := Simulate(holdings, SimulationRequest{
		AnnualExpenses: 1200000,
		HorizonYears:   30,
		B1TargetYears:  2,
		B2TargetYears:  5,
		RefillRule:     RefillOpportunistic,
		Scenario:       ScenarioCrash,
	})

	assert.Equal(t, 38400000.0, res.TotalCorpus) // Excluded home not counted
	assert.Equal(t, 7.0, res.CrashBufferYears)
	assert.Equal(t, 30, res.SurvivedYears)
	require.Len(t, res.Schedule, 30)
	assert.Equal(t, "B3 Protected", res.Schedule[0].RefillAction)
	assert.Equal(t, "B3 Protected", res.Schedule[1].RefillAction)
	// Year 1 B3 only drops by -25% market return (30M -> 22.5M), no forced selling
	assert.Equal(t, 22500000.0, res.Schedule[0].B3End)
}

func TestSimulate_OverridesAndSetupTransfers(t *testing.T) {
	holdings := []Holding{
		{ID: "h1", Account: "Assets:Bank:HDFC", Commodity: "INR", Value: 1000000, AutoBucket: Bucket1, Bucket: Bucket1},
		{ID: "h2", Account: "Assets:Brokerage:Zerodha", Commodity: "LIQUIDBEES", Value: 500000, AutoBucket: Bucket3, Bucket: Bucket3},
		{ID: "h3", Account: "Assets:Debt:FD", Commodity: "INR", Value: 4000000, AutoBucket: Bucket2, Bucket: Bucket2},
		{ID: "h4", Account: "Assets:Brokerage:Zerodha", Commodity: "NIFTYBEES", Value: 15000000, AutoBucket: Bucket3, Bucket: Bucket3},
	}

	res := Simulate(holdings, SimulationRequest{
		AnnualExpenses: 1200000,
		B1TargetYears:  2,
		B2TargetYears:  5,
		Overrides: map[string]BucketKey{
			"h2": Bucket1,
		},
	})

	assert.Equal(t, 1500000.0, res.B1Current)
	assert.Equal(t, 4000000.0, res.B2Current)
	assert.Equal(t, 15000000.0, res.B3Current)
	require.Len(t, res.SetupTransfers, 2)
	assert.Equal(t, SetupTransfer{From: Bucket2, To: Bucket1, Amount: 900000}, res.SetupTransfers[0])
	assert.Equal(t, SetupTransfer{From: Bucket3, To: Bucket2, Amount: 2000000}, res.SetupTransfers[1])
}

func TestClassifyHolding_NameHeuristics(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

	b1, _ := ClassifyHolding("Assets:Bank:Savings", "INR", now)
	assert.Equal(t, Bucket1, b1)

	b2, _ := ClassifyHolding("Assets:Debt:CorporateFD", "INR", now)
	assert.Equal(t, Bucket2, b2)

	b3, _ := ClassifyHolding("Assets:Equity:VTI", "VTI", now)
	assert.Equal(t, Bucket3, b3)
}
