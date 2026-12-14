package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"

	"gorm.io/gorm"
)

func sortTransactionsDesc(transactions []transaction.Transaction) {
	sort.Slice(transactions, func(i, j int) bool {
		if transactions[i].Date.Equal(transactions[j].Date) {
			return transactions[i].ID > transactions[j].ID
		}
		return transactions[i].Date.After(transactions[j].Date)
	})
}

func GetTransactions(db *gorm.DB) gin.H {
	postings := query.Init(db).Desc().All()
	postings = accounting.PopulateBalance(postings)
	transactions := transaction.Build(postings)
	sortTransactionsDesc(transactions)

	return gin.H{"transactions": transactions}
}

// GetTransactionsHandler handles GET /api/transaction with optional query parameters:
//   - ?q=<text>          – full-text filter on payee, transaction narration, and account
//   - ?amount_min=<n>    – minimum absolute posting amount inside a transaction
//   - ?amount_max=<n>    – maximum absolute posting amount inside a transaction
//   - ?account=<prefix>  – filter to transactions touching the given account prefix
//   - ?commodity=<code>  – filter to transactions containing the given commodity
//   - ?status=<status>   – filter to transactions with matching status (cleared, pending, unmarked)
//   - ?tag=<name>        – filter to transactions matching a recurring/period tag or #tag in notes
//   - ?date_from=<date>  – inclusive lower date bound (YYYY-MM-DD)
//   - ?date_to=<date>    – inclusive upper date bound (YYYY-MM-DD)
//   - ?limit=<n>         – return at most n transactions (applied after building transactions)
//   - ?offset=<n>        – skip the first n transactions (applied after building transactions)
func GetTransactionsHandler(db *gorm.DB, c *gin.Context) {
	requestDB, telemetry := beginRequestTelemetry(db)
	filters := parseTransactionFilters(c)

	q := query.Init(requestDB).Desc()
	if filters.Account != "" {
		q = q.AccountPrefix(filters.Account)
	}
	if filters.DateFrom != nil {
		q = q.Where("date >= ?", *filters.DateFrom)
	}
	if filters.DateTo != nil {
		q = q.Where("date <= ?", *filters.DateTo)
	}
	if filters.Query != "" {
		like := "%" + strings.ToLower(filters.Query) + "%"
		q = q.Where("LOWER(payee) LIKE ? OR LOWER(transaction_note) LIKE ? OR LOWER(account) LIKE ?", like, like, like)
	}
	postings := q.All()
	posting_tag.EnrichPostings(db, postings)
	postings = accounting.PopulateBalance(postings)
	transactions := transaction.Build(postings)

	sortTransactionsDesc(transactions)
	if filters.Commodity != "" || filters.AmountMin != nil || filters.AmountMax != nil || filters.Status != "" || filters.Tag != "" {
		matcher := newTransactionFilterMatcher(filters)
		transactions = lo.Filter(transactions, func(t transaction.Transaction, _ int) bool {
			return matcher(t)
		})
	}

	totalCount := len(transactions)

	var allRunningBalances map[string]float64
	var allRunningByCommodity map[string]map[string]float64
	var filteredTotal float64
	var filteredTotals map[string]float64
	primaryCommodity := ""
	runningBalanceMode := ""
	if filters.Account != "" {
		sortTransactionsForAccountDesc(transactions, filters.Account)
		allRunningBalances, allRunningByCommodity, filteredTotal, filteredTotals, primaryCommodity =
			computeAccountRunningBalances(transactions, filters.Account)
		if filters.DateFrom == nil && filters.Query == "" && filters.Commodity == "" && filters.AmountMin == nil && filters.AmountMax == nil && filters.Status == "" && filters.Tag == "" {
			runningBalanceMode = "account"
		} else {
			runningBalanceMode = "filtered"
		}
	}

	// Apply offset and limit at the transaction level to preserve transaction integrity.
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if n, err := strconv.Atoi(offsetStr); err == nil && n > 0 {
			if n >= len(transactions) {
				transactions = []transaction.Transaction{}
			} else {
				transactions = transactions[n:]
			}
		}
	}
	if limitStr := c.Query("limit"); limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 && n < len(transactions) {
			transactions = transactions[:n]
		}
	}
	if transactions == nil {
		transactions = []transaction.Transaction{}
	}

	resp := gin.H{
		"transactions": transactions,
		"total_count":  totalCount,
	}
	if filters.Account != "" {
		pageBalances := make(map[string]float64, len(transactions))
		pageBalancesByCommodity := make(map[string]map[string]float64, len(transactions))
		for _, tx := range transactions {
			if bal, ok := allRunningBalances[tx.ID]; ok {
				pageBalances[tx.ID] = bal
			}
			if byComm, ok := allRunningByCommodity[tx.ID]; ok {
				pageBalancesByCommodity[tx.ID] = byComm
			}
		}
		resp["running_balances"] = pageBalances
		resp["running_balance_by_commodity"] = pageBalancesByCommodity
		resp["running_balance_commodity"] = primaryCommodity
		resp["filtered_total"] = filteredTotal
		resp["filtered_totals"] = filteredTotals
		resp["running_balance_mode"] = runningBalanceMode
	}

	telemetry.writeHeaders(c)
	c.JSON(http.StatusOK, resp)
}

