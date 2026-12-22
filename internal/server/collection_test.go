package server

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollectionMatchesAccount(t *testing.T) {
	col := config.CollectionConfig{
		ID:              "daily",
		Name:            "Daily",
		Accounts:        []string{"Assets:Checking:*", "Expenses:Food"},
		ExcludeAccounts: []string{"Assets:Checking:Escrow"},
	}

	assert.True(t, CollectionMatchesAccount(col, "Assets:Checking:Main"))
	assert.True(t, CollectionMatchesAccount(col, "Expenses:Food"))
	assert.True(t, CollectionMatchesAccount(col, "Expenses:Food:Dining"))
	assert.False(t, CollectionMatchesAccount(col, "Assets:Checking:Escrow"))
	assert.False(t, CollectionMatchesAccount(col, "Assets:Brokerage:Stocks"))
}

func TestResolveCollectionDB_ScopesPostings(t *testing.T) {
	ClearCollectionDBCache()
	t.Cleanup(ClearCollectionDBCache)

	db := openTestDB(t)
	prev := config.GetConfig()
	yamlCfg := []byte("journal_path: /tmp/test.ledger\ndb_path: /tmp/test.db\ncollections:\n  - id: personal\n    name: Personal\n    accounts:\n      - \"Assets:Personal:*\"\n")
	require.NoError(t, config.LoadConfig(yamlCfg, ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+prev.JournalPath+"\ndb_path: "+prev.DBPath+"\n"), "")
	})

	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-1",
		Date:          time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Account:       "Assets:Personal:Bank",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(1000),
		Amount:        decimal.NewFromInt(1000),
		MarketAmount:  decimal.NewFromInt(1000),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-2",
		Date:          time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Account:       "Assets:Business:Bank",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(5000),
		Amount:        decimal.NewFromInt(5000),
		MarketAmount:  decimal.NewFromInt(5000),
	}).Error)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/dashboard?collection=personal", nil)

	scoped := resolveCollectionDB(c, db)
	require.NotNil(t, scoped)
	assert.NotEqual(t, db, scoped)

	ps := query.Init(scoped).All()
	require.Len(t, ps, 1)
	assert.Equal(t, "Assets:Personal:Bank", ps[0].Account)

	// Without collection param, returns original DB
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest("GET", "/api/dashboard", nil)
	assert.Equal(t, db, resolveCollectionDB(c2, db))
}
