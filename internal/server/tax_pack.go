package server

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// parseFYDateRange resolves the start and end dates for a given FY string and jurisdiction.
// Supports "2025-26" (IN/UK/AU) and "2025" (US). Falls back to the current FY when empty.
func parseFYDateRange(fy string, jurisdiction TaxJurisdiction, now time.Time) (string, time.Time, time.Time, error) {
	trimmed := strings.TrimSpace(fy)
	if trimmed == "" {
		trimmed = formatJurisdictionFY(jurisdiction, now)
	}

	var startYear int
	if strings.Contains(trimmed, "-") {
		parts := strings.SplitN(trimmed, "-", 2)
		y, err := strconv.Atoi(parts[0])
		if err != nil || y < 1900 || y > 2200 {
			return "", time.Time{}, time.Time{}, fmt.Errorf("invalid fy %q", fy)
		}
		startYear = y
	} else {
		y, err := strconv.Atoi(trimmed)
		if err != nil || y < 1900 || y > 2200 {
			return "", time.Time{}, time.Time{}, fmt.Errorf("invalid fy %q", fy)
		}
		startYear = y
	}

	switch jurisdiction {
	case JurisdictionUS:
		start := time.Date(startYear, time.January, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(startYear, time.December, 31, 23, 59, 59, 0, time.UTC)
		return fmt.Sprintf("%d", startYear), start, end, nil
	case JurisdictionUK:
		start := time.Date(startYear, time.April, 6, 0, 0, 0, 0, time.UTC)
		end := time.Date(startYear+1, time.April, 5, 23, 59, 59, 0, time.UTC)
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100), start, end, nil
	case JurisdictionAU:
		start := time.Date(startYear, time.July, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(startYear+1, time.June, 30, 23, 59, 59, 0, time.UTC)
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100), start, end, nil
	default: // JurisdictionIN
		start := time.Date(startYear, time.April, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(startYear+1, time.March, 31, 23, 59, 59, 0, time.UTC)
		return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100), start, end, nil
	}
}