func matchesAccountPrefix(account, prefix string) bool {
	if strings.EqualFold(account, prefix) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(account), strings.ToLower(prefix)+":")
}

func postingActualQuantity(p posting.Posting) decimal.Decimal {
	if !p.Quantity.IsZero() {
		return p.Quantity
	}
	return p.Amount
}

func netAccountAmount(tx transaction.Transaction, accountPrefix string) decimal.Decimal {
	sum := decimal.Zero
	for _, p := range tx.Postings {
		if matchesAccountPrefix(p.Account, accountPrefix) {
			sum = sum.Add(postingActualQuantity(p))
		}
	}
	return sum
}

// sortTransactionsForAccountDesc orders transactions newest-first while ensuring
// that within the same calendar date, chronological order (oldest-first, i.e. reverse)
// processes credits (> 0) before debits (<= 0).
func sortTransactionsForAccountDesc(transactions []transaction.Transaction, accountPrefix string) {
	sort.Slice(transactions, func(i, j int) bool {
		di := transactions[i].Date.Format("2006-01-02")
		dj := transactions[j].Date.Format("2006-01-02")
		if di != dj {
			return di > dj
		}
		iCredit := netAccountAmount(transactions[i], accountPrefix).IsPositive()
		jCredit := netAccountAmount(transactions[j], accountPrefix).IsPositive()
		if iCredit != jCredit {
			// In newest-first order, debits appear above credits so that
			// chronological traversal (reverse) processes credits first.
			return !iCredit
		}
		return transactions[i].ID > transactions[j].ID
	})
}

// computeAccountRunningBalances walks newest-first transactions in chronological
// order (oldest-first) and accumulates the actual posting quantity per commodity
// for the filtered account prefix.
func computeAccountRunningBalances(
	transactions []transaction.Transaction,
	accountPrefix string,
) (map[string]float64, map[string]map[string]float64, float64, map[string]float64, string) {
	balances := make(map[string]float64, len(transactions))
	byCommodity := make(map[string]map[string]float64, len(transactions))
	runningByComm := make(map[string]decimal.Decimal)
	primaryCommodity := ""

	for i := len(transactions) - 1; i >= 0; i-- {
		tx := transactions[i]
		txCommodities := make(map[string]bool)
		for _, p := range tx.Postings {
			if !matchesAccountPrefix(p.Account, accountPrefix) {
				continue
			}
			comm := strings.TrimSpace(p.Commodity)
			if primaryCommodity == "" && comm != "" {
				primaryCommodity = comm
			}
			runningByComm[comm] = runningByComm[comm].Add(postingActualQuantity(p))
			txCommodities[comm] = true
		}

		snapshot := make(map[string]float64, len(txCommodities))
		for comm := range txCommodities {
			snapshot[comm] = runningByComm[comm].InexactFloat64()
		}
		if len(snapshot) == 0 && primaryCommodity != "" {
			snapshot[primaryCommodity] = runningByComm[primaryCommodity].InexactFloat64()
		}
		byCommodity[tx.ID] = snapshot
		balances[tx.ID] = runningByComm[primaryCommodity].InexactFloat64()
	}

	filteredTotals := make(map[string]float64, len(runningByComm))
	for comm, val := range runningByComm {
		filteredTotals[comm] = val.InexactFloat64()
	}

	return balances, byCommodity, runningByComm[primaryCommodity].InexactFloat64(), filteredTotals, primaryCommodity
}

type transactionFilters struct {
	Query     string
	AmountMin *float64
	AmountMax *float64
	Account   string
	Commodity string
	Status    string
	Tag       string
	DateFrom  *time.Time
	DateTo    *time.Time
}

