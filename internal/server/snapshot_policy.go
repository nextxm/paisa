package server

import (
	"database/sql"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/utils"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type snapshotKind string

var snapshotRefreshLocks = map[snapshotKind]*sync.Mutex{
	snapshotKindDashboard:        {},
	snapshotKindProjection:       {},
	snapshotKindInvestmentIncome: {},
	snapshotKindNetworth:         {},
	snapshotKindGain:             {},
	snapshotKindAllocation:       {},
	snapshotKindAlerts:           {},
	snapshotKindAssetsBalance:    {},
	snapshotKindAssetsFlat:       {},
	snapshotKindDoctor:           {},
	snapshotKindTaxLots:          {},
	snapshotKindCapitalGains:     {},
	snapshotKindLiabilitiesInt:   {},
	snapshotKindLiabilitiesBal:   {},
	snapshotKindInvestment:       {},
	snapshotKindExpense:          {},
}

type snapshotMemKey struct {
	sqlDB *sql.DB
	kind  snapshotKind
}

type snapshotMemEntry struct {
	date    string
	payload []byte
}

var (
	snapshotMemMu    sync.RWMutex
	snapshotMemCache = make(map[snapshotMemKey]snapshotMemEntry)
)

func dbPointerKey(db *gorm.DB) *sql.DB {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil
	}
	return sqlDB
}

func getSnapshotMemCache(db *gorm.DB, kind snapshotKind) ([]byte, bool) {
	sqlDB := dbPointerKey(db)
	if sqlDB == nil {
		return nil, false
	}
	today := utils.Now().Format("2006-01-02")
	snapshotMemMu.RLock()
	entry, ok := snapshotMemCache[snapshotMemKey{sqlDB: sqlDB, kind: kind}]
	snapshotMemMu.RUnlock()
	if !ok || entry.date != today || len(entry.payload) == 0 {
		return nil, false
	}
	return entry.payload, true
}

func setSnapshotMemCache(db *gorm.DB, kind snapshotKind, payload []byte) {
	sqlDB := dbPointerKey(db)
	if sqlDB == nil || len(payload) == 0 {
		return
	}
	today := utils.Now().Format("2006-01-02")
	snapshotMemMu.Lock()
	snapshotMemCache[snapshotMemKey{sqlDB: sqlDB, kind: kind}] = snapshotMemEntry{
		date:    today,
		payload: payload,
	}
	snapshotMemMu.Unlock()
}

func invalidateSnapshotMemCache(db *gorm.DB, kind snapshotKind) {
	sqlDB := dbPointerKey(db)
	if sqlDB == nil {
		return
	}
	snapshotMemMu.Lock()
	delete(snapshotMemCache, snapshotMemKey{sqlDB: sqlDB, kind: kind})
	snapshotMemMu.Unlock()
}

func invalidateAllSnapshotMemCache(db *gorm.DB) {
	sqlDB := dbPointerKey(db)
	if sqlDB == nil {
		return
	}
	snapshotMemMu.Lock()
	for k := range snapshotMemCache {
		if k.sqlDB == sqlDB {
			delete(snapshotMemCache, k)
		}
	}
	snapshotMemMu.Unlock()
}

func snapshotLock(kind snapshotKind) *sync.Mutex {
	if mu, ok := snapshotRefreshLocks[kind]; ok {
		return mu
	}
	return nil
}

const (
	snapshotKindDashboard        snapshotKind = "dashboard"
	snapshotKindProjection       snapshotKind = "projection"
	snapshotKindInvestmentIncome snapshotKind = "investment_income"
	snapshotKindNetworth         snapshotKind = "networth"
	snapshotKindGain             snapshotKind = "gain"
	snapshotKindAllocation       snapshotKind = "allocation"
	snapshotKindAlerts           snapshotKind = "alerts"
	snapshotKindAssetsBalance    snapshotKind = "assets_balance"
	snapshotKindAssetsFlat       snapshotKind = "assets_balance_flat"
	snapshotKindDoctor           snapshotKind = "doctor"
	snapshotKindTaxLots          snapshotKind = "tax_lots"
	snapshotKindCapitalGains     snapshotKind = "capital_gains"
	snapshotKindLiabilitiesInt   snapshotKind = "liabilities_interest"
	snapshotKindLiabilitiesBal   snapshotKind = "liabilities_balance"
	snapshotKindInvestment       snapshotKind = "investment"
	snapshotKindExpense          snapshotKind = "expense"
)

