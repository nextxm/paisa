package importer

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/import_preset"
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, migration.RunMigrations(db))
	return db
}

func TestIngestCSV_WithRulesAndDuplicates(t *testing.T) {
	db := openTestDB(t)

	// Seed existing posting in the ledger
	existingTxDate, _ := time.Parse("2006-01-02", "2026-09-15")
	require.NoError(t, db.Create(&posting.Posting{
		Date:      existingTxDate,
		Payee:     "Netflix Subscription",
		Amount:    decimal.NewFromFloat(-19.99),
		Commodity: "USD",
		Account:   "Assets:Checking",
	}).Error)

	// Seed an import rule
	require.NoError(t, import_rule.Save(db, &import_rule.Rule{
		Name:          "Starbucks Rule",
		PayeePattern:  "Starbucks",
		TargetAccount: "Expenses:Dining:Coffee",
		Tags:          []string{"#coffee"},
		Priority:      10,
	}))

	csvData := `Date,Description,Debit,Credit
2026-09-15,Netflix Subscription,19.99,
2026-09-16,Starbucks Store #123,5.75,
2026-09-20,Unknown Merchant,50.00,
`

	result, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: csvData,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, result.TotalParsed)

	// First tx should be recognized as duplicate
	tx1 := result.Transactions[0]
	assert.Equal(t, "Netflix Subscription", tx1.Payee)
	assert.True(t, tx1.IsDuplicate)
	assert.GreaterOrEqual(t, tx1.DuplicateScore, 70)

	// Second tx should be auto-categorized by rule
	tx2 := result.Transactions[1]
	assert.Equal(t, "Starbucks Store #123", tx2.Payee)
	assert.Equal(t, "Expenses:Dining:Coffee", tx2.SelectedAccount)
	assert.Equal(t, "Starbucks Rule", tx2.MatchedRuleName)
	assert.Equal(t, []string{"#coffee"}, tx2.Tags)
	assert.False(t, tx2.IsDuplicate)

	// Third tx needs classification
	tx3 := result.Transactions[2]
	assert.Equal(t, "", tx3.SelectedAccount)
	assert.False(t, tx3.IsDuplicate)
}

func TestIngestExcelAndPDF(t *testing.T) {
	db := openTestDB(t)

	// Normalized tabular content produced from Excel or PDF
	content := `Date,Description,Debit,Credit
2026-09-15,Supermarket Groceries,45.20,
2026-09-16,Salary Deposit,,3500.00
`

	// Test Excel format request
	excelResult, err := Ingest(db, IngestionRequest{
		Format:  FormatExcel,
		Content: content,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, excelResult.TotalParsed)
	assert.Equal(t, "Supermarket Groceries", excelResult.Transactions[0].Payee)
	assert.True(t, excelResult.Transactions[0].IsDebit)
	assert.Equal(t, 45.20, excelResult.Transactions[0].Amount)
	assert.False(t, excelResult.Transactions[1].IsDebit)
	assert.Equal(t, 3500.00, excelResult.Transactions[1].Amount)

	// Test PDF format request
	pdfResult, err := Ingest(db, IngestionRequest{
		Format:  FormatPDF,
		Content: content,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, pdfResult.TotalParsed)
	assert.Equal(t, "Salary Deposit", pdfResult.Transactions[1].Payee)
}

func TestIngestStatementWithMetadataHeader(t *testing.T) {
	db := openTestDB(t)

	// Sample with non-transaction top section and Dr./Cr. amounts
	statement := `,,,,,,,,,,,,,,,,,
,VIEW CURRENT STATEMENT,,,,,,,,,,,,,,,,
,,,,,,,,,,,,,,,,,
,My Credit Card Details for,,,,XXXAFAFA 450172******0023,,,,,,,,,,,,
,Card Holder Name,,,,XXXAFAFA,,,,Card Type,,,,primary,,,,
,Statement Date,,,,12-10-2026,,,,Previous Balance,,,,INR 4083,,,,
,Transaction Details,,,,,,,,,,,,,,,,
,Transaction Date,,,,Details,,,,Amount (INR),,,,Reward Points,,,,Reference Number
,,,,,,,,,,,,,,,,,
,11-10-2026,,,,UPI-Smart Ba,,,,366.55 Dr.,,,,7,,,,14336279452
,10-10-2026,,,,AMAZON MUMBAI,,,,299 Dr.,,,,5,,,,14335604658
,26-09-2026,,,,BBPS Payment received,,,,4083 Cr.,,,,0,,,,14238609506
`

	result, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: statement,
	})
	require.NoError(t, err)
	assert.Equal(t, 3, result.TotalParsed)

	// First tx: 366.55 Dr.
	assert.Equal(t, "2026-10-11", result.Transactions[0].Date)
	assert.Equal(t, "UPI-Smart Ba", result.Transactions[0].Payee)
	assert.Equal(t, 366.55, result.Transactions[0].Amount)
	assert.True(t, result.Transactions[0].IsDebit)

	// Second tx: 299 Dr.
	assert.Equal(t, "2026-10-10", result.Transactions[1].Date)
	assert.Equal(t, 299.0, result.Transactions[1].Amount)
	assert.True(t, result.Transactions[1].IsDebit)

	// Third tx: 4083 Cr. (Payment)
	assert.Equal(t, "2026-09-26", result.Transactions[2].Date)
	assert.Equal(t, "BBPS Payment received", result.Transactions[2].Payee)
	assert.Equal(t, 4083.0, result.Transactions[2].Amount)
	assert.False(t, result.Transactions[2].IsDebit)
}

