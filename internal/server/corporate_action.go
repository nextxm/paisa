package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type CorporateActionType string

const (
	CorporateActionSplit  CorporateActionType = "split"
	CorporateActionBonus  CorporateActionType = "bonus"
	CorporateActionMerger CorporateActionType = "merger"
	CorporateActionRename CorporateActionType = "rename"
)

type CorporateActionRequest struct {
	ActionType        CorporateActionType `json:"action_type" binding:"required"`
	Date              string              `json:"date" binding:"required"`
	Account           string              `json:"account" binding:"required"`
	Commodity         string              `json:"commodity" binding:"required"`
	TargetAccount     string              `json:"target_account"`
	TargetCommodity   string              `json:"target_commodity"`
	Numerator         string              `json:"numerator"`
	Denominator       string              `json:"denominator"`
	CashInLieu        string              `json:"cash_in_lieu"`
	CashAccount       string              `json:"cash_account"`
	AdjustmentAccount string              `json:"adjustment_account"`
	Narration         string              `json:"narration"`
}

type CorporateActionPreview struct {
	Dialect          string          `json:"dialect"`
	ActionType       string          `json:"action_type"`
	CurrentUnits     decimal.Decimal `json:"current_units"`
	CurrentCostBasis decimal.Decimal `json:"current_cost_basis"`
	BaseCurrency     string          `json:"base_currency"`
	NewUnits         decimal.Decimal `json:"new_units"`
	NewUnitCost      decimal.Decimal `json:"new_unit_cost"`
	Entry            string          `json:"entry"`
	Warnings         []string        `json:"warnings"`
}

func parsePositiveDecimal(raw string, fallback decimal.Decimal) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, nil
	}
	v, err := decimal.NewFromString(trimmed)
	if err != nil || v.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("must be a positive number")
	}
	return v, nil
}

func parseNonNegativeDecimal(raw string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	v, err := decimal.NewFromString(trimmed)
	if err != nil || v.IsNegative() {
		return decimal.Zero, fmt.Errorf("must be zero or positive")
	}
	return v, nil
}

func computeOpenPositionAsOf(db *gorm.DB, account, commodity string, asOf time.Time) (decimal.Decimal, decimal.Decimal) {
	ps := query.Init(db).Account(account).Commodities([]config.Commodity{{Name: commodity}}).UntilDate(utils.EndOfDay(asOf)).All()
	if len(ps) == 0 {
		return decimal.Zero, decimal.Zero
	}
	sort.SliceStable(ps, func(i, j int) bool {
		if !ps[i].Date.Equal(ps[j].Date) {
			return ps[i].Date.Before(ps[j].Date)
		}
		return ps[i].ID < ps[j].ID
	})
	splitRatios := collectSplitTxRatios(db, ps)
	appliedSplits := make(map[string]bool)
	var available []posting.Posting
	for _, p := range ps {
		if ratio, isSplit := splitRatios[p.TransactionID]; isSplit {
			if !appliedSplits[p.TransactionID] {
				available = applySplitToLots(available, ratio)
				appliedSplits[p.TransactionID] = true
			}
			continue
		}
		if p.Quantity.GreaterThan(decimal.Zero) {
			available = append(available, p)
		} else {
			_, available = matchSellAgainstLots(available, p, p.Quantity.Neg())
		}
	}
	totalUnits := decimal.Zero
	totalCost := decimal.Zero
	for _, lot := range available {
		if lot.Quantity.LessThanOrEqual(decimal.Zero) {
			continue
		}
		totalUnits = totalUnits.Add(lot.Quantity)
		cost := lot.Amount
		if cost.IsZero() && !lot.Price().IsZero() {
			cost = lot.Price().Mul(lot.Quantity)
		}
		totalCost = totalCost.Add(cost)
	}
	return totalUnits, totalCost
}

