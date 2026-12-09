package server

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildFYTaxPackZIP(t *testing.T) {
	db := openTestDB(t)

	// Salary income + Expense in FY 2025-26 (Apr 2025 - Mar 2026)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        1,
		Account:   "Income:Salary",
		Commodity: "INR",
		Quantity:  decimal.NewFromInt(-120000),
		Amount:    decimal.NewFromInt(-120000),
		Date:      time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        2,
		Account:   "Expenses:Food",
		Commodity: "INR",
		Quantity:  decimal.NewFromInt(30000),
		Amount:    decimal.NewFromInt(30000),
		Date:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        3,
		Account:   "Assets:Bank:Checking",
		Commodity: "INR",
		Quantity:  decimal.NewFromInt(90000),
		Amount:    decimal.NewFromInt(90000),
		Date:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
	}).Error)

	// Stock buy & partial sell
	require.NoError(t, db.Create(&posting.Posting{
		ID:        4,
		Account:   "Assets:Stocks:INFY",
		Commodity: "INFY",
		Quantity:  decimal.NewFromInt(20),
		Amount:    decimal.NewFromInt(20000),
		Date:      time.Date(2025, 4, 10, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&posting.Posting{
		ID:        5,
		Account:   "Assets:Stocks:INFY",
		Commodity: "INFY",
		Quantity:  decimal.NewFromInt(-5),
		Amount:    decimal.NewFromInt(-6500),
		Date:      time.Date(2025, 11, 15, 0, 0, 0, 0, time.UTC),
	}).Error)
	require.NoError(t, db.Create(&price.Price{
		CommodityName:  "INFY",
		QuoteCommodity: "INR",
		Value:          decimal.NewFromInt(1400),
		Date:           time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
	}).Error)

	fyLabel, zipBytes, err := BuildFYTaxPackZIP(db, "2025-26", "IN")
	require.NoError(t, err)
	assert.Equal(t, "2025-26", fyLabel)
	require.NotEmpty(t, zipBytes)

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	require.NoError(t, err)

	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		rc.Close()
		require.NoError(t, err)
		files[f.Name] = string(data)
	}

	assert.Contains(t, files, "README.txt")
	assert.Contains(t, files, "income_statement.csv")
	assert.Contains(t, files, "balance_sheet.csv")
	assert.Contains(t, files, "capital_gains.csv")
	assert.Contains(t, files, "open_lots.csv")

	assert.Contains(t, files["income_statement.csv"], "Income:Salary,120000.00")
	assert.Contains(t, files["income_statement.csv"], "Expenses:Food,30000.00")
	assert.Contains(t, files["balance_sheet.csv"], "Assets:Bank:Checking,90000.00")
	assert.Contains(t, files["capital_gains.csv"], "Assets:Stocks:INFY,INFY")
	assert.Contains(t, files["open_lots.csv"], "Assets:Stocks:INFY,INFY")
}
