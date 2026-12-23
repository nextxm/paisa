package server

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreditCardsSummaryAndDetail(t *testing.T) {
	orig := config.GetConfig()
	yaml := `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
credit_cards:
  - account: Liabilities:CreditCard:HDFC
    network: visa
    number: "1234"
    statement_end_day: 15
    due_day: 5
    expiration_date: "2028-12-31"
    credit_limit: 100000
`
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	utils.SetNow("2024-03-20")
	defer utils.UnsetNow()

	db := openTestDB(t)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "cc-1",
		Date:          time.Date(2024, 2, 10, 0, 0, 0, 0, time.UTC),
		Account:       "Liabilities:CreditCard:HDFC",
		Commodity:     "INR",
		Amount:        decimal.NewFromInt(-5000),
		Quantity:      decimal.NewFromInt(-5000),
		AmountNum:     -5000,
		QuantityNum:   -5000,
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "cc-2",
		Date:          time.Date(2024, 2, 20, 0, 0, 0, 0, time.UTC),
		Account:       "Liabilities:CreditCard:HDFC",
		Commodity:     "INR",
		Amount:        decimal.NewFromInt(2000),
		Quantity:      decimal.NewFromInt(2000),
		AmountNum:     2000,
		QuantityNum:   2000,
	}).Error)

	all := GetCreditCards(db)
	cards, ok := all["creditCards"].([]CreditCardSummary)
	require.True(t, ok)
	require.Len(t, cards, 1)
	assert.Equal(t, "Liabilities:CreditCard:HDFC", cards[0].Account)
	assert.True(t, decimal.NewFromInt(3000).Equal(cards[0].Balance))

	detail := GetCreditCard(db, "Liabilities:CreditCard:HDFC")
	assert.Equal(t, true, detail["found"])

	missing := GetCreditCard(db, "Liabilities:CreditCard:Unknown")
	assert.Equal(t, false, missing["found"])
}
