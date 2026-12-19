package server

import (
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
)

func parseSnapshotKind(raw string) snapshotKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(snapshotKindDashboard):
		return snapshotKindDashboard
	case string(snapshotKindProjection), "networth_projection":
		return snapshotKindProjection
	case string(snapshotKindInvestmentIncome), "income", "investment":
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
	}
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
		snapshotKindAlerts,
		snapshotKindDoctor,
		snapshotKindNetworth,
		snapshotKindGain,
		snapshotKindAssetsBalance,
		snapshotKindAssetsFlat,
		snapshotKindAllocation,
		snapshotKindInvestmentIncome,
		snapshotKindProjection,
		snapshotKindTaxLots,
		snapshotKindCapitalGains,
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
