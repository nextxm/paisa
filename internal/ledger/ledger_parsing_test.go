package ledger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLedgerErrors_ExtractsFileAndLineRange(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(dir, "main.ledger")
	sub := filepath.Join(dir, "2024", "jan.ledger")

	output := "While parsing file \"" + sub + "\", line 14:\n" +
		"While balancing transaction from \"" + sub + "\", lines 12-15:\n" +
		"> 2024/01/05 * Coffee\n" +
		"Error: Transaction does not balance\n"

	errs := parseLedgerErrors(output, journal)
	require.Len(t, errs, 1)
	assert.Equal(t, filepath.Join("2024", "jan.ledger"), errs[0].FileName)
	assert.Equal(t, uint64(12), errs[0].LineFrom)
	assert.Equal(t, uint64(15), errs[0].LineTo)
	assert.Contains(t, errs[0].Message, "Transaction does not balance")
	assert.Contains(t, errs[0].String(), "12-15")
}

func TestParseBeancountIncludes_HandlesNestedAndCycles(t *testing.T) {
	dir := t.TempDir()
	mainFile := filepath.Join(dir, "main.beancount")
	aFile := filepath.Join(dir, "a.beancount")
	bFile := filepath.Join(dir, "b.beancount")
	unreferenced := filepath.Join(dir, "unused.beancount")

	require.NoError(t, os.WriteFile(mainFile, []byte("include \"a.beancount\"\n"), 0644))
	require.NoError(t, os.WriteFile(aFile, []byte("include \"b.beancount\"\n"), 0644))
	require.NoError(t, os.WriteFile(bFile, []byte("include \"a.beancount\"\n"), 0644))
	require.NoError(t, os.WriteFile(unreferenced, []byte(""), 0644))

	files := parseBeancountIncludes(mainFile, map[string]bool{})
	assert.Equal(t, []string{mainFile, aFile, bFile}, files)
	assert.True(t, IsFileIncluded(mainFile, bFile))
	assert.False(t, IsFileIncluded(mainFile, unreferenced))
}

func TestParseBeanQueryPrices_And_LookupPrice(t *testing.T) {
	orig := config.GetConfig()
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.beancount\ndb_path: paisa.db\ndefault_currency: INR\n"), ""))
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath+"\ndefault_currency: "+orig.DefaultCurrency), "")
	})

	raw := []byte("date,currency,amount,quote\n2024-05-01,USD,83.5,INR\n2024-05-02,EUR,90.1,INR\n2024-05-02,GBP,1.25,USD\n")
	prices, err := parseBeanQueryPrices(raw)
	require.NoError(t, err)
	require.Len(t, prices, 3)
	assert.Equal(t, "USD", prices[0].CommodityName)
	assert.Equal(t, "INR", prices[0].QuoteCommodity)
	assert.True(t, decimal.RequireFromString("83.5").Equal(prices[0].Value))

	_, err = parseBeanQueryPrices([]byte(""))
	assert.Error(t, err)

	beanPrices, err := parseBeancountPrices("2024-05-01 price USD 83.5 INR\n")
	require.NoError(t, err)
	require.Len(t, beanPrices, 1)
	assert.Equal(t, "USD", beanPrices[0].CommodityName)

	tree := buildPricesTree(prices)
	assert.True(t, decimal.RequireFromString("83.5").Equal(lookupPrice(tree, "USD", time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))))
	assert.True(t, lookupPrice(tree, "GBP", time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)).IsZero())

	// Also verify parseBeancountNumber
	n, err := parseBeancountNumber("1234.56")
	require.NoError(t, err)
	assert.True(t, decimal.RequireFromString("1234.56").Equal(n))
}

func TestCli_SelectsConfiguredDialect(t *testing.T) {
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath+"\nledger_cli: "+orig.LedgerCli), "")
	})

	require.NoError(t, config.LoadConfig([]byte("journal_path: main.beancount\ndb_path: paisa.db\nledger_cli: beancount\n"), ""))
	_, isBean := Cli().(Beancount)
	assert.True(t, isBean)

	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\nledger_cli: hledger\n"), ""))
	_, isHLedger := Cli().(HLedgerCLI)
	assert.True(t, isHLedger)

	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\nledger_cli: ledger\n"), ""))
	_, isLedger := Cli().(LedgerCLI)
	assert.True(t, isLedger)
}

func TestBuildPricesTree_Empty(t *testing.T) {
	tree := buildPricesTree([]price.Price{})
	assert.Empty(t, tree)
}
