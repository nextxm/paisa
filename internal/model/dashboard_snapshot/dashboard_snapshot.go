package dashboard_snapshot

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
	// SnapshotName is the singleton dashboard snapshot row key.
	SnapshotName = "dashboard"
	// SchemaVersion tracks the snapshot payload contract persisted in SQLite.
	SchemaVersion = 2
)

// DashboardSnapshot stores the materialized /api/dashboard response payload.
type DashboardSnapshot struct {
	Name          string    `gorm:"primaryKey;not null"`
	SchemaVersion int       `gorm:"not null"`
	Payload       []byte    `gorm:"type:blob;not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (DashboardSnapshot) TableName() string {
	return "dashboard_snapshots"
}

func Get(db *gorm.DB) (DashboardSnapshot, error) {
	row, err := dbutil.Queries(db).GetDashboardSnapshot(context.Background(), SnapshotName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DashboardSnapshot{}, gorm.ErrRecordNotFound
		}
		return DashboardSnapshot{}, err
	}
	return DashboardSnapshot{
		Name:          row.Name,
		SchemaVersion: int(row.SchemaVersion),
		Payload:       row.Payload,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func Replace(tx *gorm.DB, payload []byte) error {
	return dbutil.Queries(tx).UpsertDashboardSnapshot(context.Background(), sqlcdb.UpsertDashboardSnapshotParams{
		Name:          SnapshotName,
		SchemaVersion: SchemaVersion,
		Payload:       append([]byte(nil), payload...),
		UpdatedAt:     time.Now(),
	})
}
