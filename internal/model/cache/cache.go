package cache

import (
	"context"
	"fmt"
	"sync"
	"time"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/kelindar/binary"
	"github.com/mitchellh/hashstructure/v2"
	"gorm.io/gorm"
)

type Cache struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	HashKey   string    `gorm:"uniqueIndex" json:"hash_key"`
	Value     []byte    `gorm:"type:BLOB" json:"item"`
}

func DeleteExpired(db *gorm.DB) error {
	return dbutil.Queries(db).DeleteExpiredCaches(context.Background(), dbutil.NullTime(time.Now()))
}

var (
	gcMu                   sync.Mutex
	lastGarbageCollectedAt time.Time
)

func maybeCollectExpired(db *gorm.DB) {
	now := time.Now()
	gcMu.Lock()
	shouldRun := lastGarbageCollectedAt.IsZero() || now.Sub(lastGarbageCollectedAt) > 24*time.Hour
	if shouldRun {
		lastGarbageCollectedAt = now
	}
	gcMu.Unlock()

	if shouldRun {
		_ = DeleteExpired(db)
	}
}

func Lookup[I any, K any](db *gorm.DB, key K, fallback func() I) I {
	var item I

	maybeCollectExpired(db)

	ctx := context.Background()
	q := dbutil.Queries(db)
	hash, err := hashstructure.Hash(key, hashstructure.FormatV2, nil)
	hashKey := fmt.Sprintf("%d", hash)
	if err == nil {
		row, err := q.GetCacheByHashKey(ctx, dbutil.NullString(hashKey))
		if err == nil && row.ExpiresAt.Valid && time.Now().Before(row.ExpiresAt.Time) {
			if err := binary.Unmarshal(row.Value, &item); err == nil {
				return item
			}
		}
	}

	item = fallback()
	bytes, err := binary.Marshal(item)
	if err == nil {
		_ = q.UpsertCache(ctx, sqlcdb.UpsertCacheParams{
			ExpiresAt: dbutil.NullTime(time.Now().Add(365 * 24 * time.Hour)),
			HashKey:   dbutil.NullString(hashKey),
			Value:     bytes,
		})
	}
	return item
}
