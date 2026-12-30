package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/gin-gonic/gin"
)

type BulkReplaceRequest struct {
	Action string `json:"action" binding:"required"` // "rename_payee", "rename_account"
	From   string `json:"from" binding:"required"`
	To     string `json:"to" binding:"required"`
}

func replacePayeeOnHeaderLine(line, fromPayee, toPayee string) (string, bool) {
	if !isTransactionHeaderLine(line) {
		return line, false
	}
	commentIdx := strings.Index(line, ";")
	codePart := line
	commentPart := ""
	if commentIdx >= 0 {
		codePart = line[:commentIdx]
		commentPart = line[commentIdx:]
	}
	if !strings.Contains(codePart, fromPayee) {
		return line, false
	}
	updatedCode := strings.ReplaceAll(codePart, fromPayee, toPayee)
	return updatedCode + commentPart, updatedCode != codePart
}

func applyBulkReplaceToLines(lines []string, action, from, to string) (int, bool, error) {
	updatedCount := 0
	for i, line := range lines {
		switch action {
		case "rename_account":
			if updated, ok := replaceAccountOnPostingLine(line, from, to); ok {
				lines[i] = updated
				updatedCount++
				continue
			}
			// Also handle explicit `account <from>` directives.
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "account ") {
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "account "))
				if rest == from {
					idx := strings.Index(line, from)
					if idx >= 0 {
						lines[i] = line[:idx] + to + line[idx+len(from):]
						updatedCount++
					}
				}
			}
		case "rename_payee":
			if updated, ok := replacePayeeOnHeaderLine(line, from, to); ok {
				lines[i] = updated
				updatedCount++
			}
		default:
			return 0, false, fmt.Errorf("unsupported bulk replace action %q", action)
		}
	}
	return updatedCount, updatedCount > 0, nil
}

// BulkReplaceHandler renames a payee or account across all journal files,
// validates every modified file, and writes .backup.* snapshots before saving.
func BulkReplaceHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req BulkReplaceRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		from := strings.TrimSpace(req.From)
		to := strings.TrimSpace(req.To)
		if from == "" || to == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "from and to are required")
			return
		}
		if req.Action != "rename_payee" && req.Action != "rename_account" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, fmt.Sprintf("unsupported bulk replace action %q", req.Action))
			return
		}

		journalPath := config.GetJournalPath()
		if strings.TrimSpace(journalPath) == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "journal_path is not configured")
			return
		}
		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		dir := filepath.Dir(journalPath)
		paths, err := doublestar.FilepathGlob(dir + "/**/*" + filepath.Ext(journalPath))
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to list journal files")
			return
		}

		type stagedEdit struct {
			fullPath        string
			existingContent []byte
			newContent      string
			perm            os.FileMode
			linesUpdated    int
		}
		var staged []stagedEdit

		for _, fullPath := range paths {
			fileStat, err := os.Stat(fullPath)
			if err != nil {
				continue
			}
			rawBytes, err := os.ReadFile(fullPath)
			if err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, fmt.Sprintf("failed to read %s", filepath.Base(fullPath)))
				return
			}
			rawStr := string(rawBytes)
			if !strings.Contains(rawStr, from) {
				continue
			}

			useCRLF := strings.Contains(rawStr, "\r\n")
			lines := splitNormalizedLines(rawStr)
			count, changed, err := applyBulkReplaceToLines(lines, req.Action, from, to)
			if err != nil {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
				return
			}
			if !changed {
				continue
			}

			sep := "\n"
			if useCRLF {
				sep = "\r\n"
			}
			newContent := strings.Join(lines, sep)
			errors, _, err := validateWithTempFile(fullPath, newContent)
			if err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
				return
			}
			if len(errors) > 0 {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"errors":  errors,
					"message": "Validation failed",
				})
				return
			}

			staged = append(staged, stagedEdit{
				fullPath:        fullPath,
				existingContent: rawBytes,
				newContent:      newContent,
				perm:            fileStat.Mode().Perm(),
				linesUpdated:    count,
			})
		}

		updatedLines := 0
		for _, s := range staged {
			if _, err := createBackupSnapshot(s.fullPath, s.existingContent, s.perm); err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create backup")
				return
			}
			if err := os.WriteFile(s.fullPath, []byte(s.newContent), s.perm); err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write updated journal")
				return
			}
			updatedLines += s.linesUpdated
		}

		if len(staged) > 0 {
			invalidateJournalDirtyCache()
		}

		c.JSON(http.StatusOK, gin.H{
			"success":       true,
			"updated_files": len(staged),
			"updated_lines": updatedLines,
		})
	}
}