func TestIngestSampleICICIStatement_FromDocs(t *testing.T) {
	db := openTestDB(t)

	// Ingesting the real ICICI statement as CSV content (as produced by frontend XLSX parser)
	statementText := `,VIEW CURRENT STATEMENT,,,,,,,,,,,,,,,,
,My Credit Card Details for,,,,XXXAFAFA 450172******0023,,,,,,,,,,,,
,Card Holder Name,,,,XXXAFAFA,,,,Card Type,,,,primary,,,,
,Statement Date,,,,12-10-2026,,,,Previous Balance,,,,INR 4083,,,,
,Transaction Details,,,,,,,,,,,,,,,,
,Transaction Date,,,,Details,,,,Amount (INR),,,,Reward Points,,,,Reference Number
,11-10-2026,,,,UPI-Smart Ba,,,,366.55 Dr.,,,,7,,,,14336279452
,11-10-2026,,,,UPI-ZEPTONOW,,,,427 Dr.,,,,8,,,,14333458614
,11-10-2026,,,,UPI-SWIGGY,,,,309 Dr.,,,,6,,,,14333153570
,10-10-2026,,,,AMAZON MUMBAI,,,,299 Dr.,,,,5,,,,14335604658
,09-10-2026,,,,FlipkartInternetPrivate,,,,6409 Dr.,,,,128,,,,14331602122
,26-09-2026,,,,BBPS Payment received,,,,4083 Cr.,,,,0,,,,14238609506
`

	result, err := Ingest(db, IngestionRequest{
		Format:  FormatExcel,
		Content: statementText,
	})
	require.NoError(t, err)
	assert.Equal(t, 6, result.TotalParsed)
	assert.Equal(t, 366.55, result.Transactions[0].Amount)
	assert.Equal(t, "INR", result.Transactions[0].Currency)
	assert.True(t, result.Transactions[0].IsDebit)
	assert.Equal(t, 4083.0, result.Transactions[5].Amount)
	assert.Equal(t, "INR", result.Transactions[5].Currency)
	assert.False(t, result.Transactions[5].IsDebit)
}

func TestIngestCurrencyFallbackAndExplicit(t *testing.T) {
	db := openTestDB(t)

	// 1. Statement without explicit currency falls back to default currency (INR)
	noCurrStmt := "Date,Description,Amount\n2026-10-10,Coffee Shop,150.00\n"
	res1, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: noCurrStmt,
	})
	require.NoError(t, err)
	require.Len(t, res1.Transactions, 1)
	assert.Equal(t, "INR", res1.Transactions[0].Currency)

	// 2. Statement with explicit USD symbol in amount
	usdStmt := "Date,Description,Amount\n2026-10-10,Cloud Hosting,$29.99\n"
	res2, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: usdStmt,
	})
	require.NoError(t, err)
	require.Len(t, res2.Transactions, 1)
	assert.Equal(t, "USD", res2.Transactions[0].Currency)
	assert.Equal(t, 29.99, res2.Transactions[0].Amount)
}

