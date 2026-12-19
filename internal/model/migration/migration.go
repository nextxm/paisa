package migration

import (
	"fmt"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/account_balance"
	"github.com/ananthakumaran/paisa/internal/model/account_note"
	"github.com/ananthakumaran/paisa/internal/model/account_reconciliation"
	"github.com/ananthakumaran/paisa/internal/model/cache"
	"github.com/ananthakumaran/paisa/internal/model/cii"
	"github.com/ananthakumaran/paisa/internal/model/dashboard_snapshot"
	"github.com/ananthakumaran/paisa/internal/model/duplicate_suppression"
	"github.com/ananthakumaran/paisa/internal/model/finding_dismissal"
	"github.com/ananthakumaran/paisa/internal/model/import_preset"
	"github.com/ananthakumaran/paisa/internal/model/import_rule"
	"github.com/ananthakumaran/paisa/internal/model/investment_income_snapshot"
	"github.com/ananthakumaran/paisa/internal/model/job"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/monthly_account_balance"
	mutualfundModel "github.com/ananthakumaran/paisa/internal/model/mutualfund/scheme"
	npsModel "github.com/ananthakumaran/paisa/internal/model/nps/scheme"
	"github.com/ananthakumaran/paisa/internal/model/portfolio"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/posting_tag"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/model/projection_snapshot"
	"github.com/ananthakumaran/paisa/internal/model/report_snapshot"
	"github.com/ananthakumaran/paisa/internal/model/session"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// SchemaVersion records an applied migration version in the database.
type SchemaVersion struct {
	Version   int       `gorm:"primaryKey"`
	AppliedAt time.Time `gorm:"not null"`
}

type migrationFn func(db *gorm.DB) error

type step struct {
	Version int
	Apply   migrationFn
}

// steps is the ordered list of all database migrations.
var steps = []step{
	{Version: 1, Apply: v1Baseline},
	{Version: 2, Apply: v2AddQuoteCommodity},
	{Version: 3, Apply: v3AddMetadata},
	{Version: 4, Apply: v4AddAccountNotes},
	{Version: 5, Apply: v5AddImportPresets},
	{Version: 6, Apply: v6AddAccountReconciliation},
	{Version: 7, Apply: v7AddAccountBalances},
	{Version: 8, Apply: v8AddParserTrainingLog},
	{Version: 9, Apply: v9AddPostingTransactionHash},
	{Version: 10, Apply: v10AddDashboardSnapshots},
	{Version: 11, Apply: v11AddProjectionSnapshots},
	{Version: 12, Apply: v12AddPostingReadIndexes},
	{Version: 13, Apply: v13AddInvestmentIncomeSnapshots},
	{Version: 14, Apply: v14AddProjectionSnapshotSyncMetadata},
	{Version: 15, Apply: v15AddPostingOriginalAmount},
	{Version: 16, Apply: v16AddPersistentJobs},
	{Version: 17, Apply: v17AddDuplicateSuppressions},
	{Version: 18, Apply: v18AddFindingDismissals},
	{Version: 19, Apply: v19AddImportRules},
	{Version: 20, Apply: v20AddCacheHashKeyUniqueIndex},
	{Version: 21, Apply: v21AddMonthlyAccountBalances},
	{Version: 22, Apply: v22AddReportSnapshots},
	{Version: 23, Apply: v23AddPostingAttributes},
	{Version: 24, Apply: v24AddPostingNumericColumns},
}

// v1Baseline is the initial migration that creates all tables for existing models.
func v1Baseline(db *gorm.DB) error {
	return db.AutoMigrate(
		&npsModel.Scheme{},
		&mutualfundModel.Scheme{},
		&posting.Posting{},
		&price.Price{},
		&portfolio.Portfolio{},
		&cii.CII{},
		&cache.Cache{},
		&session.Session{},
	)
}

// v2AddQuoteCommodity adds the quote_commodity and source columns to the prices
// table, backfills existing rows with the configured default currency, and
// creates indexes for efficient pair-aware lookups.
func v2AddQuoteCommodity(db *gorm.DB) error {
	// AutoMigrate adds the new columns to any existing prices table; for a
	// fresh install the table was already created with all columns by v1.
	if err := db.AutoMigrate(&price.Price{}); err != nil {
		return fmt.Errorf("v2: AutoMigrate prices failed: %w", err)
	}

	// Determine the default currency for the backfill.
	dc := config.DefaultCurrency()
	if dc == "" {
		dc = "INR"
	}

	// Backfill existing rows that pre-date this migration (quote_commodity = '' or NULL).
	if err := db.Exec(
		"UPDATE prices SET quote_commodity = ? WHERE quote_commodity IS NULL OR quote_commodity = ''", dc,
	).Error; err != nil {
		return fmt.Errorf("v2: backfill quote_commodity failed: %w", err)
	}

	// Index on commodity_name for fast per-commodity history queries.
	if err := db.Exec(
		"CREATE INDEX IF NOT EXISTS idx_prices_commodity_name ON prices(commodity_name)",
	).Error; err != nil {
		return fmt.Errorf("v2: create idx_prices_commodity_name failed: %w", err)
	}

	// Index on quote_commodity for pair-aware queries.
	if err := db.Exec(
		"CREATE INDEX IF NOT EXISTS idx_prices_quote_commodity ON prices(quote_commodity)",
	).Error; err != nil {
		return fmt.Errorf("v2: create idx_prices_quote_commodity failed: %w", err)
	}

	// Unique index enforces no duplicate prices per (commodity_type, date, base, quote) tuple.
	if err := db.Exec(
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_prices_type_date_base_quote " +
			"ON prices(commodity_type, date, commodity_name, quote_commodity)",
	).Error; err != nil {
		return fmt.Errorf("v2: create idx_prices_type_date_base_quote failed: %w", err)
	}

	return nil
}

// v3AddMetadata creates the metadata key/value table with a unique index on key.
func v3AddMetadata(db *gorm.DB) error {
	if err := db.AutoMigrate(&metadata.Metadata{}); err != nil {
		return fmt.Errorf("v3: AutoMigrate metadata failed: %w", err)
	}
	return nil
}

// v4AddAccountNotes creates the account_notes table for per-account user notes.
func v4AddAccountNotes(db *gorm.DB) error {
	if err := db.AutoMigrate(&account_note.AccountNote{}); err != nil {
		return fmt.Errorf("v4: AutoMigrate account_notes failed: %w", err)
	}
	return nil
}

// v5AddImportPresets creates the import_presets table for reusable import mappings.
func v5AddImportPresets(db *gorm.DB) error {
	if err := db.AutoMigrate(&import_preset.Preset{}); err != nil {
		return fmt.Errorf("v5: AutoMigrate import_presets failed: %w", err)
	}
	return nil
}

// v6AddAccountReconciliation creates the account_reconciliation table for per-account reconciliation metadata.
func v6AddAccountReconciliation(db *gorm.DB) error {
	if err := db.AutoMigrate(&account_reconciliation.AccountReconciliation{}); err != nil {
		return fmt.Errorf("v6: AutoMigrate account_reconciliation failed: %w", err)
	}
	return nil
}

// v7AddAccountBalances creates the account_balances materialized-summary table that
// stores pre-computed per-(account, commodity) balance totals refreshed on every sync.
func v7AddAccountBalances(db *gorm.DB) error {
	if err := db.AutoMigrate(&account_balance.AccountBalance{}); err != nil {
		return fmt.Errorf("v7: AutoMigrate account_balances failed: %w", err)
	}
	return nil
}

// v8AddParserTrainingLog creates parser_training_log table for NL parser learning data.
func v8AddParserTrainingLog(db *gorm.DB) error {
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS parser_training_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at DATETIME,
		input_text TEXT,
		predicted_date DATETIME,
		predicted_amount TEXT,
		predicted_currency TEXT,
		predicted_payee TEXT,
		predicted_from_account TEXT,
		predicted_to_account TEXT,
		predicted_direction TEXT,
		confidence_date REAL,
		confidence_amount REAL,
		confidence_currency REAL,
		confidence_payee REAL,
		confidence_from_account REAL,
		confidence_to_account REAL,
		confidence_direction REAL,
		confidence_overall REAL,
		actual_date DATETIME,
		actual_amount TEXT,
		actual_currency TEXT,
		actual_payee TEXT,
		actual_from_account TEXT,
		actual_to_account TEXT,
		actual_direction TEXT,
		user_corrected NUMERIC,
		correction_notes TEXT,
		suggestions_shown INTEGER,
		suggestion_used INTEGER,
		time_to_confirm INTEGER
	)`).Error; err != nil {
		return fmt.Errorf("v8: create parser_training_log table failed: %w", err)
	}

	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_parser_training_log_created_at ON parser_training_log(created_at)`).Error; err != nil {
		return fmt.Errorf("v8: create idx_parser_training_log_created_at failed: %w", err)
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_parser_training_log_user_corrected ON parser_training_log(user_corrected)`).Error; err != nil {
		return fmt.Errorf("v8: create idx_parser_training_log_user_corrected failed: %w", err)
	}
	return nil
}

// v9AddPostingTransactionHash adds the transaction_hash column to the postings
// table and a covering index to support efficient DeltaUpsert lookups.
// Existing rows are backfilled with an empty string; the next sync will
// recompute and populate the correct hash, causing a one-time full re-insert.
func v9AddPostingTransactionHash(db *gorm.DB) error {
	if err := db.AutoMigrate(&posting.Posting{}); err != nil {
		return fmt.Errorf("v9: AutoMigrate postings failed: %w", err)
	}
	// Index on (transaction_id, transaction_hash) to support the lightweight
	// SELECT DISTINCT projection used by DeltaUpsert.
	if err := db.Exec(
		"CREATE INDEX IF NOT EXISTS idx_postings_txn_hash ON postings(transaction_id, transaction_hash)",
	).Error; err != nil {
		return fmt.Errorf("v9: create idx_postings_txn_hash failed: %w", err)
	}
	return nil
}

// v10AddDashboardSnapshots creates the dashboard_snapshots materialized-read
// model table that stores the pre-rendered /api/dashboard response payload.
func v10AddDashboardSnapshots(db *gorm.DB) error {
	if err := db.AutoMigrate(&dashboard_snapshot.DashboardSnapshot{}); err != nil {
		return fmt.Errorf("v10: AutoMigrate dashboard_snapshots failed: %w", err)
	}
	return nil
}

// v11AddProjectionSnapshots creates the projection_snapshots materialized-read
// model table that stores the precomputed /api/networth/projection base inputs.
func v11AddProjectionSnapshots(db *gorm.DB) error {
	if err := db.AutoMigrate(&projection_snapshot.ProjectionSnapshot{}); err != nil {
		return fmt.Errorf("v11: AutoMigrate projection_snapshots failed: %w", err)
	}
	return nil
}

// v12AddPostingReadIndexes adds composite indexes to accelerate long-history
// dashboard/projection query patterns that filter by forecast/date/account.
func v12AddPostingReadIndexes(db *gorm.DB) error {
	// Supports forecast + date-range scans used by UntilToday/LastNMonths paths.
	if err := db.Exec(
		"CREATE INDEX IF NOT EXISTS idx_postings_forecast_date ON postings(forecast, date)",
	).Error; err != nil {
		return fmt.Errorf("v12: create idx_postings_forecast_date failed: %w", err)
	}
	// Supports forecast + account-prefix + date-range scans used by projection
	// derivation and other account-scoped dashboard computations.
	if err := db.Exec(
		"CREATE INDEX IF NOT EXISTS idx_postings_forecast_account_date ON postings(forecast, account, date)",
	).Error; err != nil {
		return fmt.Errorf("v12: create idx_postings_forecast_account_date failed: %w", err)
	}
	return nil
}

// v13AddInvestmentIncomeSnapshots creates the investment_income_snapshots materialized-read
// model table that stores the pre-rendered /api/income/investment response payload.
func v13AddInvestmentIncomeSnapshots(db *gorm.DB) error {
	if err := db.AutoMigrate(&investment_income_snapshot.InvestmentIncomeSnapshot{}); err != nil {
		return fmt.Errorf("v13: AutoMigrate investment_income_snapshots failed: %w", err)
	}
	return nil
}

// v14AddProjectionSnapshotSyncMetadata adds journal_hash and last_price_sync columns
// to the projection_snapshots table to support conditional sync-state evaluation.
func v14AddProjectionSnapshotSyncMetadata(db *gorm.DB) error {
	if err := db.AutoMigrate(&projection_snapshot.ProjectionSnapshot{}); err != nil {
		return fmt.Errorf("v14: AutoMigrate projection_snapshots failed: %w", err)
	}
	return nil
}

// v15AddPostingOriginalAmount adds the original_amount column to the postings table.
func v15AddPostingOriginalAmount(db *gorm.DB) error {
	if err := db.AutoMigrate(&posting.Posting{}); err != nil {
		return fmt.Errorf("v15: AutoMigrate postings failed: %w", err)
	}
	if err := db.Exec(
		"UPDATE postings SET original_amount = quantity WHERE original_amount IS NULL OR original_amount = ''",
	).Error; err != nil {
		return fmt.Errorf("v15: backfill original_amount failed: %w", err)
	}
	return nil
}

// v16AddPersistentJobs creates the jobs table used by the persistent worker queue.
func v16AddPersistentJobs(db *gorm.DB) error {
	if err := db.AutoMigrate(&job.Job{}); err != nil {
		return fmt.Errorf("v16: AutoMigrate jobs failed: %w", err)
	}
	return nil
}

// v17AddDuplicateSuppressions creates the duplicate_suppressions table used to
// record pairs of postings that the user has explicitly dismissed as false positives
// in the Data Quality section of the Doctor page.
func v17AddDuplicateSuppressions(db *gorm.DB) error {
	if err := db.AutoMigrate(&duplicate_suppression.DuplicateSuppression{}); err != nil {
		return fmt.Errorf("v17: AutoMigrate duplicate_suppressions failed: %w", err)
	}
	return nil
}

// v18AddFindingDismissals creates the finding_dismissals table used to
// record dismissed findings by fingerprint across the Data Health dashboard.
func v18AddFindingDismissals(db *gorm.DB) error {
	if err := db.AutoMigrate(&finding_dismissal.FindingDismissal{}); err != nil {
		return fmt.Errorf("v18: AutoMigrate finding_dismissals failed: %w", err)
	}
	return nil
}

// v19AddImportRules creates the import_rules table used by the Smart Statement
// Ingestion pipeline and Visual Rule Studio for categorizing transactions.
func v19AddImportRules(db *gorm.DB) error {
	if err := db.AutoMigrate(&import_rule.Rule{}); err != nil {
		return fmt.Errorf("v19: AutoMigrate import_rules failed: %w", err)
	}
	return nil
}

// v20AddCacheHashKeyUniqueIndex deduplicates existing cache rows by hash_key
// and adds a unique index so cache upserts overwrite expired entries in place.
func v20AddCacheHashKeyUniqueIndex(db *gorm.DB) error {
	if !db.Migrator().HasTable(&cache.Cache{}) {
		return db.AutoMigrate(&cache.Cache{})
	}
	if err := db.Exec(`DELETE FROM caches WHERE id NOT IN (SELECT MAX(id) FROM caches GROUP BY hash_key)`).Error; err != nil {
		return fmt.Errorf("v20: deduplicate caches failed: %w", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_caches_hash_key ON caches(hash_key)`).Error; err != nil {
		return fmt.Errorf("v20: create idx_caches_hash_key failed: %w", err)
	}
	return nil
}

