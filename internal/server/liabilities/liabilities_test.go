package liabilities

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openLiabilitiesTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))
	return db
}

func loadLiabilitiesTestConfig(t *testing.T) {
	t.Helper()
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ndefault_currency: INR\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
}

func seedLiabilityPostings(t *testing.T, db *gorm.DB) {
	t.Helper()
	rows := []posting.Posting{
		{
			TransactionID: "l1",
			Date:          time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Liabilities:Loan:Car",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(-10000),
			Quantity:      decimal.NewFromInt(-10000),
			AmountNum:     -10000,
			QuantityNum:   -10000,
		},
		{
			TransactionID: "l2",
			Date:          time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Liabilities:Loan:Car",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(2500),
			Quantity:      decimal.NewFromInt(2500),
			AmountNum:     2500,
			QuantityNum:   2500,
		},
		{
			TransactionID: "l3",
			Date:          time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
			Account:       "Expenses:Interest:Loan:Car",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(100),
			Quantity:      decimal.NewFromInt(100),
			AmountNum:     100,
			QuantityNum:   100,
		},
	}
	for _, r := range rows {
		require.NoError(t, db.Create(&r).Error)
	}
}

func TestGetBalanceAsOf(t *testing.T) {
	loadLiabilitiesTestConfig(t)
	db := openLiabilitiesTestDB(t)
	seedLiabilityPostings(t, db)

	asOf := time.Date(2024, 2, 15, 0, 0, 0, 0, time.UTC)
	res := GetBalanceAsOf(db, asOf)
	breakdowns, ok := res["liability_breakdowns"].(map[string]AssetBreakdown)
	require.True(t, ok)

	car, ok := breakdowns["Liabilities:Loan:Car"]
	require.True(t, ok)
	assert.True(t, decimal.NewFromInt(10000).Equal(car.DrawnAmount))
	assert.True(t, decimal.NewFromInt(2600).Equal(car.RepaidAmount))
	assert.True(t, decimal.NewFromInt(7500).Equal(car.BalanceAmount))
	assert.True(t, decimal.NewFromInt(100).Equal(car.InterestAmount))
	require.Len(t, car.OriginalBalances, 1)
	assert.Equal(t, "INR", car.OriginalBalances[0].Currency)
	assert.True(t, decimal.NewFromInt(7500).Equal(car.OriginalBalances[0].Amount))
}

func TestGetInterestAsOf(t *testing.T) {
	loadLiabilitiesTestConfig(t)
	db := openLiabilitiesTestDB(t)
	seedLiabilityPostings(t, db)

	asOf := time.Date(2024, 2, 5, 0, 0, 0, 0, time.UTC)
	res := GetInterestAsOf(db, asOf)
	interests, ok := res["interest_timeline_breakdown"].([]Interest)
	require.True(t, ok)
	require.Len(t, interests, 1)
	assert.Equal(t, "Liabilities:Loan:Car", interests[0].Account)
	assert.NotEmpty(t, interests[0].OverviewTimeline)
}

func TestGetRepaymentAsOf(t *testing.T) {
	loadLiabilitiesTestConfig(t)
	db := openLiabilitiesTestDB(t)
	seedLiabilityPostings(t, db)

	asOf := time.Date(2024, 2, 15, 0, 0, 0, 0, time.UTC)
	res := GetRepaymentAsOf(db, asOf)
	repayments, ok := res["repayments"].([]posting.Posting)
	require.True(t, ok)
	// 1 credit liability posting (negative amount) + 1 interest expense posting
	assert.Len(t, repayments, 2)
}
