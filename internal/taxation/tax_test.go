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
