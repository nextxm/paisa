CREATE TABLE postings (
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
);

CREATE INDEX idx_postings_txn_hash ON postings(transaction_id, transaction_hash);
CREATE INDEX idx_postings_forecast_date ON postings(forecast, date);
CREATE INDEX idx_postings_forecast_account_date ON postings(forecast, account, date);
CREATE INDEX idx_postings_forecast_date_amount ON postings(forecast, date, amount_num);

CREATE TABLE prices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date DATETIME,
    commodity_type TEXT,
    commodity_id TEXT,
    commodity_name TEXT,
    quote_commodity TEXT,
    value TEXT,
    source TEXT
);

CREATE INDEX idx_prices_commodity_name ON prices(commodity_name);
CREATE INDEX idx_prices_quote_commodity ON prices(quote_commodity);
CREATE INDEX idx_prices_commodity_latest ON prices(commodity_name, date DESC, quote_commodity ASC, source ASC, id DESC);
CREATE UNIQUE INDEX idx_prices_type_date_base_quote ON prices(commodity_type, date, commodity_name, quote_commodity);

CREATE TABLE portfolios (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    commodity_type TEXT,
    parent_commodity_id TEXT,
    security_id TEXT,
    security_name TEXT,
    security_type TEXT,
    security_rating TEXT,
    security_industry TEXT,
    percentage TEXT
);

CREATE TABLE account_balances (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account TEXT NOT NULL,
    commodity TEXT NOT NULL,
    quantity TEXT,
    amount TEXT,
    updated_at DATETIME
);

CREATE UNIQUE INDEX idx_account_balances_account_commodity ON account_balances(account, commodity);

CREATE TABLE monthly_account_balances (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    month TEXT NOT NULL,
    account TEXT NOT NULL,
    commodity TEXT NOT NULL,
    quantity TEXT,
    amount TEXT,
    updated_at DATETIME
);

CREATE INDEX idx_monthly_account_balances_month ON monthly_account_balances(month);
CREATE UNIQUE INDEX idx_monthly_account_balances_key ON monthly_account_balances(month, account, commodity);

CREATE TABLE metadata (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    key TEXT NOT NULL,
    value TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_metadata_key ON metadata(key);

CREATE TABLE jobs (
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
);

CREATE INDEX idx_jobs_type ON jobs(type);
CREATE INDEX idx_jobs_status ON jobs(status);
CREATE INDEX idx_jobs_created_at ON jobs(created_at);

CREATE TABLE caches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    expires_at DATETIME,
    hash_key TEXT,
    value BLOB
);

CREATE UNIQUE INDEX idx_caches_hash_key ON caches(hash_key);

CREATE TABLE posting_attributes (
    transaction_id TEXT PRIMARY KEY,
    tags_json TEXT,
    links_json TEXT,
    metadata_json TEXT
);

CREATE TABLE sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    token TEXT NOT NULL,
    username TEXT NOT NULL,
    expires_at DATETIME,
    created_at DATETIME
);

CREATE UNIQUE INDEX idx_sessions_token ON sessions(token);

CREATE TABLE account_notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account TEXT NOT NULL,
    note TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_account_notes_account ON account_notes(account);

CREATE TABLE presets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    column_mappings TEXT NOT NULL,
    date_format TEXT NOT NULL,
    default_accounts TEXT NOT NULL,
    delimiter TEXT NOT NULL DEFAULT ','
);

CREATE UNIQUE INDEX idx_presets_name ON presets(name);

CREATE TABLE finding_dismissals (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    fingerprint TEXT NOT NULL,
    rule_id TEXT,
    note TEXT,
    created_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX idx_finding_dismissals_fingerprint ON finding_dismissals(fingerprint);
CREATE INDEX idx_finding_dismissals_rule_id ON finding_dismissals(rule_id);

CREATE TABLE duplicate_suppressions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    posting_id_1 INTEGER NOT NULL,
    posting_id_2 INTEGER NOT NULL,
    created_at DATETIME NOT NULL
);

CREATE INDEX idx_suppression_pair ON duplicate_suppressions(posting_id_1, posting_id_2);

CREATE TABLE import_rules (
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
);

CREATE INDEX idx_import_rules_priority ON import_rules(priority);
CREATE INDEX idx_import_rules_enabled ON import_rules(enabled);

CREATE TABLE account_reconciliation (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account TEXT NOT NULL,
    last_reconciled_date DATETIME,
    frequency_days INTEGER NOT NULL DEFAULT 30
);

CREATE UNIQUE INDEX idx_account_reconciliation_account ON account_reconciliation(account);

CREATE TABLE ciis (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    financial_year TEXT,
    cost_inflation_index INTEGER
);

CREATE TABLE schemes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    amc TEXT,
    code TEXT,
    name TEXT,
    type TEXT,
    category TEXT,
    nav_name TEXT
);

CREATE TABLE nps_schemes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    pfm_name TEXT,
    scheme_id TEXT,
    scheme_name TEXT
);

CREATE TABLE parser_training_log (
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
    user_corrected BOOLEAN,
    correction_notes TEXT,
    suggestions_shown INTEGER,
    suggestion_used INTEGER,
    time_to_confirm INTEGER
);

CREATE TABLE dashboard_snapshots (
    name TEXT PRIMARY KEY NOT NULL,
    schema_version INTEGER NOT NULL,
    payload BLOB NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE report_snapshots (
    name TEXT PRIMARY KEY NOT NULL,
    schema_version INTEGER NOT NULL,
    payload BLOB NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE investment_income_snapshots (
    name TEXT PRIMARY KEY NOT NULL,
    schema_version INTEGER NOT NULL,
    payload BLOB NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE projection_snapshots (
    name TEXT PRIMARY KEY NOT NULL,
    schema_version INTEGER NOT NULL,
    current_networth TEXT NOT NULL,
    monthly_contribution TEXT NOT NULL,
    savings_rate TEXT NOT NULL,
    annual_expenses TEXT NOT NULL,
    journal_hash TEXT NOT NULL DEFAULT '',
    last_price_sync TEXT NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL
);