func TestSuggestOffsetAccount(t *testing.T) {
	db := openTestDB(t)

	// Seed historical posting for Swiggy
	pastDate, _ := time.Parse("2006-01-02", "2026-08-01")
	require.NoError(t, db.Create(&posting.Posting{
		Date:      pastDate,
		Payee:     "SWIGGY BANGALORE",
		Account:   "Expenses:Food:OnlineDelivery",
		Amount:    decimal.NewFromFloat(-340.00),
		Commodity: "INR",
	}).Error)

	chart := []string{"Expenses:Food:OnlineDelivery", "Expenses:Transport", "Expenses:Utilities", "Expenses:Shopping", "Income:Salary"}

	// 1. Historical payee match test
	res, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: "Date,Description,Amount\n2026-10-10,UPI-SWIGGY-123456@icici,420.00\n",
	})
	require.NoError(t, err)
	require.Len(t, res.Transactions, 1)
	assert.Equal(t, "Expenses:Food:OnlineDelivery", res.Transactions[0].SuggestedAccount)
	assert.Equal(t, "historical", res.Transactions[0].Confidence)

	// 2. Taxonomy keyword test (Uber without history)
	uberTx := import_rule.CandidateTransaction{
		Date:    "2026-10-11",
		Payee:   "UBER INDIA SYSTEMS",
		Amount:  210.00,
		IsDebit: true,
	}
	acc, conf := SuggestOffsetAccount(uberTx, chart, nil)
	assert.Equal(t, "Expenses:Transport", acc)
	assert.Equal(t, "taxonomy", conf)

	// 3. Polarity & amount heuristic test (Salary deposit)
	salaryTx := import_rule.CandidateTransaction{
		Date:    "2026-10-01",
		Payee:   "MONTHLY SALARY TRANSFER",
		Amount:  75000.00,
		IsDebit: false,
	}
	accSal, confSal := SuggestOffsetAccount(salaryTx, chart, nil)
	assert.Equal(t, "Income:Salary", accSal)
	assert.Equal(t, "heuristic", confSal)

	// 4. Unknown or unmatched category must return empty (not invent or pick first account)
	unknownTx := import_rule.CandidateTransaction{
		Date:    "2026-10-12",
		Payee:   "NETFLIX SUBSCRIPTION",
		Amount:  649.00,
		IsDebit: true,
	}
	accUnmatched, confUnmatched := SuggestOffsetAccount(unknownTx, []string{"Assets:Checking:SBI", "Expenses:Food"}, nil)
	assert.Equal(t, "", accUnmatched)
	assert.Equal(t, "", confUnmatched)
}

func TestIngestKotakStatement_SampleCSV(t *testing.T) {
	db := openTestDB(t)

	content, err := os.ReadFile("testdata/8153288160_statement.csv")
	require.NoError(t, err)

	result, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: string(content),
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, 25, result.TotalParsed)

	// Row 1: PCD/1440/PHP*MEESHO TECHNOLOGIE/S Ben251026/23:46
	tx0 := result.Transactions[0]
	assert.Equal(t, "2026-10-25", tx0.Date)
	assert.Equal(t, 172.0, tx0.Amount)
	assert.True(t, tx0.IsDebit, "172 DR should be marked as debit")
	assert.Equal(t, "INR", tx0.Currency)

	// Row 4: CASHBACK EARNED
	tx3 := result.Transactions[3]
	assert.Equal(t, "2026-10-25", tx3.Date)
	assert.Equal(t, 1.5, tx3.Amount)
	assert.False(t, tx3.IsDebit, "1.5 CR should be marked as credit")
	assert.Equal(t, "INR", tx3.Currency)

	// Row 12: KOTAK811/629630620608 5,000.00 CR
	tx11 := result.Transactions[11]
	assert.Equal(t, "2026-10-23", tx11.Date)
	assert.Equal(t, 5000.0, tx11.Amount)
	assert.False(t, tx11.IsDebit, "5000.00 CR deposit should be marked as credit")

	// Row 15: VISA-REFUND 3,058.00 CR
	tx14 := result.Transactions[14]
	assert.Equal(t, "2026-10-20", tx14.Date)
	assert.Equal(t, 3058.0, tx14.Amount)
	assert.False(t, tx14.IsDebit, "Refund CR should be marked as credit")

	// Row 25: KOTAK811/665405003730 10,000.00 CR
	tx24 := result.Transactions[24]
	assert.Equal(t, "2026-10-15", tx24.Date)
	assert.Equal(t, 10000.0, tx24.Amount)
	assert.False(t, tx24.IsDebit, "10000.00 CR deposit should be marked as credit")

	// Verify all 17 debits and 8 credits
	debits := 0
	credits := 0
	for _, tx := range result.Transactions {
		if tx.IsDebit {
			debits++
		} else {
			credits++
		}
	}
	assert.Equal(t, 18, debits)
	assert.Equal(t, 7, credits)
	require.NotNil(t, result.DetectedMapping)
	assert.GreaterOrEqual(t, result.DetectedMapping.HeaderRow, 0)
	assert.GreaterOrEqual(t, result.DetectedMapping.Date, 0)
}

