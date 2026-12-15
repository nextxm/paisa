package service

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsStockSplit_ForeignCurrencyNotSplit(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
default_currency: INR
currencies:
  - USD
`), ""))
	db := openTestDB(t)
	transaction.ClearCache()

	d := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "buy-us",
			Date:          d,
			Account:       "Assets:Broker:US",
			Commodity:     "AAPL",
			Quantity:      decimal.NewFromInt(10),
			Amount:        decimal.NewFromInt(150000),
		},
		{
			TransactionID: "buy-us",
			Date:          d,
			Account:       "Assets:Broker:US",
			Commodity:     "USD",
			Quantity:      decimal.NewFromInt(-1800),
			Amount:        decimal.NewFromInt(-150000),
		},
	}).Error)

	var aaplPosting posting.Posting
	require.NoError(t, db.Where("transaction_id = ? AND commodity = ?", "buy-us", "AAPL").First(&aaplPosting).Error)
	assert.False(t, IsStockSplit(db, aaplPosting))
}

func TestIsInterest_WithTDSDeduction(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
default_currency: INR
`), ""))
	db := openTestDB(t)
	ClearInterestCache()

	d := time.Date(2025, 3, 31, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]posting.Posting{
		{
			TransactionID: "fd-int-1",
			Date:          d,
			Payee:         "Bank FD Interest",
			Account:       "Assets:FD:HDFC",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(1800),
			Amount:        decimal.NewFromInt(1800),
		},
		{
			TransactionID: "fd-int-1",
			Date:          d,
			Payee:         "Bank FD Interest",
			Account:       "Expenses:Tax:TDS",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(200),
			Amount:        decimal.NewFromInt(200),
		},
		{
			TransactionID: "fd-int-1",
			Date:          d,
			Payee:         "Bank FD Interest",
			Account:       "Income:Interest:FD",
			Commodity:     "INR",
			Quantity:      decimal.NewFromInt(-2000),
			Amount:        decimal.NewFromInt(-2000),
		},
	}).Error)

	var fdPosting, incPosting posting.Posting
	require.NoError(t, db.Where("account = ?", "Assets:FD:HDFC").First(&fdPosting).Error)
	require.NoError(t, db.Where("account = ?", "Income:Interest:FD").First(&incPosting).Error)

	assert.True(t, IsInterest(db, fdPosting), "TDS-reduced FD interest posting should be recognized via TransactionID")
	assert.False(t, IsInterest(db, incPosting), "Income:Interest posting itself should not be classified as asset interest")
}
