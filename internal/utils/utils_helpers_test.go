package utils

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/google/btree"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testGroupItem struct {
	date   time.Time
	amount decimal.Decimal
}

func (g testGroupItem) GroupDate() time.Time { return g.date }

type testBTreeItem int

func (i testBTreeItem) Less(than btree.Item) bool { return i < than.(testBTreeItem) }

func loadUtilsTestConfig(t *testing.T, yaml string) {
	t.Helper()
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})
}

func TestFinancialYearBoundaries(t *testing.T) {
	loadUtilsTestConfig(t, `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
financial_year_starting_month: 4
`)

	beforeApril := time.Date(2024, time.March, 31, 0, 0, 0, 0, time.UTC)
	onApril := time.Date(2024, time.April, 1, 0, 0, 0, 0, time.UTC)

	assert.Equal(t, "2023-24", FY(beforeApril))
	assert.Equal(t, "2024-25", FY(onApril))
	assert.Equal(t, "2023 - 24", FYHuman(beforeApril))
	assert.Equal(t, "2024 - 25", FYHuman(onApril))

	start, end := ParseFY("2024 - 25")
	assert.Equal(t, time.Date(2024, time.April, 1, 0, 0, 0, 0, time.UTC), start)
	assert.Equal(t, 2025, end.Year())
	assert.Equal(t, time.March, end.Month())
	assert.Equal(t, 31, end.Day())

	// Calendar year mode (January start)
	loadUtilsTestConfig(t, `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
financial_year_starting_month: 1
`)
	assert.Equal(t, "2024", FY(beforeApril))
	assert.Equal(t, "2024", FYHuman(onApril))
}

func TestMatchAccountAndFlags(t *testing.T) {
	loadUtilsTestConfig(t, `journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
checking_accounts:
  - Assets:Checking
inactive_accounts:
  - Assets:Old:*
accounts:
  - name: Assets:ClosedLeaf
    inactive: true
`)

	assert.True(t, MatchAccount("Assets:Checking:SBI", "Assets:Checking"))
	assert.False(t, MatchAccount("Assets:Checking2", "Assets:Checking"))
	assert.True(t, MatchAccount("Assets:Equity:TCS", "Assets:*:TCS"))
	assert.True(t, MatchAccount("Assets:Equity:INFY", "regex:^Assets:Equity:(TCS|INFY)$"))
	assert.False(t, MatchAccount("Assets:Equity:WIPRO", "regex:^Assets:Equity:(TCS|INFY)$"))

	assert.True(t, IsCheckingAccount("Assets:Checking:SBI"))
	assert.False(t, IsCheckingAccount("Expenses:Food"))

	assert.True(t, IsInactiveAccount("Assets:Old:HDFC"))
	assert.True(t, IsInactiveAccount("Assets:ClosedLeaf"))
	assert.False(t, IsInactiveAccount("Assets:Checking:SBI"))

	assert.True(t, IsParent("Assets:Checking:SBI", "Assets:Checking"))
	assert.False(t, IsParent("Assets:Checking", "Assets:Checking"))
	assert.True(t, IsSameOrParent("Assets:Checking", "Assets:Checking"))
	assert.True(t, IsExpenseInterestAccount("Expenses:Interest:HomeLoan"))
	assert.False(t, IsExpenseInterestAccount("Expenses:Food"))
}

func TestGroupingAndCollections(t *testing.T) {
	loadUtilsTestConfig(t, "journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: UTC\nfinancial_year_starting_month: 4\n")

	d1 := time.Date(2024, time.March, 15, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2024, time.April, 10, 0, 0, 0, 0, time.UTC)
	items := []testGroupItem{
		{date: d1, amount: decimal.NewFromInt(100)},
		{date: d2, amount: decimal.NewFromInt(250)},
	}

	assert.Len(t, GroupByDate(items), 2)
	assert.Len(t, GroupByMonth(items), 2)
	assert.Contains(t, GroupByFY(items), "2023 - 24")
	assert.Contains(t, GroupByFY(items), "2024 - 25")

	cutoff := time.Date(2024, time.April, 1, 0, 0, 0, 0, time.UTC)
	byCutoff := GroupByYearCutoffAt(items, cutoff)
	assert.Len(t, byCutoff["2023 - 24"], 1)
	assert.Len(t, byCutoff["2024 - 25"], 1)

	total := SumBy(items, func(i testGroupItem) decimal.Decimal { return i.amount })
	assert.True(t, decimal.NewFromInt(350).Equal(total))

	assert.Equal(t, []string{"a", "b", "c"}, SortedKeys(map[string]int{"c": 3, "a": 1, "b": 2}))
	assert.Equal(t, "hello", UnQuote(`"hello"`))
	assert.Equal(t, "a", UnQuote("a"))
	assert.Equal(t, d2, MaxTime(d1, d2))
}

func TestBTreeHelpers(t *testing.T) {
	tree := btree.New(2)
	tree.ReplaceOrInsert(testBTreeItem(10))
	tree.ReplaceOrInsert(testBTreeItem(20))
	tree.ReplaceOrInsert(testBTreeItem(30))

	hit := BTreeDescendFirstLessOrEqual(tree, testBTreeItem(25))
	assert.Equal(t, testBTreeItem(20), hit)

	slice := BTreeToSlice[testBTreeItem](tree)
	assert.Equal(t, []testBTreeItem{30, 20, 10}, slice)
}