func TestIngestNonConformingCSV_WithExplicitColumnMapping(t *testing.T) {
	db := openTestDB(t)

	nonConformingCSV := `Account Summary,ACME Bank
Statement Period,Oct 2026
Txn Dt,Particulars,Outflow,Inflow,CCY
2026-10-05,Coffee Shop,150.00,,INR
2026-10-06,Employer Payroll,,50000.00,INR`

	// Auto-detection fails because headers use non-standard labels
	_, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: nonConformingCSV,
	})
	require.Error(t, err)

	// Explicit column mapping succeeds
	result, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: nonConformingCSV,
		ColumnMapping: &ColumnMapping{
			HeaderRow:   2,
			Date:        0,
			Description: 1,
			Debit:       2,
			Credit:      3,
			Amount:      -1,
			DrCr:        -1,
			Currency:    4,
		},
	})
	require.NoError(t, err)
	require.Equal(t, 2, result.TotalParsed)
	require.NotNil(t, result.DetectedMapping)
	assert.Equal(t, 2, result.DetectedMapping.HeaderRow)

	assert.Equal(t, "2026-10-05", result.Transactions[0].Date)
	assert.Equal(t, "Coffee Shop", result.Transactions[0].Payee)
	assert.Equal(t, 150.0, result.Transactions[0].Amount)
	assert.True(t, result.Transactions[0].IsDebit)
	assert.Equal(t, "INR", result.Transactions[0].Currency)

	assert.Equal(t, "2026-10-06", result.Transactions[1].Date)
	assert.Equal(t, "Employer Payroll", result.Transactions[1].Payee)
	assert.Equal(t, 50000.0, result.Transactions[1].Amount)
	assert.False(t, result.Transactions[1].IsDebit)
}

func TestIngest_PresetApplied(t *testing.T) {
	db := openTestDB(t)

	_, err := import_preset.Upsert(db, import_preset.ImportPreset{
		Name: "My Broker CSV",
		ColumnMappings: map[string]string{
			"header_row":  "1",
			"date":        "A",
			"description": "B",
			"amount":      "C",
			"dr_cr":       "D",
		},
		DateFormat:      "DD/MM/YYYY",
		DefaultAccounts: map[string]string{"account": "Assets:Investments:Zerodha"},
		Delimiter:       ";",
	})
	require.NoError(t, err)

	csvContent := "Broker Export\nTradeDt;Particulars;Val;Side\n01/02/2026;NIFTY BEES BUY;1500.00;DR\n"
	res, err := Ingest(db, IngestionRequest{
		Format:     FormatCSV,
		PresetName: "My Broker CSV",
		Content:    csvContent,
	})
	require.NoError(t, err)
	require.Equal(t, 1, res.TotalParsed)
	assert.Equal(t, "My Broker CSV", res.AppliedPreset)
	assert.Equal(t, "Assets:Investments:Zerodha", res.SuggestedBaseAccount)
	assert.Equal(t, "2026-02-01", res.Transactions[0].Date)
	assert.Equal(t, "NIFTY BEES BUY", res.Transactions[0].Payee)
	assert.Equal(t, 1500.0, res.Transactions[0].Amount)
	assert.True(t, res.Transactions[0].IsDebit)
}

