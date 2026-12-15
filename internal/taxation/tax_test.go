package taxation

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/cii"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openTaxTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&cii.CII{}))
	return db
}

func TestCalculate_LeapYearAnniversaryAndLossNonNegativeTax(t *testing.T) {
	db := openTaxTestDB(t)
	comm := config.Commodity{Name: "INFY", TaxCategory: config.Equity}

	// Leap year: bought 2024-01-01, sold 2025-01-01 (366 days, exact 1-year anniversary -> still STCG!)
	buyDate := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	exactAnniv := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	dayAfterAnniv := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)

	resAnniv := Calculate(db, decimal.NewFromInt(10), comm, decimal.NewFromInt(100), buyDate, decimal.NewFromInt(200), exactAnniv)
	assert.True(t, resAnniv.ShortTerm.Equal(decimal.NewFromInt(200))) // 20% of 1000
	assert.True(t, resAnniv.LongTerm.IsZero())
	assert.Equal(t, "STCG", ClassifyTerm(config.Equity, buyDate, exactAnniv))

	resDayAfter := Calculate(db, decimal.NewFromInt(10), comm, decimal.NewFromInt(100), buyDate, decimal.NewFromInt(200), dayAfterAnniv)
	assert.True(t, resDayAfter.LongTerm.Equal(decimal.NewFromInt(125))) // 12.5% of 1000
	assert.True(t, resDayAfter.ShortTerm.IsZero())
	assert.Equal(t, "LTCG", ClassifyTerm(config.Equity, buyDate, dayAfterAnniv))

	// Capital loss should preserve negative Gain/Taxable but produce zero tax
	resLoss := Calculate(db, decimal.NewFromInt(10), comm, decimal.NewFromInt(200), buyDate, decimal.NewFromInt(100), dayAfterAnniv)
	assert.True(t, resLoss.Gain.Equal(decimal.NewFromInt(-1000)))
	assert.True(t, resLoss.Taxable.Equal(decimal.NewFromInt(-1000)))
	assert.True(t, resLoss.LongTerm.IsZero())
	assert.True(t, resLoss.ShortTerm.IsZero())
}

func TestCalculate_MissingCIIDoesNotPanic(t *testing.T) {
	db := openTaxTestDB(t)
	comm := config.Commodity{Name: "DEBTFUND", TaxCategory: config.Debt}

	// Pre-reform debt fund held > 3 years with empty CII table -> should not divide by zero
	buyDate := time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	sellDate := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	res := Calculate(db, decimal.NewFromInt(10), comm, decimal.NewFromInt(100), buyDate, decimal.NewFromInt(150), sellDate)
	assert.True(t, res.Gain.Equal(decimal.NewFromInt(500)))
	assert.True(t, res.LongTerm.Equal(decimal.NewFromInt(100))) // 20% of 500 without panic
}

func TestCalculate_ListedDebtAndPre2010Pre2001CII(t *testing.T) {
	db := openTaxTestDB(t)
	require.NoError(t, db.Create(&[]cii.CII{
		{FinancialYear: "2001-02", CostInflationIndex: 100},
		{FinancialYear: "2004-05", CostInflationIndex: 113},
		{FinancialYear: "2023-24", CostInflationIndex: 348},
	}).Error)

	// ListedDebt bought after Apr 1, 2023 and held > 1 year -> LTCG 12.5% post-Jul 23, 2024 (not Sec 50AA SLAB)
	listedBond := config.Commodity{Name: "NHAI_BOND", TaxCategory: config.ListedDebt}
	buyBond := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)
	sellBond := time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "LTCG", ClassifyTerm(config.ListedDebt, buyBond, sellBond))
	resBond := Calculate(db, decimal.NewFromInt(10), listedBond, decimal.NewFromInt(1000), buyBond, decimal.NewFromInt(1200), sellBond)
	assert.True(t, resBond.LongTerm.Equal(decimal.NewFromInt(250)), "expected 12.5%% of 2000 = 250, got %s", resBond.LongTerm)
	assert.True(t, resBond.Slab.IsZero())

	// Pre-2010 Debt purchase in FY 2004-05 -> CII key "2004-05" (113), not "2004-5"
	debtComm := config.Commodity{Name: "OLD_DEBT", TaxCategory: config.Debt}
	res2004 := Calculate(db, decimal.NewFromInt(1), debtComm, decimal.NewFromInt(113), time.Date(2004, 6, 1, 0, 0, 0, 0, time.UTC), decimal.NewFromInt(500), time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC))
	// Indexed cost = 113 * (348 / 113) = 348; taxable = 500 - 348 = 152; 20% = 30.4
	assert.True(t, res2004.Taxable.Round(2).Equal(decimal.NewFromInt(152)), "expected taxable 152, got %s", res2004.Taxable)

	// Pre-2001 purchase -> base CII "2001-02" (100)
	res1999 := Calculate(db, decimal.NewFromInt(1), debtComm, decimal.NewFromInt(100), time.Date(1999, 5, 1, 0, 0, 0, 0, time.UTC), decimal.NewFromInt(500), time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC))
	// Indexed cost = 100 * (348 / 100) = 348; taxable = 500 - 348 = 152
	assert.True(t, res1999.Taxable.Equal(decimal.NewFromInt(152)), "expected pre-2001 base-year indexed taxable 152, got %s", res1999.Taxable)
}
