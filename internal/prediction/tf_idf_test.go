package prediction

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTokenizeAndTfIdf(t *testing.T) {
	tokens := tokenize("Blue Tokai (Coffee)/UPI:123")
	assert.Equal(t, []string{"blue", "tokai", "coffee", "upi", "123"}, tokens)

	ClearCache()
	t.Cleanup(ClearCache)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))

	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "p1",
		Date:          time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		Account:       "Expenses:Coffee",
		Payee:         "Blue Tokai",
		Commodity:     "INR",
		Amount:        decimal.NewFromInt(250),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "p2",
		Date:          time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
		Account:       "Expenses:Groceries",
		Payee:         "BigBasket",
		Commodity:     "INR",
		Amount:        decimal.NewFromInt(1500),
	}).Error)

	res := GetTfIdf(db)
	vec, ok := res["tf_idf"].(map[string]map[string]float64)
	require.True(t, ok)
	assert.Contains(t, vec, "Expenses:Coffee")
	assert.Contains(t, vec["Expenses:Coffee"], "blue")
	assert.Greater(t, vec["Expenses:Coffee"]["blue"], 0.0)
}
