package accounting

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

func setupAccountingTestConfig(t *testing.T) {
	t.Helper()
	orig := config.GetConfig()
	yaml := "journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\ndefault_currency: INR\n"
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
}

func TestRegister(t *testing.T) {
	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)

	postings := []posting.Posting{
		{Date: d1, Commodity: "INR", Quantity: decimal.NewFromInt(100)},
		{Date: d1, Commodity: "INR", Quantity: decimal.NewFromInt(50)},
		{Date: d2, Commodity: "INR", Quantity: decimal.NewFromInt(-30)},
	}

	balances := Register(postings)
	require.Len(t, balances, 2)
	assert.Equal(t, d1, balances[0].Date)
	assert.True(t, decimal.NewFromInt(150).Equal(balances[0].Quantity))
	assert.Equal(t, d2, balances[1].Date)
	assert.True(t, decimal.NewFromInt(120).Equal(balances[1].Quantity))
}

func TestFilterByGlob(t *testing.T) {
	ps := []posting.Posting{
		{Account: "Assets:Checking:SBI"},
		{Account: "Assets:Checking:HDFC"},
		{Account: "Expenses:Food"},
		{Account: "Income:CapitalGains:Stocks:TCS"},
	}

	assert.Len(t, FilterByGlob(ps, []string{"Assets:Checking:*"}), 2)
	assert.Len(t, FilterByGlob(ps, []string{"!Expenses:*"}), 3)
	assert.Len(t, FilterByGlob(ps, []string{"Assets:*", "!Assets:Checking:HDFC"}), 2)
	assert.Len(t, FilterByGlob(ps, []string{"Assets:Stocks:*"}), 1)
}

func TestFIFO_CurrencyAndUnits(t *testing.T) {
	setupAccountingTestConfig(t)
	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

	unitPostings := []posting.Posting{
		{ID: 1, Date: d1, Account: "Assets:Equity:TCS", Commodity: "TCS", Quantity: decimal.NewFromInt(10), Amount: decimal.NewFromInt(1000)},
		{ID: 2, Date: d2, Account: "Assets:Equity:TCS", Commodity: "TCS", Quantity: decimal.NewFromInt(5), Amount: decimal.NewFromInt(600)},
		{ID: 3, Date: d3, Account: "Assets:Equity:TCS", Commodity: "TCS", Quantity: decimal.NewFromInt(-12), Amount: decimal.NewFromInt(-1400)},
	}

	remaining := FIFO(unitPostings)
	require.Len(t, remaining, 1)
	assert.True(t, decimal.NewFromInt(3).Equal(remaining[0].Quantity))
	assert.True(t, decimal.NewFromInt(360).Equal(CostBalance(unitPostings)))

	cashPostings := []posting.Posting{
		{ID: 1, Date: d1, Account: "Assets:FD", Commodity: "INR", Quantity: decimal.NewFromInt(1000), Amount: decimal.NewFromInt(1000)},
		{ID: 2, Date: d2, Account: "Assets:FD", Commodity: "INR", Quantity: decimal.NewFromInt(-400), Amount: decimal.NewFromInt(-400)},
	}
	cashRem := FIFO(cashPostings)
	require.Len(t, cashRem, 1)
	assert.True(t, decimal.NewFromInt(600).Equal(cashRem[0].Amount))
}

