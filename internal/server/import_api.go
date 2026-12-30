package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/importer"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// HandleParseStatement parses statement uploads (CSV/OFX/QFX) and applies rules & duplicate scoring.
func HandleParseStatement(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req importer.IngestionRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		result, err := importer.Ingest(db, req)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		c.JSON(http.StatusOK, result)
	}
}

// HandleGetRules lists all user classification rules.
func HandleGetRules(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		rules, err := import_rule.All(db)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"rules": rules})
	}
}

// HandleSaveRule creates or updates an import rule.
func HandleSaveRule(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var r import_rule.Rule
		if !BindJSONOrError(c, &r) {
			return
		}

		if err := import_rule.Save(db, &r); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		c.JSON(http.StatusOK, gin.H{"rule": r, "saved": true})
	}
}

// HandleDeleteRule deletes an import rule by ID.
func HandleDeleteRule(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		id, err := strconv.ParseUint(idStr, 10, 64)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid rule id")
			return
		}

		if err := import_rule.Delete(db, uint(id)); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true})
	}
}

// ClosingBalanceAssertion optionally appends a Beancount balance assertion at the end of a commit.
type ClosingBalanceAssertion struct {
	Date     string  `json:"date"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// CommitImportRequest defines candidate items to commit directly to the ledger.
type CommitImportRequest struct {
	BaseAccount    string                       `json:"base_account"` // The account being statemented, e.g. Assets:Checking:Chase
	Commodity      string                       `json:"commodity"`
	GroupByDate    bool                         `json:"group_by_date"`
	FlagForReview  bool                         `json:"flag_for_review"`
	TargetFile     string                       `json:"target_file"`
	RawContent     string                       `json:"raw_content"`
	ClosingBalance *ClosingBalanceAssertion     `json:"closing_balance,omitempty"`
	Transactions   []CommitCandidateTransaction `json:"transactions"`
}

// CommitSplitItem represents a single split posting in a commit transaction.
type CommitSplitItem struct {
	Account string  `json:"account"`
	Amount  float64 `json:"amount"`
}

// CommitCandidateTransaction represents an individual entry to append.
type CommitCandidateTransaction struct {
	Date            string            `json:"date" binding:"required"`
	Payee           string            `json:"payee"`
	Memo            string            `json:"memo"`
	Amount          float64           `json:"amount" binding:"required"`
	Currency        string            `json:"currency"`
	IsDebit         bool              `json:"is_debit"`
	Units           float64           `json:"units,omitempty"`
	Price           float64           `json:"price,omitempty"`
	Commodity       string            `json:"commodity,omitempty"`
	Action          string            `json:"action,omitempty"`
	SelectedAccount string            `json:"selected_account" binding:"required"`
	Splits          []CommitSplitItem `json:"splits,omitempty"`
	Tags            []string          `json:"tags"`
	FlagForReview   *bool             `json:"flag_for_review,omitempty"`
}

const lastImportBatchMetadataKey = "last_import_batch"

// ImportBatchRecord tracks the byte range of the most recent import commit for safe undo.
type ImportBatchRecord struct {
	TargetFile     string `json:"target_file"`
	ByteOffset     int64  `json:"byte_offset"`
	ByteLength     int64  `json:"byte_length"`
	CommittedCount int    `json:"committed_count"`
	CreatedAt      string `json:"created_at"`
}

var journalFileMu sync.Mutex

func countRawTransactions(raw string) int {
	count := 0
	for _, line := range strings.Split(raw, "\n") {
		if isTransactionHeaderLine(line) {
			count++
		}
	}
	if count == 0 && strings.TrimSpace(raw) != "" {
		return 1
	}
	return count
}

// HandleCommitImport validates and writes the approved staged transactions to the journal file.
func HandleCommitImport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req CommitImportRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		trimmedRaw := strings.TrimSpace(req.RawContent)
		if len(req.Transactions) == 0 && trimmedRaw == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "no transactions to commit")
			return
		}

		defaultCommodity := req.Commodity
		if defaultCommodity == "" {
			defaultCommodity = config.DefaultCurrency()
		}
		if defaultCommodity == "" {
			defaultCommodity = "INR"
		}

		targetFile, err := resolveCommitTargetFile(req.TargetFile)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		var contentToAppend string
		if trimmedRaw != "" {
			contentToAppend = "\n" + trimmedRaw + "\n"
		} else {
			contentToAppend = formatTransactionsForCommit(db, req, defaultCommodity)
		}

		// Ensure destination directory exists
		if err := os.MkdirAll(filepath.Dir(targetFile), 0750); err != nil {
			log.Warn("Failed to create destination directory: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create directory")
			return
		}

		mainJournal := config.GetJournalPath()

		journalFileMu.Lock()
		var byteOffset int64
		needLeadingNewline := false
		if info, statErr := os.Stat(targetFile); statErr == nil {
			byteOffset = info.Size()
			if byteOffset > 0 && !strings.HasPrefix(contentToAppend, "\n") {
				if existingBytes, readErr := os.ReadFile(targetFile); readErr == nil && len(existingBytes) > 0 && existingBytes[len(existingBytes)-1] != '\n' {
					needLeadingNewline = true
				}
			}
		}
		if needLeadingNewline {
			contentToAppend = "\n" + contentToAppend
		}

		// Validate candidate content in a temporary file BEFORE writing to targetFile
		blockingErrors := validateBeforeCommit(targetFile, mainJournal, contentToAppend)
		if len(blockingErrors) > 0 {
			journalFileMu.Unlock()
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, blockingErrors[0].Message)
			return
		}

		f, err := os.OpenFile(targetFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			journalFileMu.Unlock()
			log.Warn("Failed to open journal file for append: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to open journal file")
			return
		}

		_, err = f.WriteString(contentToAppend)
		_ = f.Close()
		invalidateJournalDirtyCache()
		journalFileMu.Unlock()
		if err != nil {
			log.Warn("Failed to write to journal file: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to append to journal")
			return
		}

		committedCount := len(req.Transactions)
		if committedCount == 0 && trimmedRaw != "" {
			committedCount = countRawTransactions(trimmedRaw)
		}

		if db != nil {
			record := ImportBatchRecord{
				TargetFile:     targetFile,
				ByteOffset:     byteOffset,
				ByteLength:     int64(len(contentToAppend)),
				CommittedCount: committedCount,
				CreatedAt:      time.Now().UTC().Format(time.RFC3339),
			}
			if rawRecord, mErr := json.Marshal(record); mErr == nil {
				_ = metadata.Set(db, lastImportBatchMetadataKey, string(rawRecord))
			}
			if strings.TrimSpace(req.BaseAccount) != "" && len(req.Transactions) > 0 {
				maxDate := ""
				for _, tx := range req.Transactions {
					d := strings.ReplaceAll(strings.TrimSpace(tx.Date), "/", "-")
					if d != "" && d > maxDate {
						maxDate = d
					}
				}
				if maxDate != "" {
					watermarkKey := "last_import_date:" + strings.ToLower(strings.TrimSpace(req.BaseAccount))
					prevDate, _ := metadata.GetOrDefault(db, watermarkKey, "")
					if maxDate > prevDate {
						_ = metadata.Set(db, watermarkKey, maxDate)
					}
				}
			}
		}

		// Validate ledger journal (validate targetFile directly if separate from main journal)
		validatePath := mainJournal
		if targetFile != "" && targetFile != validatePath {
			validatePath = targetFile
		}
		errors, _, _ := ledger.Cli().ValidateFile(validatePath)

		includedInJournal := ledger.IsFileIncluded(mainJournal, targetFile)
		includeDirective := ""
		if !includedInJournal {
			rel, relErr := filepath.Rel(filepath.Dir(mainJournal), targetFile)
			if relErr != nil || rel == "" {
				rel = filepath.Base(targetFile)
			}
			relSlash := filepath.ToSlash(rel)
			if config.GetConfig().LedgerCli == "beancount" {
				includeDirective = fmt.Sprintf("include %q", relSlash)
			} else {
				includeDirective = fmt.Sprintf("include %s", relSlash)
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"success":             true,
			"committed_count":     committedCount,
			"target_file":         targetFile,
			"included_in_journal": includedInJournal,
			"include_directive":   includeDirective,
			"can_undo":            true,
			"errors":              errors,
		})
	}
}

func validateBeforeCommit(targetFile, mainJournal, contentToAppend string) []ledger.LedgerFileError {
	existing, err := os.ReadFile(targetFile)
	if err != nil && !os.IsNotExist(err) {
		return []ledger.LedgerFileError{{FileName: targetFile, LineFrom: 1, LineTo: 1, Message: fmt.Sprintf("failed to read target file for validation: %v", err)}}
	}

	ext := filepath.Ext(targetFile)
	if ext == "" {
		ext = ".ledger"
	}
	tmp, err := os.CreateTemp(filepath.Dir(targetFile), ".paisa-validate-*"+ext)
	if err != nil {
		return []ledger.LedgerFileError{{FileName: targetFile, LineFrom: 1, LineTo: 1, Message: fmt.Sprintf("failed to create temporary validation file: %v", err)}}
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(existing); err != nil {
		_ = tmp.Close()
		return []ledger.LedgerFileError{{FileName: targetFile, LineFrom: 1, LineTo: 1, Message: fmt.Sprintf("failed to write temporary validation file: %v", err)}}
	}
	if _, err := tmp.WriteString(contentToAppend); err != nil {
		_ = tmp.Close()
		return []ledger.LedgerFileError{{FileName: targetFile, LineFrom: 1, LineTo: 1, Message: fmt.Sprintf("failed to append temporary validation file: %v", err)}}
	}
	_ = tmp.Close()

	errs, _, _ := ledger.Cli().ValidateFile(tmpPath)
	if len(errs) == 0 {
		return nil
	}

	// If validating a separate include file (e.g. import.beancount) standalone,
	// Beancount reports "Invalid reference to unknown account" for accounts opened in main.ledger.
	isSeparateInclude := targetFile != "" && mainJournal != "" && filepath.Clean(targetFile) != filepath.Clean(mainJournal)
	if isSeparateInclude && config.GetConfig().LedgerCli == "beancount" {
		var blocking []ledger.LedgerFileError
		for _, e := range errs {
			if strings.Contains(e.Message, "Invalid reference to unknown account") {
				continue
			}
			blocking = append(blocking, e)
		}
		return blocking
	}

	return errs
}

// HandleGetLastImport returns metadata for the most recent import commit (if undoable).
func HandleGetLastImport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := metadata.Get(db, lastImportBatchMetadataKey)
		if err != nil || strings.TrimSpace(raw) == "" {
			c.JSON(http.StatusOK, gin.H{"last_import": nil})
			return
		}
		var record ImportBatchRecord
		if err := json.Unmarshal([]byte(raw), &record); err != nil || record.TargetFile == "" || record.ByteLength <= 0 {
			c.JSON(http.StatusOK, gin.H{"last_import": nil})
			return
		}
		c.JSON(http.StatusOK, gin.H{"last_import": record})
	}
}

// HandleUndoLastImport reverts the most recent import commit by truncating the appended bytes.
func HandleUndoLastImport(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := metadata.Get(db, lastImportBatchMetadataKey)
		if err != nil || strings.TrimSpace(raw) == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "no recent import to undo")
			return
		}

		var record ImportBatchRecord
		if err := json.Unmarshal([]byte(raw), &record); err != nil || record.TargetFile == "" || record.ByteLength <= 0 {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "no valid recent import to undo")
			return
		}

		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		info, err := os.Stat(record.TargetFile)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "target journal file no longer exists")
			return
		}

		expectedSize := record.ByteOffset + record.ByteLength
		if info.Size() != expectedSize {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "cannot undo: target file was modified after the last import")
			return
		}

		if err := os.Truncate(record.TargetFile, record.ByteOffset); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to revert target file")
			return
		}
		invalidateJournalDirtyCache()
		_ = metadata.Set(db, lastImportBatchMetadataKey, "")

		c.JSON(http.StatusOK, gin.H{
			"success":        true,
			"reverted_count": record.CommittedCount,
			"target_file":    record.TargetFile,
		})
	}
}

func resolveCommitTargetFile(requested string) (string, error) {
	trimmed := strings.TrimSpace(requested)
	if trimmed != "" {
		journalDir := filepath.Dir(config.GetJournalPath())
		cleaned := filepath.Clean(trimmed)
		var target string
		if filepath.IsAbs(cleaned) {
			target = cleaned
		} else {
			target = filepath.Join(journalDir, cleaned)
		}
		absJournalDir, err := filepath.Abs(journalDir)
		if err != nil {
			return "", fmt.Errorf("failed to resolve journal directory")
		}
		if resolvedDir, symErr := filepath.EvalSymlinks(absJournalDir); symErr == nil {
			absJournalDir = resolvedDir
		}
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return "", fmt.Errorf("invalid target file path")
		}
		// Resolve symlinks on the target or its deepest existing ancestor so symlinks cannot escape journalDir.
		evalTarget := absTarget
		var trailing []string
		for {
			if resolved, symErr := filepath.EvalSymlinks(evalTarget); symErr == nil {
				for i := len(trailing) - 1; i >= 0; i-- {
					resolved = filepath.Join(resolved, trailing[i])
				}
				evalTarget = resolved
				break
			}
			parent := filepath.Dir(evalTarget)
			if parent == evalTarget {
				break
			}
			trailing = append(trailing, filepath.Base(evalTarget))
			evalTarget = parent
		}
		rel, err := filepath.Rel(absJournalDir, evalTarget)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("target_file must stay within the journal directory")
		}
		return absTarget, nil
	}

	if addPath := config.GetAddJournalPath(); addPath != "" {
		return addPath, nil
	}
	return config.GetJournalPath(), nil
}

func resolveTxFlag(batchFlag bool, txFlag *bool) string {
	flagged := batchFlag || (txFlag != nil && *txFlag)
	if flagged {
		return "!"
	}
	return "*"
}

func formatTransactionsForCommit(db *gorm.DB, req CommitImportRequest, defaultCommodity string) string {
	var sb strings.Builder
	dialect := config.GetConfig().LedgerCli
	baseAcc, _ := matchAccount(db, req.BaseAccount)
	if baseAcc == "" {
		baseAcc = req.BaseAccount
	}

	if req.GroupByDate {
		// Group all entries by (Date, Currency) into 1 entry per date while preserving chronological appearance
		type groupKey struct {
			date     string
			currency string
		}
		var keys []groupKey
		groups := make(map[groupKey][]CommitCandidateTransaction)

		for _, tx := range req.Transactions {
			curr := strings.TrimSpace(tx.Currency)
			if curr == "" {
				curr = defaultCommodity
			}
			tx.Currency = curr

			k := groupKey{date: tx.Date, currency: curr}
			if _, exists := groups[k]; !exists {
				keys = append(keys, k)
			}
			groups[k] = append(groups[k], tx)
		}

		for _, k := range keys {
			txs := groups[k]
			dateStr := strings.ReplaceAll(k.date, "/", "-")
			if len(txs) == 1 {
				writeSingleLedgerEntry(&sb, db, baseAcc, txs[0], k.currency, dialect, resolveTxFlag(req.FlagForReview, txs[0].FlagForReview))
				continue
			}

			allDebits := true
			allCredits := true
			anyFlagged := req.FlagForReview
			for _, tx := range txs {
				if tx.IsDebit {
					allCredits = false
				} else {
					allDebits = false
				}
				if tx.FlagForReview != nil && *tx.FlagForReview {
					anyFlagged = true
				}
			}

			flag := "*"
			if anyFlagged {
				flag = "!"
			}

			desc := fmt.Sprintf("Consolidated Entries (%d items)", len(txs))
			if allDebits {
				desc = fmt.Sprintf("Consolidated Debits (%d items)", len(txs))
			} else if allCredits {
				desc = fmt.Sprintf("Consolidated Credits (%d items)", len(txs))
			}

			sb.WriteString(fmt.Sprintf("%s %s %q\n", dateStr, flag, desc))
			var netDebitCents int64
			for _, tx := range txs {
				offsetAcc, _ := matchAccount(db, tx.SelectedAccount)
				if offsetAcc == "" {
					offsetAcc = tx.SelectedAccount
				}
				absCents := int64(math.Round(math.Abs(tx.Amount) * 100))
				signedCents := absCents
				if !tx.IsDebit {
					signedCents = -absCents
				}
				if tx.Amount < 0 {
					signedCents = -signedCents
				}
				amtStr := fmt.Sprintf("%.2f", float64(signedCents)/100.0)
				netDebitCents += signedCents
				note := extractShortNote(tx.Payee, tx.Memo)
				if note != "" {
					sb.WriteString(fmt.Sprintf("  %-40s   %s %s  ; %s\n", offsetAcc, amtStr, k.currency, note))
				} else {
					sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n", offsetAcc, amtStr, k.currency))
				}
			}
			if netDebitCents != 0 {
				balStr := fmt.Sprintf("%.2f", float64(-netDebitCents)/100.0)
				sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n\n", baseAcc, balStr, k.currency))
			} else {
				sb.WriteString("\n")
			}
		}
		appendClosingBalanceAssertion(&sb, baseAcc, req.ClosingBalance, defaultCommodity, dialect)
		return sb.String()
	}

	for _, tx := range req.Transactions {
		curr := strings.TrimSpace(tx.Currency)
		if curr == "" {
			curr = defaultCommodity
		}
		writeSingleLedgerEntry(&sb, db, baseAcc, tx, curr, dialect, resolveTxFlag(req.FlagForReview, tx.FlagForReview))
	}

	appendClosingBalanceAssertion(&sb, baseAcc, req.ClosingBalance, defaultCommodity, dialect)
	return sb.String()
}

func appendClosingBalanceAssertion(sb *strings.Builder, baseAcc string, cb *ClosingBalanceAssertion, defaultCommodity string, dialect string) {
	if cb == nil || strings.TrimSpace(baseAcc) == "" || strings.TrimSpace(cb.Date) == "" || dialect != "beancount" {
		return
	}
	curr := strings.TrimSpace(cb.Currency)
	if curr == "" {
		curr = defaultCommodity
	}
	dateStr := strings.ReplaceAll(strings.TrimSpace(cb.Date), "/", "-")
	if parsed, err := time.Parse("2006-01-02", dateStr); err == nil {
		dateStr = parsed.AddDate(0, 0, 1).Format("2006-01-02")
	}
	sb.WriteString(fmt.Sprintf("%s balance %s %.2f %s\n\n", dateStr, baseAcc, cb.Amount, curr))
}

// extractShortNote cleans raw statement payee/memo to produce a concise note without random bank IDs or hashes.
func extractShortNote(payee, memo string) string {
	raw := strings.TrimSpace(payee)
	if raw == "" {
		raw = strings.TrimSpace(memo)
	}
	if raw == "" {
		return ""
	}
	return importer.CleanPayee(raw)
}

func formatUnitPrice(p float64) string {
	s := fmt.Sprintf("%.6f", p)
	if dotIdx := strings.IndexByte(s, '.'); dotIdx >= 0 {
		trimmed := strings.TrimRight(s, "0")
		// Keep at least 2 decimal places
		for len(trimmed)-dotIdx-1 < 2 {
			trimmed += "0"
		}
		return trimmed
	}
	return s
}

func writeSingleLedgerEntry(sb *strings.Builder, db *gorm.DB, baseAcc string, tx CommitCandidateTransaction, commodity string, dialect string, flag string) {
	offsetAcc, _ := matchAccount(db, tx.SelectedAccount)
	if offsetAcc == "" {
		offsetAcc = tx.SelectedAccount
	}
	if flag == "" {
		flag = "*"
	}

	shortNote := extractShortNote(tx.Payee, tx.Memo)
	if shortNote == "" {
		shortNote = strings.TrimSpace(tx.Payee)
	}
	absAmt := math.Abs(tx.Amount)
	isDebit := tx.IsDebit
	if tx.Amount < 0 {
		isDebit = !isDebit
	}
	amtStr := fmt.Sprintf("%.2f", absAmt)

	var cleanTags []string
	for _, tag := range tx.Tags {
		cleanTag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
		if cleanTag != "" {
			cleanTags = append(cleanTags, "#"+cleanTag)
		}
	}

	dateStr := strings.ReplaceAll(tx.Date, "/", "-")
	if dialect == "beancount" {
		sb.WriteString(dateStr)
		sb.WriteByte(' ')
		sb.WriteString(flag)
		sb.WriteByte(' ')
		sb.WriteString(fmt.Sprintf("%q", shortNote))
		for _, tag := range cleanTags {
			sb.WriteByte(' ')
			sb.WriteString(tag)
		}
		sb.WriteString("\n")
	} else {
		sb.WriteString(dateStr)
		sb.WriteByte(' ')
		sb.WriteString(flag)
		sb.WriteByte(' ')
		sb.WriteString(fmt.Sprintf("%q", shortNote))
		if len(cleanTags) > 0 {
			sb.WriteString("  ; ")
			sb.WriteString(strings.Join(cleanTags, " "))
		}
		sb.WriteString("\n")
	}

	if tx.Units > 0 && strings.TrimSpace(tx.Commodity) != "" {
		comm := strings.TrimSpace(tx.Commodity)
		unitPrice := tx.Price
		if unitPrice <= 0 && tx.Units > 0 {
			unitPrice = absAmt / tx.Units
		}
		priceStr := formatUnitPrice(unitPrice)
		isSell := strings.EqualFold(tx.Action, "sell") || !isDebit
		if isSell {
			if dialect == "beancount" {
				sb.WriteString(fmt.Sprintf("  %-40s  -%.4f %s {} @ %s %s\n", offsetAcc, tx.Units, comm, priceStr, commodity))
			} else {
				sb.WriteString(fmt.Sprintf("  %-40s  -%.4f %s @ %s %s\n", offsetAcc, tx.Units, comm, priceStr, commodity))
			}
			sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n\n", baseAcc, amtStr, commodity))
		} else {
			if dialect == "beancount" {
				sb.WriteString(fmt.Sprintf("  %-40s   %.4f %s {%s %s}\n", offsetAcc, tx.Units, comm, priceStr, commodity))
			} else {
				sb.WriteString(fmt.Sprintf("  %-40s   %.4f %s @ %s %s\n", offsetAcc, tx.Units, comm, priceStr, commodity))
			}
			sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n\n", baseAcc, amtStr, commodity))
		}
		return
	}

	if len(tx.Splits) > 0 {
		for _, sp := range tx.Splits {
			acc := strings.TrimSpace(sp.Account)
			if acc == "" {
				continue
			}
			if matched, _ := matchAccount(db, acc); matched != "" {
				acc = matched
			}
			spAmt := sp.Amount
			if !isDebit {
				spAmt = -spAmt
			}
			if spAmt < 0 {
				sb.WriteString(fmt.Sprintf("  %-40s  -%.2f %s\n", acc, math.Abs(spAmt), commodity))
			} else {
				sb.WriteString(fmt.Sprintf("  %-40s   %.2f %s\n", acc, spAmt, commodity))
			}
		}
		if isDebit {
			sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n\n", baseAcc, amtStr, commodity))
		} else {
			sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n\n", baseAcc, amtStr, commodity))
		}
		return
	}

	if isDebit {
		sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n", baseAcc, amtStr, commodity))
		sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n\n", offsetAcc, amtStr, commodity))
	} else {
		sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n", baseAcc, amtStr, commodity))
		sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n\n", offsetAcc, amtStr, commodity))
	}
}

// Ensure accounting import is referenced
var _ = accounting.AllAccounts

// PendingImportPosting represents a posting within a flagged (!) transaction awaiting review.
type PendingImportPosting struct {
	Account   string  `json:"account"`
	Amount    float64 `json:"amount"`
	Commodity string  `json:"commodity"`
	Note      string  `json:"note,omitempty"`
}

// PendingImportTransaction represents a flagged (!) transaction grouped by transaction_id.
type PendingImportTransaction struct {
	TransactionID string                 `json:"transaction_id"`
	Date          string                 `json:"date"`
	Payee         string                 `json:"payee"`
	FileName      string                 `json:"file_name"`
	BeginLine     uint64                 `json:"begin_line"`
	EndLine       uint64                 `json:"end_line"`
	Postings      []PendingImportPosting `json:"postings"`
}

// HandleGetPendingImports returns all transactions marked with ! (status = "pending") for review.
func HandleGetPendingImports(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlRows, err := dbutil.Queries(db).ListPendingPostings(context.Background())
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		rows := make([]posting.Posting, len(sqlRows))
		for i, r := range sqlRows {
			rows[i] = posting.FromSQLCRow(r)
		}

		order := make([]string, 0)
		byID := make(map[string]*PendingImportTransaction)
		for _, p := range rows {
			txID := p.TransactionID
			if txID == "" {
				txID = fmt.Sprintf("%s:%d", p.FileName, p.TransactionBeginLine)
			}
			grp, exists := byID[txID]
			if !exists {
				grp = &PendingImportTransaction{
					TransactionID: txID,
					Date:          p.Date.Format("2006-01-02"),
					Payee:         p.Payee,
					FileName:      p.FileName,
					BeginLine:     p.TransactionBeginLine,
					EndLine:       p.TransactionEndLine,
				}
				byID[txID] = grp
				order = append(order, txID)
			}
			amt := p.OriginalAmount.InexactFloat64()
			if amt == 0 {
				amt = p.Amount.InexactFloat64()
			}
			grp.Postings = append(grp.Postings, PendingImportPosting{
				Account:   p.Account,
				Amount:    amt,
				Commodity: p.Commodity,
				Note:      p.Note,
			})
		}

		items := make([]PendingImportTransaction, 0, len(order))
		for _, id := range order {
			items = append(items, *byID[id])
		}
		c.JSON(http.StatusOK, gin.H{"transactions": items, "total": len(items)})
	}
}

type ApprovePendingItem struct {
	FileName  string `json:"file_name" binding:"required"`
	BeginLine int    `json:"begin_line" binding:"required"`
}

type ApprovePendingRequest struct {
	Items []ApprovePendingItem `json:"items" binding:"required"`
}

func approveFlagOnLine(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 12 {
		return line, false
	}
	// Match date prefix (YYYY-MM-DD or YYYY/MM/DD) followed by whitespace and !
	rest := trimmed[10:]
	spaceLen := len(rest) - len(strings.TrimLeft(rest, " \t"))
	if spaceLen == 0 || !strings.HasPrefix(rest[spaceLen:], "!") {
		return line, false
	}
	prefixLen := len(line) - len(trimmed) + 10 + spaceLen
	return line[:prefixLen] + "*" + line[prefixLen+1:], true
}

// HandleApprovePendingImports converts ! flags to * on the specified journal transaction lines.
func HandleApprovePendingImports(_ *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req ApprovePendingRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if len(req.Items) == 0 {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "no items to approve")
			return
		}

		// Group line numbers by file
		byFile := make(map[string][]int)
		for _, it := range req.Items {
			if it.BeginLine < 1 {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid begin_line")
				return
			}
			byFile[it.FileName] = append(byFile[it.FileName], it.BeginLine)
		}

		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		approvedCount := 0
		for fileName, lineNums := range byFile {
			fullPath, err := resolveJournalSubPath(fileName)
			if err != nil {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
				return
			}
			rawBytes, err := os.ReadFile(fullPath)
			if err != nil {
				RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, fmt.Sprintf("failed to read %s", fileName))
				return
			}

			rawStr := string(rawBytes)
			useCRLF := strings.Contains(rawStr, "\r\n")
			lines := splitNormalizedLines(rawStr)
			changed := false
			for _, ln := range lineNums {
				if ln < 1 || ln > len(lines) {
					continue
				}
				if updated, ok := approveFlagOnLine(lines[ln-1]); ok {
					lines[ln-1] = updated
					approvedCount++
					changed = true
				}
			}
			if changed {
				sep := "\n"
				if useCRLF {
					sep = "\r\n"
				}
				if err := os.WriteFile(fullPath, []byte(strings.Join(lines, sep)), 0644); err != nil {
					RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write updated journal")
					return
				}
				invalidateJournalDirtyCache()
			}
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "approved_count": approvedCount})
	}
}
