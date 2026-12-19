package report_snapshot

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

// ReportSnapshot stores a materialized JSON response payload keyed by report name.
type ReportSnapshot struct {
	Name          string    `gorm:"primaryKey;not null"`
	SchemaVersion int       `gorm:"not null"`
	Payload       []byte    `gorm:"type:blob;not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (ReportSnapshot) TableName() string {
	return "report_snapshots"
}

func Get(db *gorm.DB, name string) (ReportSnapshot, error) {
	row, err := dbutil.Queries(db).GetReportSnapshot(context.Background(), name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReportSnapshot{}, gorm.ErrRecordNotFound
		}
		return ReportSnapshot{}, err
	}
	return ReportSnapshot{
		Name:          row.Name,
		SchemaVersion: int(row.SchemaVersion),
		Payload:       row.Payload,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func Replace(tx *gorm.DB, name string, schemaVersion int, payload []byte) error {
	return dbutil.Queries(tx).UpsertReportSnapshot(context.Background(), sqlcdb.UpsertReportSnapshotParams{
		Name:          name,
		SchemaVersion: int64(schemaVersion),
		Payload:       append([]byte(nil), payload...),
		UpdatedAt:     time.Now(),
	})
}