func TestBalancesAndSorting(t *testing.T) {
	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)

	ps := []posting.Posting{
		{ID: 2, Date: d2, Account: "Assets:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(200), Amount: decimal.NewFromInt(200), MarketAmount: decimal.NewFromInt(210)},
		{ID: 1, Date: d1, Account: "Assets:Bank", Commodity: "INR", Quantity: decimal.NewFromInt(100), Amount: decimal.NewFromInt(100), MarketAmount: decimal.NewFromInt(110)},
	}

	assert.True(t, decimal.NewFromInt(320).Equal(CurrentBalance(ps)))
	assert.True(t, decimal.NewFromInt(300).Equal(CostSum(ps)))

	populated := PopulateBalance(ps)
	assert.Equal(t, uint(1), populated[0].ID)
	assert.True(t, decimal.NewFromInt(100).Equal(populated[0].Balance))
	assert.True(t, decimal.NewFromInt(300).Equal(populated[1].Balance))

	SortDesc(populated)
	assert.Equal(t, uint(2), populated[0].ID)

	grouped := GroupByAccount(populated)
	assert.Len(t, grouped["Assets:Bank"], 2)
}

func TestGroupByMonthlyBillingCycle(t *testing.T) {
	ps := []posting.Posting{
		{Date: time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC)},
		{Date: time.Date(2024, 1, 20, 0, 0, 0, 0, time.UTC)},
	}
	grouped := GroupByMonthlyBillingCycle(ps, 15)
	assert.Len(t, grouped["2024-01"], 1)
	assert.Len(t, grouped["2024-02"], 1)
}

func TestPostingWithBehaviours(t *testing.T) {
	ps := []posting.Posting{
		{Account: "Assets:Checking"},
		{Account: "Expenses:Food"},
	}
	filtered := PostingWithBehaviours(ps, []string{posting.ASSETS})
	require.Len(t, filtered, 1)
	assert.Equal(t, "Assets:Checking", filtered[0].Account)
}

func TestBuildBalancedPostings(t *testing.T) {
	txns := []transaction.Transaction{
		{
			ID: "tx-1",
			Postings: []posting.Posting{
				{Account: "Assets:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(-500), Amount: decimal.NewFromInt(-500)},
				{Account: "Expenses:Food", Commodity: "INR", Quantity: decimal.NewFromInt(300), Amount: decimal.NewFromInt(300)},
				{Account: "Expenses:Coffee", Commodity: "INR", Quantity: decimal.NewFromInt(200), Amount: decimal.NewFromInt(200)},
			},
		},
	}

	pairs := BuildBalancedPostings(txns)
	require.Len(t, pairs, 2)
	assert.Equal(t, "Assets:Checking", pairs[0].From.Account)
	assert.Equal(t, "Expenses:Food", pairs[0].To.Account)
	assert.True(t, decimal.NewFromInt(300).Equal(pairs[0].To.Amount))
	assert.Equal(t, "Assets:Checking", pairs[1].From.Account)
	assert.Equal(t, "Expenses:Coffee", pairs[1].To.Account)
	assert.True(t, decimal.NewFromInt(200).Equal(pairs[1].To.Amount))
}

func TestRegister_MultiCommoditySameDay(t *testing.T) {
	d1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	postings := []posting.Posting{
		{Date: d1, Commodity: "INR", Quantity: decimal.NewFromInt(100)},
		{Date: d1, Commodity: "USD", Quantity: decimal.NewFromInt(50)},
		{Date: d1, Commodity: "INR", Quantity: decimal.NewFromInt(25)},
	}
	balances := Register(postings)
	require.Len(t, balances, 2)
	assert.Equal(t, "INR", balances[0].Commodity)
	assert.True(t, decimal.NewFromInt(125).Equal(balances[0].Quantity))
	assert.Equal(t, "USD", balances[1].Commodity)
	assert.True(t, decimal.NewFromInt(50).Equal(balances[1].Quantity))
}

func TestFilterByGlob_MultiplePositiveWithNegation(t *testing.T) {
	ps := []posting.Posting{
		{Account: "Assets:Checking:SBI"},
		{Account: "Assets:Checking:HDFC"},
		{Account: "Assets:Broker:Zerodha"},
		{Account: "Expenses:Food"},
	}
	filtered := FilterByGlob(ps, []string{"Assets:Checking:*", "Assets:Broker:*", "!Assets:Checking:HDFC"})
	assert.Len(t, filtered, 2)
}
