package liabilities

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

type Overview struct {
	Date           time.Time       `json:"date"`
	DrawnAmount    decimal.Decimal `json:"drawn_amount"`
	RepaidAmount   decimal.Decimal `json:"repaid_amount"`
	InterestAmount decimal.Decimal `json:"interest_amount"`
}

type Interest struct {
	Account          string          `json:"account"`
	OverviewTimeline []Overview      `json:"overview_timeline"`
	APR              decimal.Decimal `json:"apr"`
}

func GetInterest(db *gorm.DB) gin.H {
	return GetInterestAsOf(db, utils.ToDate(utils.Now()))
}

func GetInterestAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	postings := query.Init(db).UntilDate(asOfDate).Like("Liabilities:%").All()
	expenses := query.Init(db).UntilDate(asOfDate).Like("Expenses:Interest:%").All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.RestName(1) })
	var interests []Interest
	for account, ps := range byAccount {
		interestAccount := "Interest:" + account
		es := lo.Filter(expenses, func(e posting.Posting, _ int) bool {
			r := e.RestName(1)
			return r == interestAccount || strings.HasPrefix(interestAccount, r+":")
		})
		ps = append(ps, es...)
		interests = append(interests, Interest{Account: "Liabilities:" + account, APR: service.APRAsOf(db, ps, asOfDate), OverviewTimeline: computeOverviewTimelineAsOf(db, ps, asOfDate)})
	}

	return gin.H{"interest_timeline_breakdown": interests}
}

func computeOverviewTimeline(db *gorm.DB, postings []posting.Posting) []Overview {
	return computeOverviewTimelineAsOf(db, postings, utils.ToDate(utils.Now()))
}

func computeOverviewTimelineAsOf(db *gorm.DB, postings []posting.Posting, asOfDate time.Time) []Overview {
	accounting.SortAsc(postings)
	netliabilities := []Overview{}

	if len(postings) == 0 {
		return netliabilities
	}

	dc := config.DefaultCurrency()
	runningDrawn := decimal.Zero
	runningRepaid := decimal.Zero
	runningDCBalance := decimal.Zero
	var foreignPostings []posting.Posting

	end := utils.MaxTime(utils.EndOfDay(asOfDate), postings[len(postings)-1].Date)
	for start := postings[0].Date; start.Before(end) || start.Equal(end); start = start.AddDate(0, 0, 1) {
		for len(postings) > 0 && (postings[0].Date.Before(start) || postings[0].Date.Equal(start)) {
			p := postings[0]
			postings = postings[1:]

			if !p.Amount.GreaterThan(decimal.Zero) && !utils.IsExpenseInterestAccount(p.Account) {
				runningDrawn = runningDrawn.Add(p.Amount.Neg())
			}
			if !p.Amount.LessThan(decimal.Zero) {
				runningRepaid = runningRepaid.Add(p.Amount)
			}
			if !utils.IsExpenseInterestAccount(p.Account) {
				if p.Commodity == dc {
					runningDCBalance = runningDCBalance.Add(p.Amount.Neg())
				} else {
					foreignPostings = append(foreignPostings, p)
				}
			}
		}

		balance := runningDCBalance
		for _, p := range foreignPostings {
			balance = balance.Add(service.GetMarketPrice(db, p, start).Neg())
		}

		interest := balance.Add(runningRepaid).Sub(runningDrawn)
		netliabilities = append(netliabilities, Overview{Date: start, DrawnAmount: runningDrawn, RepaidAmount: runningRepaid, InterestAmount: interest})

		if len(postings) == 0 && balance.Abs().LessThan(decimal.NewFromFloat(0.01)) {
			break
		}
	}
	return netliabilities
}
