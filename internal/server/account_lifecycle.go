package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
)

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
