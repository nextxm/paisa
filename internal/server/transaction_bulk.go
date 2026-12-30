package server

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
)

type BulkTriageItem struct {
	FileName  string `json:"file_name" binding:"required"`
	BeginLine int    `json:"begin_line" binding:"required"`
	EndLine   int    `json:"end_line" binding:"required"`
}

type BulkTriageRequest struct {
	Items       []BulkTriageItem `json:"items" binding:"required"`
	Action      string           `json:"action" binding:"required"` // "set_status", "add_tag", "remove_tag", "replace_account"
	Status      string           `json:"status"`                    // "*" or "!"
	Tag         string           `json:"tag"`
	FromAccount string           `json:"from_account"`
	ToAccount   string           `json:"to_account"`
}

var headerStatusPattern = regexp.MustCompile(`^(\s*\d{4}[-/]\d{2}[-/]\d{2})(\s+)([*!])(\s+.*)$`)
var headerTxnPattern = regexp.MustCompile(`^(\s*\d{4}[-/]\d{2}[-/]\d{2})(\s+)txn(\s+.*)$`)
var headerNoStatusPattern = regexp.MustCompile(`^(\s*\d{4}[-/]\d{2}[-/]\d{2})(\s+)(.*)$`)

func setStatusOnHeaderLine(line string, targetStatus string) (string, bool) {
	if targetStatus != "*" && targetStatus != "!" {
		return line, false
	}
	if m := headerStatusPattern.FindStringSubmatch(line); m != nil {
		if m[3] == targetStatus {
			return line, false
		}
		return m[1] + m[2] + targetStatus + m[4], true
	}
	if m := headerTxnPattern.FindStringSubmatch(line); m != nil {
		return m[1] + m[2] + targetStatus + m[3], true
	}
	if m := headerNoStatusPattern.FindStringSubmatch(line); m != nil {
		return m[1] + m[2] + targetStatus + " " + m[3], true
	}
	return line, false
}

func normalizeTagName(tag string) string {
	sanitized := strings.NewReplacer("\r", "", "\n", "").Replace(tag)
	return strings.TrimPrefix(strings.TrimSpace(sanitized), "#")
}

func findUnquotedCommentIndex(line string) int {
	inQuotes := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if ch == ';' && !inQuotes {
			return i
		}
	}
	return -1
}

func addTagToHeaderLine(line string, tag string) (string, bool) {
	clean := normalizeTagName(tag)
	if clean == "" {
		return line, false
	}
	token := "#" + clean
	dialect := config.GetConfig().LedgerCli
	if idx := findUnquotedCommentIndex(line); idx >= 0 {
		for _, field := range strings.Fields(line[idx:]) {
			if field == token {
				return line, false
			}
		}
		if dialect == "beancount" {
			// Also check unquoted Beancount tags before comment
			for _, field := range strings.Fields(line[:idx]) {
				if field == token {
					return line, false
				}
			}
			before := strings.TrimRight(line[:idx], " \t")
			comment := line[idx:]
			return before + " " + token + "  " + comment, true
		}
		return strings.TrimRight(line, " \t") + " " + token, true
	}
	if dialect == "beancount" {
		for _, field := range strings.Fields(line) {
			if field == token {
				return line, false
			}
		}
		return strings.TrimRight(line, " \t") + " " + token, true
	}
	// Ledger / hledger: tags belong in a ; comment so the payee is not mutated.
	return strings.TrimRight(line, " \t") + "  ; " + token, true
}

func removeTagFromLine(line string, tag string) (string, bool) {
	clean := normalizeTagName(tag)
	if clean == "" {
		return line, false
	}
	token := "#" + clean
	re := regexp.MustCompile(`(^|[ \t])` + regexp.QuoteMeta(token) + `([ \t]|$)`)
	if !re.MatchString(line) {
		return line, false
	}
	updated := line
	for re.MatchString(updated) {
		updated = re.ReplaceAllStringFunc(updated, func(match string) string {
			hasPrefixWS := len(match) > 0 && (match[0] == ' ' || match[0] == '\t')
			hasSuffixWS := len(match) > 0 && (match[len(match)-1] == ' ' || match[len(match)-1] == '\t')
			if hasPrefixWS && hasSuffixWS {
				return string(match[0])
			}
			return ""
		})
	}
	updated = strings.TrimRight(updated, " \t")
	if strings.HasSuffix(updated, ";") {
		if idx := findUnquotedCommentIndex(updated); idx == len(updated)-1 {
			updated = strings.TrimRight(updated[:idx], " \t")
		}
	}
	return updated, updated != line
}