func normalizeStatusFilter(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "*":
		return "cleared"
	case "!":
		return "pending"
	case "cleared", "pending", "unmarked":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func parseTransactionFilters(c *gin.Context) transactionFilters {
	filters := transactionFilters{
		Query:     strings.TrimSpace(c.Query("q")),
		Account:   strings.TrimSpace(c.Query("account")),
		Commodity: strings.TrimSpace(c.Query("commodity")),
		Status:    normalizeStatusFilter(c.Query("status")),
		Tag:       strings.TrimPrefix(strings.TrimSpace(c.Query("tag")), "#"),
	}

	if v, err := strconv.ParseFloat(c.Query("amount_min"), 64); err == nil {
		filters.AmountMin = lo.ToPtr(v)
	}
	if v, err := strconv.ParseFloat(c.Query("amount_max"), 64); err == nil {
		filters.AmountMax = lo.ToPtr(v)
	}
	if v, err := time.ParseInLocation("2006-01-02", c.Query("date_from"), config.TimeZone()); err == nil {
		date := v
		filters.DateFrom = &date
	}
	if v, err := time.ParseInLocation("2006-01-02", c.Query("date_to"), config.TimeZone()); err == nil {
		date := utils.EndOfDay(v)
		filters.DateTo = &date
	}

	return filters
}

func newTransactionFilterMatcher(filters transactionFilters) func(transaction.Transaction) bool {
	var minDec, maxDec decimal.Decimal
	hasMin := filters.AmountMin != nil
	if hasMin {
		minDec = decimal.NewFromFloat(*filters.AmountMin)
	}
	hasMax := filters.AmountMax != nil
	if hasMax {
		maxDec = decimal.NewFromFloat(*filters.AmountMax)
	}

	return func(t transaction.Transaction) bool {
		if filters.Commodity != "" {
			hasCommodity := lo.SomeBy(t.Postings, func(p posting.Posting) bool {
				return strings.EqualFold(p.Commodity, filters.Commodity)
			})
			if !hasCommodity {
				return false
			}
		}

		if hasMin || hasMax {
			matched := lo.SomeBy(t.Postings, func(p posting.Posting) bool {
				amount := p.Amount.Abs()
				if hasMin && amount.LessThan(minDec) {
					return false
				}
				if hasMax && amount.GreaterThan(maxDec) {
					return false
				}
				return true
			})
			if !matched {
				return false
			}
		}

		if filters.Status != "" {
			hasStatus := lo.SomeBy(t.Postings, func(p posting.Posting) bool {
				return strings.EqualFold(p.Status, filters.Status)
			})
			if !hasStatus {
				return false
			}
		}

		if filters.Tag != "" {
			tagNorm := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filters.Tag)), "#"), "^")
			hashToken := "#" + tagNorm
			hasTag := strings.EqualFold(t.TagRecurring, tagNorm) ||
				strings.EqualFold(t.TagPeriod, tagNorm) ||
				containsTagToken(t.Note, hashToken) ||
				lo.SomeBy(t.Tags, func(tag string) bool { return strings.EqualFold(tag, tagNorm) }) ||
				lo.SomeBy(t.Links, func(link string) bool { return strings.EqualFold(link, tagNorm) }) ||
				lo.SomeBy(t.Postings, func(p posting.Posting) bool {
					return strings.EqualFold(p.TagRecurring, tagNorm) ||
						strings.EqualFold(p.TagPeriod, tagNorm) ||
						containsTagToken(p.Note, hashToken) ||
						containsTagToken(p.TransactionNote, hashToken) ||
						lo.SomeBy(p.Tags, func(tag string) bool { return strings.EqualFold(tag, tagNorm) }) ||
						lo.SomeBy(p.Links, func(link string) bool { return strings.EqualFold(link, tagNorm) })
				})
			if !hasTag {
				return false
			}
		}

		return true
	}
}

func containsTagToken(note, hashToken string) bool {
	if note == "" {
		return false
	}
	for _, field := range strings.Fields(strings.ToLower(note)) {
		if field == hashToken {
			return true
		}
	}
	return false
}

func GetTagsHandler(db *gorm.DB, c *gin.Context) {
	c.JSON(http.StatusOK, posting_tag.GetSummary(db))
}

func GetBalancedPostings(db *gorm.DB) gin.H {
	postings := query.Init(db).Desc().All()
	transactions := transaction.Build(postings)
	balancePostings := accounting.BuildBalancedPostings(transactions)

	return gin.H{"balancedPostings": balancePostings}
}

func GetLatestTransactions(db *gorm.DB) []transaction.Transaction {
	return GetLatestTransactionsAsOf(db, utils.ToDate(utils.Now()))
}

func GetLatestTransactionsAsOf(db *gorm.DB, asOfDate time.Time) []transaction.Transaction {
	postings := query.Init(db).UntilDate(asOfDate).Desc().Limit(200).All()
	postings = accounting.PopulateBalance(postings)
	transactions := transaction.Build(postings)
	sortTransactionsDesc(transactions)

	return transactions
}
