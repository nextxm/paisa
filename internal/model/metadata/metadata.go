package metadata

import (
	"context"
	"database/sql"
	"errors"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"gorm.io/gorm"
)

// Metadata persists arbitrary key/value pairs in the database.
// Keys are unique; calling Set on an existing key upserts the value.
type Metadata struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Key   string `gorm:"uniqueIndex;not null" json:"key"`
	Value string `gorm:"not null" json:"value"`
}

// Get returns the value for the given key, or gorm.ErrRecordNotFound if absent.
func Get(db *gorm.DB, key string) (string, error) {
	val, err := dbutil.Queries(db).GetMetadata(context.Background(), key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", gorm.ErrRecordNotFound
	}
	return val, err
}

// GetOrDefault returns the stored value for key, or defaultValue when the key
// does not exist.  Any other database error is returned as-is.
func GetOrDefault(db *gorm.DB, key, defaultValue string) (string, error) {
	val, err := Get(db, key)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaultValue, nil
	}
	return val, err
}

// Set inserts or updates the value for the given key using INSERT … ON CONFLICT DO UPDATE.
func Set(db *gorm.DB, key, value string) error {
	return dbutil.Queries(db).UpsertMetadata(context.Background(), sqlcdb.UpsertMetadataParams{
		Key:   key,
		Value: value,
	})
}