const (
	dashboardSnapshotDirtyKey        = "snapshot_dirty_dashboard"
	projectionSnapshotDirtyKey       = "snapshot_dirty_projection"
	investmentIncomeSnapshotDirtyKey = "snapshot_dirty_investment_income"
	networthSnapshotDirtyKey         = "snapshot_dirty_networth"
	gainSnapshotDirtyKey             = "snapshot_dirty_gain"
	allocationSnapshotDirtyKey       = "snapshot_dirty_allocation"
	alertsSnapshotDirtyKey           = "snapshot_dirty_alerts"
	assetsBalanceSnapshotDirtyKey    = "snapshot_dirty_assets_balance"
	assetsFlatSnapshotDirtyKey       = "snapshot_dirty_assets_balance_flat"
	doctorSnapshotDirtyKey           = "snapshot_dirty_doctor"
	taxLotsSnapshotDirtyKey          = "snapshot_dirty_tax_lots"
	capitalGainsSnapshotDirtyKey     = "snapshot_dirty_capital_gains"
	liabilitiesIntSnapshotDirtyKey   = "snapshot_dirty_liabilities_interest"
	liabilitiesBalSnapshotDirtyKey   = "snapshot_dirty_liabilities_balance"
	investmentSnapshotDirtyKey       = "snapshot_dirty_investment"
	expenseSnapshotDirtyKey          = "snapshot_dirty_expense"
)

func parseSnapshotKind(raw string) snapshotKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(snapshotKindDashboard):
		return snapshotKindDashboard
	case string(snapshotKindProjection), "networth_projection":
		return snapshotKindProjection
	case string(snapshotKindInvestmentIncome), "income":
		return snapshotKindInvestmentIncome
	case string(snapshotKindNetworth):
		return snapshotKindNetworth
	case string(snapshotKindGain):
		return snapshotKindGain
	case string(snapshotKindAllocation):
		return snapshotKindAllocation
	case string(snapshotKindAlerts):
		return snapshotKindAlerts
	case string(snapshotKindAssetsBalance), "assets":
		return snapshotKindAssetsBalance
	case string(snapshotKindAssetsFlat):
		return snapshotKindAssetsFlat
	case string(snapshotKindDoctor):
		return snapshotKindDoctor
	case string(snapshotKindTaxLots):
		return snapshotKindTaxLots
	case string(snapshotKindCapitalGains):
		return snapshotKindCapitalGains
	case string(snapshotKindLiabilitiesInt):
		return snapshotKindLiabilitiesInt
	case string(snapshotKindLiabilitiesBal):
		return snapshotKindLiabilitiesBal
	case string(snapshotKindInvestment):
		return snapshotKindInvestment
	case string(snapshotKindExpense):
		return snapshotKindExpense
	default:
		return ""
	}
}

func snapshotDirtyKey(kind snapshotKind) string {
	switch kind {
	case snapshotKindDashboard:
		return dashboardSnapshotDirtyKey
	case snapshotKindProjection:
		return projectionSnapshotDirtyKey
	case snapshotKindInvestmentIncome:
		return investmentIncomeSnapshotDirtyKey
	case snapshotKindNetworth:
		return networthSnapshotDirtyKey
	case snapshotKindGain:
		return gainSnapshotDirtyKey
	case snapshotKindAllocation:
		return allocationSnapshotDirtyKey
	case snapshotKindAlerts:
		return alertsSnapshotDirtyKey
	case snapshotKindAssetsBalance:
		return assetsBalanceSnapshotDirtyKey
	case snapshotKindAssetsFlat:
		return assetsFlatSnapshotDirtyKey
	case snapshotKindDoctor:
		return doctorSnapshotDirtyKey
	case snapshotKindTaxLots:
		return taxLotsSnapshotDirtyKey
	case snapshotKindCapitalGains:
		return capitalGainsSnapshotDirtyKey
	case snapshotKindLiabilitiesInt:
		return liabilitiesIntSnapshotDirtyKey
	case snapshotKindLiabilitiesBal:
		return liabilitiesBalSnapshotDirtyKey
	case snapshotKindInvestment:
		return investmentSnapshotDirtyKey
	case snapshotKindExpense:
		return expenseSnapshotDirtyKey
	default:
		return ""
	}
}

func snapshotDateKey(kind snapshotKind) string {
	return "snapshot_date_" + string(kind)
}

func setSnapshotDirty(db *gorm.DB, kind snapshotKind, dirty bool) error {
	key := snapshotDirtyKey(kind)
	if key == "" {
		return nil
	}
	value := "false"
	if dirty {
		value = "true"
		invalidateSnapshotMemCache(db, kind)
	} else {
		_ = metadata.Set(db, snapshotDateKey(kind), utils.Now().Format("2006-01-02"))
	}
	return metadata.Set(db, key, value)
}

