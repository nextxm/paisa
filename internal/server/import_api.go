package server

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/importer"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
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

// CommitImportRequest defines candidate items to commit directly to the ledger.
type CommitImportRequest struct {
	BaseAccount   string                       `json:"base_account"` // The account being statemented, e.g. Assets:Checking:Chase
	Commodity     string                       `json:"commodity"`
	GroupByDate   bool                         `json:"group_by_date"`
	FlagForReview bool                         `json:"flag_for_review"`
	TargetFile    string                       `json:"target_file"`
	RawContent    string                       `json:"raw_content"`
	Transactions  []CommitCandidateTransaction `json:"transactions"`
}

// CommitCandidateTransaction represents an individual entry to append.
type CommitCandidateTransaction struct {
	Date            string   `json:"date" binding:"required"`
	Payee           string   `json:"payee"`
	Memo            string   `json:"memo"`
	Amount          float64  `json:"amount" binding:"required"`
	Currency        string   `json:"currency"`
	IsDebit         bool     `json:"is_debit"`
	SelectedAccount string   `json:"selected_account" binding:"required"`
	Tags            []string `json:"tags"`
	FlagForReview   *bool    `json:"flag_for_review,omitempty"`
}

// HandleCommitImport writes the approved staged transactions to the journal file.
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

		// Write to journal file
		if err := os.MkdirAll(filepath.Dir(targetFile), 0750); err != nil {
			log.Warn("Failed to create destination directory: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create directory")
			return
		}

		f, err := os.OpenFile(targetFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Warn("Failed to open journal file for append: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to open journal file")
			return
		}
		defer f.Close()

		_, err = f.WriteString(contentToAppend)
		invalidateJournalDirtyCache()
		if err != nil {
			log.Warn("Failed to write to journal file: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to append to journal")
			return
		}

		// Validate ledger journal (validate targetFile directly if separate from main journal)
		mainJournal := config.GetJournalPath()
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

		committedCount := len(req.Transactions)
		if committedCount == 0 && trimmedRaw != "" {
			committedCount = 1
		}

		c.JSON(http.StatusOK, gin.H{
			"success":             true,
			"committed_count":     committedCount,
			"target_file":         targetFile,
			"included_in_journal": includedInJournal,
			"include_directive":   includeDirective,
			"errors":              errors,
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
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return "", fmt.Errorf("invalid target file path")
		}
		rel, err := filepath.Rel(absJournalDir, absTarget)
		if err != nil || strings.HasPrefix(rel, "..") {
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
			var netDebit float64
			for _, tx := range txs {
				offsetAcc, _ := matchAccount(db, tx.SelectedAccount)
				if offsetAcc == "" {
					offsetAcc = tx.SelectedAccount
				}
				var amtStr string
				if tx.IsDebit {
					amtStr = fmt.Sprintf("%.2f", tx.Amount)
					netDebit += tx.Amount
				} else {
					amtStr = fmt.Sprintf("-%.2f", tx.Amount)
					netDebit -= tx.Amount
				}
				note := extractShortNote(tx.Payee, tx.Memo)
				if note != "" {
					sb.WriteString(fmt.Sprintf("  %-40s   %s %s  ; %s\n", offsetAcc, amtStr, k.currency, note))
				} else {
					sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n", offsetAcc, amtStr, k.currency))
				}
			}
			if math.Abs(netDebit) >= 0.005 {
				if netDebit > 0 {
					sb.WriteString(fmt.Sprintf("  %-40s  -%.2f %s\n\n", baseAcc, netDebit, k.currency))
				} else {
					sb.WriteString(fmt.Sprintf("  %-40s   %.2f %s\n\n", baseAcc, -netDebit, k.currency))
				}
			} else {
				sb.WriteString("\n")
			}
		}
		return sb.String()
	}

	for _, tx := range req.Transactions {
		curr := strings.TrimSpace(tx.Currency)
		if curr == "" {
			curr = defaultCommodity
		}
		writeSingleLedgerEntry(&sb, db, baseAcc, tx, curr, dialect, resolveTxFlag(req.FlagForReview, tx.FlagForReview))
	}

	return sb.String()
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
	amtStr := fmt.Sprintf("%.2f", tx.Amount)

	dateStr := strings.ReplaceAll(tx.Date, "/", "-")
	if dialect == "beancount" {
		sb.WriteString(dateStr)
		sb.WriteString(" " + flag + " ")
		if shortNote != "" {
			sb.WriteString(fmt.Sprintf("%q", shortNote))
		}
		for _, tag := range tx.Tags {
			cleanTag := strings.TrimPrefix(tag, "#")
			sb.WriteString(" #")
			sb.WriteString(cleanTag)
		}
		sb.WriteString("\n")
	} else {
		sb.WriteString(dateStr)
		sb.WriteString(" " + flag + " ")
		if shortNote != "" {
			sb.WriteString(fmt.Sprintf("%q", shortNote))
		}
		if len(tx.Tags) > 0 {
			sb.WriteString("  ; ")
			sb.WriteString(strings.Join(tx.Tags, " "))
		}
		sb.WriteString("\n")
	}

	if tx.IsDebit {
		sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n", baseAcc, amtStr, commodity))
		sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n\n", offsetAcc, amtStr, commodity))
	} else {
		sb.WriteString(fmt.Sprintf("  %-40s   %s %s\n", baseAcc, amtStr, commodity))
		sb.WriteString(fmt.Sprintf("  %-40s  -%s %s\n\n", offsetAcc, amtStr, commodity))
	}
}

// Ensure accounting import is referenced
var _ = accounting.AllAccounts
