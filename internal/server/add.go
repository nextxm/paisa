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

func formatTransaction(req AddTransactionRequest) string {
	var sb strings.Builder
	dialect := config.GetConfig().LedgerCli

	// Clean strings
	payee := strings.TrimSpace(req.Payee)
	narration := strings.TrimSpace(req.Narration)

	// Header line
	if dialect == "beancount" {
		sb.WriteString(req.Date)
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
		dateStr := strings.ReplaceAll(req.Date, "-", "/")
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
			sb.WriteString("  ")
			sb.WriteString(p.Account)
			sb.WriteString("  ")
			sb.WriteString(p.Amount)
			sb.WriteString(" ")
			sb.WriteString(p.Commodity)

			if p.ToAmount != "" && p.ToCommodity != "" && p.ToCommodity != p.Commodity {
				sb.WriteString(fmt.Sprintf(" @@ %s %s", p.ToAmount, p.ToCommodity))
			} else if p.ExchangeRate != "" {
				targetCmdty := p.ToCommodity
				if targetCmdty == "" {
					targetCmdty = p.Commodity
				}
				sb.WriteString(fmt.Sprintf(" @ %s %s", p.ExchangeRate, targetCmdty))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
		return sb.String()
	}

	// Write FromAccount posting (negative amount)
	sb.WriteString("  ")
	sb.WriteString(req.FromAccount)
	sb.WriteString("  -")
	sb.WriteString(req.Amount)
	sb.WriteString(" ")
	sb.WriteString(req.Commodity)

	// Add Exchange rate or ToAmount notation to the FromAccount if provided
	if req.ToAmount != "" && req.ToCommodity != "" && req.ToCommodity != req.Commodity {
		if dialect == "beancount" {
			sb.WriteString(fmt.Sprintf(" @@ %s %s", req.ToAmount, req.ToCommodity))
		} else {
			sb.WriteString(fmt.Sprintf(" @@ %s %s", req.ToAmount, req.ToCommodity))
		}
	} else if req.ExchangeRate != "" {
		targetCmdty := req.ToCommodity
		if targetCmdty == "" {
			targetCmdty = req.Commodity
		}
		sb.WriteString(fmt.Sprintf(" @ %s %s", req.ExchangeRate, targetCmdty))
	}
	sb.WriteString("\n")

	// Write ToAccount posting (positive amount)
	sb.WriteString("  ")
	sb.WriteString(req.ToAccount)

	if req.ToAmount != "" && req.ToCommodity != "" {
		sb.WriteString("   ")
		sb.WriteString(req.ToAmount)
		sb.WriteString(" ")
		sb.WriteString(req.ToCommodity)
	} else {
		// Just the positive amount in the same commodity
		sb.WriteString("   ")
		sb.WriteString(req.Amount)
		sb.WriteString(" ")
		sb.WriteString(req.Commodity)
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
	if info, statErr := os.Stat(addPath); statErr == nil && info.Size() > 0 && !strings.HasPrefix(entryText, "\n") {
		if existing, readErr := os.ReadFile(addPath); readErr == nil && len(existing) > 0 && existing[len(existing)-1] != '\n' {
			entryText = "\n" + entryText
		}
	}

	// Append to file
	f, err := os.OpenFile(addPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Warn("Failed to open add journal file: ", err)
		return "", nil, fmt.Errorf("failed to open file")
	}
	defer f.Close()

	_, err = f.WriteString(entryText)
	invalidateJournalDirtyCache()
	if err != nil {
		log.Warn("Failed to write to add journal file: ", err)
		return "", nil, fmt.Errorf("failed to write file")
	}

	// Validate the whole journal
	errors, _, _ := ledger.Cli().ValidateFile(config.GetJournalPath())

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
