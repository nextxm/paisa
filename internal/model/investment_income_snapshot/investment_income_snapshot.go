package investment_income_snapshot

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

const (
	// SnapshotName is the singleton investment income snapshot row key.
	SnapshotName = "investment_income"
	// SchemaVersion tracks the snapshot payload contract persisted in SQLite.
	SchemaVersion = 1
)

// InvestmentIncomeSnapshot stores the materialized /api/income/investment response payload.
type InvestmentIncomeSnapshot struct {
	Name          string    `gorm:"primaryKey;not null"`
	SchemaVersion int       `gorm:"not null"`
	Payload       []byte    `gorm:"type:blob;not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (InvestmentIncomeSnapshot) TableName() string {
	return "investment_income_snapshots"
}

func Get(db *gorm.DB) (InvestmentIncomeSnapshot, error) {
	row, err := dbutil.Queries(db).GetInvestmentIncomeSnapshot(context.Background(), SnapshotName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return InvestmentIncomeSnapshot{}, gorm.ErrRecordNotFound
		}
		return InvestmentIncomeSnapshot{}, err
	}
	return InvestmentIncomeSnapshot{
		Name:          row.Name,
		SchemaVersion: int(row.SchemaVersion),
		Payload:       row.Payload,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func Replace(tx *gorm.DB, payload []byte) error {
	return dbutil.Queries(tx).UpsertInvestmentIncomeSnapshot(context.Background(), sqlcdb.UpsertInvestmentIncomeSnapshotParams{
		Name:          SnapshotName,
		SchemaVersion: SchemaVersion,
		Payload:       append([]byte(nil), payload...),
		UpdatedAt:     time.Now(),
	})
}
