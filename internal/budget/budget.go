package budget

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// AccountBudget holds the budget details for a single account in a given month.
type AccountBudget struct {
	Account     string            `json:"account"`
	Forecast    decimal.Decimal   `json:"forecast"`
	Actual      decimal.Decimal   `json:"actual"`
	Rollover    decimal.Decimal   `json:"rollover"`
	Available   decimal.Decimal   `json:"available"`
	Date        time.Time         `json:"date"`
	Expenses    []posting.Posting `json:"expenses"`
	Cadence     string            `json:"cadence,omitempty"`
	SinkingFund bool              `json:"sinking_fund,omitempty"`
}

// Budget holds the aggregated budget for a single month.
type Budget struct {
	Date               time.Time       `json:"date"`
	Accounts           []AccountBudget `json:"accounts"`
	AvailableThisMonth decimal.Decimal `json:"availableThisMonth"`
	EndOfMonthBalance  decimal.Decimal `json:"endOfMonthBalance"`
	Forecast           decimal.Decimal `json:"forecast"`
}

// Summary is the result returned by Compute.
type Summary struct {
	BudgetsByMonth        map[string]Budget
	CheckingBalance       decimal.Decimal
	AvailableForBudgeting decimal.Decimal
}

// Compute orchestrates the full budget calculation for the given forecast
// and expense postings.
func Compute(db *gorm.DB, forecastPostings, expensesPostings []posting.Posting) Summary {
	return ComputeAsOf(db, forecastPostings, expensesPostings, utils.Now())
}

// ComputeAsOf orchestrates the budget calculation anchored to asOfDate.
func ComputeAsOf(db *gorm.DB, forecastPostings, expensesPostings []posting.Posting, asOfDate time.Time) Summary {
	checkingAccounts := config.GetConfig().CheckingAccounts
	if len(checkingAccounts) == 0 {
		checkingAccounts = []string{"Assets:Checking"}
	}
	checkingBalance := accounting.CostSum(query.Init(db).UntilDate(asOfDate).AccountPrefix(checkingAccounts...).All())
	availableForBudgeting := checkingBalance

	forecasts := utils.GroupByMonth(forecastPostings)
	expenses := utils.GroupByMonth(expensesPostings)

	accounts := lo.Uniq(lo.Map(forecastPostings, func(p posting.Posting, _ int) string {
		return p.Account
	}))
	// Process deepest accounts first so child targets claim their own expenses
	// before parent targets roll up remaining un-targeted child postings.
	sort.Slice(accounts, func(i, j int) bool {
		di := strings.Count(accounts[i], ":")
		dj := strings.Count(accounts[j], ":")
		if di != dj {
			return di > dj
		}
		return accounts[i] < accounts[j]
	})

	targetMeta := make(map[string]config.BudgetTarget, len(config.GetConfig().Budget.Targets))
	for _, t := range config.GetConfig().Budget.Targets {
		acc := strings.TrimSpace(t.Account)
		if acc != "" {
			targetMeta[acc] = t
		}
	}

	budgetsByMonth := make(map[string]Budget)
	balance := make(map[string]decimal.Decimal)

	currentMonth := lo.Must(time.ParseInLocation("2006-01", asOfDate.Format("2006-01"), config.TimeZone()))

	if len(forecastPostings) > 0 {
		firstMonth := utils.BeginningOfMonth(forecastPostings[0].Date)
		end := utils.EndOfMonth(forecastPostings[len(forecastPostings)-1].Date)

		for month := firstMonth; month.Before(end) || month.Equal(end); month = month.AddDate(0, 1, 0) {
			monthKey := month.Format("2006-01")
			var accountBudgets []AccountBudget

			forecastsByMonth := forecasts[monthKey]
			date := lo.Must(time.ParseInLocation("2006-01", monthKey, config.TimeZone()))
			expensesByMonth, ok := expenses[monthKey]
			if !ok {
				expensesByMonth = []posting.Posting{}
			}

			forecastsByAccount := accounting.GroupByAccount(forecastsByMonth)
			expensesByAccount := accounting.GroupByAccount(expensesByMonth)

			for _, account := range accounts {
				fs := forecastsByAccount[account]
				es := PopExpenses(account, expensesByAccount)
				meta := targetMeta[account]

				b := buildAccountBudgetWithOptions(date, account, balance[account], fs, es, date.Before(currentMonth), meta.SinkingFund, meta.Cadence)
				if b.Available.IsPositive() {
					balance[account] = b.Available
				} else {
					balance[account] = decimal.Zero
				}

				accountBudgets = append(accountBudgets, b)
			}

			sort.Slice(accountBudgets, func(i, j int) bool {
				return accountBudgets[i].Account < accountBudgets[j].Account
			})

			availableThisMonth := utils.SumBy(
				accountBudgets, func(b AccountBudget) decimal.Decimal {
					if b.Available.IsPositive() {
						return b.Available
					}
					return decimal.Zero
				})

			forecast := utils.SumBy(
				accountBudgets, func(b AccountBudget) decimal.Decimal {
					if b.Forecast.IsPositive() {
						return b.Forecast
					}
					return decimal.Zero
				})

			rollover := utils.SumBy(
				accountBudgets, func(b AccountBudget) decimal.Decimal {
					return b.Rollover
				})

			// Rollover was already reserved in the previous month.
			availableForBudgeting = availableForBudgeting.Sub(availableThisMonth.Sub(rollover))
			endOfMonthBalance := availableForBudgeting

			budgetsByMonth[monthKey] = Budget{
				Date:               date,
				Accounts:           accountBudgets,
				EndOfMonthBalance:  endOfMonthBalance,
				AvailableThisMonth: availableThisMonth,
				Forecast:           forecast,
			}
		}
	}

	return Summary{
		BudgetsByMonth:        budgetsByMonth,
		CheckingBalance:       checkingBalance,
		AvailableForBudgeting: availableForBudgeting,
	}
}

// BuildAccountBudget constructs an AccountBudget for the given account,
// applying rollover logic based on the configuration.
func BuildAccountBudget(date time.Time, account string, balance decimal.Decimal, forecasts []posting.Posting, expenses []posting.Posting, past bool) AccountBudget {
	return buildAccountBudgetWithOptions(date, account, balance, forecasts, expenses, past, false, "")
}

func buildAccountBudgetWithOptions(date time.Time, account string, balance decimal.Decimal, forecasts []posting.Posting, expenses []posting.Posting, past bool, sinkingFund bool, cadence string) AccountBudget {
	forecast := accounting.CostSum(forecasts)
	actual := accounting.CostSum(expenses)

	rollover := decimal.Zero
	available := forecast.Sub(actual)
	if past {
		available = decimal.Zero
	}
	if config.GetConfig().Budget.Rollover == config.Yes || sinkingFund {
		rollover = balance
		available = balance.Add(forecast.Sub(actual))
	}

	return AccountBudget{
		Account:     account,
		Forecast:    forecast,
		Actual:      actual,
		Rollover:    rollover,
		Available:   available,
		Date:        date,
		Expenses:    expenses,
		Cadence:     cadence,
		SinkingFund: sinkingFund,
	}
}

// PopExpenses extracts from expensesByAccount the postings belonging to
// forecastAccount or any of its sub-accounts, removing them from the map.
func PopExpenses(forecastAccount string, expensesByAccount map[string][]posting.Posting) []posting.Posting {
	expenses := []posting.Posting{}
	for account, es := range expensesByAccount {
		if utils.IsSameOrParent(account, forecastAccount) {
			expenses = append(expenses, es...)
			delete(expensesByAccount, account)
		}
	}
	return expenses
}
