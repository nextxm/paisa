package server

import (
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type InvestmentYearlyCard struct {
	StartDate         time.Time         `json:"start_date"`
	EndDate           time.Time         `json:"end_date"`
	Postings          []posting.Posting `json:"postings"`
	GrossSalaryIncome decimal.Decimal   `json:"gross_salary_income"`
	GrossOtherIncome  decimal.Decimal   `json:"gross_other_income"`
	NetTax            decimal.Decimal   `json:"net_tax"`
	NetIncome         decimal.Decimal   `json:"net_income"`
	NetInvestment     decimal.Decimal   `json:"net_investment"`
	NetExpense        decimal.Decimal   `json:"net_expense"`
	SavingsRate       decimal.Decimal   `json:"savings_rate"`
}

func GetInvestment(db *gorm.DB, reportCurrency string) gin.H {
	return GetInvestmentAsOf(db, reportCurrency, utils.ToDate(utils.Now()))
}

func GetInvestmentAsOf(db *gorm.DB, reportCurrency string, asOfDate time.Time) gin.H {
	rawAssets := query.Init(db).UntilDate(asOfDate).Like("Assets:%").NotAccountPrefix("Assets:Checking").All()
	liabilityPostings := query.Init(db).UntilDate(asOfDate).Like("Liabilities:%").All()
	liabilityTxIDs := make(map[string]bool, len(liabilityPostings))
	for _, lp := range liabilityPostings {
		if lp.TransactionID != "" {
			liabilityTxIDs[lp.TransactionID] = true
		}
	}
	assets := make([]posting.Posting, 0, len(rawAssets))
	for _, ap := range rawAssets {
		if !liabilityTxIDs[ap.TransactionID] {
			assets = append(assets, ap)
		}
	}
	incomes := query.Init(db).UntilDate(asOfDate).Like("Income:%").All()
	expenses := query.Init(db).UntilDate(asOfDate).Like("Expenses:%").All()
	p := query.Init(db).UntilDate(asOfDate).First()

	if p == nil {
		return gin.H{"assets": []posting.Posting{}, "yearly_cards": []InvestmentYearlyCard{}}
	}

	assets = lo.Filter(assets, func(p posting.Posting, _ int) bool {
		return !utils.IsCheckingAccount(p.Account) && !service.IsStockSplit(db, p) && !service.IsInterest(db, p)
	})
	if reportCurrency != "" && reportCurrency != config.DefaultCurrency() {
		assets = convertPostingsToReportCurrency(db, assets, reportCurrency)
		incomes = convertPostingsToReportCurrency(db, incomes, reportCurrency)
		expenses = convertPostingsToReportCurrency(db, expenses, reportCurrency)
	}
	return gin.H{"assets": assets, "yearly_cards": computeInvestmentYearlyCardAsOf(p.Date, assets, expenses, incomes, asOfDate)}
}

// convertPostingsToReportCurrency converts each posting's Amount (and MarketAmount)
// to the report currency by applying the exchange rate from the default currency
// on the posting's date.  Posting amounts in Paisa are always denominated in the
// default currency regardless of the p.Commodity field.  When no rate is available
// for a given date, the posting is kept unchanged so the caller always receives a
// complete result set.
func convertPostingsToReportCurrency(db *gorm.DB, postings []posting.Posting, reportCurrency string) []posting.Posting {
	defaultCurrency := config.DefaultCurrency()
	result := make([]posting.Posting, 0, len(postings))
	for _, p := range postings {
		rate, ok := service.GetRate(db, defaultCurrency, reportCurrency, p.Date)
		if !ok {
			result = append(result, p)
			continue
		}
		converted := p
		converted.Amount = p.Amount.Mul(rate)
		if !p.MarketAmount.IsZero() {
			converted.MarketAmount = p.MarketAmount.Mul(rate)
		}
		result = append(result, converted)
	}
	return result
}

func computeInvestmentYearlyCard(start time.Time, assets []posting.Posting, expenses []posting.Posting, incomes []posting.Posting) []InvestmentYearlyCard {
	return computeInvestmentYearlyCardAsOf(start, assets, expenses, incomes, utils.ToDate(utils.Now()))
}

func computeInvestmentYearlyCardAsOf(start time.Time, assets []posting.Posting, expenses []posting.Posting, incomes []posting.Posting, asOfDate time.Time) []InvestmentYearlyCard {
	var yearlyCards []InvestmentYearlyCard = make([]InvestmentYearlyCard, 0)

	if len(assets) == 0 {
		return yearlyCards
	}

	var p posting.Posting
	end := utils.EndOfDay(asOfDate)
	for start = utils.BeginningOfFinancialYear(start); start.Before(end); start = start.AddDate(1, 0, 0) {
		yearEnd := utils.EndOfFinancialYear(start)
		var currentYearPostings []posting.Posting = make([]posting.Posting, 0)
		for len(assets) > 0 && utils.IsWithDate(assets[0].Date, start, yearEnd) {
			p, assets = assets[0], assets[1:]
			currentYearPostings = append(currentYearPostings, p)
		}

		var currentYearTaxes []posting.Posting = make([]posting.Posting, 0)
		var currentYearExpenses []posting.Posting = make([]posting.Posting, 0)

		for len(expenses) > 0 && utils.IsWithDate(expenses[0].Date, start, yearEnd) {
			p, expenses = expenses[0], expenses[1:]
			if utils.IsSameOrParent(p.Account, "Expenses:Tax") {
				currentYearTaxes = append(currentYearTaxes, p)
			} else {
				currentYearExpenses = append(currentYearExpenses, p)
			}
		}

		netTax := accounting.CostSum(currentYearTaxes)
		netExpense := accounting.CostSum(currentYearExpenses)

		var currentYearIncomes []posting.Posting = make([]posting.Posting, 0)
		for len(incomes) > 0 && utils.IsWithDate(incomes[0].Date, start, yearEnd) {
			p, incomes = incomes[0], incomes[1:]
			currentYearIncomes = append(currentYearIncomes, p)
		}

		grossSalaryIncome := utils.SumBy(currentYearIncomes, func(p posting.Posting) decimal.Decimal {
			if strings.HasPrefix(p.Account, "Income:Salary") {
				return p.Amount.Neg()
			} else {
				return decimal.Zero
			}
		})
		grossOtherIncome := utils.SumBy(currentYearIncomes, func(p posting.Posting) decimal.Decimal {
			if !strings.HasPrefix(p.Account, "Income:Salary") {
				return p.Amount.Neg()
			} else {
				return decimal.Zero
			}
		})

		netInvestment := accounting.CostSum(currentYearPostings)

		netIncome := grossSalaryIncome.Add(grossOtherIncome).Sub(netTax)
		var savingsRate decimal.Decimal = decimal.Zero
		if !netIncome.Equal(decimal.Zero) {
			savingsRate = (netInvestment.Div(netIncome)).Mul(decimal.NewFromInt(100))
		}

		yearlyCards = append(yearlyCards, InvestmentYearlyCard{
			StartDate:         start,
			EndDate:           yearEnd,
			Postings:          currentYearPostings,
			NetTax:            netTax,
			GrossSalaryIncome: grossSalaryIncome,
			GrossOtherIncome:  grossOtherIncome,
			NetIncome:         netIncome,
			NetInvestment:     netInvestment,
			NetExpense:        netExpense,
			SavingsRate:       savingsRate,
		})

	}
	return yearlyCards
}
