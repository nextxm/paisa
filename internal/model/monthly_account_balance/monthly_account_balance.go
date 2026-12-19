// Package monthly_account_balance provides a materialized summary table that
// stores pre-computed per-(month, account, commodity) totals refreshed
// atomically during every journal sync.
package monthly_account_balance

import (
	"context"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// MonthlyAccountBalance stores the pre-computed balance delta for a single
// (month, account, commodity) tuple, refreshed atomically on every journal sync.
type MonthlyAccountBalance struct {
	ID        uint            `gorm:"primaryKey" json:"id"`
	Month     string          `gorm:"uniqueIndex:idx_monthly_account_balances_key;index;not null" json:"month"`
	Account   string          `gorm:"uniqueIndex:idx_monthly_account_balances_key;not null" json:"account"`
	Commodity string          `gorm:"uniqueIndex:idx_monthly_account_balances_key;not null" json:"commodity"`
	Quantity  decimal.Decimal `json:"quantity"`
	Amount    decimal.Decimal `json:"amount"`
	UpdatedAt time.Time       `json:"updated_at"`
}

func (MonthlyAccountBalance) TableName() string {
	return "monthly_account_balances"
}

// All returns every row in monthly_account_balances ordered by month, account, commodity.
func All(db *gorm.DB) ([]MonthlyAccountBalance, error) {
	sqlRows, err := dbutil.Queries(db).ListMonthlyAccountBalances(context.Background())
	if err != nil {
		return nil, err
	}
	rows := make([]MonthlyAccountBalance, len(sqlRows))
	for i, r := range sqlRows {
		rows[i] = MonthlyAccountBalance{
			ID:        uint(r.ID),
			Month:     r.Month,
			Account:   r.Account,
			Commodity: r.Commodity,
			Quantity:  r.Quantity,
			Amount:    r.Amount,
			UpdatedAt: r.UpdatedAt.Time,
		}
	}
	return rows, nil
}

// RefreshFromPostings computes per-(month, account, commodity) sums from the
// supplied postings slice and replaces monthly_account_balances within tx.
// Only non-forecast postings are included.
func RefreshFromPostings(tx *gorm.DB, postings []*posting.Posting) error {
	type key struct{ Month, Account, Commodity string }
	sums := make(map[key]*MonthlyAccountBalance)
	now := time.Now()

	for _, p := range postings {
		if p.Forecast {
			continue
		}
		month := p.Date.Format("2006-01")
		k := key{month, p.Account, p.Commodity}
		if b, ok := sums[k]; ok {
			b.Quantity = b.Quantity.Add(p.Quantity)
			b.Amount = b.Amount.Add(p.Amount)
		} else {
			sums[k] = &MonthlyAccountBalance{
				Month:     month,
				Account:   p.Account,
				Commodity: p.Commodity,
				Quantity:  p.Quantity,
				Amount:    p.Amount,
				UpdatedAt: now,
			}
		}
	}

	rows := make([]*MonthlyAccountBalance, 0, len(sums))
	for _, b := range sums {
		rows = append(rows, b)
	}
	return replaceAll(tx, rows)
}

func replaceAll(tx *gorm.DB, balances []*MonthlyAccountBalance) error {
	ctx := context.Background()
	q := dbutil.Queries(tx)
	if err := q.DeleteAllMonthlyAccountBalances(ctx); err != nil {
		return err
	}
	for _, b := range balances {
		if err := q.InsertMonthlyAccountBalance(ctx, sqlcdb.InsertMonthlyAccountBalanceParams{
			Month:     b.Month,
			Account:   b.Account,
			Commodity: b.Commodity,
			Quantity:  b.Quantity,
			Amount:    b.Amount,
			UpdatedAt: dbutil.NullTime(b.UpdatedAt),
		}); err != nil {
			return err
		}
	}
	return nil
}
