package query

import (
	"context"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// AccountCommoditySum holds aggregated totals for a single (account, commodity)
// pair.  It is returned by Query.GroupSum and used as a lightweight alternative
// to loading every individual posting row when only totals are required.
type AccountCommoditySum struct {
	Account   string
	Commodity string
	Amount    decimal.Decimal
	Quantity  decimal.Decimal
}

type Query struct {
	db                      *gorm.DB
	order                   string
	includeForecast         bool
	limit                   int
	offset                  int
	hasFromDate             bool
	fromDate                time.Time
	hasToDate               bool
	toDate                  time.Time
	statusFilter            string
	creditOnly              bool
	accountPrefixes         []string
	excludedAccountPrefixes []string
	likePatterns            []string
	notLikePatterns         []string
	commodities             []string
	excludedAccounts        []string
	accountFilter           string
	recurringOnly           bool
	searchLike              string
}

func Init(db *gorm.DB) *Query {
	return &Query{db: db, order: "ASC", includeForecast: false}
}

func (q *Query) Desc() *Query {
	q.order = "DESC"
	return q
}

func (q *Query) Forecast() *Query {
	q.includeForecast = true
	return q
}

func (q *Query) Limit(n int) *Query {
	q.limit = n
	return q
}

func (q *Query) Offset(n int) *Query {
	q.offset = n
	return q
}

func (q *Query) Clone() *Query {
	return &Query{
		db:                      q.db,
		order:                   q.order,
		includeForecast:         q.includeForecast,
		limit:                   q.limit,
		offset:                  q.offset,
		hasFromDate:             q.hasFromDate,
		fromDate:                q.fromDate,
		hasToDate:               q.hasToDate,
		toDate:                  q.toDate,
		statusFilter:            q.statusFilter,
		creditOnly:              q.creditOnly,
		accountPrefixes:         append([]string(nil), q.accountPrefixes...),
		excludedAccountPrefixes: append([]string(nil), q.excludedAccountPrefixes...),
		likePatterns:            append([]string(nil), q.likePatterns...),
		notLikePatterns:         append([]string(nil), q.notLikePatterns...),
		commodities:             append([]string(nil), q.commodities...),
		excludedAccounts:        append([]string(nil), q.excludedAccounts...),
		accountFilter:           q.accountFilter,
		recurringOnly:           q.recurringOnly,
		searchLike:              q.searchLike,
	}
}

func (q *Query) setFromDate(date time.Time) {
	if !q.hasFromDate || date.After(q.fromDate) {
		q.fromDate = date
		q.hasFromDate = true
	}
}

func (q *Query) setToDate(date time.Time) {
	if !q.hasToDate || date.Before(q.toDate) {
		q.toDate = date
		q.hasToDate = true
	}
}

func (q *Query) BeforeNMonths(n int) *Query {
	if n <= 0 {
		n = 1
	}
	monthStart := utils.BeginningOfMonth(utils.Now())
	start := monthStart.AddDate(0, -(n - 1), 0)
	q.setToDate(start.Add(-time.Nanosecond))
	return q
}

func (q *Query) UntilToday() *Query {
	end := utils.EndOfToday()
	q.setToDate(end.Add(-time.Nanosecond))
	return q
}

func (q *Query) UntilDate(date time.Time) *Query {
	end := utils.EndOfDay(date)
	q.setToDate(end)
	return q
}

func (q *Query) UntilThisMonthEnd() *Query {
	end := utils.EndOfMonth(utils.Now())
	q.setToDate(end)
	return q
}

func (q *Query) FromDate(date time.Time) *Query {
	q.setFromDate(date)
	return q
}

func (q *Query) ToDate(date time.Time) *Query {
	q.setToDate(date)
	return q
}

func (q *Query) BeforeDate(date time.Time) *Query {
	q.setToDate(date.Add(-time.Nanosecond))
	return q
}

func (q *Query) DateRange(from, to time.Time) *Query {
	q.setFromDate(from)
	q.setToDate(to)
	return q
}

func (q *Query) Account(account string) *Query {
	q.accountFilter = account
	return q
}

func (q *Query) RecurringOnly() *Query {
	q.recurringOnly = true
	return q
}

func (q *Query) SearchText(text string) *Query {
	q.searchLike = "%" + strings.ToLower(text) + "%"
	return q
}

func (q *Query) LastNMonths(n int) *Query {
	if n <= 0 {
		n = 1
	}
	monthStart := utils.BeginningOfMonth(utils.Now())
	start := monthStart.AddDate(0, -(n - 1), 0)
	end := monthStart.AddDate(0, 1, 0)
	q.setFromDate(start)
	q.setToDate(end.Add(-time.Nanosecond))
	return q
}

func (q *Query) Commodities(commodities []config.Commodity) *Query {
	names := lo.Map(commodities, func(c config.Commodity, _ int) string { return c.Name })
	q.commodities = names
	return q
}

func (q *Query) Status(status string) *Query {
	if status == "cleared" || status == "pending" {
		q.statusFilter = status
	}
	return q
}

func (q *Query) Credit() *Query {
	q.creditOnly = true
	return q
}

func (q *Query) AccountPrefix(account ...string) *Query {
	if len(account) == 0 {
		return q
	}
	q.accountPrefixes = append(q.accountPrefixes, account...)
	return q
}

func (q *Query) NotAccountPrefix(accounts ...string) *Query {
	q.excludedAccountPrefixes = append(q.excludedAccountPrefixes, accounts...)
	return q
}

func (q *Query) NotInactive() *Query {
	conf := config.GetConfig()
	for _, account := range conf.InactiveAccounts {
		q.NotAccountPrefix(account)
	}

	var inactiveAccounts []string
	for _, a := range conf.Accounts {
		if a.Inactive {
			inactiveAccounts = append(inactiveAccounts, a.Name)
		}
	}
	if len(inactiveAccounts) > 0 {
		q.excludedAccounts = append(q.excludedAccounts, inactiveAccounts...)
	}

	return q
}

func (q *Query) Like(accounts ...string) *Query {
	if len(accounts) == 0 {
		return q
	}
	q.likePatterns = append(q.likePatterns, accounts...)
	return q
}

func (q *Query) NotLike(account string) *Query {
	q.notLikePatterns = append(q.notLikePatterns, account)
	return q
}

func (q *Query) postingParams() (sqlcdb.ListPostingsAscParams, sqlcdb.ListPostingsDescParams) {
	baseAsc := sqlcdb.ListPostingsAscParams{
		Forecast:          dbutil.NullBool(q.includeForecast),
		Column2:           dbutil.BoolFlag(q.hasFromDate),
		Date:              dbutil.NullTime(q.fromDate),
		Column4:           dbutil.BoolFlag(q.hasToDate),
		Date_2:            dbutil.NullTime(q.toDate),
		Column6:           q.statusFilter,
		Column7:           dbutil.BoolFlag(q.creditOnly),
		Column8:           q.accountFilter,
		JsonArrayLength:   dbutil.JSONStringArray(q.commodities),
		JsonArrayLength_2: dbutil.JSONStringArray(q.accountPrefixes),
		JsonArrayLength_3: dbutil.JSONStringArray(q.excludedAccountPrefixes),
		JsonArrayLength_4: dbutil.JSONStringArray(q.likePatterns),
		JsonArrayLength_5: dbutil.JSONStringArray(q.notLikePatterns),
		JsonArrayLength_6: dbutil.JSONStringArray(q.excludedAccounts),
		Offset:            int64(q.offset),
		Column16:          int64(q.limit),
		RecurringOnly:     dbutil.BoolFlag(q.recurringOnly),
		SearchLike:        q.searchLike,
	}
	baseDesc := sqlcdb.ListPostingsDescParams{
		Forecast:          baseAsc.Forecast,
		Column2:           baseAsc.Column2,
		Date:              baseAsc.Date,
		Column4:           baseAsc.Column4,
		Date_2:            baseAsc.Date_2,
		Column6:           baseAsc.Column6,
		Column7:           baseAsc.Column7,
		Column8:           baseAsc.Column8,
		JsonArrayLength:   baseAsc.JsonArrayLength,
		JsonArrayLength_2: baseAsc.JsonArrayLength_2,
		JsonArrayLength_3: baseAsc.JsonArrayLength_3,
		JsonArrayLength_4: baseAsc.JsonArrayLength_4,
		JsonArrayLength_5: baseAsc.JsonArrayLength_5,
		JsonArrayLength_6: baseAsc.JsonArrayLength_6,
		Offset:            baseAsc.Offset,
		Column16:          baseAsc.Column16,
		RecurringOnly:     baseAsc.RecurringOnly,
		SearchLike:        baseAsc.SearchLike,
	}
	return baseAsc, baseDesc
}

func (q *Query) groupParams() sqlcdb.GroupPostingSumsParams {
	return sqlcdb.GroupPostingSumsParams{
		Forecast:          dbutil.NullBool(q.includeForecast),
		Column2:           dbutil.BoolFlag(q.hasFromDate),
		Date:              dbutil.NullTime(q.fromDate),
		Column4:           dbutil.BoolFlag(q.hasToDate),
		Date_2:            dbutil.NullTime(q.toDate),
		Column6:           q.statusFilter,
		Column7:           dbutil.BoolFlag(q.creditOnly),
		Column8:           q.accountFilter,
		JsonArrayLength:   dbutil.JSONStringArray(q.commodities),
		JsonArrayLength_2: dbutil.JSONStringArray(q.accountPrefixes),
		JsonArrayLength_3: dbutil.JSONStringArray(q.excludedAccountPrefixes),
		JsonArrayLength_4: dbutil.JSONStringArray(q.likePatterns),
		JsonArrayLength_5: dbutil.JSONStringArray(q.notLikePatterns),
		JsonArrayLength_6: dbutil.JSONStringArray(q.excludedAccounts),
		RecurringOnly:     dbutil.BoolFlag(q.recurringOnly),
		SearchLike:        q.searchLike,
	}
}

func mapPosting(row sqlcdb.Posting) posting.Posting {
	mapped := posting.Posting{
		ID:                   uint(row.ID),
		TransactionID:        row.TransactionID.String,
		Payee:                row.Payee.String,
		Account:              row.Account.String,
		Commodity:            row.Commodity.String,
		Quantity:             row.Quantity,
		Amount:               row.Amount,
		OriginalAmount:       row.OriginalAmount,
		Status:               row.Status.String,
		TagRecurring:         row.TagRecurring.String,
		TagPeriod:            row.TagPeriod.String,
		TransactionBeginLine: uint64(row.TransactionBeginLine.Int64),
		TransactionEndLine:   uint64(row.TransactionEndLine.Int64),
		FileName:             row.FileName.String,
		Forecast:             row.Forecast.Bool,
		Note:                 row.Note.String,
		TransactionNote:      row.TransactionNote.String,
		TransactionHash:      row.TransactionHash.String,
	}
	if row.Date.Valid {
		mapped.Date = utils.ToDate(row.Date.Time)
	}
	mapped.PreserveOriginalAmount()
	return mapped
}

func parseDecimal(value string) decimal.Decimal {
	if value == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(value)
	if err != nil {
		log.WithError(err).WithField("value", value).Warn("failed to parse decimal in posting query")
		return decimal.Zero
	}
	return d
}

// GroupSumE returns grouped posting sums or an error if the query fails.
func (q *Query) GroupSumE() ([]AccountCommoditySum, error) {
	rows, err := dbutil.Queries(q.db).GroupPostingSums(context.Background(), q.groupParams())
	if err != nil {
		return nil, err
	}
	return lo.Map(rows, func(row sqlcdb.GroupPostingSumsRow, _ int) AccountCommoditySum {
		return AccountCommoditySum{
			Account:   row.Account.String,
			Commodity: row.Commodity.String,
			Amount:    parseDecimal(row.Amount),
			Quantity:  parseDecimal(row.Quantity),
		}
	}), nil
}

func (q *Query) GroupSum() []AccountCommoditySum {
	sums, err := q.GroupSumE()
	if err != nil {
		log.WithError(err).Error("posting query GroupSum failed")
		return nil
	}
	return sums
}

// AllE returns matching postings or an error if the query fails.
func (q *Query) AllE() ([]posting.Posting, error) {
	queries := dbutil.Queries(q.db)
	ascParams, descParams := q.postingParams()
	var (
		rows []sqlcdb.Posting
		err  error
	)
	if q.order == "DESC" {
		rows, err = queries.ListPostingsDesc(context.Background(), descParams)
	} else {
		rows, err = queries.ListPostingsAsc(context.Background(), ascParams)
	}
	if err != nil {
		return nil, err
	}
	return lo.Map(rows, func(row sqlcdb.Posting, _ int) posting.Posting { return mapPosting(row) }), nil
}

func (q *Query) All() []posting.Posting {
	postings, err := q.AllE()
	if err != nil {
		log.WithError(err).Error("posting query All failed")
		return nil
	}
	return postings
}

// FirstE returns the first matching posting or an error if the query fails.
func (q *Query) FirstE() (*posting.Posting, error) {
	clone := q.Clone()
	clone.limit = 1
	clone.offset = 0
	postings, err := clone.AllE()
	if err != nil {
		return nil, err
	}
	if len(postings) == 0 {
		return nil, nil
	}
	return &postings[0], nil
}

func (q *Query) First() *posting.Posting {
	p, err := q.FirstE()
	if err != nil {
		log.WithError(err).Error("posting query First failed")
		return nil
	}
	return p
}
