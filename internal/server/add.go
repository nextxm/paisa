package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type AddPostingRequest struct {
	Account      string `json:"account"`
	Amount       string `json:"amount"`
	Commodity    string `json:"commodity"`
	ToAmount     string `json:"to_amount,omitempty"`
	ToCommodity  string `json:"to_commodity,omitempty"`
	ExchangeRate string `json:"exchange_rate,omitempty"`
}

type AddTransactionRequest struct {
	Date         string              `json:"date" binding:"required"`
	Payee        string              `json:"payee"`
	Narration    string              `json:"narration"`
	FromAccount  string              `json:"from_account"`
	ToAccount    string              `json:"to_account"`
	Amount       string              `json:"amount"`
	Commodity    string              `json:"commodity"`
	ToAmount     string              `json:"to_amount"`
	ToCommodity  string              `json:"to_commodity"`
	ExchangeRate string              `json:"exchange_rate"`
	Postings     []AddPostingRequest `json:"postings,omitempty"`
}

func matchAccount(db *gorm.DB, query string) (string, error) {
	accounts := accounting.AllAccounts(db)
	if len(accounts) == 0 {
		return query, nil // If no accounts in DB, just return the query
	}

	lowerQuery := strings.ToLower(query)

	// 1. Exact match (case-insensitive)
	for _, acc := range accounts {
		if strings.ToLower(acc) == lowerQuery {
			return acc, nil
		}
	}

	// 2. Contains match
	var matches []string
	for _, acc := range accounts {
		if strings.Contains(strings.ToLower(acc), lowerQuery) {
			matches = append(matches, acc)
		}
	}

	if len(matches) == 1 {
		return matches[0], nil
	} else if len(matches) > 1 {
		// Pick shortest match as best guess, or maybe error out?
		// We'll pick shortest match as the most "direct" hit.
		best := matches[0]
		for _, m := range matches[1:] {
			if len(m) < len(best) {
				best = m
			}
		}
		return best, nil
	}

	// 3. If no matches, return query as new account
	return query, nil
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func formatTransaction(req AddTransactionRequest) string {
	var sb strings.Builder
	dialect := config.GetConfig().LedgerCli

	// Clean strings
	reqDate := sanitizeSingleLine(req.Date)
	payee := sanitizeSingleLine(req.Payee)
	narration := sanitizeSingleLine(req.Narration)

	// Header line
	if dialect == "beancount" {
		sb.WriteString(reqDate)
		sb.WriteString(" * ")
		if payee != "" && narration != "" {
			sb.WriteString(fmt.Sprintf("%q %q", payee, narration))
		} else if payee != "" {
			sb.WriteString(fmt.Sprintf("%q", payee))
		} else {
			sb.WriteString(fmt.Sprintf("%q", narration))
		}
		sb.WriteString("\n")
	} else {
		// ledger or hledger
		dateStr := strings.ReplaceAll(reqDate, "-", "/")
		sb.WriteString(dateStr)
		sb.WriteString(" * ")
		if payee != "" && narration != "" {
			sb.WriteString(payee)
			sb.WriteString(" | ")
			sb.WriteString(narration)
		} else if payee != "" {
			sb.WriteString(payee)
		} else if narration != "" {
			sb.WriteString(narration)
		}
		sb.WriteString("\n")
	}

	if len(req.Postings) > 0 {
		for _, p := range req.Postings {
			acc := sanitizeSingleLine(p.Account)
			amt := sanitizeSingleLine(p.Amount)
			cmdty := sanitizeSingleLine(p.Commodity)
			toAmt := sanitizeSingleLine(p.ToAmount)
			toCmdty := sanitizeSingleLine(p.ToCommodity)
			exRate := sanitizeSingleLine(p.ExchangeRate)

			sb.WriteString("  ")
			sb.WriteString(acc)
			sb.WriteString("  ")
			sb.WriteString(amt)
			sb.WriteString(" ")
			sb.WriteString(cmdty)

			if toAmt != "" && toCmdty != "" && toCmdty != cmdty {
				sb.WriteString(fmt.Sprintf(" @@ %s %s", toAmt, toCmdty))
			} else if exRate != "" {
				targetCmdty := toCmdty
				if targetCmdty == "" {
					targetCmdty = cmdty
				}
				sb.WriteString(fmt.Sprintf(" @ %s %s", exRate, targetCmdty))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
		return sb.String()
	}

	fromAcc := sanitizeSingleLine(req.FromAccount)
	toAcc := sanitizeSingleLine(req.ToAccount)
	amt := sanitizeSingleLine(req.Amount)
	cmdty := sanitizeSingleLine(req.Commodity)
	toAmt := sanitizeSingleLine(req.ToAmount)
	toCmdty := sanitizeSingleLine(req.ToCommodity)
	exRate := sanitizeSingleLine(req.ExchangeRate)

	// Write FromAccount posting (negative amount)
	sb.WriteString("  ")
	sb.WriteString(fromAcc)
	sb.WriteString("  -")
	sb.WriteString(amt)
	sb.WriteString(" ")
	sb.WriteString(cmdty)

	// Add Exchange rate or ToAmount notation to the FromAccount if provided
	if toAmt != "" && toCmdty != "" && toCmdty != cmdty {
		sb.WriteString(fmt.Sprintf(" @@ %s %s", toAmt, toCmdty))
	} else if exRate != "" {
		targetCmdty := toCmdty
		if targetCmdty == "" {
			targetCmdty = cmdty
		}
		sb.WriteString(fmt.Sprintf(" @ %s %s", exRate, targetCmdty))
	}
	sb.WriteString("\n")

	// Write ToAccount posting (positive amount)
	sb.WriteString("  ")
	sb.WriteString(toAcc)

	if toAmt != "" && toCmdty != "" {
		sb.WriteString("   ")
		sb.WriteString(toAmt)
		sb.WriteString(" ")
		sb.WriteString(toCmdty)
	} else {
		// Just the positive amount in the same commodity
		sb.WriteString("   ")
		sb.WriteString(amt)
		sb.WriteString(" ")
		sb.WriteString(cmdty)
	}
	sb.WriteString("\n")

	// Add an extra newline for separation
	sb.WriteString("\n")

	return sb.String()
}

func appendTransactionAndValidate(db *gorm.DB, req AddTransactionRequest) (string, []ledger.LedgerFileError, error) {
	addPath := config.GetAddJournalPath()
	if addPath == "" {
		addPath = config.GetJournalPath()
	}
	if addPath == "" {
		return "", nil, fmt.Errorf("add_journal_path is not configured")
	}

	// Resolve accounts
	if len(req.Postings) > 0 {
		for i := range req.Postings {
			resolved, _ := matchAccount(db, req.Postings[i].Account)
			req.Postings[i].Account = resolved
		}
	} else {
		fromAcc, _ := matchAccount(db, req.FromAccount)
		req.FromAccount = fromAcc

		toAcc, _ := matchAccount(db, req.ToAccount)
		req.ToAccount = toAcc
	}

	// Format
	entryText := formatTransaction(req)

	// Ensure directory exists
	err := os.MkdirAll(filepath.Dir(addPath), 0750)
	if err != nil {
		log.Warn("Failed to create add journal directory: ", err)
		return "", nil, fmt.Errorf("failed to create directory")
	}

	// Ensure existing file ends with a newline before appending
	var origContent []byte
	existed := false
	if info, statErr := os.Stat(addPath); statErr == nil {
		existed = true
		if existing, readErr := os.ReadFile(addPath); readErr == nil {
			origContent = existing
			if info.Size() > 0 && !strings.HasPrefix(entryText, "\n") && len(existing) > 0 && existing[len(existing)-1] != '\n' {
				entryText = "\n" + entryText
			}
		}
	}

	// Append to file
	f, err := os.OpenFile(addPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Warn("Failed to open add journal file: ", err)
		return "", nil, fmt.Errorf("failed to open file")
	}

	_, writeErr := f.WriteString(entryText)
	_ = f.Close()
	if writeErr != nil {
		log.Warn("Failed to write to add journal file: ", writeErr)
		return "", nil, fmt.Errorf("failed to write file")
	}

	// Validate the whole journal; roll back if validation fails
	errors, _, _ := ledger.Cli().ValidateFile(config.GetJournalPath())
	if len(errors) > 0 {
		if existed {
			_ = os.WriteFile(addPath, origContent, 0644)
		} else {
			_ = os.Remove(addPath)
		}
		return entryText, errors, nil
	}
	invalidateJournalDirtyCache()

	return entryText, errors, nil
}

func validateAddTransactionRequest(req AddTransactionRequest) error {
	if len(req.Postings) > 0 {
		if len(req.Postings) < 2 {
			return fmt.Errorf("split transactions require at least 2 postings")
		}
		for i, p := range req.Postings {
			if strings.TrimSpace(p.Account) == "" || strings.TrimSpace(p.Amount) == "" || strings.TrimSpace(p.Commodity) == "" {
				return fmt.Errorf("posting %d requires account, amount, and commodity", i+1)
			}
		}
		return nil
	}

	if strings.TrimSpace(req.FromAccount) == "" || strings.TrimSpace(req.ToAccount) == "" ||
		strings.TrimSpace(req.Amount) == "" || strings.TrimSpace(req.Commodity) == "" {
		return fmt.Errorf("from_account, to_account, amount, and commodity are required")
	}
	return nil
}

func AddTransactionHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req AddTransactionRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := validateAddTransactionRequest(req); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		entryText, errors, err := appendTransactionAndValidate(db, req)
		if err != nil {
			if err.Error() == "add_journal_path is not configured" {
				RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			} else {
				RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			}
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "entry": entryText, "errors": errors})
	}
}