func replaceAccountOnPostingLine(line string, fromAccount, toAccount string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed == "" || strings.HasPrefix(trimmed, ";") {
		return line, false
	}
	indentLen := len(line) - len(trimmed)
	if indentLen == 0 {
		// Header line, not a posting line
		return line, false
	}
	if !strings.HasPrefix(trimmed, fromAccount) {
		return line, false
	}
	rest := trimmed[len(fromAccount):]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return line, false
	}
	return line[:indentLen] + toAccount + rest, true
}

func applyBulkTriageToLines(lines []string, items []BulkTriageItem, req BulkTriageRequest) (int, bool, error) {
	updatedCount := 0
	changed := false

	// Deduplicate by beginLine and process in descending order
	seen := make(map[int]bool)
	sorted := make([]BulkTriageItem, 0, len(items))
	for _, it := range items {
		if seen[it.BeginLine] {
			continue
		}
		seen[it.BeginLine] = true
		sorted = append(sorted, it)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].BeginLine > sorted[j].BeginLine
	})

	for _, it := range sorted {
		endLine := normalizeEndLine(lines, it.BeginLine, it.EndLine)
		if it.BeginLine < 1 || endLine < it.BeginLine || endLine > len(lines) {
			continue
		}
		itemChanged := false
		switch req.Action {
		case "set_status":
			if updated, ok := setStatusOnHeaderLine(lines[it.BeginLine-1], req.Status); ok {
				lines[it.BeginLine-1] = updated
				itemChanged = true
			}
		case "add_tag":
			if updated, ok := addTagToHeaderLine(lines[it.BeginLine-1], req.Tag); ok {
				lines[it.BeginLine-1] = updated
				itemChanged = true
			}
		case "remove_tag":
			for ln := it.BeginLine; ln <= endLine; ln++ {
				if updated, ok := removeTagFromLine(lines[ln-1], req.Tag); ok {
					lines[ln-1] = updated
					itemChanged = true
				}
			}
		case "replace_account":
			fromAcc := strings.TrimSpace(req.FromAccount)
			toAcc := strings.TrimSpace(req.ToAccount)
			if fromAcc == "" || toAcc == "" {
				return updatedCount, changed, fmt.Errorf("from_account and to_account are required")
			}
			for ln := it.BeginLine + 1; ln <= endLine; ln++ {
				if updated, ok := replaceAccountOnPostingLine(lines[ln-1], fromAcc, toAcc); ok {
					lines[ln-1] = updated
					itemChanged = true
				}
			}
		default:
			return updatedCount, changed, fmt.Errorf("unsupported bulk triage action %q", req.Action)
		}
		if itemChanged {
			updatedCount++
			changed = true
		}
	}

	return updatedCount, changed, nil
}

// BulkTriageHandler applies status, tag, or account changes to a selected list of transactions.
func BulkTriageHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req BulkTriageRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if len(req.Items) == 0 {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "no transactions selected")
			return
		}

		byFile := make(map[string][]BulkTriageItem)
		for _, it := range req.Items {
			if it.BeginLine < 1 || it.EndLine < it.BeginLine {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "invalid line range")
				return
			}
			byFile[it.FileName] = append(byFile[it.FileName], it)
		}

		totalUpdated := 0
		anyFileChanged := false
		defer func() {
			if anyFileChanged {
				invalidateJournalDirtyCache()
			}
		}()
		type stagedFileEdit struct {
			fullPath        string
			existingContent []byte
			newContent      string
			perm            os.FileMode
			count           int
		}
		var staged []stagedFileEdit

		journalFileMu.Lock()
		defer journalFileMu.Unlock()

		for fileName, items := range byFile {
			fullPath, err := resolveJournalSubPath(fileName)
			if err != nil {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
				return
			}
			fileStat, err := os.Stat(fullPath)
			if err != nil {
				RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, fmt.Sprintf("failed to stat %s", fileName))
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
			count, changed, err := applyBulkTriageToLines(lines, items, req)
			if err != nil {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
				return
			}
			if changed {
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
				staged = append(staged, stagedFileEdit{
					fullPath:        fullPath,
					existingContent: rawBytes,
					newContent:      newContent,
					perm:            fileStat.Mode().Perm(),
					count:           count,
				})
			}
		}

		for _, s := range staged {
			if _, err := createBackupSnapshot(s.fullPath, s.existingContent, s.perm); err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create backup")
				return
			}
			if err := os.WriteFile(s.fullPath, []byte(s.newContent), s.perm); err != nil {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write updated journal")
				return
			}
			totalUpdated += s.count
			anyFileChanged = true
		}

		c.JSON(http.StatusOK, gin.H{
			"success":       true,
			"updated_count": totalUpdated,
		})
	}
}
