package query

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

func openQueryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))
	return db
}

func seedQueryPostings(t *testing.T, db *gorm.DB) {
	t.Helper()
	rows := []posting.Posting{
		{
			TransactionID: "t1",
			Date:          time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC),
			Payee:         "Blue Tokai",
			Note:          "Morning coffee",
			Account:       "Expenses:Food:Coffee",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(250),
			Quantity:      decimal.NewFromInt(250),
			AmountNum:     250,
			QuantityNum:   250,
			Status:        "cleared",
		},
		{
			TransactionID: "t1",
			Date:          time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC),
			Payee:         "Blue Tokai",
			Account:       "Assets:Checking:SBI",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(-250),
			Quantity:      decimal.NewFromInt(-250),
			Status:        "cleared",
		},
		{
			TransactionID: "t2",
			Date:          time.Date(2024, 2, 10, 0, 0, 0, 0, time.UTC),
			Payee:         "Supermarket",
			Account:       "Expenses:Food:Groceries",
			Commodity:     "INR",
			Amount:        decimal.NewFromInt(1200),
			Quantity:      decimal.NewFromInt(1200),
			AmountNum:     1200,
			QuantityNum:   1200,
			Status:        "pending",
		},
		{
			TransactionID: "t3",
			Date:          time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC),
			Payee:         "Old Bank",
			Account:       "Assets:Checking:Closed",
			Commodity:     "USD",
			Amount:        decimal.NewFromInt(50),
			Quantity:      decimal.NewFromInt(50),
			Status:        "cleared",
		},
	}
	for _, r := range rows {
		require.NoError(t, db.Create(&r).Error)
	}
}

func TestQuery_FiltersAndAggregations(t *testing.T) {
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ninactive_accounts:\n  - Assets:Checking:Closed\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	db := openQueryTestDB(t)
	seedQueryPostings(t, db)

	// DateRange + Like
	res := Init(db).
		DateRange(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC)).
		Like("Expenses:Food:%").
		All()
	require.Len(t, res, 1)
	assert.Equal(t, "Blue Tokai", res[0].Payee)

	// Status + Credit
	pending := Init(db).Status("pending").Credit().All()
	require.Len(t, pending, 1)
	assert.Equal(t, "Expenses:Food:Groceries", pending[0].Account)

	// SearchText + Desc + Limit + Offset
	searched := Init(db).SearchText("coffee").Desc().Limit(1).Offset(0).All()
	require.Len(t, searched, 1)
	assert.Equal(t, "Expenses:Food:Coffee", searched[0].Account)

	// AccountPrefix + NotAccountPrefix + NotInactive
	activeChecking := Init(db).AccountPrefix("Assets:Checking").NotInactive().All()
	require.Len(t, activeChecking, 1)
	assert.Equal(t, "Assets:Checking:SBI", activeChecking[0].Account)

	// GroupSum
	sums := Init(db).AccountPrefix("Expenses:Food").GroupSum()
	require.Len(t, sums, 2)

	// First and FirstE
	first, err := Init(db).Account("Expenses:Food:Coffee").FirstE()
	require.NoError(t, err)
	assert.Equal(t, "Blue Tokai", first.Payee)

	// Clone independence
	base := Init(db).AccountPrefix("Expenses:Food")
	cloned := base.Clone().Status("cleared")
	assert.Len(t, base.All(), 2)
	assert.Len(t, cloned.All(), 1)
}
