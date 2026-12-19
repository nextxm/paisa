package account_reconciliation

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

const DefaultFrequencyDays = 30

type AccountReconciliation struct {
	ID                 uint       `gorm:"primaryKey" json:"id"`
	Account            string     `gorm:"uniqueIndex;not null" json:"account"`
	LastReconciledDate *time.Time `json:"last_reconciled_date"`
	FrequencyDays      int        `gorm:"not null;default:30" json:"frequency_days"`
}

func (AccountReconciliation) TableName() string {
	return "account_reconciliation"
}

func fromSQLCRow(r sqlcdb.AccountReconciliation) AccountReconciliation {
	var lastDate *time.Time
	if r.LastReconciledDate.Valid {
		t := r.LastReconciledDate.Time
		lastDate = &t
	}
	return AccountReconciliation{
		ID:                 uint(r.ID),
		Account:            r.Account,
		LastReconciledDate: lastDate,
		FrequencyDays:      int(r.FrequencyDays),
	}
}

func Get(db *gorm.DB, account string) (*AccountReconciliation, error) {
	row, err := dbutil.Queries(db).GetAccountReconciliation(context.Background(), account)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	rec := fromSQLCRow(row)
	return &rec, nil
}

func GetAll(db *gorm.DB) ([]AccountReconciliation, error) {
	rows, err := dbutil.Queries(db).ListAccountReconciliations(context.Background())
	if err != nil {
		return nil, err
	}
	reconciliations := make([]AccountReconciliation, len(rows))
	for i, r := range rows {
		reconciliations[i] = fromSQLCRow(r)
	}
	return reconciliations, nil
}

func Upsert(db *gorm.DB, account string, lastReconciledDate *time.Time, frequencyDays int) (*AccountReconciliation, error) {
	if frequencyDays <= 0 {
		frequencyDays = DefaultFrequencyDays
	}

	var lastDate sql.NullTime
	if lastReconciledDate != nil {
		lastDate = dbutil.NullTime(*lastReconciledDate)
	}

	row, err := dbutil.Queries(db).UpsertAccountReconciliation(context.Background(), sqlcdb.UpsertAccountReconciliationParams{
		Account:            account,
		LastReconciledDate: lastDate,
		FrequencyDays:      int64(frequencyDays),
	})
	if err != nil {
		return nil, err
	}
	rec := fromSQLCRow(row)
	return &rec, nil
}
