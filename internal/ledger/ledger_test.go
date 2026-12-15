package ledger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/google/btree"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertPriceEqual(t *testing.T, actual price.Price, date string, commodityName string, value float64, quoteCommodity string) {
	t.Helper()
	assert.Equal(t, commodityName, actual.CommodityName, "CommodityName should be equal")
	assert.Equal(t, date, actual.Date.Format("2006/01/02"), "Date should be equal")
	assert.Equal(t, value, actual.Value.InexactFloat64(), "Value should be equal")
	assert.Equal(t, quoteCommodity, actual.QuoteCommodity, "QuoteCommodity should be equal")
	assert.Equal(t, "journal", actual.Source, "Source should be journal")
}

func TestParseLegerPrices(t *testing.T) {
	// Default-currency quote prices are retained with correct QuoteCommodity.
	parsedPrices, _ := parseLedgerPrices("P 2023/05/01 00:00:00 USD 0.9 EUR\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "EUR")

	parsedPrices, _ = parseLedgerPrices("P 2023/05/01 00:00:00 EUR $1.1\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 1.1, "$")

	parsedPrices, _ = parseLedgerPrices("P 2023/05/01 00:00:00 EUR $-1.1\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", -1.1, "$")

	parsedPrices, _ = parseLedgerPrices("P 2023/05/01 00:00:00 EUR ₹70\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 70, "₹")

	// Non-default-currency quote prices are now retained (not dropped).
	parsedPrices, _ = parseLedgerPrices("P 2023/05/01 00:00:00 USD 0.9 EUR\n")
	assert.Len(t, parsedPrices, 1)
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "EUR")

	parsedPrices, _ = parseLedgerPrices("P 2023/05/01 00:00:00 USD $0.9\n")
	assert.Len(t, parsedPrices, 1)
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "$")

	parsedPrices, _ = parseLedgerPrices("P 2022/01/29 00:50:00 UAH 0.026 EUR\n")
	assertPriceEqual(t, parsedPrices[0], "2022/01/29", "UAH", 0.026, "EUR")

	// Mixed multi-currency journal: all price pairs are retained.
	multiCurrencyInput := "P 2024/01/01 00:00:00 USD 83.0 INR\nP 2024/01/01 00:00:00 EUR 90.0 INR\nP 2024/01/01 00:00:00 GBP 1.15 USD\n"
	parsedPrices, _ = parseLedgerPrices(multiCurrencyInput)
	assert.Len(t, parsedPrices, 3)
	assertPriceEqual(t, parsedPrices[0], "2024/01/01", "USD", 83.0, "INR")
	assertPriceEqual(t, parsedPrices[1], "2024/01/01", "EUR", 90.0, "INR")
	assertPriceEqual(t, parsedPrices[2], "2024/01/01", "GBP", 1.15, "USD")
}

func TestParseHLegerPrices(t *testing.T) {
	// Default-currency quote prices are retained with correct QuoteCommodity.
	parsedPrices, _ := parseHLedgerPrices("P 2023-05-01 USD 0.9 EUR\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "EUR")

	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 EUR $1.1\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 1.1, "$")

	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 EUR USD 1.1\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 1.1, "USD")

	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 EUR 1.1$\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 1.1, "$")

	parsedPrices, _ = parseHLedgerPrices(utils.Dos2Unix("P 2023-05-01 EUR 1.1$\r\n"))
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "EUR", 1.1, "$")

	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 \"AAPL0\" \"USD0\" 45.5\n")
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "AAPL0", 45.5, "USD0")

	// Non-default-currency quote prices are now retained (not dropped).
	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 USD 0.9 EUR\n")
	assert.Len(t, parsedPrices, 1)
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "EUR")

	parsedPrices, _ = parseHLedgerPrices("P 2023-05-01 USD $0.9\n")
	assert.Len(t, parsedPrices, 1)
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "$")

	parsedPrices, _ = parseHLedgerPrices(utils.Dos2Unix("P 2023-05-01 USD $0.9\r\n"))
	assert.Len(t, parsedPrices, 1)
	assertPriceEqual(t, parsedPrices[0], "2023/05/01", "USD", 0.9, "$")

	// Mixed multi-currency journal: all price pairs are retained.
	multiCurrencyInput := "P 2024-01-01 USD 83.0 INR\nP 2024-01-01 EUR 90.0 INR\nP 2024-01-01 GBP 1.15 USD\n"
	parsedPrices, _ = parseHLedgerPrices(multiCurrencyInput)
	assert.Len(t, parsedPrices, 3)
	assertPriceEqual(t, parsedPrices[0], "2024/01/01", "USD", 83.0, "INR")
	assertPriceEqual(t, parsedPrices[1], "2024/01/01", "EUR", 90.0, "INR")
	assertPriceEqual(t, parsedPrices[2], "2024/01/01", "GBP", 1.15, "USD")
}

