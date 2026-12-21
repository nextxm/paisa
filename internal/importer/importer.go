package importer

import (
	"encoding/csv"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/importer/ofx"
	"github.com/ananthakumaran/paisa/internal/model/import_preset"
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"gorm.io/gorm"
)

// IngestionFormat denotes the input file type.
type IngestionFormat string

const (
	FormatCSV   IngestionFormat = "csv"
	FormatOFX   IngestionFormat = "ofx"
	FormatQFX   IngestionFormat = "qfx"
	FormatExcel IngestionFormat = "excel"
	FormatPDF   IngestionFormat = "pdf"
	FormatCAS   IngestionFormat = "cas"
)

// StagedTransaction represents an ingested row enriched with classification and duplicate analysis.
type StagedTransaction struct {
	Index            int      `json:"index"`
	Date             string   `json:"date"`
	Payee            string   `json:"payee"`
	Memo             string   `json:"memo"`
	Amount           float64  `json:"amount"` // Absolute amount
	Currency         string   `json:"currency"`
	IsDebit          bool     `json:"is_debit"`
	Units            float64  `json:"units,omitempty"`
	Price            float64  `json:"price,omitempty"`
	Commodity        string   `json:"commodity,omitempty"`
	Action           string   `json:"action,omitempty"` // "buy", "sell", "dividend"
	SelectedAccount  string   `json:"selected_account"`
	SuggestedAccount string   `json:"suggested_account,omitempty"`
	Confidence       string   `json:"confidence,omitempty"` // "rule", "historical", "taxonomy", "heuristic"
	ConfidenceScore  int      `json:"confidence_score,omitempty"`
	MatchedRuleName  string   `json:"matched_rule_name,omitempty"`
	MatchedRuleID    uint     `json:"matched_rule_id,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	FlagForReview    bool     `json:"flag_for_review"`

	// Duplicate Detection
	IsDuplicate      bool                `json:"is_duplicate"`
	DuplicateStatus  string              `json:"duplicate_status,omitempty"` // "exact" | "possible"
	DuplicateScore   int                 `json:"duplicate_score"`            // 0-100
	DuplicateMatchID uint                `json:"duplicate_match_id,omitempty"`
	DuplicateReason  string              `json:"duplicate_reason,omitempty"`
	DuplicateMatch   *DuplicateMatchInfo `json:"duplicate_match,omitempty"`
}

// DuplicateMatchInfo describes the existing ledger transaction that matched an incoming row.
type DuplicateMatchInfo struct {
	TransactionID string  `json:"transaction_id"`
	Date          string  `json:"date"`
	Account       string  `json:"account"`
	Amount        float64 `json:"amount"`
	Description   string  `json:"description"`
	Category      string  `json:"category"`
}

// ColumnMapping specifies 0-based header row and column indices for tabular statement ingestion.
// Negative values indicate unmapped columns.
type ColumnMapping struct {
	HeaderRow   int `json:"header_row"`
	Date        int `json:"date"`
	Description int `json:"description"`
	Debit       int `json:"debit"`
	Credit      int `json:"credit"`
	Amount      int `json:"amount"`
	DrCr        int `json:"dr_cr"`
	Currency    int `json:"currency"`
}

// IngestionRequest specifies payload for statement parsing.
type IngestionRequest struct {
	Format        IngestionFormat `json:"format"`
	Content       string          `json:"content"`
	Delimiter     string          `json:"delimiter,omitempty"`
	DateFormat    string          `json:"date_format,omitempty"`
	NumberFormat  string          `json:"number_format,omitempty"` // "" (auto), "1,234.56", "1.234,56"
	PresetName    string          `json:"preset_name,omitempty"`
	BaseAccount   string          `json:"base_account,omitempty"` // e.g., Assets:Checking:Chase
	SourceAccount string          `json:"source_account,omitempty"`
	ColumnMapping *ColumnMapping  `json:"column_mapping,omitempty"`
}

// ClosingBalanceInfo represents the statement's latest closing balance extracted from a Balance column.
type ClosingBalanceInfo struct {
	Date     string  `json:"date"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// IngestionResult returns the staged candidate list.
type IngestionResult struct {
	TotalParsed          int                 `json:"total_parsed"`
	AutoCategorized      int                 `json:"auto_categorized"`
	PossibleDuplicates   int                 `json:"possible_duplicates"`
	ExactDuplicates      int                 `json:"exact_duplicates"`
	InBatchDuplicates    int                 `json:"in_batch_duplicates"`
	Transactions         []StagedTransaction `json:"transactions"`
	DetectedMapping      *ColumnMapping      `json:"detected_mapping,omitempty"`
	SuggestedBaseAccount string              `json:"suggested_base_account,omitempty"`
	AppliedPreset        string              `json:"applied_preset,omitempty"`
	ClosingBalance       *ClosingBalanceInfo `json:"closing_balance,omitempty"`
	LastImportedDate     string              `json:"last_imported_date,omitempty"`
	DateFormatAmbiguous  bool                `json:"date_format_ambiguous,omitempty"`
}

// Ingest parses input and enriches every transaction with rules and duplicate checks.
func Ingest(db *gorm.DB, req IngestionRequest) (*IngestionResult, error) {
	var candidates []import_rule.CandidateTransaction
	var detectedMapping *ColumnMapping
	var closingBalance *ClosingBalanceInfo
	var dateAmbiguous bool
	var suggestedBaseAccount string
	appliedPreset := ""

	effectiveDelimiter := req.Delimiter
	effectiveDateFormat := req.DateFormat
	effectiveNumberFormat := req.NumberFormat
	effectiveMapping := req.ColumnMapping
	effectiveBaseAccount := strings.TrimSpace(req.BaseAccount)
	if effectiveBaseAccount == "" {
		effectiveBaseAccount = strings.TrimSpace(req.SourceAccount)
	}

	if strings.TrimSpace(req.PresetName) != "" && db != nil {
		if preset, found, err := import_preset.FindByName(db, req.PresetName); err == nil && found {
			appliedPreset = preset.Name
			if effectiveDelimiter == "" && preset.Delimiter != "" {
				effectiveDelimiter = preset.Delimiter
			}
			if effectiveDateFormat == "" && preset.DateFormat != "" {
				effectiveDateFormat = preset.DateFormat
			}
			if effectiveNumberFormat == "" && preset.ColumnMappings["number_format"] != "" {
				effectiveNumberFormat = preset.ColumnMappings["number_format"]
			}
			if effectiveMapping == nil && len(preset.ColumnMappings) > 0 {
				if m := columnMappingFromPreset(preset.ColumnMappings); m != nil {
					effectiveMapping = m
				}
			}
			if acc := defaultAccountFromPreset(preset.DefaultAccounts); acc != "" {
				suggestedBaseAccount = acc
				if effectiveBaseAccount == "" {
					effectiveBaseAccount = acc
				}
			}
		}
	}

	switch strings.ToLower(string(req.Format)) {
	case string(FormatOFX), string(FormatQFX):
		stmt, err := ofx.Parse(req.Content)
		if err != nil {
			return nil, fmt.Errorf("OFX parse error: %w", err)
		}
		for _, tx := range stmt.Transactions {
			candidates = append(candidates, import_rule.CandidateTransaction{
				Date:     tx.Date.Format("2006-01-02"),
				Payee:    tx.Payee,
				Memo:     tx.Memo,
				Amount:   tx.AbsAmount(),
				Currency: stmt.Currency,
				IsDebit:  tx.IsDebit(),
			})
		}

	case string(FormatCSV), string(FormatExcel), string(FormatPDF), string(FormatCAS), "":
		parsed, mapping, cb, ambiguous, err := parseCSVRows(req.Content, effectiveDelimiter, effectiveDateFormat, effectiveNumberFormat, effectiveMapping)
		if err != nil {
			return nil, err
		}
		candidates = parsed
		detectedMapping = mapping
		closingBalance = cb
		dateAmbiguous = ambiguous

	default:
		return nil, fmt.Errorf("unsupported format %q", req.Format)
	}

	// Fetch active user rules
	var rules []import_rule.Rule
	var existingPostings []posting.Posting
	var existingAccounts []string
	if db != nil {
		rules, _ = import_rule.ActiveRules(db)
		// Fetch existing ledger postings for historical payee analysis
		db.Select("id, transaction_id, date, payee, account, quantity, amount, original_amount, note").
			Find(&existingPostings)
		// Fetch existing chart of accounts for account resolution
		existingAccounts = accounting.AllAccounts(db)
	}

	// Build historical payee mapping index & date-windowed transaction groups for fast safe deduplication
	historyMap := BuildHistoricalPayeeMap(existingPostings)
	windowedPostings := filterPostingsByCandidateWindow(existingPostings, candidates)
	txGroups := buildExistingTxGroups(windowedPostings)

	defaultCurr := config.DefaultCurrency()
	if defaultCurr == "" {
		defaultCurr = "INR"
	}

	staged := make([]StagedTransaction, 0, len(candidates))
	autoCatCount := 0
	duplicateCount := 0
	exactDuplicateCount := 0
	inBatchDuplicateCount := 0

	for i, c := range candidates {
		curr := strings.TrimSpace(c.Currency)
		if curr == "" {
			curr = defaultCurr
		}

		item := StagedTransaction{
			Index:     i,
			Date:      c.Date,
			Payee:     c.Payee,
			Memo:      c.Memo,
			Amount:    c.Amount,
			Currency:  curr,
			IsDebit:   c.IsDebit,
			Units:     c.Units,
			Price:     c.Price,
			Commodity: c.Commodity,
			Action:    c.Action,
			Tags:      []string{},
		}

		// 1. Evaluate Rule Match
		match := import_rule.MatchCandidate(rules, c)
		if match.Matched {
			item.SuggestedAccount = match.TargetAccount
			item.SelectedAccount = match.TargetAccount
			item.MatchedRuleName = match.RuleName
			item.MatchedRuleID = match.RuleID
			item.Tags = match.Tags
			item.FlagForReview = match.FlagForReview
			item.Confidence = "rule"
			item.ConfidenceScore = 100
			autoCatCount++
		} else {
			// Suggest offset account using historical postings, merchant taxonomy, or heuristics
			suggestedAcc, conf := SuggestOffsetAccount(c, existingAccounts, historyMap)
			if suggestedAcc != "" {
				item.SuggestedAccount = suggestedAcc
				item.Confidence = conf
				switch conf {
				case "historical":
					item.ConfidenceScore = 85
				case "taxonomy":
					item.ConfidenceScore = 70
				case "heuristic":
					item.ConfidenceScore = 55
				}
			}
		}

		// 2. Safe Duplicate Detection Scoring (date, account, amount, description, category)
		categoryHint := item.SelectedAccount
		if categoryHint == "" {
			categoryHint = item.SuggestedAccount
		}
		dupMatch, dupStatus, score, reason := findBestDuplicateMatch(c, effectiveBaseAccount, categoryHint, txGroups)
		if score >= 70 && dupMatch != nil {
			item.IsDuplicate = true
			item.DuplicateStatus = dupStatus
			item.DuplicateScore = score
			item.DuplicateReason = reason
			item.DuplicateMatchID = dupMatch.PostingID
			item.DuplicateMatch = &DuplicateMatchInfo{
				TransactionID: dupMatch.TransactionID,
				Date:          dupMatch.Date.Format("2006-01-02"),
				Account:       dupMatch.Account,
				Amount:        dupMatch.Amount,
				Description:   dupMatch.Description,
				Category:      dupMatch.Category,
			}
			duplicateCount++
			if dupStatus == "exact" {
				exactDuplicateCount++
			} else if dupStatus == "transfer" && item.SelectedAccount == "" && item.SuggestedAccount == "" {
				item.SuggestedAccount = dupMatch.Account
				item.Confidence = "transfer"
				item.ConfidenceScore = 80
			}
		}

		// 3. Intra-batch duplicate detection (duplicate row within the same statement upload)
		if item.DuplicateStatus != "exact" {
			for j := range staged {
				prev := staged[j]
				if prev.Date != item.Date || prev.IsDebit != item.IsDebit || math.Abs(prev.Amount-item.Amount) >= 0.01 {
					continue
				}
				exactDesc, _ := descriptionsMatch(item.Payee, item.Memo, prev.Payee, prev.Memo)
				if !exactDesc {
					continue
				}
				prevCat := prev.SelectedAccount
				if prevCat == "" {
					prevCat = prev.SuggestedAccount
				}
				if !item.IsDuplicate {
					duplicateCount++
				}
				inBatchDuplicateCount++
				item.IsDuplicate = true
				item.DuplicateStatus = "in_batch"
				item.DuplicateScore = 95
				item.DuplicateReason = fmt.Sprintf("duplicate of row #%d in this statement", j+1)
				item.DuplicateMatch = &DuplicateMatchInfo{
					TransactionID: fmt.Sprintf("row:%d", j+1),
					Date:          prev.Date,
					Account:       effectiveBaseAccount,
					Amount:        prev.Amount,
					Description:   prev.Payee,
					Category:      prevCat,
				}
				break
			}
		}

		staged = append(staged, item)
	}

	lastImportedDate := ""
	if db != nil && effectiveBaseAccount != "" {
		if d, err := metadata.Get(db, "last_import_date:"+strings.ToLower(effectiveBaseAccount)); err == nil {
			lastImportedDate = strings.TrimSpace(d)
		}
	}

	if closingBalance != nil && closingBalance.Currency == "" {
		closingBalance.Currency = defaultCurr
	}

	return &IngestionResult{
		TotalParsed:          len(staged),
		AutoCategorized:      autoCatCount,
		PossibleDuplicates:   duplicateCount,
		ExactDuplicates:      exactDuplicateCount,
		InBatchDuplicates:    inBatchDuplicateCount,
		Transactions:         staged,
		DetectedMapping:      detectedMapping,
		SuggestedBaseAccount: suggestedBaseAccount,
		AppliedPreset:        appliedPreset,
		ClosingBalance:       closingBalance,
		LastImportedDate:     lastImportedDate,
		DateFormatAmbiguous:  dateAmbiguous,
	}, nil
}

func parseCSVRows(content, delimiter, dateFormat, numberFormat string, override *ColumnMapping) ([]import_rule.CandidateTransaction, *ColumnMapping, *ClosingBalanceInfo, bool, error) {
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	if delimiter != "" {
		runes := []rune(delimiter)
		if len(runes) == 1 {
			reader.Comma = runes[0]
		}
	}

	records, err := reader.ReadAll()
	if err != nil {
		return nil, nil, nil, false, fmt.Errorf("failed to parse CSV: %w", err)
	}
	if len(records) < 2 {
		return nil, nil, nil, false, fmt.Errorf("statement must have at least a header and one data row")
	}

	var headerIdx, dateIdx, descIdx, debitIdx, creditIdx, amountIdx, drCrIdx, currIdx, fallbackDateIdx int
	var stmtCurrency string

	if override != nil {
		if override.HeaderRow < 0 || override.HeaderRow >= len(records) {
			return nil, nil, nil, false, fmt.Errorf("invalid header row index %d", override.HeaderRow)
		}
		if override.Date < 0 || (override.Debit < 0 && override.Credit < 0 && override.Amount < 0) {
			return nil, nil, nil, false, fmt.Errorf("column mapping must specify a Date column and at least one Amount/Debit/Credit column")
		}
		headerIdx = override.HeaderRow
		dateIdx = override.Date
		descIdx = override.Description
		debitIdx = override.Debit
		creditIdx = override.Credit
		amountIdx = override.Amount
		drCrIdx = override.DrCr
		currIdx = override.Currency
		fallbackDateIdx = -1
		for _, cell := range records[headerIdx] {
			if m := headerCurrencyRe.FindStringSubmatch(cell); len(m) > 0 {
				if m[1] != "" {
					stmtCurrency = strings.ToUpper(m[1])
				} else if m[2] != "" {
					stmtCurrency = strings.ToUpper(m[2])
				}
				break
			}
		}
	} else {
		headerIdx, dateIdx, descIdx, debitIdx, creditIdx, amountIdx, drCrIdx, currIdx, fallbackDateIdx, stmtCurrency = detectHeaderRow(records)
		unitsCol := -1
		if headerIdx >= 0 {
			unitsCol = findColumnIndex(records[headerIdx], []string{"units", "quantity", "qty", "shares"})
		}
		if headerIdx < 0 || dateIdx < 0 || (debitIdx < 0 && creditIdx < 0 && amountIdx < 0 && unitsCol < 0) {
			return nil, nil, nil, false, fmt.Errorf("could not detect valid transaction table header in statement")
		}
	}

	inferredDateFmt, dateAmbiguous := detectDateOrderAndAmbiguity(records, headerIdx, dateIdx, dateFormat)
	effectiveDateFmt := dateFormat
	if effectiveDateFmt == "" {
		effectiveDateFmt = inferredDateFmt
	}

	balanceIdx := findColumnIndex(records[headerIdx], []string{"closing balance", "running balance", "balance(inr)", "balance", "bal"})
	unitsIdx := findColumnIndex(records[headerIdx], []string{"units", "quantity", "qty", "shares"})
	priceIdx := findColumnIndex(records[headerIdx], []string{"nav", "unit price", "price", "rate"})
	symbolIdx := findColumnIndex(records[headerIdx], []string{"symbol", "ticker", "scheme", "scrip", "isin"})
	actionIdx := findColumnIndex(records[headerIdx], []string{"trade type", "order type", "action", "buy/sell", "side"})

	detected := &ColumnMapping{
		HeaderRow:   headerIdx,
		Date:        dateIdx,
		Description: descIdx,
		Debit:       debitIdx,
		Credit:      creditIdx,
		Amount:      amountIdx,
		DrCr:        drCrIdx,
		Currency:    currIdx,
	}

	var candidates []import_rule.CandidateTransaction
	type balPoint struct {
		date     string
		amount   float64
		currency string
	}
	var firstBal *balPoint
	var lastBal *balPoint
	var maxDateBal *balPoint
	firstRowDate := ""
	lastRowDate := ""

	for _, row := range records[headerIdx+1:] {
		if len(row) == 0 || allEmpty(row) {
			continue
		}

		dateRaw := ""
		if dateIdx >= 0 && dateIdx < len(row) {
			dateRaw = strings.TrimSpace(row[dateIdx])
		}
		dateStr, ok := normalizeDateStringWithFormat(dateRaw, effectiveDateFmt)
		if !ok && fallbackDateIdx >= 0 && fallbackDateIdx < len(row) {
			dateRaw = strings.TrimSpace(row[fallbackDateIdx])
			dateStr, ok = normalizeDateStringWithFormat(dateRaw, effectiveDateFmt)
		}
		if !ok || dateStr == "" {
			// Stitch wrapped multi-line continuation descriptions (no date, no amount, non-empty description)
			if dateRaw == "" && len(candidates) > 0 && isContinuationRow(row, descIdx, debitIdx, creditIdx, amountIdx) {
				cont := strings.TrimSpace(row[descIdx])
				last := &candidates[len(candidates)-1]
				last.Payee = strings.TrimSpace(last.Payee + " " + cont)
				last.Memo = strings.TrimSpace(last.Memo + " " + cont)
			}
			continue
		}

		desc := ""
		if descIdx >= 0 && descIdx < len(row) {
			desc = strings.TrimSpace(row[descIdx])
		}

		var amt float64
		var isDebit bool
		var rowCurr string

		if currIdx >= 0 && currIdx < len(row) {
			rowCurr = normalizeCurrencyToken(row[currIdx])
		}

		if debitIdx >= 0 && debitIdx < len(row) && strings.TrimSpace(row[debitIdx]) != "" {
			val, _, isCr, parsedCurr := parseAmountFloatWithFormat(row[debitIdx], numberFormat)
			if val > 0 {
				amt = val
				isDebit = !isCr // Default true for debit column unless explicitly marked Cr
				if rowCurr == "" && parsedCurr != "" {
					rowCurr = parsedCurr
				}
			}
		}

		if amt == 0 && creditIdx >= 0 && creditIdx < len(row) && strings.TrimSpace(row[creditIdx]) != "" {
			val, isDr, _, parsedCurr := parseAmountFloatWithFormat(row[creditIdx], numberFormat)
			if val > 0 {
				amt = val
				isDebit = isDr // Default false for credit column unless explicitly marked Dr
				if rowCurr == "" && parsedCurr != "" {
					rowCurr = parsedCurr
				}
			}
		}

		if amt == 0 && amountIdx >= 0 && amountIdx < len(row) && strings.TrimSpace(row[amountIdx]) != "" {
			val, d, isCr, parsedCurr := parseAmountFloatWithFormat(row[amountIdx], numberFormat)
			if val > 0 {
				amt = val
				if rowCurr == "" && parsedCurr != "" {
					rowCurr = parsedCurr
				}
				if drCrIdx >= 0 && drCrIdx < len(row) {
					indicator := strings.ToUpper(strings.TrimSpace(row[drCrIdx]))
					if strings.HasPrefix(indicator, "DR") || indicator == "D" || indicator == "DEBIT" {
						isDebit = true
					} else if strings.HasPrefix(indicator, "CR") || indicator == "C" || indicator == "CREDIT" {
						isDebit = false
					} else if isCr {
						isDebit = false
					} else if d {
						isDebit = true
					} else {
						isDebit = true
					}
				} else {
					if isCr {
						isDebit = false
					} else if d {
						isDebit = true
					} else {
						// Fallback: positive amount in single amount column usually treated as debit unless sign indicates otherwise
						isDebit = true
					}
				}
			}
		}

		if rowCurr == "" {
			rowCurr = stmtCurrency
		}

		var units, price float64
		var commodity, action string
		if unitsIdx >= 0 && unitsIdx < len(row) && strings.TrimSpace(row[unitsIdx]) != "" {
			uVal, _, _, _ := parseAmountFloatWithFormat(row[unitsIdx], numberFormat)
			units = uVal
		}
		if priceIdx >= 0 && priceIdx < len(row) && strings.TrimSpace(row[priceIdx]) != "" {
			pVal, _, _, pCurr := parseAmountFloatWithFormat(row[priceIdx], numberFormat)
			price = pVal
			if rowCurr == "" && pCurr != "" {
				rowCurr = pCurr
			}
		}
		if symbolIdx >= 0 && symbolIdx < len(row) {
			commodity = strings.TrimSpace(row[symbolIdx])
		}
		if actionIdx >= 0 && actionIdx < len(row) {
			act := strings.ToLower(strings.TrimSpace(row[actionIdx]))
			switch {
			case strings.Contains(act, "buy") || strings.Contains(act, "purchase") || strings.Contains(act, "sip"):
				action = "buy"
				isDebit = true
			case strings.Contains(act, "sell") || strings.Contains(act, "redemp"):
				action = "sell"
				isDebit = false
			case strings.Contains(act, "div"):
				action = "dividend"
				isDebit = false
			}
		}
		if amt == 0 && units > 0 && price > 0 {
			amt = math.Round(units*price*100) / 100
			if action == "" {
				action = "buy"
				isDebit = true
			}
		}
		if desc == "" && commodity != "" {
			if action != "" {
				desc = strings.ToUpper(action[:1]) + action[1:] + " " + commodity
			} else {
				desc = commodity
			}
		}

		if amt > 0 {
			if firstRowDate == "" {
				firstRowDate = dateStr
			}
			lastRowDate = dateStr
			if balanceIdx >= 0 && balanceIdx < len(row) && strings.TrimSpace(row[balanceIdx]) != "" {
				balRaw := strings.TrimSpace(row[balanceIdx])
				balVal, balIsDr, _, balCurr := parseAmountFloatWithFormat(balRaw, numberFormat)
				if balCurr == "" {
					balCurr = rowCurr
				}
				signedBal := balVal
				if strings.HasPrefix(balRaw, "-") || balIsDr {
					signedBal = -balVal
				}
				pt := &balPoint{date: dateStr, amount: signedBal, currency: balCurr}
				if firstBal == nil {
					firstBal = pt
				}
				lastBal = pt
				if maxDateBal == nil || dateStr > maxDateBal.date || (dateStr == maxDateBal.date && firstRowDate <= lastRowDate) {
					maxDateBal = pt
				}
			}

			candidates = append(candidates, import_rule.CandidateTransaction{
				Date:      dateStr,
				Payee:     desc,
				Memo:      desc,
				Amount:    amt,
				Currency:  rowCurr,
				IsDebit:   isDebit,
				Units:     units,
				Price:     price,
				Commodity: commodity,
				Action:    action,
			})
		}
	}

	var closingBal *ClosingBalanceInfo
	if firstBal != nil && lastBal != nil {
		chosen := maxDateBal
		if firstRowDate > lastRowDate {
			chosen = firstBal
		} else if chosen == nil {
			chosen = lastBal
		}
		closingBal = &ClosingBalanceInfo{
			Date:     chosen.date,
			Amount:   chosen.amount,
			Currency: chosen.currency,
		}
	}

	return candidates, detected, closingBal, dateAmbiguous, nil
}

var headerCurrencyRe = regexp.MustCompile(`(?i)\(([A-Z]{3})\)|\b(INR|USD|EUR|GBP|CAD|AUD|SGD|JPY|CHF|AED)\b`)

// detectHeaderRow scans the top rows of a statement (up to 150 rows) to find where the actual transaction table begins.
func detectHeaderRow(records [][]string) (headerIdx, dateIdx, descIdx, debitIdx, creditIdx, amountIdx, drCrIdx, currIdx, fallbackDateIdx int, stmtCurrency string) {
	maxScan := len(records)
	if maxScan > 150 {
		maxScan = 150
	}

	bestHeaderIdx := -1
	bestScore := -1
	var bDate, bDesc, bDebit, bCredit, bAmount, bDrCr, bCurr, bFallbackDate int
	bDrCr = -1
	bFallbackDate = -1

	for i := 0; i < maxScan; i++ {
		row := records[i]
		if len(row) == 0 || allEmpty(row) {
			continue
		}

		dIdx := findColumnIndex(row, []string{"transaction date", "txn date", "value date", "trans date", "date"})
		deIdx := findColumnIndex(row, []string{"narration", "description", "particulars", "memo", "payee", "details", "name", "transaction remarks", "remarks"})
		drIdx := findColumnIndex(row, []string{"debit amount", "withdrawal", "debit", "dr"})
		crIdx := findColumnIndex(row, []string{"credit amount", "deposit", "credit", "cr"})
		aIdx := findColumnIndex(row, []string{"amount (inr)", "net amount", "trans amount", "amount"})
		cIdx := findColumnIndex(row, []string{"currency", "curr", "ccy", "iso currency"})
		drCr := findDrCrIndicatorIndex(row, aIdx)

		var fbDate int = -1
		if dIdx >= 0 {
			for idx, cell := range row {
				if idx == dIdx {
					continue
				}
				clean := strings.ToLower(strings.TrimSpace(cell))
				if strings.Contains(clean, "date") {
					fbDate = idx
					break
				}
			}
		}

		score := 0
		if dIdx >= 0 {
			score += 4
		}
		if deIdx >= 0 {
			score += 3
		}
		if drIdx >= 0 {
			score += 3
		}
		if crIdx >= 0 {
			score += 3
		}
		if aIdx >= 0 {
			score += 3
		}
		if drCr >= 0 {
			score += 2
		}

		unitsCol := findColumnIndex(row, []string{"units", "quantity", "qty", "shares"})
		if unitsCol >= 0 {
			score += 2
		}

		// Must have date and at least one amount or units column
		if dIdx >= 0 && (drIdx >= 0 || crIdx >= 0 || aIdx >= 0 || unitsCol >= 0) && score > bestScore {
			bestScore = score
			bestHeaderIdx = i
			bDate = dIdx
			bDesc = deIdx
			bDebit = drIdx
			bCredit = crIdx
			bAmount = aIdx
			bDrCr = drCr
			bCurr = cIdx
			bFallbackDate = fbDate
		}
	}

	// Extract currency hint from header row or top metadata section
	if bestHeaderIdx >= 0 {
		for _, cell := range records[bestHeaderIdx] {
			if m := headerCurrencyRe.FindStringSubmatch(cell); len(m) > 0 {
				if m[1] != "" {
					stmtCurrency = strings.ToUpper(m[1])
					break
				} else if m[2] != "" {
					stmtCurrency = strings.ToUpper(m[2])
					break
				}
			}
		}
		if stmtCurrency == "" {
			for i := 0; i < bestHeaderIdx; i++ {
				for _, cell := range records[i] {
					if m := headerCurrencyRe.FindStringSubmatch(cell); len(m) > 0 {
						if m[1] != "" {
							stmtCurrency = strings.ToUpper(m[1])
							break
						} else if m[2] != "" {
							stmtCurrency = strings.ToUpper(m[2])
							break
						}
					}
				}
				if stmtCurrency != "" {
					break
				}
			}
		}
	}

	return bestHeaderIdx, bDate, bDesc, bDebit, bCredit, bAmount, bDrCr, bCurr, bFallbackDate, stmtCurrency
}

func isDrCrIndicatorHeader(h string) bool {
	clean := strings.ToLower(strings.TrimSpace(h))
	switch clean {
	case "dr / cr", "dr/cr", "cr / dr", "cr/dr", "dr cr", "cr dr", "dr", "cr", "d/c", "type", "txn type", "transaction type", "dr/cr indicator", "cr/dr indicator":
		return true
	}
	return false
}

func findDrCrIndicatorIndex(header []string, amountIdx int) int {
	// If amount column is detected, prefer adjacent column (e.g. column right after Amount)
	if amountIdx >= 0 {
		if amountIdx+1 < len(header) && isDrCrIndicatorHeader(header[amountIdx+1]) {
			return amountIdx + 1
		}
		if amountIdx-1 >= 0 && isDrCrIndicatorHeader(header[amountIdx-1]) {
			return amountIdx - 1
		}
	}
	// Otherwise look for any matching column
	for i, h := range header {
		if isDrCrIndicatorHeader(h) {
			return i
		}
	}
	return -1
}

func findColumnIndex(header []string, targets []string) int {
	// First pass: exact match (case-insensitive)
	for i, h := range header {
		clean := strings.ToLower(strings.TrimSpace(h))
		for _, target := range targets {
			if clean == target {
				return i
			}
		}
	}
	// Second pass: substring match for targets with length > 2
	for i, h := range header {
		clean := strings.ToLower(strings.TrimSpace(h))
		for _, target := range targets {
			if len(target) > 2 && strings.Contains(clean, target) {
				return i
			}
		}
	}
	return -1
}

func isContinuationRow(row []string, descIdx, debitIdx, creditIdx, amountIdx int) bool {
	if descIdx < 0 || descIdx >= len(row) {
		return false
	}
	desc := strings.TrimSpace(row[descIdx])
	if desc == "" {
		return false
	}
	lower := strings.ToLower(desc)
	for _, skipPrefix := range []string{"total", "opening", "closing", "balance", "legends", "page "} {
		if strings.HasPrefix(lower, skipPrefix) {
			return false
		}
	}
	for _, amtCol := range []int{debitIdx, creditIdx, amountIdx} {
		if amtCol >= 0 && amtCol < len(row) && strings.TrimSpace(row[amtCol]) != "" {
			return false
		}
	}
	return true
}

func detectDateOrderAndAmbiguity(records [][]string, headerIdx, dateIdx int, explicitFormat string) (string, bool) {
	if strings.TrimSpace(explicitFormat) != "" || dateIdx < 0 {
		return explicitFormat, false
	}
	sawP1Over12 := false
	sawP2Over12 := false
	sawDifferent := false
	sepChar := "/"

	for _, row := range records[headerIdx+1:] {
		if dateIdx >= len(row) {
			continue
		}
		raw := strings.TrimSpace(row[dateIdx])
		if raw == "" {
			continue
		}
		if fields := strings.Fields(raw); len(fields) > 0 && strings.Contains(raw, ":") {
			raw = fields[0]
		}
		sep := ""
		if strings.Contains(raw, "/") {
			sep = "/"
		} else if strings.Contains(raw, "-") {
			sep = "-"
		} else {
			continue
		}
		parts := strings.Split(raw, sep)
		if len(parts) != 3 || len(parts[0]) > 2 || len(parts[1]) > 2 {
			continue
		}
		p1, err1 := strconv.Atoi(parts[0])
		p2, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			continue
		}
		sepChar = sep
		if p1 > 12 {
			sawP1Over12 = true
		}
		if p2 > 12 {
			sawP2Over12 = true
		}
		if p1 != p2 && p1 <= 12 && p2 <= 12 {
			sawDifferent = true
		}
	}

	if sawP2Over12 && !sawP1Over12 {
		if sepChar == "-" {
			return "MM-DD-YYYY", false
		}
		return "MM/DD/YYYY", false
	}
	if sawP1Over12 && !sawP2Over12 {
		if sepChar == "-" {
			return "DD-MM-YYYY", false
		}
		return "DD/MM/YYYY", false
	}
	if !sawP1Over12 && !sawP2Over12 && sawDifferent {
		return "", true
	}
	return "", false
}

func allEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func normalizeCurrencyToken(raw string) string {
	clean := strings.ToUpper(strings.TrimSpace(raw))
	switch clean {
	case "$", "US$", "USD":
		return "USD"
	case "₹", "RS", "RS.", "INR":
		return "INR"
	case "€", "EUR":
		return "EUR"
	case "£", "GBP":
		return "GBP"
	default:
		if len(clean) == 3 {
			return clean
		}
		return ""
	}
}

var euNumberRe = regexp.MustCompile(`^[+-]?(\d{1,3}(\.\d{3})*|\d+),\d{1,4}$`)

func parseAmountFloat(val string) (amount float64, isDebit bool, isCredit bool, currency string) {
	return parseAmountFloatWithFormat(val, "")
}

func parseAmountFloatWithFormat(val, numberFormat string) (amount float64, isDebit bool, isCredit bool, currency string) {
	cleaned := strings.TrimSpace(val)
	upper := strings.ToUpper(cleaned)

	if strings.HasSuffix(upper, "DR.") {
		isDebit = true
		cleaned = cleaned[:len(cleaned)-3]
	} else if strings.HasSuffix(upper, "DR") {
		isDebit = true
		cleaned = cleaned[:len(cleaned)-2]
	} else if strings.HasSuffix(upper, "CR.") {
		isCredit = true
		cleaned = cleaned[:len(cleaned)-3]
	} else if strings.HasSuffix(upper, "CR") {
		isCredit = true
		cleaned = cleaned[:len(cleaned)-2]
	}

	upperCleaned := strings.ToUpper(cleaned)
	switch {
	case strings.Contains(upperCleaned, "INR") || strings.Contains(cleaned, "₹") || strings.Contains(upperCleaned, "RS."):
		currency = "INR"
	case strings.Contains(upperCleaned, "USD") || strings.Contains(cleaned, "$"):
		currency = "USD"
	case strings.Contains(upperCleaned, "EUR") || strings.Contains(cleaned, "€"):
		currency = "EUR"
	case strings.Contains(upperCleaned, "GBP") || strings.Contains(cleaned, "£"):
		currency = "GBP"
	}

	cleaned = strings.ReplaceAll(cleaned, "$", "")
	cleaned = strings.ReplaceAll(cleaned, "₹", "")
	cleaned = strings.ReplaceAll(cleaned, "€", "")
	cleaned = strings.ReplaceAll(cleaned, "£", "")
	for _, code := range []string{"INR", "USD", "EUR", "GBP", "CAD", "AUD", "SGD", "Rs.", "RS.", "rs."} {
		cleaned = strings.ReplaceAll(cleaned, code, "")
	}
	cleaned = strings.TrimSpace(cleaned)

	if numberFormat == "1.234,56" || (numberFormat == "" && euNumberRe.MatchString(cleaned)) {
		cleaned = strings.ReplaceAll(cleaned, ".", "")
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
	} else {
		cleaned = strings.ReplaceAll(cleaned, ",", "")
	}

	parsed, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false, false, ""
	}

	if parsed < 0 {
		return math.Abs(parsed), true, false, currency
	}
	if isDebit {
		return parsed, true, false, currency
	}
	if isCredit {
		return parsed, false, true, currency
	}
	return parsed, false, false, currency
}