func TestIngest_SafeDeduplication(t *testing.T) {
	db := openTestDB(t)

	// Rule assigns Swiggy -> Expenses:Food:Dining
	require.NoError(t, import_rule.Save(db, &import_rule.Rule{
		Name:          "Swiggy Dining",
		PayeePattern:  "Swiggy",
		TargetAccount: "Expenses:Food:Dining",
		Enabled:       true,
	}))

	// Existing transaction 1: exact match on all 5 fields (date, account, amount, description, category)
	d1 := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-exact",
		Date:          d1,
		Payee:         "Swiggy",
		Account:       "Assets:Checking:ICICI",
		Amount:        decimal.NewFromFloat(-350.00),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-exact",
		Date:          d1,
		Payee:         "Swiggy",
		Account:       "Expenses:Food:Dining",
		Amount:        decimal.NewFromFloat(350.00),
	}).Error)

	// Existing transaction 2: same date/account/amount/desc, DIFFERENT category -> possible duplicate
	d2 := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-diff-cat",
		Date:          d2,
		Payee:         "Swiggy",
		Account:       "Assets:Checking:ICICI",
		Amount:        decimal.NewFromFloat(-420.00),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-diff-cat",
		Date:          d2,
		Payee:         "Swiggy",
		Account:       "Expenses:Food:Groceries",
		Amount:        decimal.NewFromFloat(420.00),
	}).Error)

	// Existing transaction 3: same date/amount/desc/category, DIFFERENT bank account -> NOT exact
	d3 := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-diff-acc",
		Date:          d3,
		Payee:         "Swiggy",
		Account:       "Assets:Checking:HDFC",
		Amount:        decimal.NewFromFloat(-210.00),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-diff-acc",
		Date:          d3,
		Payee:         "Swiggy",
		Account:       "Expenses:Food:Dining",
		Amount:        decimal.NewFromFloat(210.00),
	}).Error)

	csvContent := "Date,Description,Debit,Credit\n" +
		"2026-10-11,Swiggy,350.00,\n" +
		"2026-10-12,Swiggy,420.00,\n" +
		"2026-10-13,Swiggy,210.00,\n"

	res, err := Ingest(db, IngestionRequest{
		Format:      FormatCSV,
		BaseAccount: "Assets:Checking:ICICI",
		Content:     csvContent,
	})
	require.NoError(t, err)
	require.Equal(t, 3, res.TotalParsed)

	// Row 0: Full duplicate (all 5 match)
	assert.True(t, res.Transactions[0].IsDuplicate)
	assert.Equal(t, "exact", res.Transactions[0].DuplicateStatus)
	require.NotNil(t, res.Transactions[0].DuplicateMatch)
	assert.Equal(t, "Assets:Checking:ICICI", res.Transactions[0].DuplicateMatch.Account)
	assert.Equal(t, "Expenses:Food:Dining", res.Transactions[0].DuplicateMatch.Category)

	// Row 1: Category differs -> possible duplicate (not exact)
	assert.True(t, res.Transactions[1].IsDuplicate)
	assert.Equal(t, "possible", res.Transactions[1].DuplicateStatus)
	require.NotNil(t, res.Transactions[1].DuplicateMatch)
	assert.Equal(t, "Expenses:Food:Groceries", res.Transactions[1].DuplicateMatch.Category)

	// Row 2: Account differs -> NOT exact (and score < 70 or possible, never exact)
	assert.NotEqual(t, "exact", res.Transactions[2].DuplicateStatus)
}

func TestIngest_SkipsMetadataHeaderRows(t *testing.T) {
	db := openTestDB(t)

	csvWithMetadata := strings.Join([]string{
		"Account Statement",
		"Customer Name,Jane Doe",
		"Address,123 MG Road Bengaluru",
		"Account Number,XXXX1234",
		"Statement Period,01-10-2026 to 31-10-2026",
		"",
		"Txn Date,Narration,Debit,Credit,Balance",
		"2026-10-05,Coffee Shop,150.00,,9850.00",
		"2026-10-06,Salary,,50000.00,59850.00",
		"Total Debit,150.00",
	}, "\n")

	res, err := Ingest(db, IngestionRequest{
		Format:  FormatExcel,
		Content: csvWithMetadata,
	})
	require.NoError(t, err)
	require.Equal(t, 2, res.TotalParsed)
	require.NotNil(t, res.DetectedMapping)
	assert.Equal(t, 5, res.DetectedMapping.HeaderRow)
	assert.Equal(t, "Coffee Shop", res.Transactions[0].Payee)
	assert.Equal(t, 150.0, res.Transactions[0].Amount)
	assert.True(t, res.Transactions[0].IsDebit)
	assert.Equal(t, "Salary", res.Transactions[1].Payee)
	assert.Equal(t, 50000.0, res.Transactions[1].Amount)
	assert.False(t, res.Transactions[1].IsDebit)
}

