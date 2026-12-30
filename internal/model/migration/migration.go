package migration

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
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
	{Version: 25, Apply: v25AddPriceLatestIndex},
	{Version: 26, Apply: v26AddApiTokens},
}

func execStatements(db *gorm.DB, stmts ...string) error {
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func hasTable(db *gorm.DB, table string) (bool, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return false, err
	}
	var count int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func hasColumn(db *gorm.DB, table, column string) (bool, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return false, err
	}
	rows, err := sqlDB.Query(fmt.Sprintf(`PRAGMA table_info("%s")`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			dfltValue  sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &primaryKey); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func ensureColumn(db *gorm.DB, table, column, columnDef string) error {
	exists, err := hasColumn(db, table, column)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return db.Exec(fmt.Sprintf(`ALTER TABLE "%s" ADD COLUMN "%s" %s`, table, column, columnDef)).Error
}

func createPostingsTable(db *gorm.DB) error {
	return db.Exec(`CREATE TABLE IF NOT EXISTS postings (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		transaction_id TEXT,
		date DATETIME,
		payee TEXT,
		account TEXT,
		commodity TEXT,
		quantity TEXT,
		amount TEXT,
		original_amount TEXT,
		quantity_num REAL NOT NULL DEFAULT 0,
		amount_num REAL NOT NULL DEFAULT 0,
		original_amount_num REAL NOT NULL DEFAULT 0,
		status TEXT,
		tag_recurring TEXT,
		tag_period TEXT,
		transaction_begin_line INTEGER,
		transaction_end_line INTEGER,
		file_name TEXT,
		forecast BOOLEAN,
		note TEXT,
		transaction_note TEXT,
		transaction_hash TEXT
	)`).Error
}

// v1Baseline is the initial migration that creates all baseline tables.
func v1Baseline(db *gorm.DB) error {
	if err := createPostingsTable(db); err != nil {
		return err
	}
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS nps_schemes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			pfm_name TEXT,
			scheme_id TEXT,
			scheme_name TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS schemes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			amc TEXT,
			code TEXT,
			name TEXT,
			type TEXT,
			category TEXT,
			nav_name TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS prices (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			date DATETIME,
			commodity_type TEXT,
			commodity_id TEXT,
			commodity_name TEXT,
			quote_commodity TEXT,
			value TEXT,
			source TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS portfolios (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			commodity_type TEXT,
			parent_commodity_id TEXT,
			security_id TEXT,
			security_name TEXT,
			security_type TEXT,
			security_rating TEXT,
			security_industry TEXT,
			percentage TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS ciis (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			financial_year TEXT,
			cost_inflation_index INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS caches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			expires_at DATETIME,
			hash_key TEXT,
			value BLOB
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token TEXT NOT NULL,
			username TEXT NOT NULL,
			expires_at DATETIME,
			created_at DATETIME
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_token ON sessions(token)`,
	)
}

// v2AddQuoteCommodity adds the quote_commodity and source columns to the prices
// table, backfills existing rows with the configured default currency, and
// creates indexes for efficient pair-aware lookups.
func v2AddQuoteCommodity(db *gorm.DB) error {
	if err := ensureColumn(db, "prices", "quote_commodity", "TEXT"); err != nil {
		return fmt.Errorf("v2: add quote_commodity failed: %w", err)
	}
	if err := ensureColumn(db, "prices", "source", "TEXT"); err != nil {
		return fmt.Errorf("v2: add source failed: %w", err)
	}

	dc := config.DefaultCurrency()
	if dc == "" {
		dc = "INR"
	}

	if err := db.Exec(
		"UPDATE prices SET quote_commodity = ? WHERE quote_commodity IS NULL OR quote_commodity = ''", dc,
	).Error; err != nil {
		return fmt.Errorf("v2: backfill quote_commodity failed: %w", err)
	}

	return execStatements(db,
		"CREATE INDEX IF NOT EXISTS idx_prices_commodity_name ON prices(commodity_name)",
		"CREATE INDEX IF NOT EXISTS idx_prices_quote_commodity ON prices(quote_commodity)",
		"CREATE UNIQUE INDEX IF NOT EXISTS idx_prices_type_date_base_quote ON prices(commodity_type, date, commodity_name, quote_commodity)",
	)
}

// v3AddMetadata creates the metadata key/value table with a unique index on key.
func v3AddMetadata(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS metadata (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			key TEXT NOT NULL,
			value TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_metadata_key ON metadata(key)`,
	)
}

// v4AddAccountNotes creates the account_notes table for per-account user notes.
func v4AddAccountNotes(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS account_notes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account TEXT NOT NULL,
			note TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_account_notes_account ON account_notes(account)`,
	)
}

// v5AddImportPresets creates the presets table for reusable import mappings.
func v5AddImportPresets(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS presets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			column_mappings TEXT NOT NULL,
			date_format TEXT NOT NULL,
			default_accounts TEXT NOT NULL,
			delimiter TEXT NOT NULL DEFAULT ','
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_presets_name ON presets(name)`,
	)
}

// v6AddAccountReconciliation creates the account_reconciliation table for per-account reconciliation metadata.
func v6AddAccountReconciliation(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS account_reconciliation (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account TEXT NOT NULL,
			last_reconciled_date DATETIME,
			frequency_days INTEGER NOT NULL DEFAULT 30
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_account_reconciliation_account ON account_reconciliation(account)`,
	)
}

// v7AddAccountBalances creates the account_balances materialized-summary table that
// stores pre-computed per-(account, commodity) balance totals refreshed on every sync.
func v7AddAccountBalances(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS account_balances (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account TEXT NOT NULL,
			commodity TEXT NOT NULL,
			quantity TEXT,
			amount TEXT,
			updated_at DATETIME
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_account_balances_account_commodity ON account_balances(account, commodity)`,
	)
}

// v8AddParserTrainingLog creates parser_training_log table for NL parser learning data.
func v8AddParserTrainingLog(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS parser_training_log (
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
		)`,
		`CREATE INDEX IF NOT EXISTS idx_parser_training_log_created_at ON parser_training_log(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_parser_training_log_user_corrected ON parser_training_log(user_corrected)`,
	)
}

// v9AddPostingTransactionHash adds the transaction_hash column to the postings
// table and a covering index to support efficient DeltaUpsert lookups.
func v9AddPostingTransactionHash(db *gorm.DB) error {
	if err := createPostingsTable(db); err != nil {
		return fmt.Errorf("v9: create postings failed: %w", err)
	}
	if err := ensureColumn(db, "postings", "transaction_hash", "TEXT"); err != nil {
		return fmt.Errorf("v9: add transaction_hash failed: %w", err)
	}
	return execStatements(db,
		"CREATE INDEX IF NOT EXISTS idx_postings_txn_hash ON postings(transaction_id, transaction_hash)",
	)
}

// v10AddDashboardSnapshots creates the dashboard_snapshots materialized-read
// model table that stores the pre-rendered /api/dashboard response payload.
func v10AddDashboardSnapshots(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS dashboard_snapshots (
			name TEXT PRIMARY KEY NOT NULL,
			schema_version INTEGER NOT NULL,
			payload BLOB NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
	)
}

// v11AddProjectionSnapshots creates the projection_snapshots materialized-read
// model table that stores the precomputed /api/networth/projection base inputs.
func v11AddProjectionSnapshots(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS projection_snapshots (
			name TEXT PRIMARY KEY NOT NULL,
			schema_version INTEGER NOT NULL,
			current_networth TEXT NOT NULL,
			monthly_contribution TEXT NOT NULL,
			savings_rate TEXT NOT NULL,
			annual_expenses TEXT NOT NULL,
			journal_hash TEXT NOT NULL DEFAULT '',
			last_price_sync TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL
		)`,
	)
}

// v12AddPostingReadIndexes adds composite indexes to accelerate long-history
// dashboard/projection query patterns that filter by forecast/date/account.
func v12AddPostingReadIndexes(db *gorm.DB) error {
	return execStatements(db,
		"CREATE INDEX IF NOT EXISTS idx_postings_forecast_date ON postings(forecast, date)",
		"CREATE INDEX IF NOT EXISTS idx_postings_forecast_account_date ON postings(forecast, account, date)",
	)
}

// v13AddInvestmentIncomeSnapshots creates the investment_income_snapshots materialized-read
// model table that stores the pre-rendered /api/income/investment response payload.
func v13AddInvestmentIncomeSnapshots(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS investment_income_snapshots (
			name TEXT PRIMARY KEY NOT NULL,
			schema_version INTEGER NOT NULL,
			payload BLOB NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
	)
}

// v14AddProjectionSnapshotSyncMetadata adds journal_hash and last_price_sync columns
// to the projection_snapshots table to support conditional sync-state evaluation.
func v14AddProjectionSnapshotSyncMetadata(db *gorm.DB) error {
	if err := ensureColumn(db, "projection_snapshots", "journal_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("v14: add journal_hash failed: %w", err)
	}
	if err := ensureColumn(db, "projection_snapshots", "last_price_sync", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("v14: add last_price_sync failed: %w", err)
	}
	return nil
}

// v15AddPostingOriginalAmount adds the original_amount column to the postings table.
func v15AddPostingOriginalAmount(db *gorm.DB) error {
	if err := createPostingsTable(db); err != nil {
		return fmt.Errorf("v15: create postings failed: %w", err)
	}
	if err := ensureColumn(db, "postings", "original_amount", "TEXT"); err != nil {
		return fmt.Errorf("v15: add original_amount failed: %w", err)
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
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL,
			status TEXT NOT NULL,
			error TEXT,
			details TEXT,
			items_completed INTEGER DEFAULT 0,
			total_items INTEGER DEFAULT 0,
			metadata TEXT,
			payload TEXT,
			created_at DATETIME NOT NULL,
			started_at DATETIME,
			finished_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_type ON jobs(type)`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status)`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at)`,
	)
}

// v17AddDuplicateSuppressions creates the duplicate_suppressions table.
func v17AddDuplicateSuppressions(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS duplicate_suppressions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			posting_id_1 INTEGER NOT NULL,
			posting_id_2 INTEGER NOT NULL,
			created_at DATETIME NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_suppression_pair ON duplicate_suppressions(posting_id_1, posting_id_2)`,
	)
}

// v18AddFindingDismissals creates the finding_dismissals table.
func v18AddFindingDismissals(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS finding_dismissals (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			fingerprint TEXT NOT NULL,
			rule_id TEXT,
			note TEXT,
			created_at DATETIME NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_finding_dismissals_fingerprint ON finding_dismissals(fingerprint)`,
		`CREATE INDEX IF NOT EXISTS idx_finding_dismissals_rule_id ON finding_dismissals(rule_id)`,
	)
}

// v19AddImportRules creates the import_rules table.
func v19AddImportRules(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS import_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			priority INTEGER DEFAULT 100,
			enabled BOOLEAN DEFAULT 1,
			payee_pattern TEXT,
			payee_match_type TEXT DEFAULT 'contains',
			memo_pattern TEXT,
			memo_match_type TEXT DEFAULT 'contains',
			tx_type TEXT DEFAULT 'any',
			min_amount REAL,
			max_amount REAL,
			target_account TEXT NOT NULL,
			tags TEXT,
			flag_for_review BOOLEAN DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_import_rules_priority ON import_rules(priority)`,
		`CREATE INDEX IF NOT EXISTS idx_import_rules_enabled ON import_rules(enabled)`,
	)
}

// v20AddCacheHashKeyUniqueIndex deduplicates existing cache rows by hash_key
// and adds a unique index so cache upserts overwrite expired entries in place.
func v20AddCacheHashKeyUniqueIndex(db *gorm.DB) error {
	exists, err := hasTable(db, "caches")
	if err != nil {
		return err
	}
	if !exists {
		return execStatements(db,
			`CREATE TABLE IF NOT EXISTS caches (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				expires_at DATETIME,
				hash_key TEXT,
				value BLOB
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_caches_hash_key ON caches(hash_key)`,
		)
	}
	return execStatements(db,
		`DELETE FROM caches WHERE id NOT IN (SELECT MAX(id) FROM caches GROUP BY hash_key)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_caches_hash_key ON caches(hash_key)`,
	)
}

// v21AddMonthlyAccountBalances creates the monthly_account_balances materialized
// summary table refreshed on every journal sync.
func v21AddMonthlyAccountBalances(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS monthly_account_balances (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			month TEXT NOT NULL,
			account TEXT NOT NULL,
			commodity TEXT NOT NULL,
			quantity TEXT,
			amount TEXT,
			updated_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_monthly_account_balances_month ON monthly_account_balances(month)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_monthly_account_balances_key ON monthly_account_balances(month, account, commodity)`,
	)
}

// v22AddReportSnapshots creates the report_snapshots table for materialized
// report payloads (networth, gain, etc.).
func v22AddReportSnapshots(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS report_snapshots (
			name TEXT PRIMARY KEY NOT NULL,
			schema_version INTEGER NOT NULL,
			payload BLOB NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
	)
}

func v23AddPostingAttributes(db *gorm.DB) error {
	return execStatements(db,
		`CREATE TABLE IF NOT EXISTS posting_attributes (
			transaction_id TEXT PRIMARY KEY,
			tags_json TEXT,
			links_json TEXT,
			metadata_json TEXT
		)`,
	)
}

// v24AddPostingNumericColumns adds indexed REAL columns (quantity_num,
// amount_num, original_amount_num) to postings and backfills existing rows so
// SQLite filters, sums, and sorts operate on native numeric values instead of
// CAST(TEXT AS REAL).
func v24AddPostingNumericColumns(db *gorm.DB) error {
	if err := createPostingsTable(db); err != nil {
		return fmt.Errorf("v24: create postings failed: %w", err)
	}
	if err := ensureColumn(db, "postings", "quantity_num", "REAL NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("v24: add quantity_num failed: %w", err)
	}
	if err := ensureColumn(db, "postings", "amount_num", "REAL NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("v24: add amount_num failed: %w", err)
	}
	if err := ensureColumn(db, "postings", "original_amount_num", "REAL NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("v24: add original_amount_num failed: %w", err)
	}
	if err := db.Exec(`UPDATE postings SET quantity_num = COALESCE(CAST(quantity AS REAL), 0), amount_num = COALESCE(CAST(amount AS REAL), 0), original_amount_num = COALESCE(CAST(original_amount AS REAL), 0)`).Error; err != nil {
		return fmt.Errorf("v24: backfill postings numeric columns failed: %w", err)
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_postings_forecast_date_amount ON postings(forecast, date, amount_num)`).Error; err != nil {
		return fmt.Errorf("v24: create idx_postings_forecast_date_amount failed: %w", err)
	}
	return nil
}

// v25AddPriceLatestIndex adds a covering composite index on prices so
// ListLatestPrices can resolve the latest price per commodity without a full
// table sort or quadratic self-join.
func v25AddPriceLatestIndex(db *gorm.DB) error {
	exists, err := hasTable(db, "prices")
	if err != nil {
		return fmt.Errorf("v25: check prices table failed: %w", err)
	}
	if !exists {
		return nil
	}
	return execStatements(db,
		`CREATE INDEX IF NOT EXISTS idx_prices_commodity_latest ON prices(commodity_name, date DESC, quote_commodity ASC, source ASC, id DESC)`,
	)
}

func v26AddApiTokens(db *gorm.DB) error {
	return execStatements(db, `
		CREATE TABLE IF NOT EXISTS api_tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			prefix TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			last_used_at DATETIME
		)
	`)
}

// RunMigrations initializes the schema_versions table, applies any unapplied
// migrations in version order, and logs the current schema version.
// It is safe to call multiple times; already-applied migrations are skipped.
func RunMigrations(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to acquire sql.DB: %w", err)
	}

	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS schema_versions (version INTEGER PRIMARY KEY, applied_at DATETIME NOT NULL)`); err != nil {
		return fmt.Errorf("failed to initialize schema_versions table: %w", err)
	}

	for _, m := range steps {
		var count int64
		if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM schema_versions WHERE version = ?`, m.Version).Scan(&count); err != nil {
			return fmt.Errorf("failed to query schema_versions: %w", err)
		}
		if count > 0 {
			continue
		}

		log.Infof("Applying database migration v%d", m.Version)
		if err := m.Apply(db); err != nil {
			return fmt.Errorf("migration v%d failed: %w", m.Version, err)
		}

		if _, err := sqlDB.Exec(`INSERT INTO schema_versions (version, applied_at) VALUES (?, ?)`, m.Version, time.Now()); err != nil {
			return fmt.Errorf("failed to record migration v%d: %w", m.Version, err)
		}
	}

	// Backfill any NULL original_amount fields in case the column was added
	// but the migration failed or got skipped, or backfill wasn't run.
	hasOrig, err := hasColumn(db, "postings", "original_amount")
	if err == nil && hasOrig {
		if _, err := sqlDB.Exec(
			"UPDATE postings SET original_amount = quantity WHERE original_amount IS NULL OR original_amount = ''",
		); err != nil {
			return fmt.Errorf("failed to backfill original_amount: %w", err)
		}
	}

	if ver := CurrentVersion(db); ver > 0 {
		log.Infof("Database schema version: %d", ver)
	}

	return nil
}

// CurrentVersion returns the highest applied schema version, or 0 if none.
func CurrentVersion(db *gorm.DB) int {
	sqlDB, err := db.DB()
	if err != nil {
		return 0
	}
	var version int
	if err := sqlDB.QueryRow(`SELECT version FROM schema_versions ORDER BY version DESC LIMIT 1`).Scan(&version); err != nil {
		return 0
	}
	return version
}
