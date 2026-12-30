package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
)

type ReconcileAccountRequest struct {
	Account                string               `json:"account" binding:"required"`
	StatementDate          string               `json:"statement_date" binding:"required"`
	StatementBalance       float64              `json:"statement_balance"`
	Currency               string               `json:"currency"`
	ApproveItems           []ApprovePendingItem `json:"approve_items"`
	AppendBalanceAssertion bool                 `json:"append_balance_assertion"`
	TargetFile             string               `json:"target_file"`
}

func formatBalanceAssertion(dialect, dateStr, account string, balance float64, currency string) string {
	dateStr = sanitizeSingleLine(dateStr)
	account = sanitizeSingleLine(account)
	curr := sanitizeSingleLine(currency)
	if curr == "" {
		curr = config.GetConfig().DefaultCurrency
		if curr == "" {
			curr = "INR"
		}
	}
	if strings.EqualFold(dialect, "beancount") {
		// Beancount evaluates balance assertions at the start of the given date,
		// so a statement-closing balance on dateStr must be asserted on dateStr + 1 day.
		effectiveDate := dateStr
		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(dateStr)); err == nil {
			effectiveDate = parsed.AddDate(0, 0, 1).Format("2006-01-02")
		}
		return fmt.Sprintf("%s balance %s %.2f %s\n", effectiveDate, account, balance, curr)
	}
	return fmt.Sprintf("%s * Balance Assertion\n    %s    0 = %.2f %s\n", dateStr, account, balance, curr)
}

func approvePendingLines(items []ApprovePendingItem) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}

	byFile := make(map[string][]int)
	for _, it := range items {
		if it.BeginLine < 1 || strings.TrimSpace(it.FileName) == "" {
			return 0, fmt.Errorf("invalid approve item: file_name and begin_line >= 1 are required")
		}
		byFile[it.FileName] = append(byFile[it.FileName], it.BeginLine)
	}

	approvedCount := 0
	for fileName, lineNums := range byFile {
		fullPath, err := resolveJournalSubPath(fileName)
		if err != nil {
			return approvedCount, err
		}
		rawBytes, err := os.ReadFile(fullPath)
		if err != nil {
			return approvedCount, fmt.Errorf("failed to read %s: %w", fileName, err)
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
			fileStat, statErr := os.Stat(fullPath)
			perm := os.FileMode(0644)
			if statErr == nil {
				perm = fileStat.Mode().Perm()
			}
			newContent := strings.Join(lines, sep)
			if errs, _, valErr := validateWithTempFile(fullPath, newContent); valErr != nil {
				return approvedCount, fmt.Errorf("validation failed for %s: %w", fileName, valErr)
			} else if len(errs) > 0 {
				return approvedCount, fmt.Errorf("validation failed for %s: %s", fileName, errs[0].Message)
			}
			if _, bErr := createBackupSnapshot(fullPath, rawBytes, perm); bErr != nil {
				return approvedCount, fmt.Errorf("failed to create backup for %s: %w", fileName, bErr)
			}
			if err := os.WriteFile(fullPath, []byte(newContent), perm); err != nil {
				return approvedCount, fmt.Errorf("failed to write %s: %w", fileName, err)
			}
		}
	}
	return approvedCount, nil
}

// ReconcileAccountHandler clears selected pending transactions (! -> *) and optionally
// appends a balance assertion at the statement date.
func ReconcileAccountHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req ReconcileAccountRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.StatementDate)); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "statement_date must be YYYY-MM-DD")
			return
		}

		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		dirty := false
		defer func() {
			if dirty {
				invalidateJournalDirtyCache()
			}
		}()

		approvedCount, err := approvePendingLines(req.ApproveItems)
		if approvedCount > 0 {
			dirty = true
		}
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		assertionWritten := false
		assertionFile := ""
		if req.AppendBalanceAssertion {
			journalPath := config.GetJournalPath()
			if journalPath == "" {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "journal_path is not configured")
				return
			}
			targetPath := journalPath
			if strings.TrimSpace(req.TargetFile) != "" {
				resolved, err := resolveJournalSubPath(req.TargetFile)
				if err != nil {
					RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
					return
				}
				targetPath = resolved
			}

			fileStat, statErr := os.Stat(targetPath)
			perm := os.FileMode(0644)
			if statErr == nil {
				perm = fileStat.Mode().Perm()
			}
			rawBytes, err := os.ReadFile(targetPath)
			if err != nil {
				RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "failed to read target journal file")
				return
			}
			content := string(rawBytes)
			if content != "" && !strings.HasSuffix(content, "\n") {
				content += "\n"
			}
			if content != "" && !strings.HasSuffix(content, "\n\n") {
				content += "\n"
			}
			assertion := formatBalanceAssertion(
				config.GetConfig().LedgerCli,
				strings.TrimSpace(req.StatementDate),
				strings.TrimSpace(req.Account),
				req.StatementBalance,
				req.Currency,
			)
			updatedContent := content + assertion
			if errs, _, valErr := validateWithTempFile(targetPath, updatedContent); valErr != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, valErr.Error())
				return
			} else if len(errs) > 0 {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, errs[0].Message)
				return
			}
			if _, bErr := createBackupSnapshot(targetPath, rawBytes, perm); bErr != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create backup")
				return
			}
			if err := os.WriteFile(targetPath, []byte(updatedContent), perm); err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write balance assertion")
				return
			}
			assertionWritten = true
			dirty = true
			if rel, relErr := filepath.Rel(filepath.Dir(journalPath), targetPath); relErr == nil {
				assertionFile = filepath.ToSlash(rel)
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"success":           true,
			"approved_count":    approvedCount,
			"assertion_written": assertionWritten,
			"assertion_file":    assertionFile,
		})
	}
}