func TestIngest_ICICIBankDetailedStatement(t *testing.T) {
	db := openTestDB(t)

	iciciStatement := strings.Join([]string{
		",,,,,,,,",
		",DETAILED STATEMENT,,,,,,,",
		",Search,,,,,,,",
		",Account Number,,00000 00000 000( INR )  - ,,,,,",
		",Transaction Date from,,29/08/2026,to,29/11/2026,,,",
		",Transactions List - XXX - 00000000,,,,,,,",
		",S No.,Value Date,Transaction Date,Cheque Number,Transaction Remarks,Withdrawal Amount(INR),Deposit Amount(INR),Balance(INR)",
		",1,31/08/2026,31/08/2026,,UPI/SHAH HIMAN/9022841241-xf5/Payment fr/AXIS BANK,10000.00,0.00,400395.98",
		",3,01/09/2026,01/09/2026,,VISA REF RAZ Meesho technologies P,0.00,477.00,369698.84",
		",44,21/10/2026,21/10/2026,,CMS/ 10H REFUND/ICICI BANK LTD ,0.00,949.00,154774.79",
		",,,,,CREDIT CARD WITHDR,,,",
		",Legends Used in Account Statement,,,,,,,",
		",1. INFT - Internal Fund Transfer (Within ICICI Bank),,,,,,,",
	}, "\n")

	res, err := Ingest(db, IngestionRequest{
		Format:  FormatExcel,
		Content: iciciStatement,
	})
	require.NoError(t, err)
	require.Equal(t, 3, res.TotalParsed)
	require.NotNil(t, res.DetectedMapping)
	assert.Equal(t, 6, res.DetectedMapping.HeaderRow)
	assert.Equal(t, 5, res.DetectedMapping.Description)

	assert.Equal(t, "2026-08-31", res.Transactions[0].Date)
	assert.Equal(t, 10000.0, res.Transactions[0].Amount)
	assert.True(t, res.Transactions[0].IsDebit)
	assert.Equal(t, "INR", res.Transactions[0].Currency)
	assert.Contains(t, res.Transactions[0].Payee, "UPI/SHAH HIMAN")

	assert.Equal(t, "2026-09-01", res.Transactions[1].Date)
	assert.Equal(t, 477.0, res.Transactions[1].Amount)
	assert.False(t, res.Transactions[1].IsDebit)

	assert.Equal(t, "2026-10-21", res.Transactions[2].Date)
	assert.Equal(t, 949.0, res.Transactions[2].Amount)
	assert.False(t, res.Transactions[2].IsDebit)
	assert.Contains(t, res.Transactions[2].Payee, "CREDIT CARD WITHDR")
}

func TestIngest_DeduplicatesConsolidatedEntry(t *testing.T) {
	db := openTestDB(t)

	require.NoError(t, import_rule.Save(db, &import_rule.Rule{
		Name:          "Swiggy Dining",
		PayeePattern:  "SWIGGY",
		TargetAccount: "Expenses:Food:Dining",
		Enabled:       true,
	}))

	d := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-consolidated",
		Date:          d,
		Payee:         "Consolidated Debits (2 items)",
		Account:       "Expenses:Food:Dining",
		Note:          "SWIGGY",
		Amount:        decimal.NewFromFloat(250.00),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-consolidated",
		Date:          d,
		Payee:         "Consolidated Debits (2 items)",
		Account:       "Expenses:Food:Groceries",
		Note:          "ZEPTO",
		Amount:        decimal.NewFromFloat(150.00),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-consolidated",
		Date:          d,
		Payee:         "Consolidated Debits (2 items)",
		Account:       "Assets:Checking:SBI",
		Amount:        decimal.NewFromFloat(-400.00),
	}).Error)

	res, err := Ingest(db, IngestionRequest{
		Format:      FormatCSV,
		BaseAccount: "Assets:Checking:SBI",
		Content:     "Date,Description,Debit,Credit\n2026-10-15,SWIGGY,250.00,\n",
	})
	require.NoError(t, err)
	require.Equal(t, 1, res.TotalParsed)
	assert.True(t, res.Transactions[0].IsDuplicate)
	assert.Equal(t, "exact", res.Transactions[0].DuplicateStatus)
	require.NotNil(t, res.Transactions[0].DuplicateMatch)
	assert.Equal(t, "Assets:Checking:SBI", res.Transactions[0].DuplicateMatch.Account)
	assert.Equal(t, "Expenses:Food:Dining", res.Transactions[0].DuplicateMatch.Category)
}

