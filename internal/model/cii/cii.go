package cii

import (
	"context"
	"database/sql"
	"errors"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type CII struct {
	ID                 uint   `gorm:"primaryKey" json:"id"`
	FinancialYear      string `json:"financial_year"`
	CostInflationIndex uint   `json:"cost_inflation_index"`
}

func UpsertAll(db *gorm.DB, ciis []*CII) error {
	return db.Transaction(func(tx *gorm.DB) error {
		ctx := context.Background()
		q := dbutil.Queries(tx)
		if err := q.DeleteAllCIIs(ctx); err != nil {
			return err
		}
		for _, c := range ciis {
			if err := q.InsertCII(ctx, sqlcdb.InsertCIIParams{
				FinancialYear:      dbutil.NullString(c.FinancialYear),
				CostInflationIndex: dbutil.NullInt64(int64(c.CostInflationIndex)),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func GetIndex(db *gorm.DB, financialYear string) uint {
	ctx := context.Background()
	q := dbutil.Queries(db)
	val, err := q.GetCIIByFinancialYear(ctx, dbutil.NullString(financialYear))
	if errors.Is(err, sql.ErrNoRows) {
		log.Warnf("Cost Inflation Index not found for %s. Falling back to latest available value", financialYear)
		val, err = q.GetLatestCII(ctx)
	}
	if err != nil {
		log.Warnf("Cost Inflation Index lookup failed for %s: %v", financialYear, err)
		return 0
	}
	return uint(val.Int64)
}