func normalizeDateString(raw string) (string, bool) {
	return normalizeDateStringWithFormat(raw, "")
}

func dateFormatLayouts(preferred string) []string {
	switch strings.ToUpper(strings.TrimSpace(preferred)) {
	case "DD/MM/YYYY":
		return []string{"02/01/2006", "2/1/2006", "02/01/2006 15:04:05", "02/01/2006 15:04"}
	case "MM/DD/YYYY":
		return []string{"01/02/2006", "1/2/2006", "01/02/2006 15:04:05", "01/02/2006 15:04"}
	case "YYYY-MM-DD":
		return []string{"2006-01-02", "2006-01-02 15:04:05", "2006-01-02 15:04"}
	case "DD-MM-YYYY":
		return []string{"02-01-2006", "2-1-2006", "02-01-2006 15:04:05", "02-01-2006 15:04"}
	case "DD-MM-YY":
		return []string{"02-01-06", "2-1-06", "02-01-06 15:04:05", "02-01-06 15:04"}
	case "DD/MM/YY":
		return []string{"02/01/06", "2/1/06", "02/01/06 15:04:05", "02/01/06 15:04"}
	case "MM/DD/YY":
		return []string{"01/02/06", "1/2/06"}
	case "D MMM YYYY", "DD MMM YYYY":
		return []string{"2 Jan 2006", "02 Jan 2006"}
	case "DD-MMM-YYYY", "D-MMM-YYYY":
		return []string{"02-Jan-2006", "2-Jan-2006"}
	case "DD-MMM-YY", "D-MMM-YY":
		return []string{"02-Jan-06", "2-Jan-06"}
	default:
		return nil
	}
}

