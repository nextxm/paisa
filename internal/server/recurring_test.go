package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeRecurringTransactionsAsOf(t *testing.T) {
	asOf := time.Date(2024, 4, 15, 0, 0, 0, 0, time.UTC)

	postings := []posting.Posting{
		// Monthly rent (3 occurrences -> included, interval 30 days)
		{TransactionID: "r1", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Account: "Expenses:Rent", TagRecurring: "rent", TagPeriod: "monthly", Amount: decimal.NewFromInt(20000)},
		{TransactionID: "r2", Date: time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC), Account: "Expenses:Rent", TagRecurring: "rent", TagPeriod: "monthly", Amount: decimal.NewFromInt(20000)},
		{TransactionID: "r3", Date: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), Account: "Expenses:Rent", TagRecurring: "rent", TagPeriod: "monthly", Amount: decimal.NewFromInt(20000)},
		// Future posting after asOfDate -> ignored
		{TransactionID: "r4", Date: time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC), Account: "Expenses:Rent", TagRecurring: "rent", TagPeriod: "monthly", Amount: decimal.NewFromInt(20000)},
		// Single occurrence -> excluded because len(Transactions) <= 1
		{TransactionID: "s1", Date: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC), Account: "Expenses:OneOff", TagRecurring: "oneoff", Amount: decimal.NewFromInt(500)},
	}

	seqs := ComputeRecurringTransactionsAsOf(postings, asOf)
	require.Len(t, seqs, 1)
	assert.Equal(t, "rent", seqs[0].Key)
	assert.Equal(t, "monthly", seqs[0].Period)
	assert.Equal(t, 30, seqs[0].Interval)
	assert.Len(t, seqs[0].Transactions, 3)
	// Most recent transaction is first
	assert.Equal(t, "r3", seqs[0].Transactions[0].ID)
}

func TestGetRecurringTransactionsAsOf_EmptyDB(t *testing.T) {
	db := openTestDB(t)
	res := GetRecurringTransactionsAsOf(db, time.Date(2024, 4, 15, 0, 0, 0, 0, time.UTC))
	seqs, ok := res["transaction_sequences"].([]TransactionSequence)
	require.True(t, ok)
	assert.Empty(t, seqs)
}