func TestParseAmount(t *testing.T) {
	commodity, amount, _ := parseAmount("0.9 USD")
	assert.Equal(t, "USD", commodity)
	assert.Equal(t, 0.9, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("$0.9")
	assert.Equal(t, "$", commodity)
	assert.Equal(t, 0.9, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("0.9$")
	assert.Equal(t, "$", commodity)
	assert.Equal(t, 0.9, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("$-0.9")
	assert.Equal(t, "$", commodity)
	assert.Equal(t, -0.9, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("-0.9$")
	assert.Equal(t, "$", commodity)
	assert.Equal(t, -0.9, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("100,000 EUR")
	assert.Equal(t, "EUR", commodity)
	assert.Equal(t, 100000.0, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("100,000.00 \"EUR0-0\"")
	assert.Equal(t, "EUR0-0", commodity)
	assert.Equal(t, 100000.0, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("-100,000.00 \"EUR0-0\"")
	assert.Equal(t, "EUR0-0", commodity)
	assert.Equal(t, -100000.0, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("\"EUR0-0\" -100,000.00")
	assert.Equal(t, "EUR0-0", commodity)
	assert.Equal(t, -100000.0, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("INR 70.0099")
	assert.Equal(t, "INR", commodity)
	assert.Equal(t, 70.0099, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("1E-8 BTC")
	assert.Equal(t, "BTC", commodity)
	assert.Equal(t, 1e-08, amount.InexactFloat64())

	commodity, amount, _ = parseAmount("100E-8    BTC")
	assert.Equal(t, "BTC", commodity)
	assert.Equal(t, 1e-06, amount.InexactFloat64())
}

func TestLookupPrice_UsesSameDayIntradayPrice(t *testing.T) {
	assert.NoError(t, config.LoadConfig([]byte(`
journal_path: /tmp/test.journal
db_path: /tmp/test.db
default_currency: INR
`), ""))

	pricesTree := buildPricesTree([]price.Price{
		{
			Date:           time.Date(2026, time.April, 20, 7, 0, 0, 0, time.UTC),
			CommodityName:  "VOD.L",
			QuoteCommodity: "INR",
			Value:          decimal.NewFromFloat(116.6),
		},
		{
			Date:           time.Date(2026, time.April, 21, 7, 0, 0, 0, time.UTC),
			CommodityName:  "VOD.L",
			QuoteCommodity: "INR",
			Value:          decimal.NewFromFloat(117.2),
		},
	})

	value := lookupPrice(pricesTree, "VOD.L", time.Date(2026, time.April, 21, 0, 0, 0, 0, time.UTC))
	assert.Equal(t, 117.2, value.InexactFloat64())
}

func TestParseBeancountIncludes(t *testing.T) {
	tmpDir := t.TempDir()

	subDir := filepath.Join(tmpDir, "accounts")
	require.NoError(t, os.MkdirAll(subDir, 0755))

	mainFile := filepath.Join(tmpDir, "main.beancount")
	accFile := filepath.Join(subDir, "assets.beancount")
	optFile := filepath.Join(tmpDir, "options.beancount")

	require.NoError(t, os.WriteFile(accFile, []byte("2020-01-01 open Assets:Checking USD\n"), 0644))
	require.NoError(t, os.WriteFile(optFile, []byte("option \"title\" \"Test\"\n"), 0644))
	require.NoError(t, os.WriteFile(mainFile, []byte("include \"accounts/assets.beancount\"\ninclude \"options.beancount\"\n"), 0644))

	visited := make(map[string]bool)
	files := parseBeancountIncludes(mainFile, visited)

	assert.Len(t, files, 3)
	assert.Contains(t, files, filepath.Clean(mainFile))
	assert.Contains(t, files, filepath.Clean(accFile))
	assert.Contains(t, files, filepath.Clean(optFile))
	assert.True(t, IsFileIncluded(mainFile, accFile))
	assert.False(t, IsFileIncluded(mainFile, filepath.Join(tmpDir, "unlinked.beancount")))
}

func TestBuildHLedgerPostings_TotalPriceSellSign(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: INR\n"), ""))

	tx := HLedgerTransaction{
		Date:        "2025-05-01",
		Description: "Sell FOO",
		ID:          42,
		Status:      "Cleared",
	}
	var hp HLedgerPosting
	hp.Account = "Assets:Stocks:FOO"
	hp.Amount = make([]struct {
		Commodity string `json:"acommodity"`
		Quantity  struct {
			Value float64 `json:"floatingPoint"`
		} `json:"aquantity"`
		Price struct {
			Contents struct {
				Commodity string `json:"acommodity"`
				Quantity  struct {
					Value float64 `json:"floatingPoint"`
				} `json:"aquantity"`
			} `json:"contents"`
			Tag string `json:"tag"`
		} `json:"aprice"`
	}, 1)
	hp.Amount[0].Commodity = "FOO"
	hp.Amount[0].Quantity.Value = -10
	hp.Amount[0].Price.Tag = "TotalPrice"
	hp.Amount[0].Price.Contents.Commodity = "INR"
	hp.Amount[0].Price.Contents.Quantity.Value = 1500

	ps, err := buildHLedgerPostings("main.ledger", hp, tx, map[string]*btree.BTree{}, time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, ps, 1)
	assert.True(t, ps[0].Quantity.Equal(decimal.NewFromInt(-10)))
	assert.True(t, ps[0].Amount.Equal(decimal.NewFromInt(-1500)), "expected -1500, got %s", ps[0].Amount)
}
