package accounting

import (
	"sort"
	"time"

	"path/filepath"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type Balance struct {
	Date      time.Time
	Commodity string
	Quantity  decimal.Decimal
}

func Register(postings []posting.Posting) []Balance {
	balances := make([]Balance, 0)
	runningByCommodity := make(map[string]decimal.Decimal)
	lastIdxByDayCommodity := make(map[string]int)
	for _, p := range postings {
		qty := runningByCommodity[p.Commodity].Add(p.Quantity)
		runningByCommodity[p.Commodity] = qty
		b := Balance{Date: p.Date, Quantity: qty, Commodity: p.Commodity}
		key := p.Date.Format("2006-01-02") + "|" + p.Commodity
		if idx, exists := lastIdxByDayCommodity[key]; exists {
			balances[idx] = b
		} else {
			lastIdxByDayCommodity[key] = len(balances)
			balances = append(balances, b)
		}
	}
	return balances
}

func FilterByGlob(postings []posting.Posting, accounts []string) []posting.Posting {
	nonEmpty := lo.Filter(accounts, func(g string, _ int) bool { return g != "" })
	if len(nonEmpty) == 0 {
		return []posting.Posting{}
	}
	var positiveGlobs, negativeGlobs []string
	for _, g := range nonEmpty {
		if g[0] == '!' {
			negativeGlobs = append(negativeGlobs, g[1:])
		} else {
			positiveGlobs = append(positiveGlobs, g)
		}
	}

	matchGlob := func(accountGlob string, p posting.Posting) bool {
		account := p.Account
		if service.IsCapitalGains(p) {
			account = service.CapitalGainsSourceAccount(p.Account)
		}
		match, err := filepath.Match(accountGlob, account)
		if err != nil {
			log.WithError(err).WithField("glob", accountGlob).Warn("Invalid account glob used for filtering")
			return false
		}
		return match
	}

	return lo.Filter(postings, func(p posting.Posting, _ int) bool {
		if len(positiveGlobs) > 0 && !lo.SomeBy(positiveGlobs, func(g string) bool { return matchGlob(g, p) }) {
			return false
		}
		if len(negativeGlobs) > 0 && lo.SomeBy(negativeGlobs, func(g string) bool { return matchGlob(g, p) }) {
			return false
		}
		return true
	})
}

func FIFO(postings []posting.Posting) []posting.Posting {
	sorted := make([]posting.Posting, len(postings))
	copy(sorted, postings)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Date.Equal(sorted[j].Date) {
			return sorted[i].Date.Before(sorted[j].Date)
		}
		return sorted[i].ID < sorted[j].ID
	})

	var available []posting.Posting
	for _, p := range sorted {
		if utils.IsCurrency(p.Commodity) {
			if p.Amount.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				amount := p.Amount.Neg()
				for amount.GreaterThan(decimal.Zero) && len(available) > 0 {
					first := available[0]
					if first.Amount.GreaterThan(amount) {
						first.AddAmount(amount.Neg())
						available[0] = first
						amount = decimal.Zero
					} else {
						amount = amount.Sub(first.Amount)
						available = available[1:]
					}
				}
			}
		} else {
			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				quantity := p.Quantity.Neg()
				for quantity.GreaterThan(decimal.Zero) && len(available) > 0 {
					first := available[0]
					if first.Quantity.GreaterThan(quantity) {
						first.AddQuantity(quantity.Neg())
						available[0] = first
						quantity = decimal.Zero
					} else {
						quantity = quantity.Sub(first.Quantity)
						available = available[1:]
					}
				}
			}
		}
	}

	return available
}

func CostBalance(postings []posting.Posting) decimal.Decimal {
	byAccountAndCommodity := lo.GroupBy(postings, func(p posting.Posting) string {
		return p.Account + "|" + p.Commodity
	})
	return utils.SumBy(lo.Values(byAccountAndCommodity), func(ps []posting.Posting) decimal.Decimal {
		sorted := make([]posting.Posting, len(ps))
		copy(sorted, ps)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].Date.Equal(sorted[j].Date) {
				return sorted[i].ID < sorted[j].ID
			}
			return sorted[i].Date.Before(sorted[j].Date)
		})
		return utils.SumBy(FIFO(sorted), func(p posting.Posting) decimal.Decimal {
			return p.Amount
		})
	})

}

