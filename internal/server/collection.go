package server

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type collectionDBKey struct {
	sqlDB        *sql.DB
	collectionID string
}

var (
	collectionDBMu    sync.RWMutex
	collectionDBCache = make(map[collectionDBKey]*gorm.DB)
)

// ClearCollectionDBCache closes and evicts all cached collection-scoped in-memory DBs.
func ClearCollectionDBCache() {
	collectionDBMu.Lock()
	defer collectionDBMu.Unlock()
	for k, cdb := range collectionDBCache {
		if sqlDB, err := cdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
		delete(collectionDBCache, k)
	}
}

// FindCollection looks up a configured collection by its ID.
func FindCollection(id string) (config.CollectionConfig, bool) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return config.CollectionConfig{}, false
	}
	for _, col := range config.GetConfig().Collections {
		if col.ID == trimmed {
			return col, true
		}
	}
	return config.CollectionConfig{}, false
}

// MatchAccountPattern matches an account name against a pattern supporting
// exact match, trailing '*' prefix, or filepath-style '*' wildcards.
func MatchAccountPattern(account, pattern string) bool {
	acc := strings.TrimSpace(account)
	pat := strings.TrimSpace(pattern)
	if acc == "" || pat == "" {
		return false
	}
	if pat == "*" {
		return true
	}
	if strings.HasSuffix(pat, "*") && !strings.Contains(pat[:len(pat)-1], "*") {
		prefix := pat[:len(pat)-1]
		return strings.HasPrefix(acc, prefix)
	}
	if strings.Contains(pat, "*") {
		// Replace ':' with '/' so filepath.Match treats segments uniformly
		ok, err := filepath.Match(strings.ReplaceAll(pat, ":", "/"), strings.ReplaceAll(acc, ":", "/"))
		return err == nil && ok
	}
	return acc == pat || strings.HasPrefix(acc, pat+":")
}

// CollectionMatchesAccount reports whether an account belongs to the given collection.
func CollectionMatchesAccount(col config.CollectionConfig, account string) bool {
	for _, exc := range col.ExcludeAccounts {
		if MatchAccountPattern(account, exc) {
			return false
		}
	}
	if len(col.Accounts) == 0 {
		return true
	}
	for _, inc := range col.Accounts {
		if MatchAccountPattern(account, inc) {
			return true
		}
	}
	return false
}

// resolveCollectionID extracts the requested collection ID from query or header.
func resolveCollectionID(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if q := strings.TrimSpace(c.Query("collection")); q != "" {
		return q
	}
	return strings.TrimSpace(c.GetHeader("X-Collection"))
}

// resolveCollectionDB returns a collection-scoped in-memory DB if a valid
// collection is requested, or the original db otherwise.
func resolveCollectionDB(c *gin.Context, db *gorm.DB) *gorm.DB {
	if db == nil {
		return nil
	}
	colID := resolveCollectionID(c)
	if colID == "" {
		return db
	}
	col, ok := FindCollection(colID)
	if !ok {
		return db
	}

	baseSQLDB := dbPointerKey(db)
	if baseSQLDB != nil {
		key := collectionDBKey{sqlDB: baseSQLDB, collectionID: col.ID}
		collectionDBMu.RLock()
		cached, hit := collectionDBCache[key]
		collectionDBMu.RUnlock()
		if hit && cached != nil {
			return cached
		}
	}

	scoped, err := buildCollectionScopedDB(db, col)
	if err != nil {
		log.WithError(err).WithField("collection", col.ID).Warn("Failed to build collection-scoped DB; falling back to full DB")
		return db
	}

	if baseSQLDB != nil {
		key := collectionDBKey{sqlDB: baseSQLDB, collectionID: col.ID}
		collectionDBMu.Lock()
		if existing, hit := collectionDBCache[key]; hit && existing != nil {
			collectionDBMu.Unlock()
			if sqlDB, err := scoped.DB(); err == nil {
				_ = sqlDB.Close()
			}
			return existing
		}
		collectionDBCache[key] = scoped
		collectionDBMu.Unlock()
	}

	return scoped
}

func buildCollectionScopedDB(baseDB *gorm.DB, col config.CollectionConfig) (*gorm.DB, error) {
	scoped, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	if sqlDB, err := scoped.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
	}
	if err := migration.RunMigrations(scoped); err != nil {
		return nil, err
	}

	ctx := context.Background()
	queries := dbutil.Queries(baseDB)

	allPostings, err := queries.ListAllPostingsOrdered(ctx)
	if err != nil {
		return nil, err
	}
	filtered := make([]posting.Posting, 0, len(allPostings))
	for _, row := range allPostings {
		p := posting.FromSQLCRow(row)
		if CollectionMatchesAccount(col, p.Account) {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) > 0 {
		if err := scoped.CreateInBatches(filtered, 500).Error; err != nil {
			return nil, err
		}
	}

	allPrices, err := queries.ListAllPrices(ctx)
	if err != nil {
		return nil, err
	}
	if len(allPrices) > 0 {
		prices := make([]price.Price, 0, len(allPrices))
		for _, row := range allPrices {
			prices = append(prices, price.FromSQLCRow(row))
		}
		if err := scoped.CreateInBatches(prices, 500).Error; err != nil {
			return nil, err
		}
	}

	return scoped, nil
}
