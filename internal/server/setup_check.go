package server

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ananthakumaran/paisa/internal/binary"
	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"gorm.io/gorm"
)

type SetupCheckItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	OK          bool   `json:"ok"`
	Severity    string `json:"severity"` // "ok" | "warning" | "error"
	Detail      string `json:"detail"`
	ActionLabel string `json:"action_label,omitempty"`
	ActionHref  string `json:"action_href,omitempty"`
}

type SetupCheckResponse struct {
	AllOK     bool             `json:"all_ok"`
	HasErrors bool             `json:"has_errors"`
	Dialect   string           `json:"dialect"`
	Checks    []SetupCheckItem `json:"checks"`
}

func defaultCLIChecker(dialect string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(dialect)) {
	case "hledger":
		return binary.LookPath("hledger")
	case "beancount":
		return binary.BeancountBinaryPath("bean-query")
	default:
		return binary.LedgerBinaryPath()
	}
}

func GetSetupCheck(db *gorm.DB) SetupCheckResponse {
	conf := config.GetConfig()
	resolvedJournalPath := strings.TrimSpace(conf.JournalPath)
	if resolvedJournalPath != "" {
		resolvedJournalPath = config.GetJournalPath()
	}
	return getSetupCheckWith(db, conf, resolvedJournalPath, defaultCLIChecker)
}

func getSetupCheckWith(db *gorm.DB, conf config.Config, resolvedJournalPath string, cliChecker func(dialect string) (string, error)) SetupCheckResponse {
	dialect := strings.TrimSpace(conf.LedgerCli)
	if dialect == "" {
		dialect = "ledger"
	}

	checks := make([]SetupCheckItem, 0, 4)

	// 1. Journal path check
	journalPath := strings.TrimSpace(resolvedJournalPath)
	journalOK := false
	if journalPath == "" {
		checks = append(checks, SetupCheckItem{
			ID:          "journal_path",
			Label:       "Journal file configured",
			OK:          false,
			Severity:    "error",
			Detail:      "journal_path is not set in your configuration.",
			ActionLabel: "Core Setup",
			ActionHref:  "/settings?section=core-setup",
		})
	} else if info, err := os.Stat(journalPath); err != nil {
		checks = append(checks, SetupCheckItem{
			ID:          "journal_path",
			Label:       "Journal file accessible",
			OK:          false,
			Severity:    "error",
			Detail:      fmt.Sprintf("Cannot access %s (%v).", journalPath, err),
			ActionLabel: "Core Setup",
			ActionHref:  "/settings?section=core-setup",
		})
	} else if info.IsDir() {
		checks = append(checks, SetupCheckItem{
			ID:          "journal_path",
			Label:       "Journal file accessible",
			OK:          false,
			Severity:    "error",
			Detail:      fmt.Sprintf("%s is a directory; expected a journal file.", journalPath),
			ActionLabel: "Core Setup",
			ActionHref:  "/settings?section=core-setup",
		})
	} else {
		journalOK = true
		checks = append(checks, SetupCheckItem{
			ID:       "journal_path",
			Label:    "Journal file accessible",
			OK:       true,
			Severity: "ok",
			Detail:   journalPath,
		})
	}

	// 2. Dialect CLI availability check
	if cliPath, err := cliChecker(dialect); err != nil || strings.TrimSpace(cliPath) == "" {
		detail := fmt.Sprintf("%s CLI binary was not found.", dialect)
		if err != nil {
			detail = fmt.Sprintf("%s CLI unavailable: %v", dialect, err)
		}
		checks = append(checks, SetupCheckItem{
			ID:          "dialect_cli",
			Label:       fmt.Sprintf("Ledger engine (%s)", dialect),
			OK:          false,
			Severity:    "error",
			Detail:      detail,
			ActionLabel: "Core Setup",
			ActionHref:  "/settings?section=core-setup",
		})
	} else {
		checks = append(checks, SetupCheckItem{
			ID:       "dialect_cli",
			Label:    fmt.Sprintf("Ledger engine (%s)", dialect),
			OK:       true,
			Severity: "ok",
			Detail:   cliPath,
		})
	}

	// 3. Default currency check
	if strings.TrimSpace(conf.DefaultCurrency) == "" {
		checks = append(checks, SetupCheckItem{
			ID:          "default_currency",
			Label:       "Default currency configured",
			OK:          false,
			Severity:    "warning",
			Detail:      "default_currency is empty; reports may use fallback formatting.",
			ActionLabel: "Display & Format",
			ActionHref:  "/settings?section=display-format",
		})
	} else {
		checks = append(checks, SetupCheckItem{
			ID:       "default_currency",
			Label:    "Default currency configured",
			OK:       true,
			Severity: "ok",
			Detail:   strings.ToUpper(strings.TrimSpace(conf.DefaultCurrency)),
		})
	}

	// 4. Postings synced check
	var postingCount int64
	if db != nil {
		postingCount, _ = dbutil.Queries(db).CountPostings(context.Background())
	}
	if journalOK && postingCount == 0 {
		checks = append(checks, SetupCheckItem{
			ID:          "journal_synced",
			Label:       "Journal synced",
			OK:          false,
			Severity:    "warning",
			Detail:      "No postings are synced in the database yet. Run Sync or import transactions.",
			ActionLabel: "Ledger Import",
			ActionHref:  "/ledger?tab=import",
		})
	} else {
		checks = append(checks, SetupCheckItem{
			ID:       "journal_synced",
			Label:    "Journal synced",
			OK:       true,
			Severity: "ok",
			Detail:   fmt.Sprintf("%d postings indexed", postingCount),
		})
	}

	allOK := true
	hasErrors := false
	for _, c := range checks {
		if !c.OK {
			allOK = false
			if c.Severity == "error" {
				hasErrors = true
			}
		}
	}

	return SetupCheckResponse{
		AllOK:     allOK,
		HasErrors: hasErrors,
		Dialect:   dialect,
		Checks:    checks,
	}
}