func CurrentBalance(postings []posting.Posting) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return p.MarketAmount
	})
}

func CurrentBalanceOn(db *gorm.DB, postings []posting.Posting, date time.Time) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return service.GetMarketPrice(db, p, date)
	})
}

func CostSum(postings []posting.Posting) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return p.Amount
	})
}

type Point struct {
	Date  time.Time       `json:"date"`
	Value decimal.Decimal `json:"value"`
}

func RunningBalance(db *gorm.DB, postings []posting.Posting) []Point {
	sorted := make([]posting.Posting, len(postings))
	copy(sorted, postings)
	SortAsc(sorted)
	var series []Point

	if len(sorted) == 0 {
		return series
	}

	type commoditySum struct {
		units decimal.Decimal
		cost  decimal.Decimal
	}
	var p posting.Posting
	accumulator := make(map[string]commoditySum)

	end := utils.EndOfToday()
	for start := sorted[0].Date; start.Before(end); start = start.AddDate(0, 0, 1) {
		for len(sorted) > 0 && (sorted[0].Date.Before(start) || sorted[0].Date.Equal(start)) {
			p, sorted = sorted[0], sorted[1:]
			cs := accumulator[p.Commodity]
			cs.units = cs.units.Add(p.Quantity)
			cs.cost = cs.cost.Add(p.Amount)
			accumulator[p.Commodity] = cs
		}

		balance := decimal.Zero

		for commodity, cs := range accumulator {
			if utils.IsCurrency(commodity) {
				balance = balance.Add(cs.cost)
			} else if !cs.units.IsZero() {
				price := service.GetUnitPrice(db, commodity, start)
				if !price.Value.Equal(decimal.Zero) {
					balance = balance.Add(cs.units.Mul(price.Value))
				} else {
					balance = balance.Add(cs.cost)
				}
			}
		}
		series = append(series, Point{Date: start, Value: balance})
	}
	return series
}

func SortTransactionAsc(transactions []transaction.Transaction) []transaction.Transaction {
	sort.Slice(transactions, func(i, j int) bool { return transactions[i].Date.Before(transactions[j].Date) })
	return transactions
}

func SortAsc(postings []posting.Posting) []posting.Posting {
	sort.Slice(postings, func(i, j int) bool {
		if postings[i].Date.Equal(postings[j].Date) {
			return postings[i].ID < postings[j].ID
		}
		return postings[i].Date.Before(postings[j].Date)
	})
	return postings
}

func SortDesc(postings []posting.Posting) []posting.Posting {
	sort.Slice(postings, func(i, j int) bool {
		if postings[i].Date.Equal(postings[j].Date) {
			return postings[i].ID > postings[j].ID
		}
		return postings[i].Date.After(postings[j].Date)
	})
	return postings
}

func PopulateBalance(postings []posting.Posting) []posting.Posting {
	SortAsc(postings)
	accumulator := make(map[string]decimal.Decimal)

	for i, p := range postings {
		key := p.Account + "|" + p.Commodity
		accumulator[key] = accumulator[key].Add(p.Quantity)
		postings[i].Balance = accumulator[key]
	}
	return postings
}

func GroupByAccount(posts []posting.Posting) map[string][]posting.Posting {
	return lo.GroupBy(posts, func(post posting.Posting) string {
		return post.Account
	})
}

func GroupByMonthlyBillingCycle(postsings []posting.Posting, billDate int) map[string][]posting.Posting {
	return lo.GroupBy(postsings, func(p posting.Posting) string {
		if p.Date.Day() > billDate {
			return utils.BeginningOfMonth(p.Date).AddDate(0, 1, 0).Format("2006-01")
		} else {
			return p.Date.Format("2006-01")
		}
	})
}
