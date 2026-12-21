package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/gin-gonic/gin"
)

var (
	beancountCloseRe = regexp.MustCompile(`^(\d{4}[-/]\d{2}[-/]\d{2})\s+close\s+(\S+)`)
	ledgerCloseRe    = regexp.MustCompile(`^;\s*closed\s+(\S+)\s+on\s+(\d{4}[-/]\d{2}[-/]\d{2})`)
)

func parseClosedAccountEntriesFromContent(content string) map[string]string {
	closed := make(map[string]string)
	for _, raw := range splitNormalizedLines(content) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		cleaned := trimmed
		if idx := strings.Index(cleaned, ";"); idx >= 0 {
			cleaned = strings.TrimSpace(cleaned[:idx])
		}
		if m := beancountCloseRe.FindStringSubmatch(cleaned); m != nil {
			closed[m[2]] = strings.ReplaceAll(m[1], "/", "-")
			continue
		}
		if m := ledgerCloseRe.FindStringSubmatch(trimmed); m != nil {
			closed[m[1]] = strings.ReplaceAll(m[2], "/", "-")
		}
	}
	return closed
}

func parseClosedAccountsFromContent(content string) []string {
	entries := parseClosedAccountEntriesFromContent(content)
	closed := make([]string, 0, len(entries))
	for acc := range entries {
		closed = append(closed, acc)
	}
	sort.Strings(closed)
	return closed
}

// collectClosedAccounts returns a sorted, deduplicated list of accounts marked
// closed via journal close directives or inactive via configuration.
func collectClosedAccounts(allAccounts []string) []string {
	closed, _ := collectClosedAccountsWithDates(allAccounts)
	return closed
}

// collectClosedAccountsWithDates returns a sorted, deduplicated list of closed
// accounts along with a map of account name -> close date (YYYY-MM-DD) for
// accounts closed via journal directives.
func collectClosedAccountsWithDates(allAccounts []string) ([]string, map[string]string) {
	seen := make(map[string]bool)
	dates := make(map[string]string)
	add := func(acc string) {
		acc = strings.TrimSpace(acc)
		if acc != "" {
			seen[acc] = true
		}
	}

	if journalPath := config.GetJournalPath(); journalPath != "" {
		dir := filepath.Dir(journalPath)
		paths, err := doublestar.FilepathGlob(dir + "/**/*" + filepath.Ext(journalPath))
		if err != nil || len(paths) == 0 {
			paths = []string{journalPath}
		}
		for _, p := range paths {
			rawBytes, readErr := os.ReadFile(p)
			if readErr != nil {
				continue
			}
			for acc, closeDate := range parseClosedAccountEntriesFromContent(string(rawBytes)) {
				acc = strings.TrimSpace(acc)
				if acc != "" {
					add(acc)
					if closeDate != "" {
						dates[acc] = closeDate
					}
				}
			}
		}
	}

	conf := config.GetConfig()
	for _, accCfg := range conf.Accounts {
		if accCfg.Inactive {
			add(accCfg.Name)
		}
	}
	for _, acc := range allAccounts {
		for _, pattern := range conf.InactiveAccounts {
			if utils.MatchAccount(acc, pattern) {
				add(acc)
				break
			}
		}
	}

	if len(seen) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(seen))
	for acc := range seen {
		out = append(out, acc)
	}
	sort.Strings(out)
	if len(dates) == 0 {
		return out, nil
	}
	return out, dates
}

type AccountLifecycleRequest struct {
	Action     string `json:"action" binding:"required"` // "open" or "close"
	Account    string `json:"account" binding:"required"`
	Date       string `json:"date" binding:"required"` // YYYY-MM-DD
	Currency   string `json:"currency"`
	TargetFile string `json:"target_file"`
}

func formatAccountLifecycleDirective(dialect, action, account, dateStr, currency string) (string, error) {
	acc := strings.TrimSpace(account)
	if acc == "" || strings.ContainsAny(acc, " \t\r\n") {
		return "", fmt.Errorf("account name must be non-empty and cannot contain spaces")
	}
	act := strings.ToLower(strings.TrimSpace(action))
	isBeancount := strings.EqualFold(dialect, "beancount")

	switch act {
	case "open":
		if isBeancount {
			curr := strings.TrimSpace(currency)
			if curr != "" {
				return fmt.Sprintf("%s open %s %s\n", dateStr, acc, curr), nil
			}
			return fmt.Sprintf("%s open %s\n", dateStr, acc), nil
		}
		return fmt.Sprintf("; opened %s\naccount %s\n", dateStr, acc), nil
	case "close":
		if isBeancount {
			return fmt.Sprintf("%s close %s\n", dateStr, acc), nil
		}
		return fmt.Sprintf("; closed %s on %s\n", acc, dateStr), nil
	default:
		return "", fmt.Errorf("unsupported action %q (expected 'open' or 'close')", action)
	}
}

// AccountLifecycleHandler appends an open or close account directive to the journal.
func AccountLifecycleHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req AccountLifecycleRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		dateStr := strings.TrimSpace(req.Date)
		if _, err := time.Parse("2006-01-02", dateStr); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "date must be YYYY-MM-DD")
			return
		}

		directive, err := formatAccountLifecycleDirective(
			config.GetConfig().LedgerCli,
			req.Action,
			req.Account,
			dateStr,
			req.Currency,
		)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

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

		rawBytes, err := os.ReadFile(targetPath)
		if err != nil {
			RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "failed to read target journal file")
			return
		}
		content := string(rawBytes)
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		if err := os.WriteFile(targetPath, []byte(content+directive), 0644); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write account directive")
			return
		}

		invalidateJournalDirtyCache()

		c.JSON(http.StatusOK, gin.H{
			"success":   true,
			"action":    strings.ToLower(strings.TrimSpace(req.Action)),
			"account":   strings.TrimSpace(req.Account),
			"directive": strings.TrimSpace(directive),
		})
	}
}
