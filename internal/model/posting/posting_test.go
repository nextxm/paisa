package posting

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openPostingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))
	return db
}

func TestPostingSplitAndHelpers(t *testing.T) {
	p := Posting{
		Account:   "Assets:Equity:TCS",
		Commodity: "TCS",
		Quantity:  decimal.NewFromInt(10),
		Amount:    decimal.NewFromInt(30000),
	}

	left, right := p.Split(decimal.NewFromInt(9000))
	assert.True(t, decimal.NewFromInt(9000).Equal(left.Amount))
	assert.True(t, decimal.NewFromInt(3).Equal(left.Quantity))
	assert.True(t, decimal.NewFromInt(21000).Equal(right.Amount))
	assert.True(t, decimal.NewFromInt(7).Equal(right.Quantity))

	zeroQty := Posting{Account: "Expenses:Food", Amount: decimal.NewFromInt(100)}
	zl, zr := zeroQty.Split(decimal.NewFromInt(40))
	assert.True(t, decimal.NewFromInt(40).Equal(zl.Amount))
	assert.True(t, decimal.NewFromInt(60).Equal(zr.Amount))
	assert.True(t, zl.Quantity.IsZero())

	p.PreserveOriginalAmount()
	assert.True(t, decimal.NewFromInt(30000).Equal(p.OriginalAmount))

	assert.Equal(t, "Equity:TCS", p.RestName(1))
	assert.Equal(t, "", p.RestName(10))
	assert.True(t, p.HasBehaviour(ASSETS))
	assert.False(t, p.HasBehaviour(EXPENSES))

	cash := Posting{Account: "Assets:Checking:SBI"}
	assert.True(t, cash.HasBehaviour(ASSETS_CASH))
	tax := Posting{Account: "Expenses:Tax:TDS"}
	assert.True(t, tax.HasBehaviour(EXPENSES_TAXES))
}

func TestComputeTransactionHash_OrderIndependent(t *testing.T) {
	d := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	p1 := &Posting{TransactionID: "tx-1", Date: d, Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(-500), Amount: decimal.NewFromInt(-500)}
	p2 := &Posting{TransactionID: "tx-1", Date: d, Account: "Expenses:Food", Commodity: "INR", Quantity: decimal.NewFromInt(500), Amount: decimal.NewFromInt(500)}

	h1 := ComputeTransactionHash([]*Posting{p1, p2})
	h2 := ComputeTransactionHash([]*Posting{p2, p1})
	assert.Equal(t, h1, h2)

	p2Modified := *p2
	p2Modified.Amount = decimal.NewFromInt(501)
	h3 := ComputeTransactionHash([]*Posting{p1, &p2Modified})
	assert.NotEqual(t, h1, h3)
}

func TestDeltaUpsert_TracksAddedUpdatedUnchangedRemoved(t *testing.T) {
	db := openPostingTestDB(t)
	d := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

	initial := []*Posting{
		{TransactionID: "tx-keep", Date: d, Payee: "Cafe", Account: "Expenses:Food", Commodity: "INR", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100)},
		{TransactionID: "tx-update", Date: d, Payee: "Store", Account: "Expenses:Shopping", Commodity: "INR", Quantity: decimal.NewFromInt(200), Amount: decimal.NewFromInt(200)},
		{TransactionID: "tx-remove", Date: d, Payee: "Old", Account: "Expenses:Misc", Commodity: "INR", Quantity: decimal.NewFromInt(50), Amount: decimal.NewFromInt(50)},
	}
	StampTransactionHash(initial)

	added, updated, unchanged, removed, err := DeltaUpsert(db, initial)
	require.NoError(t, err)
	assert.Equal(t, 3, added)
	assert.Equal(t, 0, updated)
	assert.Equal(t, 0, unchanged)
	assert.Equal(t, 0, removed)

	next := []*Posting{
		{TransactionID: "tx-keep", Date: d, Payee: "Cafe", Account: "Expenses:Food", Commodity: "INR", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100)},
		{TransactionID: "tx-update", Date: d, Payee: "Store", Account: "Expenses:Shopping", Commodity: "INR", Quantity: decimal.NewFromInt(350), Amount: decimal.NewFromInt(350)},
		{TransactionID: "tx-new", Date: d, Payee: "New", Account: "Expenses:Travel", Commodity: "INR", Quantity: decimal.NewFromInt(900), Amount: decimal.NewFromInt(900)},
	}
	StampTransactionHash(next)

	added, updated, unchanged, removed, err = DeltaUpsert(db, next)
	require.NoError(t, err)
	assert.Equal(t, 1, added)
	assert.Equal(t, 1, updated)
	assert.Equal(t, 1, unchanged)
	assert.Equal(t, 1, removed)

	var count int64
	require.NoError(t, db.Model(&Posting{}).Count(&count).Error)
	assert.Equal(t, int64(3), count)

	// UpsertAll with empty slice clears the table
	require.NoError(t, UpsertAll(db, nil))
	require.NoError(t, db.Model(&Posting{}).Count(&count).Error)
	assert.Equal(t, int64(0), count)
}