func formatCorporateActionEntry(dialect string, date string, narration string, postings []string) string {
	isBeancount := strings.EqualFold(strings.TrimSpace(dialect), "beancount")
	var b strings.Builder
	b.WriteString("\n")
	if isBeancount {
		escaped := strings.ReplaceAll(strings.ReplaceAll(narration, `\`, `\\`), `"`, `\"`)
		b.WriteString(fmt.Sprintf("%s * \"%s\"\n", date, escaped))
		for _, p := range postings {
			b.WriteString("  ")
			b.WriteString(p)
			b.WriteString("\n")
		}
		return b.String()
	}

	b.WriteString(fmt.Sprintf("%s * %s\n", date, narration))
	for _, p := range postings {
		b.WriteString("    ")
		b.WriteString(p)
		b.WriteString("\n")
	}
	return b.String()
}

func buildCorporateActionPreview(db *gorm.DB, req CorporateActionRequest) (CorporateActionPreview, error) {
	parsedDate, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date))
	if err != nil {
		return CorporateActionPreview{}, fmt.Errorf("invalid date (expected YYYY-MM-DD)")
	}

	account := strings.TrimSpace(req.Account)
	commodity := strings.TrimSpace(req.Commodity)
	if account == "" || commodity == "" {
		return CorporateActionPreview{}, fmt.Errorf("account and commodity are required")
	}

	cfg := config.GetConfig()
	baseCurrency := cfg.DefaultCurrency
	if baseCurrency == "" {
		baseCurrency = "INR"
	}
	dialect := cfg.LedgerCli
	if dialect == "" {
		dialect = "ledger"
	}
	isBeancount := strings.EqualFold(dialect, "beancount")

	currentUnits, currentCostBasis := computeOpenPositionAsOf(db, account, commodity, parsedDate)
	warnings := make([]string, 0)
	if currentUnits.LessThanOrEqual(decimal.Zero) {
		warnings = append(warnings, fmt.Sprintf("No open units found for %s in %s as of %s; verify account/commodity or date.", commodity, account, req.Date))
	}

	oldUnitCost := decimal.Zero
	if currentUnits.GreaterThan(decimal.Zero) {
		oldUnitCost = currentCostBasis.Div(currentUnits)
	}

	targetAccount := strings.TrimSpace(req.TargetAccount)
	if targetAccount == "" {
		targetAccount = account
	}
	targetCommodity := strings.TrimSpace(req.TargetCommodity)
	adjustmentAccount := strings.TrimSpace(req.AdjustmentAccount)
	if adjustmentAccount == "" {
		adjustmentAccount = "Equity:CorporateActions"
	}

	var newUnits decimal.Decimal
	var newUnitCost decimal.Decimal
	var postings []string
	narration := strings.TrimSpace(req.Narration)

	switch req.ActionType {
	case CorporateActionSplit:
		num, err := parsePositiveDecimal(req.Numerator, decimal.NewFromInt(2))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("numerator %s", err)
		}
		den, err := parsePositiveDecimal(req.Denominator, decimal.NewFromInt(1))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("denominator %s", err)
		}
		ratio := num.Div(den)
		newUnits = currentUnits.Mul(ratio)
		if newUnits.GreaterThan(decimal.Zero) {
			newUnitCost = currentCostBasis.Div(newUnits)
		}
		if narration == "" {
			narration = fmt.Sprintf("Corporate Action: Stock Split %s:%s (%s)", num.String(), den.String(), commodity)
		}
		if isBeancount {
			postings = []string{
				fmt.Sprintf("%s  -%s %s {}", account, currentUnits.StringFixed(4), commodity),
				fmt.Sprintf("%s  %s %s {%s %s}", account, newUnits.StringFixed(4), commodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
		} else {
			postings = []string{
				fmt.Sprintf("%s    -%s %s @ %s %s", account, currentUnits.StringFixed(4), commodity, formatUnitPrice(oldUnitCost.InexactFloat64()), baseCurrency),
				fmt.Sprintf("%s    %s %s @ %s %s", account, newUnits.StringFixed(4), commodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
		}

	case CorporateActionBonus:
		num, err := parsePositiveDecimal(req.Numerator, decimal.NewFromInt(1))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("numerator %s", err)
		}
		den, err := parsePositiveDecimal(req.Denominator, decimal.NewFromInt(1))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("denominator %s", err)
		}
		ratio := num.Div(den)
		bonusUnits := currentUnits.Mul(ratio)
		newUnits = currentUnits.Add(bonusUnits)
		if newUnits.GreaterThan(decimal.Zero) {
			newUnitCost = currentCostBasis.Div(newUnits)
		}
		if narration == "" {
			narration = fmt.Sprintf("Corporate Action: Bonus Issue %s:%s (%s)", num.String(), den.String(), commodity)
		}
		if isBeancount {
			postings = []string{
				fmt.Sprintf("%s  %s %s {0.00 %s}", account, bonusUnits.StringFixed(4), commodity, baseCurrency),
				fmt.Sprintf("%s  0.00 %s", adjustmentAccount, baseCurrency),
			}
		} else {
			postings = []string{
				fmt.Sprintf("%s    %s %s @ 0.00 %s", account, bonusUnits.StringFixed(4), commodity, baseCurrency),
				fmt.Sprintf("%s    0.00 %s", adjustmentAccount, baseCurrency),
			}
		}

	case CorporateActionMerger:
		if targetCommodity == "" {
			return CorporateActionPreview{}, fmt.Errorf("target_commodity is required for merger")
		}
		num, err := parsePositiveDecimal(req.Numerator, decimal.NewFromInt(1))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("numerator %s", err)
		}
		den, err := parsePositiveDecimal(req.Denominator, decimal.NewFromInt(1))
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("denominator %s", err)
		}
		cashInLieu, err := parseNonNegativeDecimal(req.CashInLieu)
		if err != nil {
			return CorporateActionPreview{}, fmt.Errorf("cash_in_lieu %s", err)
		}
		ratio := num.Div(den)
		newUnits = currentUnits.Mul(ratio)
		remainingCost := currentCostBasis.Sub(cashInLieu)
		excessCashGain := decimal.Zero
		if remainingCost.IsNegative() {
			excessCashGain = remainingCost.Abs()
			remainingCost = decimal.Zero
			warnings = append(warnings, "Cash in lieu exceeds current cost basis; new lot cost basis clamped to 0 and excess recorded as capital gain.")
		}
		if newUnits.GreaterThan(decimal.Zero) {
			newUnitCost = remainingCost.Div(newUnits)
		}
		if narration == "" {
			narration = fmt.Sprintf("Corporate Action: Merger (%s -> %s)", commodity, targetCommodity)
		}
		if isBeancount {
			postings = []string{
				fmt.Sprintf("%s  -%s %s {}", account, currentUnits.StringFixed(4), commodity),
				fmt.Sprintf("%s  %s %s {%s %s}", targetAccount, newUnits.StringFixed(4), targetCommodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
			if cashInLieu.GreaterThan(decimal.Zero) {
				cashAcc := strings.TrimSpace(req.CashAccount)
				if cashAcc == "" {
					cashAcc = "Assets:Bank"
				}
				postings = append(postings, fmt.Sprintf("%s  %s %s", cashAcc, cashInLieu.StringFixed(2), baseCurrency))
			}
			if excessCashGain.GreaterThan(decimal.Zero) {
				postings = append(postings, fmt.Sprintf("%s  -%s %s", service.CapitalGainsAccount(account), excessCashGain.StringFixed(2), baseCurrency))
			}
		} else {
			postings = []string{
				fmt.Sprintf("%s    -%s %s @ %s %s", account, currentUnits.StringFixed(4), commodity, formatUnitPrice(oldUnitCost.InexactFloat64()), baseCurrency),
				fmt.Sprintf("%s    %s %s @ %s %s", targetAccount, newUnits.StringFixed(4), targetCommodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
			if cashInLieu.GreaterThan(decimal.Zero) {
				cashAcc := strings.TrimSpace(req.CashAccount)
				if cashAcc == "" {
					cashAcc = "Assets:Bank"
				}
				postings = append(postings, fmt.Sprintf("%s    %s %s", cashAcc, cashInLieu.StringFixed(2), baseCurrency))
			}
			if excessCashGain.GreaterThan(decimal.Zero) {
				postings = append(postings, fmt.Sprintf("%s    -%s %s", service.CapitalGainsAccount(account), excessCashGain.StringFixed(2), baseCurrency))
			}
		}

	case CorporateActionRename:
		if targetCommodity == "" {
			return CorporateActionPreview{}, fmt.Errorf("target_commodity is required for ticker rename")
		}
		newUnits = currentUnits
		newUnitCost = oldUnitCost
		if narration == "" {
			narration = fmt.Sprintf("Corporate Action: Ticker Rename (%s -> %s)", commodity, targetCommodity)
		}
		if isBeancount {
			postings = []string{
				fmt.Sprintf("%s  -%s %s {}", account, currentUnits.StringFixed(4), commodity),
				fmt.Sprintf("%s  %s %s {%s %s}", targetAccount, newUnits.StringFixed(4), targetCommodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
		} else {
			postings = []string{
				fmt.Sprintf("%s    -%s %s @ %s %s", account, currentUnits.StringFixed(4), commodity, formatUnitPrice(oldUnitCost.InexactFloat64()), baseCurrency),
				fmt.Sprintf("%s    %s %s @ %s %s", targetAccount, newUnits.StringFixed(4), targetCommodity, formatUnitPrice(newUnitCost.InexactFloat64()), baseCurrency),
			}
		}

	default:
		return CorporateActionPreview{}, fmt.Errorf("unsupported action_type: %s", req.ActionType)
	}

	// Ensure unused posting import doesn't happen if we don't reference posting directly
	_ = posting.Posting{}

	entry := formatCorporateActionEntry(dialect, strings.TrimSpace(req.Date), narration, postings)
	return CorporateActionPreview{
		Dialect:          dialect,
		ActionType:       string(req.ActionType),
		CurrentUnits:     currentUnits,
		CurrentCostBasis: currentCostBasis,
		BaseCurrency:     baseCurrency,
		NewUnits:         newUnits,
		NewUnitCost:      newUnitCost,
		Entry:            entry,
		Warnings:         warnings,
	}, nil
}

func PreviewCorporateActionHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req CorporateActionRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		preview, err := buildCorporateActionPreview(db, req)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		c.JSON(http.StatusOK, preview)
	}
}

func ApplyCorporateActionHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req CorporateActionRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		preview, err := buildCorporateActionPreview(db, req)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		addPath := config.GetAddJournalPath()
		if addPath == "" {
			addPath = config.GetJournalPath()
		}
		if addPath == "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "add_journal_path is not configured")
			return
		}

		if err := os.MkdirAll(filepath.Dir(addPath), 0750); err != nil {
			log.Warn("Failed to create journal directory: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to create directory")
			return
		}

		entryText := preview.Entry
		if info, statErr := os.Stat(addPath); statErr == nil && info.Size() > 0 && !strings.HasPrefix(entryText, "\n") {
			if existing, readErr := os.ReadFile(addPath); readErr == nil && len(existing) > 0 && existing[len(existing)-1] != '\n' {
				entryText = "\n" + entryText
			}
		}
		if blocking := validateBeforeCommit(addPath, config.GetJournalPath(), entryText); len(blocking) > 0 {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, blocking[0].Message)
			return
		}

		f, err := os.OpenFile(addPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Warn("Failed to open journal file: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to open file")
			return
		}
		defer f.Close()

		if _, err := f.WriteString(entryText); err != nil {
			log.Warn("Failed to write corporate action to journal: ", err)
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "failed to write file")
			return
		}
		invalidateJournalDirtyCache()

		var validationErrors []ledger.LedgerFileError
		if jp := config.GetJournalPath(); jp != "" {
			validationErrors, _, _ = ledger.Cli().ValidateFile(jp)
		}

		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"entry":   preview.Entry,
			"preview": preview,
			"errors":  validationErrors,
		})
	}
}
