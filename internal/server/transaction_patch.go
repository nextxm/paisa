package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type TransactionPatchRequest struct {
	FileName  string `json:"file_name" binding:"required"`
	BeginLine int    `json:"begin_line" binding:"required"`
	EndLine   int    `json:"end_line" binding:"required"`
	Action    string `json:"action" binding:"required"` // "replace" or "delete"
	Content   string `json:"content"`
}

func resolveJournalSubPath(fileName string) (string, error) {
	journalPath := config.GetJournalPath()
	if journalPath == "" {
		return "", fmt.Errorf("journal_path is not configured")
	}
	dir := filepath.Dir(journalPath)
	return utils.BuildSubPath(dir, fileName)
}

func splitNormalizedLines(content string) []string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	return strings.Split(normalized, "\n")
}

func validateWithTempFile(filePath string, content string) ([]ledger.LedgerFileError, string, error) {
	tmpfile, err := os.CreateTemp(filepath.Dir(filePath), "paisa-tmp-")
	if err != nil {
		return nil, "", fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(content)); err != nil {
		tmpfile.Close()
		return nil, "", fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmpfile.Close(); err != nil {
		return nil, "", fmt.Errorf("failed to close temp file: %w", err)
	}

	errs, _, err := ledger.Cli().ValidateFile(tmpfile.Name())
	if err != nil || len(errs) == 0 {
		return errs, "", err
	}
	mainJournal := config.GetJournalPath()
	isSeparateInclude := filePath != "" && mainJournal != "" && filepath.Clean(filePath) != filepath.Clean(mainJournal)
	if isSeparateInclude && config.GetConfig().LedgerCli == "beancount" {
		var blocking []ledger.LedgerFileError
		for _, e := range errs {
			if strings.Contains(e.Message, "Invalid reference to unknown account") {
				continue
			}
			blocking = append(blocking, e)
		}
		return blocking, "", nil
	}
	return errs, "", nil
}

// clampEndLine adjusts endLine when Beancount's lastPostingLine+1 overshoots a file with no trailing newline.
func clampEndLine(beginLine, endLine, lineCount int) int {
	if endLine == lineCount+1 && beginLine >= 1 && beginLine <= lineCount {
		return lineCount
	}
	return endLine
}

func isTransactionHeaderLine(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 10 {
		return false
	}
	for i := 0; i < 4; i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return false
		}
	}
	return (trimmed[4] == '-' || trimmed[4] == '/') && (trimmed[7] == '-' || trimmed[7] == '/')
}

// normalizeEndLine adjusts Beancount's TransactionEndLine (which is lastPostingLine + 1)
// so patching or deleting does not consume the blank separator or next transaction header.
func normalizeEndLine(lines []string, beginLine, endLine int) int {
	if config.GetConfig().LedgerCli == "beancount" && endLine > beginLine {
		if endLine == len(lines)+1 {
			endLine--
		} else if endLine <= len(lines) {
			line := lines[endLine-1]
			trimmed := strings.TrimSpace(line)
			isIndented := len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
			if trimmed == "" || isTransactionHeaderLine(line) || !isIndented {
				endLine--
			}
		}
	}
	return clampEndLine(beginLine, endLine, len(lines))
}

func patchTransactionLines(lines []string, beginLine int, endLine int, action string, replacement string) (string, error) {
	endLine = normalizeEndLine(lines, beginLine, endLine)
	if beginLine < 1 || endLine < beginLine || endLine > len(lines) {
		return "", fmt.Errorf("line range %d..%d out of bounds (file has %d lines)", beginLine, endLine, len(lines))
	}

	var newLines []string
	switch action {
	case "replace":
		if strings.TrimSpace(replacement) == "" {
			return "", fmt.Errorf("content is required for replace action")
		}
		repLines := splitNormalizedLines(strings.TrimRight(replacement, "\r\n"))
		newLines = make([]string, 0, len(lines)-(endLine-beginLine+1)+len(repLines))
		newLines = append(newLines, lines[:beginLine-1]...)
		newLines = append(newLines, repLines...)
		newLines = append(newLines, lines[endLine:]...)
	case "delete":
		endIdx := endLine
		if endIdx < len(lines) && strings.TrimSpace(lines[endIdx]) == "" {
			endIdx++
		}
		newLines = make([]string, 0, len(lines)-(endIdx-(beginLine-1)))
		newLines = append(newLines, lines[:beginLine-1]...)
		newLines = append(newLines, lines[endIdx:]...)
	default:
		return "", fmt.Errorf("unsupported action %q", action)
	}

	return strings.Join(newLines, "\n"), nil
}

// GetRawTransactionHandler returns the raw journal lines for a transaction's file and line range.
func GetRawTransactionHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		fileName := strings.TrimSpace(c.Query("file_name"))
		beginLine, err1 := strconv.Atoi(c.Query("begin_line"))
		endLine, err2 := strconv.Atoi(c.Query("end_line"))
		if fileName == "" || err1 != nil || err2 != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "file_name, begin_line, and end_line are required")
			return
		}

		filePath, err := resolveJournalSubPath(fileName)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		rawBytes, err := os.ReadFile(filePath)
		if err != nil {
			RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "failed to read journal file")
			return
		}

		lines := splitNormalizedLines(string(rawBytes))
		endLine = normalizeEndLine(lines, beginLine, endLine)
		if beginLine < 1 || endLine < beginLine || endLine > len(lines) {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "line range out of bounds")
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"file_name":  fileName,
			"begin_line": beginLine,
			"end_line":   endLine,
			"raw":        strings.Join(lines[beginLine-1:endLine], "\n"),
		})
	}
}

// PatchTransactionHandler patches or deletes a transaction line range in a journal file,
// validates the resulting file, and saves a .backup.* snapshot before writing.
func PatchTransactionHandler(_ *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req TransactionPatchRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		filePath, err := resolveJournalSubPath(req.FileName)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		fileStat, err := os.Stat(filePath)
		if err != nil {
			RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "journal file does not exist")
			return
		}

		existingContent, err := os.ReadFile(filePath)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to read journal file")
			return
		}

		existingStr := string(existingContent)
		useCRLF := strings.Contains(existingStr, "\r\n")
		lines := splitNormalizedLines(existingStr)
		newContent, err := patchTransactionLines(lines, req.BeginLine, req.EndLine, req.Action, req.Content)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		if useCRLF {
			newContent = strings.ReplaceAll(newContent, "\n", "\r\n")
		}

		errors, _, err := validateWithTempFile(filePath, newContent)
		if err != nil {
			log.Warn("Transaction patch validation failed: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		if len(errors) > 0 {
			c.JSON(http.StatusOK, gin.H{
				"saved":   false,
				"errors":  errors,
				"message": "Validation failed",
			})
			return
		}

		perm := fileStat.Mode().Perm()
		if _, err := createBackupSnapshot(filePath, existingContent, perm); err != nil {
			log.Warn("Failed to create backup before patching: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create backup")
			return
		}

		if err := os.WriteFile(filePath, []byte(newContent), perm); err != nil {
			log.Warn("Failed to write patched journal file: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write file")
			return
		}

		invalidateJournalDirtyCache()
		c.JSON(http.StatusOK, gin.H{
			"saved":  true,
			"errors": errors,
		})
	}
}