func normalizeDateStringWithFormat(raw string, preferredFormat string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}

	// Try parsing standard date formats, prioritizing preset format if provided.
	formats := append([]string{}, dateFormatLayouts(preferredFormat)...)
	formats = append(formats,
		"2006-01-02", "02/01/2006", "01/02/2006", "02-01-2006", "01-02-2006",
		"02-Jan-2006", "02 Jan 2006", "2006/01/02", "2/1/2006", "02/01/06", "02-01-06",
		"02-Jan-06", "02 Jan 06", "2/1/06", "2-1-06", "2-1-2006",
		"2006-01-02 15:04:05", "02/01/2006 15:04:05", "02-01-2006 15:04:05",
		"2006-01-02 15:04", "02/01/2006 15:04", "02-01-2006 15:04",
		"02-01-06 15:04", "02-01-06 15:04:05", "02/01/06 15:04", "02/01/06 15:04:05",
		"2/1/2006 15:04", "2/1/2006 15:04:05", "2/1/06 15:04",
		"2006-01-02T15:04:05", "2006-01-02T15:04:05Z",
	)
	for _, f := range formats {
		if t, err := time.Parse(f, raw); err == nil {
			return t.Format("2006-01-02"), true
		}
	}

	// If there's a space-separated time component, strip it and try date part
	fields := strings.Fields(raw)
	if len(fields) >= 2 {
		if strings.Contains(fields[1], ":") {
			for _, f := range formats {
				if t, err := time.Parse(f, fields[0]); err == nil {
					return t.Format("2006-01-02"), true
				}
			}
		}
		lastIdx := len(fields) - 1
		if strings.Contains(fields[lastIdx], ":") {
			datePart := strings.Join(fields[:lastIdx], " ")
			for _, f := range formats {
				if t, err := time.Parse(f, datePart); err == nil {
					return t.Format("2006-01-02"), true
				}
			}
		}
	}

	return "", false
}

