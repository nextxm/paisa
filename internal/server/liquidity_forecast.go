package server

import (
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type LiquidityEvent struct {
	Date           string          `json:"date"`
	Label          string          `json:"label"`
	Source         string          `json:"source"` // "recurring" | "credit_card"
	Amount         decimal.Decimal `json:"amount"` // positive = inflow, negative = outflow
	ProjectedAfter decimal.Decimal `json:"projected_after"`
}

type LiquidityForecastResponse struct {
	AsOfDate          string           `json:"as_of_date"`
	HorizonDays       int              `json:"horizon_days"`
	StartingLiquid    decimal.Decimal  `json:"starting_liquid"`
	Balance30d        decimal.Decimal  `json:"balance_30d"`
	Balance60d        decimal.Decimal  `json:"balance_60d"`
	Balance90d        decimal.Decimal  `json:"balance_90d"`
	LowestBalance     decimal.Decimal  `json:"lowest_balance"`
	LowestBalanceDate string           `json:"lowest_balance_date"`
	OverdraftRisk     bool             `json:"overdraft_risk"`
	Events            []LiquidityEvent `json:"events"`
}

func GetLiquidityForecastAsOf(db *gorm.DB, horizonDays int, asOfDate time.Time) LiquidityForecastResponse {
	if horizonDays <= 0 {
		horizonDays = 90
	}
	if horizonDays > 180 {
		horizonDays = 180
	}

	// 1. Starting liquid/checking balance
	assetPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	assetPostings = service.PopulateMarketPriceAt(db, assetPostings, asOfDate)
	byAcc := lo.GroupBy(assetPostings, func(p posting.Posting) string { return p.Account })

	startingLiquid := decimal.Zero
	for acc, ps := range byAcc {
		if utils.IsInactiveAccount(acc) {
			continue
		}
		if config.ClassifyAccountLiquidity(acc) == "liquid" {
			startingLiquid = startingLiquid.Add(accounting.CurrentBalance(ps))
		}
	}

	horizonEnd := asOfDate.AddDate(0, 0, horizonDays)
	projectionDays := horizonDays
	if projectionDays < 90 {
		projectionDays = 90
	}
	projectionEnd := asOfDate.AddDate(0, 0, projectionDays)
	type rawEvent struct {
		date   time.Time
		label  string
		source string
		amount decimal.Decimal
	}
	rawEvents := make([]rawEvent, 0)

	// 2. Project recurring transactions forward
	recPostings := query.Init(db).RecurringOnly().UntilDate(asOfDate).All()
	sequences := ComputeRecurringTransactionsAsOf(recPostings, asOfDate)
	for _, seq := range sequences {
		if len(seq.Transactions) == 0 || seq.Interval <= 0 {
			continue
		}
		latest := seq.Transactions[0]
		// Determine net cashflow impact on liquid accounts (or infer from Income vs Expenses)
		delta := decimal.Zero
		for _, p := range latest.Postings {
			if strings.HasPrefix(p.Account, "Assets:") && config.ClassifyAccountLiquidity(p.Account) == "liquid" {
				delta = delta.Add(p.Amount)
			}
		}
		if delta.IsZero() {
			for _, p := range latest.Postings {
				if strings.HasPrefix(p.Account, "Income:") {
					delta = delta.Add(p.Amount.Neg())
				} else if strings.HasPrefix(p.Account, "Expenses:") {
					delta = delta.Sub(p.Amount)
				}
			}
		}
		if delta.IsZero() {
			continue
		}

		label := strings.TrimSpace(latest.Payee)
		if label == "" {
			label = seq.Key
		}

		nextDate := latest.Date
		for !nextDate.After(asOfDate) {
			nextDate = nextDate.AddDate(0, 0, seq.Interval)
		}
		for !nextDate.After(projectionEnd) {
			rawEvents = append(rawEvents, rawEvent{
				date:   nextDate,
				label:  label,
				source: "recurring",
				amount: delta.Round(2),
			})
			nextDate = nextDate.AddDate(0, 0, seq.Interval)
		}
	}

	// 3. Project upcoming unpaid Credit Card bills within projection horizon
	defaultCurrency := config.DefaultCurrency()
	for _, ccCfg := range config.GetConfig().CreditCards {
		ps := query.Init(db).Account(ccCfg.Account).UntilDate(asOfDate).All()
		if len(ps) == 0 {
			continue
		}
		summary := buildCreditCard(db, ccCfg, ps, false)
		scheduledBalance := decimal.Zero
		for _, bill := range summary.Bills {
			if bill.PaidDate != nil || !bill.ClosingBalance.GreaterThan(decimal.Zero) {
				continue
			}
			incremental := bill.ClosingBalance.Sub(scheduledBalance)
			if !incremental.GreaterThan(decimal.Zero) {
				continue
			}
			if bill.DueDate.After(asOfDate) && !bill.DueDate.After(projectionEnd) {
				billAmt := incremental
				if bill.Currency != "" && bill.Currency != defaultCurrency {
					rate, ok := service.GetRate(db, bill.Currency, defaultCurrency, asOfDate)
					if !ok {
						rate, ok = service.GetRate(db, bill.Currency, defaultCurrency, utils.EndOfToday())
					}
					if ok {
						billAmt = billAmt.Mul(rate)
					}
				}
				scheduledBalance = bill.ClosingBalance
				rawEvents = append(rawEvents, rawEvent{
					date:   bill.DueDate,
					label:  "CC Due: " + ccCfg.Account,
					source: "credit_card",
					amount: billAmt.Neg().Round(2),
				})
			}
		}
	}

	sort.SliceStable(rawEvents, func(i, j int) bool {
		if !rawEvents[i].date.Equal(rawEvents[j].date) {
			return rawEvents[i].date.Before(rawEvents[j].date)
		}
		// Inflows before outflows on same day
		return rawEvents[i].amount.GreaterThan(rawEvents[j].amount)
	})

	running := startingLiquid.Round(2)
	lowest := running
	lowestDate := asOfDate.Format("2006-01-02")

	d30 := asOfDate.AddDate(0, 0, 30)
	d60 := asOfDate.AddDate(0, 0, 60)
	d90 := asOfDate.AddDate(0, 0, 90)
	bal30 := running
	bal60 := running
	bal90 := running

	events := make([]LiquidityEvent, 0, len(rawEvents))
	for _, ev := range rawEvents {
		running = running.Add(ev.amount).Round(2)
		if running.LessThan(lowest) {
			lowest = running
			lowestDate = ev.date.Format("2006-01-02")
		}
		if !ev.date.After(d30) {
			bal30 = running
		}
		if !ev.date.After(d60) {
			bal60 = running
		}
		if !ev.date.After(d90) {
			bal90 = running
		}
		if !ev.date.After(horizonEnd) {
			events = append(events, LiquidityEvent{
				Date:           ev.date.Format("2006-01-02"),
				Label:          ev.label,
				Source:         ev.source,
				Amount:         ev.amount,
				ProjectedAfter: running,
			})
		}
	}

	return LiquidityForecastResponse{
		AsOfDate:          asOfDate.Format("2006-01-02"),
		HorizonDays:       horizonDays,
		StartingLiquid:    startingLiquid.Round(2),
		Balance30d:        bal30,
		Balance60d:        bal60,
		Balance90d:        bal90,
		LowestBalance:     lowest,
		LowestBalanceDate: lowestDate,
		OverdraftRisk:     lowest.IsNegative(),
		Events:            events,
	}
}