func writeCSVFileToZip(zw *zip.Writer, filename string, headers []string, rows [][]string) error {
	w, err := zw.Create(filename)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(headers); err != nil {
		return err
	}
	for _, row := range rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func buildIncomeStatementCSVRows(db *gorm.DB, fyStart, fyEnd time.Time) [][]string {
	postings := query.Init(db).UntilDate(fyEnd).All()
	var windowPostings []posting.Posting
	for _, p := range postings {
		if !p.Date.Before(fyStart) && !p.Date.After(fyEnd) {
			windowPostings = append(windowPostings, p)
		}
	}

	byAccount := make(map[string]decimal.Decimal)
	for _, p := range windowPostings {
		cat := utils.FirstName(p.Account)
		switch cat {
		case "Income", "Expenses", "Tax":
			val := p.Amount
			if val.IsZero() && !p.Quantity.IsZero() {
				val = service.GetPrice(db, p.Commodity, p.Quantity, p.Date)
			}
			byAccount[p.Account] = byAccount[p.Account].Add(val)
		}
	}

	accounts := make([]string, 0, len(byAccount))
	for acc := range byAccount {
		accounts = append(accounts, acc)
	}
	sort.Strings(accounts)

	rows := make([][]string, 0, len(accounts)+3)
	totalIncome := decimal.Zero
	totalExpenses := decimal.Zero
	totalTax := decimal.Zero

	for _, acc := range accounts {
		amt := byAccount[acc]
		category := "Expense"
		displayAmt := amt
		if strings.HasPrefix(acc, "Income:") {
			category = "Income"
			// Income postings are negative in double-entry; present positive magnitude in statement
			displayAmt = amt.Neg()
			totalIncome = totalIncome.Add(displayAmt)
		} else if strings.HasPrefix(acc, "Expenses:Tax") {
			category = "Tax"
			totalTax = totalTax.Add(displayAmt)
		} else {
			totalExpenses = totalExpenses.Add(displayAmt)
		}
		rows = append(rows, []string{category, acc, displayAmt.StringFixed(2)})
	}

	netSavings := totalIncome.Sub(totalExpenses).Sub(totalTax)
	rows = append(rows,
		[]string{"Summary", "Total Income", totalIncome.StringFixed(2)},
		[]string{"Summary", "Total Expenses", totalExpenses.StringFixed(2)},
		[]string{"Summary", "Total Tax", totalTax.StringFixed(2)},
		[]string{"Summary", "Net Surplus / Savings", netSavings.StringFixed(2)},
	)
	return rows
}

func buildBalanceSheetCSVRows(db *gorm.DB, asOf time.Time) [][]string {
	postings := query.Init(db).UntilDate(asOf).All()
	type accComm struct {
		account   string
		commodity string
	}
	qtyByAccComm := make(map[accComm]decimal.Decimal)
	for _, p := range postings {
		cat := utils.FirstName(p.Account)
		if cat != "Assets" && cat != "Liabilities" {
			continue
		}
		key := accComm{account: p.Account, commodity: p.Commodity}
		qtyByAccComm[key] = qtyByAccComm[key].Add(p.Quantity)
	}

	byAccount := make(map[string]decimal.Decimal)
	for key, qty := range qtyByAccComm {
		if qty.IsZero() {
			continue
		}
		val := service.GetPrice(db, key.commodity, qty, asOf)
		byAccount[key.account] = byAccount[key.account].Add(val)
	}

	accounts := make([]string, 0, len(byAccount))
	for acc := range byAccount {
		accounts = append(accounts, acc)
	}
	sort.Strings(accounts)

	rows := make([][]string, 0, len(accounts)+3)
	totalAssets := decimal.Zero
	totalLiabilities := decimal.Zero

	for _, acc := range accounts {
		val := byAccount[acc]
		section := "Asset"
		if strings.HasPrefix(acc, "Liabilities:") {
			section = "Liability"
			totalLiabilities = totalLiabilities.Add(val)
		} else {
			totalAssets = totalAssets.Add(val)
		}
		rows = append(rows, []string{section, acc, val.StringFixed(2)})
	}

	netWorth := totalAssets.Add(totalLiabilities)
	rows = append(rows,
		[]string{"Summary", "Total Assets", totalAssets.StringFixed(2)},
		[]string{"Summary", "Total Liabilities", totalLiabilities.StringFixed(2)},
		[]string{"Summary", "Net Worth", netWorth.StringFixed(2)},
	)
	return rows
}

// BuildFYTaxPackZIP creates an in-memory ZIP archive containing Income Statement,
// Balance Sheet, Capital Gains, and Open Lots CSVs for the specified FY and jurisdiction.
func BuildFYTaxPackZIP(db *gorm.DB, fyRaw, jurisdictionRaw string) (string, []byte, error) {
	jurisdiction := resolveJurisdiction(jurisdictionRaw)
	fyLabel, fyStart, fyEnd, err := parseFYDateRange(fyRaw, jurisdiction, utils.Now())
	if err != nil {
		return "", nil, err
	}

	baseCurrency := config.DefaultCurrency()
	if baseCurrency == "" {
		baseCurrency = "INR"
	}

	allLotsResp := GetTaxLots(db, string(jurisdiction), "", fyEnd)
	faResp := GetScheduleFA(db, fyStart.Year(), fyEnd)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// 1. README.txt
	readmeW, err := zw.Create("README.txt")
	if err != nil {
		return "", nil, err
	}
	faLine := ""
	if len(faResp.Entries) > 0 {
		faLine = fmt.Sprintf("- schedule_fa.csv      : Calendar-Year %d foreign asset disclosure (Schedule FA)\n", faResp.CalendarYear)
	}
	readme := fmt.Sprintf(
		"Paisa Financial-Year Tax / CA Export Pack\n"+
			"=========================================\n"+
			"Financial Year : %s\n"+
			"Jurisdiction   : %s\n"+
			"Period         : %s to %s\n"+
			"Base Currency  : %s\n"+
			"Generated At   : %s\n\n"+
			"Included Files:\n"+
			"- income_statement.csv : Income, Expenses, and Taxes for the FY\n"+
			"- balance_sheet.csv    : Assets and Liabilities as of %s\n"+
			"- capital_gains.csv    : Realized FIFO/SpecID capital gains in %s (with FX decomposition)\n"+
			"- open_lots.csv        : Unrealized open investment lots as of %s\n"+
			"%s",
		fyLabel,
		jurisdiction,
		fyStart.Format("2006-01-02"),
		fyEnd.Format("2006-01-02"),
		baseCurrency,
		time.Now().UTC().Format(time.RFC3339),
		fyEnd.Format("2006-01-02"),
		fyLabel,
		fyEnd.Format("2006-01-02"),
		faLine,
	)
	if _, err := readmeW.Write([]byte(readme)); err != nil {
		return "", nil, err
	}

	// 2. income_statement.csv
	if err := writeCSVFileToZip(
		zw,
		"income_statement.csv",
		[]string{"Category", "Account", fmt.Sprintf("Amount (%s)", baseCurrency)},
		buildIncomeStatementCSVRows(db, fyStart, fyEnd),
	); err != nil {
		return "", nil, err
	}

	// 3. balance_sheet.csv
	if err := writeCSVFileToZip(
		zw,
		"balance_sheet.csv",
		[]string{"Section", "Account", fmt.Sprintf("Balance (%s)", baseCurrency)},
		buildBalanceSheetCSVRows(db, fyEnd),
	); err != nil {
		return "", nil, err
	}

	// 4. capital_gains.csv
	cgRows := make([][]string, 0)
	for _, lot := range allLotsResp.Lots {
		if lot.Status != "realized" || lot.FY != fyLabel {
			continue
		}
		sellDate := ""
		if lot.SellDate != nil {
			sellDate = lot.SellDate.Format("2006-01-02")
		}
		cgRows = append(cgRows, []string{
			lot.Account,
			lot.Commodity,
			lot.TaxCategory,
			lot.PurchaseDate.Format("2006-01-02"),
			sellDate,
			lot.FY,
			strconv.Itoa(lot.HoldingDays),
			lot.Term,
			lot.Units.StringFixed(4),
			lot.CostBasis.StringFixed(2),
			lot.ProceedsOrValue.StringFixed(2),
			lot.Gain.StringFixed(2),
			lot.SourceCurrency,
			lot.SourceGain.StringFixed(2),
			lot.AssetGainBase.StringFixed(2),
			lot.FXGainBase.StringFixed(2),
			lot.Tax.LongTerm.StringFixed(2),
			lot.Tax.ShortTerm.StringFixed(2),
			lot.Tax.Slab.StringFixed(2),
		})
	}
	if err := writeCSVFileToZip(
		zw,
		"capital_gains.csv",
		[]string{
			"Account", "Commodity", "TaxCategory", "PurchaseDate", "SellDate", "FY",
			"HoldingDays", "Term", "Units", "CostBasis", "Proceeds", "TotalGain",
			"SourceCurrency", "SourceGain", "AssetGainBase", "FXGainBase",
			"LongTermTax", "ShortTermTax", "SlabTaxableGain",
		},
		cgRows,
	); err != nil {
		return "", nil, err
	}

	// 5. open_lots.csv
	openRows := make([][]string, 0)
	for _, lot := range allLotsResp.Lots {
		if lot.Status != "unrealized" {
			continue
		}
		openRows = append(openRows, []string{
			lot.Account,
			lot.Commodity,
			lot.TaxCategory,
			lot.PurchaseDate.Format("2006-01-02"),
			strconv.Itoa(lot.HoldingDays),
			strconv.Itoa(lot.DaysToLTCG),
			lot.LTCGEligibleDate.Format("2006-01-02"),
			lot.Term,
			lot.Units.StringFixed(4),
			lot.PurchaseUnitPrice.StringFixed(4),
			lot.CostBasis.StringFixed(2),
			lot.CurrentUnitPrice.StringFixed(4),
			lot.ProceedsOrValue.StringFixed(2),
			lot.Gain.StringFixed(2),
			lot.SourceCurrency,
			lot.SourceGain.StringFixed(2),
			lot.AssetGainBase.StringFixed(2),
			lot.FXGainBase.StringFixed(2),
		})
	}
	if err := writeCSVFileToZip(
		zw,
		"open_lots.csv",
		[]string{
			"Account", "Commodity", "TaxCategory", "PurchaseDate", "HoldingDays",
			"DaysToLTCG", "LTCGEligibleDate", "Term", "Units", "PurchaseUnitPrice",
			"CostBasis", "CurrentUnitPrice", "MarketValue", "UnrealizedGain",
			"SourceCurrency", "SourceGain", "AssetGainBase", "FXGainBase",
		},
		openRows,
	); err != nil {
		return "", nil, err
	}

	// 6. schedule_fa.csv (Calendar Year foreign asset disclosure if any foreign holdings exist)
	if len(faResp.Entries) > 0 {
		faHeaders, faRows := buildScheduleFACSV(faResp)
		if err := writeCSVFileToZip(zw, "schedule_fa.csv", faHeaders, faRows); err != nil {
			return "", nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return "", nil, err
	}

	return fyLabel, buf.Bytes(), nil
}

func ExportFYTaxPackHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		fyLabel, zipBytes, err := BuildFYTaxPackZIP(db, c.Query("fy"), c.Query("jurisdiction"))
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		filename := fmt.Sprintf("paisa-tax-pack-%s.zip", fyLabel)
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		c.Data(http.StatusOK, "application/zip", zipBytes)
	}
}
