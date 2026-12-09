package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTagsEndToEnd(t *testing.T) {
	db := openTestDB(t)
	require.NoError(t, db.AutoMigrate(&posting_tag.PostingAttribute{}))

	d1 := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)

	p1 := posting.Posting{
		ID:            1,
		TransactionID: "tx-1",
		Account:       "Expenses:Travel",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(25000),
		Amount:        decimal.NewFromInt(25000),
		Date:          d1,
		Tags:          []string{"japan-2026", "reimbursable"},
		Links:         []string{"trip-42"},
		Metadata:      map[string]string{"receipt": "flight.pdf"},
	}
	p2 := posting.Posting{
		ID:            2,
		TransactionID: "tx-1",
		Account:       "Assets:Bank:Checking",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(-25000),
		Amount:        decimal.NewFromInt(-25000),
		Date:          d1,
		Tags:          []string{"japan-2026", "reimbursable"},
		Links:         []string{"trip-42"},
		Metadata:      map[string]string{"receipt": "flight.pdf"},
	}
	p3 := posting.Posting{
		ID:            3,
		TransactionID: "tx-2",
		Account:       "Expenses:Food",
		Commodity:     "INR",
		Quantity:      decimal.NewFromInt(500),
		Amount:        decimal.NewFromInt(500),
		Date:          d2,
	}

	require.NoError(t, db.Create(&p1).Error)
	require.NoError(t, db.Create(&p2).Error)
	require.NoError(t, db.Create(&p3).Error)
	require.NoError(t, posting_tag.SyncForPostings(db, []*posting.Posting{&p1, &p2, &p3}))

	summary := posting_tag.GetSummary(db)
	require.Len(t, summary.Tags, 2)
	assert.Equal(t, []string{"trip-42"}, summary.Links)
	assert.Equal(t, []string{"receipt"}, summary.MetadataKeys)

	// Cash flow filtered by tag should only include tx-1 (25000)
	asOf := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	cfRes := GetCashFlowAsOfWithTag(db, asOf, "japan-2026")
	flows := cfRes["cash_flows"].([]CashFlow)
	require.Len(t, flows, 1)
	assert.True(t, flows[0].Expenses.Equal(decimal.NewFromInt(25000)))

	// Expense filtered by tag should only include Expenses:Travel
	expRes := GetExpenseAsOfWithTag(db, 1, 2026, "", asOf, "japan-2026")
	expPostings := expRes["expenses"].([]posting.Posting)
	require.Len(t, expPostings, 1)
	assert.Equal(t, "Expenses:Travel", expPostings[0].Account)
	assert.True(t, expPostings[0].Amount.Equal(decimal.NewFromInt(25000)))
}