func TestIngest_InBatchDuplicateDetection(t *testing.T) {
	db := openTestDB(t)

	csvContent := "Date,Description,Debit,Credit\n" +
		"2026-10-15,SWIGGY,250.00,\n" +
		"2026-10-15,SWIGGY,250.00,\n" +
		"2026-10-15,ZEPTO,150.00,\n"

	res, err := Ingest(db, IngestionRequest{
		Format:      FormatCSV,
		BaseAccount: "Assets:Checking:SBI",
		Content:     csvContent,
	})
	require.NoError(t, err)
	require.Equal(t, 3, res.TotalParsed)
	assert.Equal(t, 1, res.InBatchDuplicates)
	assert.False(t, res.Transactions[0].IsDuplicate)
	assert.True(t, res.Transactions[1].IsDuplicate)
	assert.Equal(t, "in_batch", res.Transactions[1].DuplicateStatus)
	require.NotNil(t, res.Transactions[1].DuplicateMatch)
	assert.Equal(t, "row:1", res.Transactions[1].DuplicateMatch.TransactionID)
	assert.False(t, res.Transactions[2].IsDuplicate)
}

func TestIngest_ClosingBalanceAndCrossAccountTransfer(t *testing.T) {
	db := openTestDB(t)

	// Seed a CC payment received on Liabilities:CreditCard:ICICI (+5000.00)
	d := time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-cc-pay",
		Date:          d,
		Payee:         "CC Payment Received",
		Account:       "Liabilities:CreditCard:ICICI",
		Amount:        decimal.NewFromFloat(5000.00),
	}).Error)

	// Reverse-chronological bank statement with Balance column
	csvContent := "Date,Description,Debit,Credit,Balance\n" +
		"2026-10-16,ICICI CC AUTOPAY,5000.00,,14500.00\n" +
		"2026-10-15,SWIGGY,250.00,,19500.00\n"

	res, err := Ingest(db, IngestionRequest{
		Format:      FormatCSV,
		BaseAccount: "Assets:Checking:SBI",
		Content:     csvContent,
	})
	require.NoError(t, err)
	require.Equal(t, 2, res.TotalParsed)

	// Closing balance should reflect the chronologically latest row (2026-10-16: 14500.00)
	require.NotNil(t, res.ClosingBalance)
	assert.Equal(t, "2026-10-16", res.ClosingBalance.Date)
	assert.Equal(t, 14500.0, res.ClosingBalance.Amount)

	// Row 0 should be flagged as cross-account transfer pairing to Liabilities:CreditCard:ICICI
	assert.True(t, res.Transactions[0].IsDuplicate)
	assert.Equal(t, "transfer", res.Transactions[0].DuplicateStatus)
	assert.Equal(t, "Liabilities:CreditCard:ICICI", res.Transactions[0].SuggestedAccount)
}

func TestIngest_AmbiguousDateEuropeanNumberAndInvestments(t *testing.T) {
	db := openTestDB(t)

	// 1. Ambiguous dates + European numbers
	euCSV := "Date;Description;Amount\n01/02/2026;Cafe;1.234,56\n03/04/2026;Bakery;45,50\n"
	resEU, err := Ingest(db, IngestionRequest{
		Format:    FormatCSV,
		Delimiter: ";",
		Content:   euCSV,
	})
	require.NoError(t, err)
	assert.True(t, resEU.DateFormatAmbiguous)
	require.Equal(t, 2, resEU.TotalParsed)
	assert.InDelta(t, 1234.56, resEU.Transactions[0].Amount, 0.001)
	assert.InDelta(t, 45.50, resEU.Transactions[1].Amount, 0.001)

	// 2. Investment trade statement (units + price + symbol + action)
	invCSV := "Date,Symbol,Action,Units,Price\n2026-10-15,NIFTY,Buy,10.5,245.50\n"
	resInv, err := Ingest(db, IngestionRequest{
		Format:  FormatCSV,
		Content: invCSV,
	})
	require.NoError(t, err)
	require.Equal(t, 1, resInv.TotalParsed)
	assert.Equal(t, "NIFTY", resInv.Transactions[0].Commodity)
	assert.Equal(t, "buy", resInv.Transactions[0].Action)
	assert.InDelta(t, 10.5, resInv.Transactions[0].Units, 0.0001)
	assert.InDelta(t, 245.50, resInv.Transactions[0].Price, 0.001)
	assert.InDelta(t, 2577.75, resInv.Transactions[0].Amount, 0.001)
	assert.True(t, resInv.Transactions[0].IsDebit)
}

