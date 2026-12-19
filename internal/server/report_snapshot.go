package server

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/report_snapshot"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/server/liabilities"
	"github.com/ananthakumaran/paisa/internal/utils"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

const (
	networthSnapshotName          = "networth"
	networthSnapshotSchemaVersion = 1

	gainSnapshotName          = "gain"
	gainSnapshotSchemaVersion = 1

	allocationSnapshotName          = "allocation"
	allocationSnapshotSchemaVersion = 1

	alertsSnapshotName          = "alerts"
	alertsSnapshotSchemaVersion = 1

	assetsBalanceSnapshotName          = "assets_balance"
	assetsBalanceSnapshotSchemaVersion = 1

	assetsFlatSnapshotName          = "assets_balance_flat"
	assetsFlatSnapshotSchemaVersion = 1

	doctorSnapshotName          = "doctor"
	doctorSnapshotSchemaVersion = 1

	taxLotsSnapshotName          = "tax_lots"
	taxLotsSnapshotSchemaVersion = 1

	capitalGainsSnapshotName          = "capital_gains"
	capitalGainsSnapshotSchemaVersion = 1

	liabilitiesIntSnapshotName          = "liabilities_interest"
	liabilitiesIntSnapshotSchemaVersion = 1

	liabilitiesBalSnapshotName          = "liabilities_balance"
	liabilitiesBalSnapshotSchemaVersion = 1

	investmentSnapshotName          = "investment"
	investmentSnapshotSchemaVersion = 1

	expenseSnapshotName          = "expense"
	expenseSnapshotSchemaVersion = 1
)

func RefreshNetworthSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetNetworth(db, ""))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, networthSnapshotName, networthSnapshotSchemaVersion, payload)
	})
}

func RefreshGainSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetGain(db))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, gainSnapshotName, gainSnapshotSchemaVersion, payload)
	})
}

func RefreshAllocationSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetAllocation(db))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, allocationSnapshotName, allocationSnapshotSchemaVersion, payload)
	})
}

func RefreshAlertsSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetAlertsAsOf(db, time.Time{}))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, alertsSnapshotName, alertsSnapshotSchemaVersion, payload)
	})
}

func getAlertsSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindAlerts, alertsSnapshotName, alertsSnapshotSchemaVersion)
}

func RefreshAssetsBalanceSnapshot(db *gorm.DB, flat bool) error {
	payload, err := json.Marshal(assets.GetBalanceByMode(db, "", flat))
	if err != nil {
		return err
	}
	name := assetsBalanceSnapshotName
	ver := assetsBalanceSnapshotSchemaVersion
	if flat {
		name = assetsFlatSnapshotName
		ver = assetsFlatSnapshotSchemaVersion
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, name, ver, payload)
	})
}

func getAssetsBalanceSnapshotPayload(db *gorm.DB, flat bool) ([]byte, bool) {
	if flat {
		return getReportSnapshotPayload(db, snapshotKindAssetsFlat, assetsFlatSnapshotName, assetsFlatSnapshotSchemaVersion)
	}
	return getReportSnapshotPayload(db, snapshotKindAssetsBalance, assetsBalanceSnapshotName, assetsBalanceSnapshotSchemaVersion)
}

func RefreshDoctorSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetUnifiedFindings(db))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, doctorSnapshotName, doctorSnapshotSchemaVersion, payload)
	})
}

func getDoctorSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindDoctor, doctorSnapshotName, doctorSnapshotSchemaVersion)
}

func RefreshTaxLotsSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetTaxLots(db, "", "", utils.ToDate(utils.Now())))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, taxLotsSnapshotName, taxLotsSnapshotSchemaVersion, payload)
	})
}

func getTaxLotsSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindTaxLots, taxLotsSnapshotName, taxLotsSnapshotSchemaVersion)
}

func RefreshCapitalGainsSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetCapitalGainsAsOf(db, "", utils.ToDate(utils.Now())))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, capitalGainsSnapshotName, capitalGainsSnapshotSchemaVersion, payload)
	})
}

func getCapitalGainsSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindCapitalGains, capitalGainsSnapshotName, capitalGainsSnapshotSchemaVersion)
}

func RefreshLiabilitiesInterestSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(liabilities.GetInterest(db))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, liabilitiesIntSnapshotName, liabilitiesIntSnapshotSchemaVersion, payload)
	})
}

func getLiabilitiesInterestSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindLiabilitiesInt, liabilitiesIntSnapshotName, liabilitiesIntSnapshotSchemaVersion)
}

func RefreshLiabilitiesBalanceSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(liabilities.GetBalance(db))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, liabilitiesBalSnapshotName, liabilitiesBalSnapshotSchemaVersion, payload)
	})
}

func getLiabilitiesBalanceSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindLiabilitiesBal, liabilitiesBalSnapshotName, liabilitiesBalSnapshotSchemaVersion)
}

func RefreshInvestmentSnapshot(db *gorm.DB) error {
	payload, err := json.Marshal(GetInvestment(db, ""))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, investmentSnapshotName, investmentSnapshotSchemaVersion, payload)
	})
}

func getInvestmentSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindInvestment, investmentSnapshotName, investmentSnapshotSchemaVersion)
}

func RefreshExpenseSnapshot(db *gorm.DB) error {
	asOf := utils.ToDate(utils.Now())
	payload, err := json.Marshal(GetExpenseAsOfWithTag(db, parseYearsParam(""), parseUntilYearParamWithDefault("", asOf.Year()), "", asOf, ""))
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return report_snapshot.Replace(tx, expenseSnapshotName, expenseSnapshotSchemaVersion, payload)
	})
}

func getExpenseSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindExpense, expenseSnapshotName, expenseSnapshotSchemaVersion)
}

func getNetworthSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindNetworth, networthSnapshotName, networthSnapshotSchemaVersion)
}

func getGainSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindGain, gainSnapshotName, gainSnapshotSchemaVersion)
}

func getAllocationSnapshotPayload(db *gorm.DB) ([]byte, bool) {
	return getReportSnapshotPayload(db, snapshotKindAllocation, allocationSnapshotName, allocationSnapshotSchemaVersion)
}

func isValidReportSnapshot(snapshot report_snapshot.ReportSnapshot, schemaVersion int) bool {
	return snapshot.SchemaVersion == schemaVersion && len(snapshot.Payload) > 0 && json.Valid(snapshot.Payload)
}

func getReportSnapshotPayload(db *gorm.DB, kind snapshotKind, name string, schemaVersion int) ([]byte, bool) {
	if cached, ok := getSnapshotMemCache(db, kind); ok {
		return cached, true
	}
	if err := ensureSnapshotFresh(db, kind); err != nil {
		log.WithError(err).WithField("snapshot", name).Warn("Failed to refresh report snapshot; falling back to live query path")
		return nil, false
	}

	snapshot, err := report_snapshot.Get(db, name)
	if err == nil && isValidReportSnapshot(snapshot, schemaVersion) {
		setSnapshotMemCache(db, kind, snapshot.Payload)
		return snapshot.Payload, true
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		log.WithError(err).WithField("snapshot", name).Warn("Failed to load report snapshot; falling back to live query path")
		return nil, false
	}

	// Populate on miss (or schema mismatch / invalid payload) so repeat reads
	// are O(1) even before the next sync.
	if mu := snapshotLock(kind); mu != nil {
		mu.Lock()
		defer mu.Unlock()
	}
	if latest, latestErr := report_snapshot.Get(db, name); latestErr == nil && isValidReportSnapshot(latest, schemaVersion) {
		return latest.Payload, true
	}
	if refreshErr := refreshSnapshotByKind(db, kind); refreshErr != nil {
		log.WithError(refreshErr).WithField("snapshot", name).Warn("Failed to populate report snapshot on miss; falling back to live query path")
		return nil, false
	}
	snapshot, err = report_snapshot.Get(db, name)
	if err != nil || !isValidReportSnapshot(snapshot, schemaVersion) {
		return nil, false
	}
	return snapshot.Payload, true
}
