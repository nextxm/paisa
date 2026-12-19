package projection_snapshot

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	// SnapshotName is the singleton projection snapshot row key.
	SnapshotName = "networth_projection"
	// SchemaVersion tracks the persisted projection-input contract.
	SchemaVersion = 2
)

// ProjectionSnapshot stores the precomputed base inputs for
// GET /api/networth/projection.
type ProjectionSnapshot struct {
	Name                string          `gorm:"primaryKey;not null"`
	SchemaVersion       int             `gorm:"not null"`
	CurrentNetworth     decimal.Decimal `gorm:"not null"`
	MonthlyContribution decimal.Decimal `gorm:"not null"`
	SavingsRate         decimal.Decimal `gorm:"not null"`
	AnnualExpenses      decimal.Decimal `gorm:"not null"`
	JournalHash         string          `gorm:"not null;default:''"`
	LastPriceSync       string          `gorm:"not null;default:''"`
	UpdatedAt           time.Time       `gorm:"not null"`
}

func (ProjectionSnapshot) TableName() string {
	return "projection_snapshots"
}

func Get(db *gorm.DB) (ProjectionSnapshot, error) {
	row, err := dbutil.Queries(db).GetProjectionSnapshot(context.Background(), SnapshotName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ProjectionSnapshot{}, gorm.ErrRecordNotFound
		}
		return ProjectionSnapshot{}, err
	}
	return ProjectionSnapshot{
		Name:                row.Name,
		SchemaVersion:       int(row.SchemaVersion),
		CurrentNetworth:     row.CurrentNetworth,
		MonthlyContribution: row.MonthlyContribution,
		SavingsRate:         row.SavingsRate,
		AnnualExpenses:      row.AnnualExpenses,
		JournalHash:         row.JournalHash,
		LastPriceSync:       row.LastPriceSync,
		UpdatedAt:           row.UpdatedAt,
	}, nil
}

func Replace(
	tx *gorm.DB,
	currentNetworth decimal.Decimal,
	monthlyContribution decimal.Decimal,
	savingsRate decimal.Decimal,
	annualExpenses decimal.Decimal,
	journalHash string,
	lastPriceSync string,
) error {
	return dbutil.Queries(tx).UpsertProjectionSnapshot(context.Background(), sqlcdb.UpsertProjectionSnapshotParams{
		Name:                SnapshotName,
		SchemaVersion:       SchemaVersion,
		CurrentNetworth:     currentNetworth,
		MonthlyContribution: monthlyContribution,
		SavingsRate:         savingsRate,
		AnnualExpenses:      annualExpenses,
		JournalHash:         journalHash,
		LastPriceSync:       lastPriceSync,
		UpdatedAt:           time.Now(),
	})
}