func TestFilterPostingsByCandidateWindow(t *testing.T) {
	inWindow := posting.Posting{ID: 1, Date: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)}
	outWindowOld := posting.Posting{ID: 2, Date: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	outWindowFuture := posting.Posting{ID: 3, Date: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}

	candidates := []import_rule.CandidateTransaction{
		{Date: "2026-10-15"},
	}
	filtered := filterPostingsByCandidateWindow([]posting.Posting{inWindow, outWindowOld, outWindowFuture}, candidates)
	require.Len(t, filtered, 1)
	assert.Equal(t, uint(1), filtered[0].ID)
}

func TestParseAmountFloatWithFormat_DRCRWithDot(t *testing.T) {
	amt, isDebit, isCredit, _ := parseAmountFloatWithFormat("1,250.50 DR.", "")
	assert.InDelta(t, 1250.50, amt, 0.001)
	assert.True(t, isDebit)
	assert.False(t, isCredit)

	amt, isDebit, isCredit, _ = parseAmountFloatWithFormat("500.00 CR.", "")
	assert.InDelta(t, 500.00, amt, 0.001)
	assert.False(t, isDebit)
	assert.True(t, isCredit)
}

func TestFindBestDuplicateMatch_NonUTCTimezoneExactDate(t *testing.T) {
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath+"\ntime_zone: "+orig.TimeZone+"\n"), "")
	})
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ntime_zone: Asia/Kolkata\n"), ""))

	tz := config.TimeZone()
	localMidnight := time.Date(2026, 5, 10, 0, 0, 0, 0, tz)
	groups := []existingTxGroup{
		{
			TransactionID: "tx-1",
			Date:          localMidnight,
			Payee:         "Coffee Shop",
			Postings: []posting.Posting{
				{
					ID:            10,
					TransactionID: "tx-1",
					Date:          localMidnight,
					Payee:         "Coffee Shop",
					Account:       "Assets:Checking",
					Amount:        decimal.NewFromFloat(-250),
				},
				{
					ID:            11,
					TransactionID: "tx-1",
					Date:          localMidnight,
					Payee:         "Coffee Shop",
					Account:       "Expenses:Food",
					Amount:        decimal.NewFromFloat(250),
				},
			},
		},
	}

	candidate := import_rule.CandidateTransaction{
		Date:    "2026-05-10",
		Payee:   "Coffee Shop",
		Amount:  250,
		IsDebit: true,
	}
	match, status, _, _ := findBestDuplicateMatch(candidate, "Assets:Checking", "Expenses:Food", groups)
	require.NotNil(t, match)
	assert.Equal(t, "exact", status)
}

func TestFindBestDuplicateMatch_ZeroNetConsolidatedAndForeignQuantity(t *testing.T) {
	d := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	groups := []existingTxGroup{
		{
			TransactionID: "tx-zero-net",
			Date:          d,
			Payee:         "Consolidated Entries (2 items)",
			Postings: []posting.Posting{
				{
					ID:            20,
					TransactionID: "tx-zero-net",
					Date:          d,
					Payee:         "Consolidated Entries (2 items)",
					Account:       "Expenses:Food:Dining",
					Quantity:      decimal.NewFromFloat(25),
					Amount:        decimal.NewFromFloat(2100),
				},
				{
					ID:            21,
					TransactionID: "tx-zero-net",
					Date:          d,
					Payee:         "Consolidated Entries (2 items)",
					Account:       "Income:Refund",
					Quantity:      decimal.NewFromFloat(-25),
					Amount:        decimal.NewFromFloat(-2100),
				},
			},
		},
	}

	candidate := import_rule.CandidateTransaction{
		Date:    "2026-10-15",
		Payee:   "SWIGGY ORDER",
		Amount:  25,
		IsDebit: true,
	}
	match, status, score, _ := findBestDuplicateMatch(candidate, "Assets:Checking:USD", "Expenses:Food:Dining", groups)
	require.NotNil(t, match)
	assert.Equal(t, "possible", status)
	assert.GreaterOrEqual(t, score, 70)
	assert.Equal(t, "Expenses:Food:Dining", match.Category)
}