func parseColumnRef(val string) int {
	val = strings.TrimSpace(val)
	if val == "" {
		return -1
	}
	if idx, err := strconv.Atoi(val); err == nil {
		return idx
	}
	upper := strings.ToUpper(val)
	col := 0
	for _, r := range upper {
		if r < 'A' || r > 'Z' {
			return -1
		}
		col = col*26 + int(r-'A'+1)
	}
	return col - 1
}

func columnMappingFromPreset(m map[string]string) *ColumnMapping {
	if len(m) == 0 {
		return nil
	}
	headerRow := 0
	if hr, ok := m["header_row"]; ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(hr)); err == nil && parsed >= 0 {
			headerRow = parsed
		}
	}
	cm := &ColumnMapping{
		HeaderRow:   headerRow,
		Date:        parseColumnRef(m["date"]),
		Description: parseColumnRef(m["description"]),
		Debit:       parseColumnRef(m["debit"]),
		Credit:      parseColumnRef(m["credit"]),
		Amount:      parseColumnRef(m["amount"]),
		DrCr:        parseColumnRef(m["dr_cr"]),
		Currency:    parseColumnRef(m["currency"]),
	}
	if cm.Date < 0 || (cm.Debit < 0 && cm.Credit < 0 && cm.Amount < 0) {
		return nil
	}
	return cm
}