func isSnapshotDirty(db *gorm.DB, kind snapshotKind) bool {
	key := snapshotDirtyKey(kind)
	if key == "" {
		return false
	}
	value, err := metadata.GetOrDefault(db, key, "false")
	if err != nil {
		log.WithError(err).WithField("snapshot", kind).Warn("snapshot: failed reading dirty marker")
		return false
	}
	if strings.EqualFold(value, "true") {
		return true
	}
	// Roll over snapshots automatically when the calendar date changes.
	dateVal, err := metadata.GetOrDefault(db, snapshotDateKey(kind), "")
	if err != nil || dateVal == "" {
		return false
	}
	return dateVal != utils.Now().Format("2006-01-02")
}

func markAllSnapshotsDirty(db *gorm.DB) error {
	kinds := []snapshotKind{
		snapshotKindDashboard,
		snapshotKindProjection,
		snapshotKindInvestmentIncome,
		snapshotKindNetworth,
		snapshotKindGain,
		snapshotKindAllocation,
		snapshotKindAlerts,
		snapshotKindAssetsBalance,
		snapshotKindAssetsFlat,
		snapshotKindDoctor,
		snapshotKindTaxLots,
		snapshotKindCapitalGains,
		snapshotKindLiabilitiesInt,
		snapshotKindLiabilitiesBal,
		snapshotKindInvestment,
		snapshotKindExpense,
	}
	invalidateAllSnapshotMemCache(db)
	ClearCollectionDBCache()
	return db.Transaction(func(tx *gorm.DB) error {
		for _, kind := range kinds {
			if err := setSnapshotDirty(tx, kind, true); err != nil {
				return err
			}
		}
		return nil
	})
}

func refreshSnapshotByKind(db *gorm.DB, kind snapshotKind) error {
	start := time.Now()
	var err error
	switch kind {
	case snapshotKindDashboard:
		err = RefreshDashboardSnapshot(db)
	case snapshotKindProjection:
		err = RefreshNetworthProjectionSnapshot(db)
	case snapshotKindInvestmentIncome:
		err = RefreshInvestmentIncomeSnapshot(db)
	case snapshotKindNetworth:
		err = RefreshNetworthSnapshot(db)
	case snapshotKindGain:
		err = RefreshGainSnapshot(db)
	case snapshotKindAllocation:
		err = RefreshAllocationSnapshot(db)
	case snapshotKindAlerts:
		err = RefreshAlertsSnapshot(db)
	case snapshotKindAssetsBalance:
		err = RefreshAssetsBalanceSnapshot(db, false)
	case snapshotKindAssetsFlat:
		err = RefreshAssetsBalanceSnapshot(db, true)
	case snapshotKindDoctor:
		err = RefreshDoctorSnapshot(db)
	case snapshotKindTaxLots:
		err = RefreshTaxLotsSnapshot(db)
	case snapshotKindCapitalGains:
		err = RefreshCapitalGainsSnapshot(db)
	case snapshotKindLiabilitiesInt:
		err = RefreshLiabilitiesInterestSnapshot(db)
	case snapshotKindLiabilitiesBal:
		err = RefreshLiabilitiesBalanceSnapshot(db)
	case snapshotKindInvestment:
		err = RefreshInvestmentSnapshot(db)
	case snapshotKindExpense:
		err = RefreshExpenseSnapshot(db)
	default:
		return nil
	}
	recordSnapshotRefreshMetric(kind, time.Since(start), err)
	if err != nil {
		return err
	}
	return setSnapshotDirty(db, kind, false)
}

func ensureSnapshotFresh(db *gorm.DB, kind snapshotKind) error {
	if !isSnapshotDirty(db, kind) {
		return nil
	}
	if mu := snapshotLock(kind); mu != nil {
		mu.Lock()
		defer mu.Unlock()
	}
	if !isSnapshotDirty(db, kind) {
		return nil
	}
	return refreshSnapshotByKind(db, kind)
}

// warmRemainingSnapshots refreshes all dirty snapshots (except `skip`, which
// was already refreshed synchronously) so subsequent page loads hit warm
// snapshots instead of computing on the request path.
func warmRemainingSnapshots(db *gorm.DB, skip snapshotKind) {
	order := []snapshotKind{
		snapshotKindDashboard,
		snapshotKindDoctor,
		snapshotKindCapitalGains,
		snapshotKindInvestmentIncome,
		snapshotKindTaxLots,
		snapshotKindAssetsBalance,
		snapshotKindAssetsFlat,
		snapshotKindNetworth,
		snapshotKindProjection,
		snapshotKindAllocation,
		snapshotKindGain,
		snapshotKindInvestment,
		snapshotKindExpense,
		snapshotKindLiabilitiesBal,
		snapshotKindLiabilitiesInt,
		snapshotKindAlerts,
	}
	for _, kind := range order {
		if kind == skip {
			continue
		}
		if err := ensureSnapshotFresh(db, kind); err != nil {
			log.WithError(err).WithField("snapshot", kind).Warn("Background snapshot warm-up failed")
		}
	}
}
