package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/projection/simulator"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimulator_RealTermsTaxDragPostFIREIncomeAndStressTests(t *testing.T) {
	base := simulator.DefaultConfig()
	base.Iterations = 100
	base.MonthsToProject = 120
	base.StartDate = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	base.CurrentNetworth = decimal.NewFromInt(5000000)
	base.MonthlyContrib = decimal.NewFromInt(50000)
	base.AnnualExpenses = decimal.NewFromInt(600000)

	nominal := simulator.Run(base)
	require.Len(t, nominal.StressTests, 3)

	// RealTerms deflates future P50 balances below nominal P50
	realCfg := base
	realCfg.RealTerms = true
	realRes := simulator.Run(realCfg)
	assert.True(t, realRes.RealTerms)
	nomEnd := nominal.Bands["p50"][len(nominal.Bands["p50"])-1].BalanceAmount
	realEnd := realRes.Bands["p50"][len(realRes.Bands["p50"])-1].BalanceAmount
	assert.True(t, realEnd.LessThan(nomEnd), "expected real end %s < nominal end %s", realEnd, nomEnd)

	// Post-FIRE monthly income reduces target corpus; withdrawal tax drag increases target corpus
	incomeCfg := base
	incomeCfg.PostFIREMonthlyIncome = decimal.NewFromInt(20000) // ₹2.4L/yr offsets ₹6L expenses
	incomeRes := simulator.Run(incomeCfg)
	assert.True(t, incomeRes.TargetCorpus.LessThan(nominal.TargetCorpus))

	dragCfg := base
	dragCfg.WithdrawalTaxDragPct = decimal.NewFromInt(10)
	dragRes := simulator.Run(dragCfg)
	assert.True(t, dragRes.TargetCorpus.GreaterThan(nominal.TargetCorpus))
}

func TestGetProtectionChecklistAsOf_InsuranceAndNominees(t *testing.T) {
	loadTestConfig(t, false)
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
accounts:
  - name: Assets:Equity:Nifty
    nominee_verified: true
protection:
  term_life_cover: 20000000
  health_cover: 1500000
  policies:
    - name: HDFC Ergo Optima
      type: health
      cover_amount: 1500000
      renewal_date: "2026-07-01"
`), ""))
	db := openTestDB(t)
	cache.Clear()

	asOf := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{ID: 1, Account: "Assets:Equity:Nifty", Commodity: "INR", Quantity: decimal.NewFromInt(1000000), Amount: decimal.NewFromInt(1000000), Date: asOf},
		{ID: 2, Account: "Assets:Checking:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(200000), Amount: decimal.NewFromInt(200000), Date: asOf},
		{ID: 3, Account: "Income:Salary", Commodity: "INR", Quantity: decimal.NewFromInt(-1200000), Amount: decimal.NewFromInt(-1200000), Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
	}).Error)

	res := GetProtectionChecklistAsOf(db, asOf)
	assert.True(t, res.TermLifeAdequate)
	assert.True(t, res.HealthCoverAdequate)
	assert.Equal(t, 1, res.VerifiedNomineeCount)
	assert.Equal(t, 2, res.TotalActiveAssetCount)
	assert.Contains(t, res.UnverifiedNomineeSample, "Assets:Checking:Bank")
	require.Len(t, res.Policies, 1)
	assert.Equal(t, "renewing_soon", res.Policies[0].Status)
	assert.GreaterOrEqual(t, res.ReadinessScore, 80)
}