func defaultAccountFromPreset(accounts map[string]string) string {
	for _, key := range []string{"account", "base_account", "asset", "liability", "investment"} {
		if v := strings.TrimSpace(accounts[key]); v != "" {
			return v
		}
	}
	for _, v := range accounts {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type existingTxGroup struct {
	TransactionID string
	Date          time.Time
	Payee         string
	Postings      []posting.Posting
}

type duplicateMatchResult struct {
	PostingID     uint
	TransactionID string
	Date          time.Time
	Account       string
	Amount        float64
	Description   string
	Category      string
}

func filterPostingsByCandidateWindow(existing []posting.Posting, candidates []import_rule.CandidateTransaction) []posting.Posting {
	if len(existing) == 0 || len(candidates) == 0 {
		return existing
	}
	var minTime, maxTime time.Time
	for _, c := range candidates {
		t, err := time.Parse("2006-01-02", c.Date)
		if err != nil {
			continue
		}
		if minTime.IsZero() || t.Before(minTime) {
			minTime = t
		}
		if maxTime.IsZero() || t.After(maxTime) {
			maxTime = t
		}
	}
	if minTime.IsZero() || maxTime.IsZero() {
		return existing
	}
	windowStart := minTime.AddDate(0, 0, -7)
	windowEnd := maxTime.AddDate(0, 0, 7)

	filtered := make([]posting.Posting, 0, len(existing))
	for _, p := range existing {
		if p.Date.Before(windowStart) || p.Date.After(windowEnd) {
			continue
		}
		filtered = append(filtered, p)
	}
	return filtered
}

func buildExistingTxGroups(existing []posting.Posting) []existingTxGroup {
	order := make([]string, 0, len(existing)/2+1)
	byID := make(map[string]*existingTxGroup)
	for _, p := range existing {
		txID := strings.TrimSpace(p.TransactionID)
		if txID == "" {
			txID = fmt.Sprintf("posting:%d", p.ID)
		}
		grp, exists := byID[txID]
		if !exists {
			grp = &existingTxGroup{
				TransactionID: txID,
				Date:          p.Date,
				Payee:         p.Payee,
			}
			byID[txID] = grp
			order = append(order, txID)
		}
		grp.Postings = append(grp.Postings, p)
	}
	groups := make([]existingTxGroup, 0, len(order))
	for _, id := range order {
		groups = append(groups, *byID[id])
	}
	return groups
}

func postingAbsAmount(p posting.Posting) float64 {
	if !p.Quantity.IsZero() {
		return math.Abs(p.Quantity.InexactFloat64())
	}
	amt := math.Abs(p.Amount.InexactFloat64())
	if amt == 0 {
		amt = math.Abs(p.OriginalAmount.InexactFloat64())
	}
	return amt
}

func descriptionsMatch(cPayee, cMemo, pPayee, pNote string) (exact bool, partial bool) {
	cRaw := strings.TrimSpace(strings.ToLower(cPayee))
	pRaw := strings.TrimSpace(strings.ToLower(pPayee))
	pNoteRaw := strings.TrimSpace(strings.ToLower(pNote))
	cNorm := NormalizePayeeName(cPayee)
	if cNorm == "" {
		cNorm = NormalizePayeeName(cMemo)
	}
	pNorm := NormalizePayeeName(pPayee)
	pNoteNorm := NormalizePayeeName(pNote)

	if (cRaw != "" && ((pRaw != "" && cRaw == pRaw) || (pNoteRaw != "" && cRaw == pNoteRaw))) ||
		(cNorm != "" && ((pNorm != "" && cNorm == pNorm) || (pNoteNorm != "" && cNorm == pNoteNorm))) {
		return true, true
	}

	pFull := strings.TrimSpace(strings.ToLower(pPayee + " " + pNote))
	cFull := strings.TrimSpace(strings.ToLower(cPayee + " " + cMemo))
	if cFull != "" && pFull != "" && (strings.Contains(pFull, cFull) || strings.Contains(cFull, pFull)) {
		return false, true
	}
	if cNorm != "" && pNorm != "" && (strings.Contains(pNorm, cNorm) || strings.Contains(cNorm, pNorm)) {
		return false, true
	}
	if cNorm != "" && pNoteNorm != "" && (strings.Contains(pNoteNorm, cNorm) || strings.Contains(cNorm, pNoteNorm)) {
		return false, true
	}
	return false, false
}

func findBestDuplicateMatch(c import_rule.CandidateTransaction, baseAccount string, categoryAccount string, groups []existingTxGroup) (*duplicateMatchResult, string, int, string) {
	tz := config.TimeZone()
	cTime, err := time.ParseInLocation("2006-01-02", c.Date, tz)
	if err != nil {
		cTime = time.Now().In(tz)
	}
	cy, cm, cd := cTime.In(tz).Date()
	cDay := time.Date(cy, cm, cd, 0, 0, 0, 0, time.UTC)

	baseNorm := strings.TrimSpace(baseAccount)
	catNorm := strings.TrimSpace(categoryAccount)

	var bestMatch *duplicateMatchResult
	bestStatus := ""
	highestScore := 0
	bestReason := ""
	var bestTransfer *duplicateMatchResult
	bestTransferReason := ""

	for _, grp := range groups {
		// 1. Date proximity (compare calendar days in configured timezone)
		gy, gm, gd := grp.Date.In(tz).Date()
		grpDay := time.Date(gy, gm, gd, 0, 0, 0, 0, time.UTC)
		daysDiff := math.Abs(grpDay.Sub(cDay).Hours() / 24.0)
		if daysDiff > 7 {
			continue
		}

		// 2. Find matching amount & account posting within this transaction
		var matchedPosting *posting.Posting
		var categoryPosting *posting.Posting
		var baseAccountPosting *posting.Posting
		bestDiff := math.MaxFloat64
		accountMatched := false
		categoryMatched := false
		hasBaseAccountInGroup := false

		for i := range grp.Postings {
			p := &grp.Postings[i]
			if baseNorm != "" && strings.EqualFold(strings.TrimSpace(p.Account), baseNorm) {
				hasBaseAccountInGroup = true
				if baseAccountPosting == nil {
					baseAccountPosting = p
				}
			}
			pAmt := postingAbsAmount(*p)
			diff := math.Abs(pAmt - c.Amount)

			if baseNorm != "" && strings.EqualFold(strings.TrimSpace(p.Account), baseNorm) {
				if diff <= 0.05 && (matchedPosting == nil || !accountMatched || diff < bestDiff) {
					matchedPosting = p
					bestDiff = diff
					accountMatched = true
				}
			} else if diff <= 0.05 && !accountMatched {
				// Prefer a posting whose category or note also matches when multiple items share an amount in a consolidated entry
				preferThis := matchedPosting == nil || diff < bestDiff
				if !preferThis && math.Abs(diff-bestDiff) < 0.005 {
					if catNorm != "" && strings.EqualFold(strings.TrimSpace(p.Account), catNorm) {
						preferThis = true
					} else {
						ex, _ := descriptionsMatch(c.Payee, c.Memo, grp.Payee, p.Note)
						if ex {
							preferThis = true
						}
					}
				}
				if preferThis {
					matchedPosting = p
					bestDiff = diff
				}
			}
		}

		if matchedPosting == nil {
			continue
		}

		matchedIsBase := baseNorm != "" && strings.EqualFold(strings.TrimSpace(matchedPosting.Account), baseNorm)
		matchedIsCat := catNorm != "" && strings.EqualFold(strings.TrimSpace(matchedPosting.Account), catNorm)
		if !matchedIsBase && (hasBaseAccountInGroup || matchedIsCat) {
			// Consolidated 1-entry-per-date transaction (or zero-net entry where baseAccount was omitted):
			// matchedPosting is the individual category/item line.
			if hasBaseAccountInGroup {
				accountMatched = true
			}
			categoryPosting = matchedPosting
			if matchedIsCat {
				categoryMatched = true
			}
		} else {
			// Standard transaction: find sibling category posting (the offset account)
			for i := range grp.Postings {
				p := &grp.Postings[i]
				if p.ID == matchedPosting.ID {
					continue
				}
				if categoryPosting == nil {
					categoryPosting = p
				}
				if catNorm != "" && strings.EqualFold(strings.TrimSpace(p.Account), catNorm) {
					categoryPosting = p
					categoryMatched = true
					break
				}
			}
		}

		score := 0
		reasons := []string{}

		exactAmt := bestDiff < 0.01
		if exactAmt {
			score += 40
			reasons = append(reasons, "exact amount")
		} else {
			score += 20
			reasons = append(reasons, "close amount")
		}

		sameDay := daysDiff == 0
		if sameDay {
			score += 25
			reasons = append(reasons, "same date")
		} else if daysDiff <= 3 {
			score += 15
			reasons = append(reasons, fmt.Sprintf("within %.0f days", daysDiff))
		} else {
			score += 5
		}

		if baseNorm != "" {
			if accountMatched {
				score += 15
				reasons = append(reasons, "same account")
			} else if !categoryMatched {
				// Different bank/CC account on same amount/date is less likely a duplicate
				// unless the destination/category account matched (e.g. zero-net consolidated entry).
				score -= 10
			}
		}

		pNote := matchedPosting.Note
		if pNote == "" && categoryPosting != nil {
			pNote = categoryPosting.Note
		}
		exactDesc, partialDesc := descriptionsMatch(c.Payee, c.Memo, grp.Payee, pNote)
		if exactDesc {
			score += 15
			reasons = append(reasons, "same description")
		} else if partialDesc {
			score += 10
			reasons = append(reasons, "similar description")
		}

		if catNorm != "" && categoryMatched {
			score += 15
			reasons = append(reasons, "same category")
		}

		isFullDup := sameDay && exactAmt && exactDesc && (baseNorm != "" && accountMatched) && (catNorm != "" && categoryMatched)
		status := ""
		if isFullDup {
			score = 100
			status = "exact"
		} else if score >= 70 {
			if score > 99 {
				score = 99
			}
			status = "possible"
		}

		if !hasBaseAccountInGroup && baseNorm != "" && daysDiff <= 3 && exactAmt {
			// Check for cross-account transfer / CC payment pairing (opposite polarity on another Assets/CreditCard account)
			for i := range grp.Postings {
				p := &grp.Postings[i]
				pAcc := strings.TrimSpace(p.Account)
				pAccLower := strings.ToLower(pAcc)
				if !strings.HasPrefix(pAccLower, "assets:") && !strings.HasPrefix(pAccLower, "liabilities:creditcard") {
					continue
				}
				if strings.EqualFold(pAcc, baseNorm) {
					continue
				}
				rawAmt := p.Amount.InexactFloat64()
				if rawAmt == 0 {
					rawAmt = p.OriginalAmount.InexactFloat64()
				}
				// Bank debit (outflow) pairs with positive inflow on target Assets/CC account; bank credit pairs with negative outflow.
				oppositePolarity := (c.IsDebit && rawAmt > 0) || (!c.IsDebit && rawAmt < 0)
				if oppositePolarity && math.Abs(math.Abs(rawAmt)-c.Amount) < 0.01 && bestTransfer == nil {
					bestTransfer = &duplicateMatchResult{
						PostingID:     p.ID,
						TransactionID: grp.TransactionID,
						Date:          grp.Date,
						Account:       pAcc,
						Amount:        math.Abs(rawAmt),
						Description:   grp.Payee,
						Category:      baseNorm,
					}
					bestTransferReason = "matching transfer / CC payment on " + pAcc
				}
			}
		}

		if score > highestScore {
			highestScore = score
			bestStatus = status
			bestReason = strings.Join(reasons, ", ")
			catAcc := ""
			if categoryPosting != nil {
				catAcc = categoryPosting.Account
			}
			desc := grp.Payee
			if pNote != "" && !strings.Contains(strings.ToLower(desc), strings.ToLower(pNote)) {
				desc = strings.TrimSpace(desc + " — " + pNote)
			}
			matchAcc := matchedPosting.Account
			if hasBaseAccountInGroup && baseAccountPosting != nil {
				matchAcc = baseAccountPosting.Account
			}
			bestMatch = &duplicateMatchResult{
				PostingID:     matchedPosting.ID,
				TransactionID: grp.TransactionID,
				Date:          grp.Date,
				Account:       matchAcc,
				Amount:        postingAbsAmount(*matchedPosting),
				Description:   desc,
				Category:      catAcc,
			}
		}
	}

	if highestScore < 70 && bestTransfer != nil {
		return bestTransfer, "transfer", 80, bestTransferReason
	}

	return bestMatch, bestStatus, highestScore, bestReason
}