// v21AddMonthlyAccountBalances creates the monthly_account_balances materialized
// summary table refreshed on every journal sync.
func v21AddMonthlyAccountBalances(db *gorm.DB) error {
	if err := db.AutoMigrate(&monthly_account_balance.MonthlyAccountBalance{}); err != nil {
		return fmt.Errorf("v21: AutoMigrate monthly_account_balances failed: %w", err)
	}
	return nil
}

// v22AddReportSnapshots creates the report_snapshots table for materialized
// report payloads (networth, gain).
func v22AddReportSnapshots(db *gorm.DB) error {
	if err := db.AutoMigrate(&report_snapshot.ReportSnapshot{}); err != nil {
		return fmt.Errorf("v22: AutoMigrate report_snapshots failed: %w", err)
	}
	return nil
}

func v23AddPostingAttributes(db *gorm.DB) error {
	if err := db.AutoMigrate(&posting_tag.PostingAttribute{}); err != nil {
		return fmt.Errorf("v23: AutoMigrate posting_attributes failed: %w", err)
	}
	return nil
}

// v24AddPostingNumericColumns adds indexed REAL columns (quantity_num,
// amount_num, original_amount_num) to postings and backfills existing rows so
// SQLite filters, sums, and sorts operate on native numeric values instead of
// CAST(TEXT AS REAL).
func v24AddPostingNumericColumns(db *gorm.DB) error {
	if err := db.AutoMigrate(&posting.Posting{}); err != nil {
		return fmt.Errorf("v24: AutoMigrate postings failed: %w", err)
	}
	if err := db.Exec(`UPDATE postings SET quantity_num = COALESCE(CAST(quantity AS REAL), 0), amount_num = COALESCE(CAST(amount AS REAL), 0), original_amount_num = COALESCE(CAST(original_amount AS REAL), 0)`).Error; err != nil {
		return fmt.Errorf("v24: backfill postings numeric columns failed: %w", err)
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_postings_forecast_date_amount ON postings(forecast, date, amount_num)`).Error; err != nil {
		return fmt.Errorf("v24: create idx_postings_forecast_date_amount failed: %w", err)
	}
	return nil
}

// RunMigrations initializes the schema_versions table, applies any unapplied
// migrations in version order, and logs the current schema version.
// It is safe to call multiple times; already-applied migrations are skipped.
func RunMigrations(db *gorm.DB) error {
	if err := db.AutoMigrate(&SchemaVersion{}); err != nil {
		return fmt.Errorf("failed to initialize schema_versions table: %w", err)
	}

	for _, m := range steps {
		var count int64
		if err := db.Model(&SchemaVersion{}).Where("version = ?", m.Version).Count(&count).Error; err != nil {
			return fmt.Errorf("failed to query schema_versions: %w", err)
		}
		if count > 0 {
			continue
		}

		log.Infof("Applying database migration v%d", m.Version)
		if err := m.Apply(db); err != nil {
			return fmt.Errorf("migration v%d failed: %w", m.Version, err)
		}

		if err := db.Create(&SchemaVersion{Version: m.Version, AppliedAt: time.Now()}).Error; err != nil {
			return fmt.Errorf("failed to record migration v%d: %w", m.Version, err)
		}
	}

	// Backfill any NULL original_amount fields in case the column was added
	// but the migration failed or got skipped, or backfill wasn't run.
	if db.Migrator().HasColumn(&posting.Posting{}, "original_amount") {
		if err := db.Exec(
			"UPDATE postings SET original_amount = quantity WHERE original_amount IS NULL OR original_amount = ''",
		).Error; err != nil {
			return fmt.Errorf("failed to backfill original_amount: %w", err)
		}
	}

	var current SchemaVersion
	if err := db.Order("version desc").First(&current).Error; err == nil {
		log.Infof("Database schema version: %d", current.Version)
	}

	return nil
}

// CurrentVersion returns the highest applied schema version, or 0 if none.
func CurrentVersion(db *gorm.DB) int {
	var current SchemaVersion
	if err := db.Order("version desc").First(&current).Error; err != nil {
		return 0
	}
	return current.Version
}
