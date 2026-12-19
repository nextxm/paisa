-- name: ListPostingsAsc :many
SELECT
    id,
    transaction_id,
    date,
    payee,
    account,
    commodity,
    quantity,
    amount,
    original_amount,
    quantity_num,
    amount_num,
    original_amount_num,
    status,
    tag_recurring,
    tag_period,
    transaction_begin_line,
    transaction_end_line,
    file_name,
    forecast,
    note,
    transaction_note,
    transaction_hash
FROM postings
WHERE forecast = ?1
  AND (?2 = 0 OR date >= ?3)
  AND (?4 = 0 OR date <= ?5)
  AND (?6 = '' OR status = ?6)
  AND (?7 = 0 OR amount_num > 0)
  AND (?8 = '' OR account = ?8)
  AND (json_array_length(?9) = 0 OR commodity IN (SELECT value FROM json_each(?9)))
  AND (json_array_length(?10) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?10)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?11) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?11)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?12) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?12)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?13) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?13)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?14) = 0 OR account NOT IN (SELECT value FROM json_each(?14)))
  AND (sqlc.arg(recurring_only) = 0 OR (tag_recurring != '' AND tag_recurring IS NOT NULL))
  AND (sqlc.arg(search_like) = '' OR LOWER(payee) LIKE sqlc.arg(search_like) OR LOWER(transaction_note) LIKE sqlc.arg(search_like) OR LOWER(account) LIKE sqlc.arg(search_like))
ORDER BY date ASC, amount_num DESC, account ASC
LIMIT CASE WHEN ?16 > 0 THEN ?16 ELSE -1 END
OFFSET ?15;

-- name: ListPostingsDesc :many
SELECT
    id,
    transaction_id,
    date,
    payee,
    account,
    commodity,
    quantity,
    amount,
    original_amount,
    quantity_num,
    amount_num,
    original_amount_num,
    status,
    tag_recurring,
    tag_period,
    transaction_begin_line,
    transaction_end_line,
    file_name,
    forecast,
    note,
    transaction_note,
    transaction_hash
FROM postings
WHERE forecast = ?1
  AND (?2 = 0 OR date >= ?3)
  AND (?4 = 0 OR date <= ?5)
  AND (?6 = '' OR status = ?6)
  AND (?7 = 0 OR amount_num > 0)
  AND (?8 = '' OR account = ?8)
  AND (json_array_length(?9) = 0 OR commodity IN (SELECT value FROM json_each(?9)))
  AND (json_array_length(?10) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?10)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?11) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?11)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?12) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?12)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?13) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?13)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?14) = 0 OR account NOT IN (SELECT value FROM json_each(?14)))
  AND (sqlc.arg(recurring_only) = 0 OR (tag_recurring != '' AND tag_recurring IS NOT NULL))
  AND (sqlc.arg(search_like) = '' OR LOWER(payee) LIKE sqlc.arg(search_like) OR LOWER(transaction_note) LIKE sqlc.arg(search_like) OR LOWER(account) LIKE sqlc.arg(search_like))
ORDER BY date DESC, amount_num DESC, account ASC
LIMIT CASE WHEN ?16 > 0 THEN ?16 ELSE -1 END
OFFSET ?15;

-- name: GroupPostingSums :many
SELECT
    account,
    commodity,
    CAST(SUM(amount_num) AS TEXT) AS amount,
    CAST(SUM(quantity_num) AS TEXT) AS quantity
FROM postings
WHERE forecast = ?1
  AND (?2 = 0 OR date >= ?3)
  AND (?4 = 0 OR date <= ?5)
  AND (?6 = '' OR status = ?6)
  AND (?7 = 0 OR amount_num > 0)
  AND (?8 = '' OR account = ?8)
  AND (json_array_length(?9) = 0 OR commodity IN (SELECT value FROM json_each(?9)))
  AND (json_array_length(?10) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?10)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?11) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?11)
        WHERE postings.account = value OR postings.account LIKE value || ':%'
    ))
  AND (json_array_length(?12) = 0 OR EXISTS (
        SELECT 1 FROM json_each(?12)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?13) = 0 OR NOT EXISTS (
        SELECT 1 FROM json_each(?13)
        WHERE postings.account LIKE value
    ))
  AND (json_array_length(?14) = 0 OR account NOT IN (SELECT value FROM json_each(?14)))
  AND (sqlc.arg(recurring_only) = 0 OR (tag_recurring != '' AND tag_recurring IS NOT NULL))
  AND (sqlc.arg(search_like) = '' OR LOWER(payee) LIKE sqlc.arg(search_like) OR LOWER(transaction_note) LIKE sqlc.arg(search_like) OR LOWER(account) LIKE sqlc.arg(search_like))
GROUP BY account, commodity
ORDER BY account ASC, commodity ASC;

-- name: ListPostingTransactionHashes :many
SELECT DISTINCT transaction_id, transaction_hash
FROM postings
ORDER BY transaction_id ASC;

-- name: DeletePostingsByTransactionID :exec
DELETE FROM postings
WHERE transaction_id = ?1;

-- name: DeleteAllPostings :exec
DELETE FROM postings;

-- name: InsertPosting :exec
INSERT INTO postings (
    transaction_id,
    date,
    payee,
    account,
    commodity,
    quantity,
    amount,
    original_amount,
    quantity_num,
    amount_num,
    original_amount_num,
    status,
    tag_recurring,
    tag_period,
    transaction_begin_line,
    transaction_end_line,
    file_name,
    forecast,
    note,
    transaction_note,
    transaction_hash
) VALUES (
    sqlc.arg(transaction_id),
    sqlc.arg(date),
    sqlc.arg(payee),
    sqlc.arg(account),
    sqlc.arg(commodity),
    sqlc.arg(quantity),
    sqlc.arg(amount),
    sqlc.arg(original_amount),
    sqlc.arg(quantity_num),
    sqlc.arg(amount_num),
    sqlc.arg(original_amount_num),
    sqlc.arg(status),
    sqlc.arg(tag_recurring),
    sqlc.arg(tag_period),
    sqlc.arg(transaction_begin_line),
    sqlc.arg(transaction_end_line),
    sqlc.arg(file_name),
    sqlc.arg(forecast),
    sqlc.arg(note),
    sqlc.arg(transaction_note),
    sqlc.arg(transaction_hash)
);

-- name: ListPrices :many
SELECT id, date, commodity_type, commodity_id, commodity_name, quote_commodity, value, source
FROM prices
WHERE (?1 = '' OR commodity_name = ?1)
  AND (?2 = '' OR quote_commodity = ?2)
  AND (?3 = '' OR source = ?3)
  AND (?4 = 0 OR date >= ?5)
  AND (?6 = 0 OR date <= ?7)
ORDER BY date ASC, commodity_name ASC, quote_commodity ASC, source ASC;

-- name: ListLatestPrices :many
SELECT p1.id, p1.date, p1.commodity_type, p1.commodity_id, p1.commodity_name, p1.quote_commodity, p1.value, p1.source
FROM prices AS p1
WHERE (?1 = '' OR p1.commodity_name = ?1)
  AND (?2 = '' OR p1.quote_commodity = ?2)
  AND (?3 = '' OR p1.source = ?3)
  AND (?4 = 0 OR p1.date >= ?5)
  AND (?6 = 0 OR p1.date <= ?7)
  AND NOT EXISTS (
        SELECT 1
        FROM prices AS p2
        WHERE p2.commodity_name = p1.commodity_name
          AND (?1 = '' OR p2.commodity_name = ?1)
          AND (?2 = '' OR p2.quote_commodity = ?2)
          AND (?3 = '' OR p2.source = ?3)
          AND (?4 = 0 OR p2.date >= ?5)
          AND (?6 = 0 OR p2.date <= ?7)
          AND (
                p2.date > p1.date OR
                (p2.date = p1.date AND p2.quote_commodity < p1.quote_commodity) OR
                (p2.date = p1.date AND p2.quote_commodity = p1.quote_commodity AND p2.source < p1.source) OR
                (p2.date = p1.date AND p2.quote_commodity = p1.quote_commodity AND p2.source = p1.source AND p2.id > p1.id)
          )
    )
ORDER BY date ASC, commodity_name ASC, quote_commodity ASC, source ASC;

-- name: FindPriceByDateBaseQuote :one
SELECT id, date, commodity_type, commodity_id, commodity_name, quote_commodity, value, source
FROM prices
WHERE commodity_name = sqlc.arg(base_commodity)
  AND quote_commodity = sqlc.arg(quote_commodity)
  AND date <= sqlc.arg(at_or_before)
ORDER BY date DESC
LIMIT 1;

-- name: DeletePricesByType :exec
DELETE FROM prices
WHERE commodity_type = sqlc.arg(commodity_type);

-- name: UpsertPrice :exec
INSERT INTO prices (
    date,
    commodity_type,
    commodity_id,
    commodity_name,
    quote_commodity,
    value,
    source
) VALUES (
    sqlc.arg(date),
    sqlc.arg(commodity_type),
    sqlc.arg(commodity_id),
    sqlc.arg(commodity_name),
    sqlc.arg(quote_commodity),
    sqlc.arg(value),
    sqlc.arg(source)
)
ON CONFLICT (commodity_type, date, commodity_name, quote_commodity) DO UPDATE SET
    commodity_id = excluded.commodity_id,
    value = excluded.value,
    source = excluded.source;

-- name: ListPortfoliosByParent :many
SELECT id, commodity_type, parent_commodity_id, security_id, security_name, security_type, security_rating, security_industry, percentage
FROM portfolios
WHERE parent_commodity_id = sqlc.arg(parent_commodity_id)
ORDER BY security_name ASC, security_id ASC;

-- name: ListPortfolioParentCommodityIDs :many
SELECT DISTINCT parent_commodity_id
FROM portfolios
ORDER BY parent_commodity_id ASC;

-- name: DeletePortfoliosByTypeAndParent :exec
DELETE FROM portfolios
WHERE commodity_type = sqlc.arg(commodity_type)
  AND parent_commodity_id = sqlc.arg(parent_commodity_id);

-- name: InsertPortfolio :exec
INSERT INTO portfolios (
    commodity_type,
    parent_commodity_id,
    security_id,
    security_name,
    security_type,
    security_rating,
    security_industry,
    percentage
) VALUES (
    sqlc.arg(commodity_type),
    sqlc.arg(parent_commodity_id),
    sqlc.arg(security_id),
    sqlc.arg(security_name),
    sqlc.arg(security_type),
    sqlc.arg(security_rating),
    sqlc.arg(security_industry),
    sqlc.arg(percentage)
);

-- name: ListAccountBalances :many
SELECT
    id,
    account,
    commodity,
    quantity,
    amount,
    updated_at
FROM account_balances
ORDER BY account ASC, commodity ASC;

-- name: ListAccountBalancesByAccount :many
SELECT
    id,
    account,
    commodity,
    quantity,
    amount,
    updated_at
FROM account_balances
WHERE account = ?1
ORDER BY commodity ASC;

-- name: DeleteAllAccountBalances :exec
DELETE FROM account_balances;

-- name: InsertAccountBalance :exec
INSERT INTO account_balances (
    account,
    commodity,
    quantity,
    amount,
    updated_at
) VALUES (
    sqlc.arg(account),
    sqlc.arg(commodity),
    sqlc.arg(quantity),
    sqlc.arg(amount),
    sqlc.arg(updated_at)
);

-- name: ListMonthlyAccountBalances :many
SELECT
    id,
    month,
    account,
    commodity,
    quantity,
    amount,
    updated_at
FROM monthly_account_balances
ORDER BY month ASC, account ASC, commodity ASC;

-- name: DeleteAllMonthlyAccountBalances :exec
DELETE FROM monthly_account_balances;

-- name: InsertMonthlyAccountBalance :exec
INSERT INTO monthly_account_balances (
    month,
    account,
    commodity,
    quantity,
    amount,
    updated_at
) VALUES (
    sqlc.arg(month),
    sqlc.arg(account),
    sqlc.arg(commodity),
    sqlc.arg(quantity),
    sqlc.arg(amount),
    sqlc.arg(updated_at)
);

-- name: GetMetadata :one
SELECT value
FROM metadata
WHERE key = ?1
LIMIT 1;

-- name: UpsertMetadata :exec
INSERT INTO metadata (key, value)
VALUES (?1, ?2)
ON CONFLICT(key) DO UPDATE SET value = excluded.value;

-- name: ListJobsAsc :many
SELECT
    id,
    type,
    status,
    error,
    details,
    items_completed,
    total_items,
    metadata,
    payload,
    created_at,
    started_at,
    finished_at,
    updated_at
FROM jobs
ORDER BY created_at ASC;

-- name: DeleteTerminalJobsBefore :exec
DELETE FROM jobs
WHERE (status = 'completed' OR status = 'failed')
  AND created_at < ?1;

-- name: DeleteAllTerminalJobs :exec
DELETE FROM jobs
WHERE status = 'completed' OR status = 'failed';

-- name: UpsertJob :exec
INSERT INTO jobs (
    id,
    type,
    status,
    error,
    details,
    items_completed,
    total_items,
    metadata,
    payload,
    created_at,
    started_at,
    finished_at,
    updated_at
) VALUES (
    sqlc.arg(id),
    sqlc.arg(type),
    sqlc.arg(status),
    sqlc.arg(error),
    sqlc.arg(details),
    sqlc.arg(items_completed),
    sqlc.arg(total_items),
    sqlc.arg(metadata),
    sqlc.arg(payload),
    sqlc.arg(created_at),
    sqlc.arg(started_at),
    sqlc.arg(finished_at),
    sqlc.arg(updated_at)
)
ON CONFLICT(id) DO UPDATE SET
    type = excluded.type,
    status = excluded.status,
    error = excluded.error,
    details = excluded.details,
    items_completed = excluded.items_completed,
    total_items = excluded.total_items,
    metadata = excluded.metadata,
    payload = excluded.payload,
    created_at = excluded.created_at,
    started_at = excluded.started_at,
    finished_at = excluded.finished_at,
    updated_at = excluded.updated_at;

-- name: GetCacheByHashKey :one
SELECT
    id,
    expires_at,
    hash_key,
    value
FROM caches
WHERE hash_key = ?1
LIMIT 1;

-- name: UpsertCache :exec
INSERT INTO caches (expires_at, hash_key, value)
VALUES (?1, ?2, ?3)
ON CONFLICT(hash_key) DO UPDATE SET
    expires_at = excluded.expires_at,
    value = excluded.value;

-- name: DeleteExpiredCaches :exec
DELETE FROM caches
WHERE expires_at < ?1;

-- name: DeleteAllPostingAttributes :exec
DELETE FROM posting_attributes;

-- name: InsertPostingAttribute :exec
INSERT INTO posting_attributes (
    transaction_id,
    tags_json,
    links_json,
    metadata_json
) VALUES (?1, ?2, ?3, ?4);

-- name: ListPostingAttributesByTransactionIDs :many
SELECT
    transaction_id,
    tags_json,
    links_json,
    metadata_json
FROM posting_attributes
WHERE json_array_length(?1) > 0
  AND transaction_id IN (SELECT value FROM json_each(?1));

-- name: ListAllPostingAttributes :many
SELECT
    transaction_id,
    tags_json,
    links_json,
    metadata_json
FROM posting_attributes;

-- name: InsertSession :one
INSERT INTO sessions (
    token,
    username,
    expires_at,
    created_at
) VALUES (?1, ?2, ?3, ?4)
RETURNING id, token, username, expires_at, created_at;

-- name: GetValidSessionByToken :one
SELECT
    id,
    token,
    username,
    expires_at,
    created_at
FROM sessions
WHERE token = ?1
  AND expires_at > ?2
LIMIT 1;

-- name: DeleteSessionByToken :exec
DELETE FROM sessions
WHERE token = ?1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at < ?1;

-- name: ListAccountNotes :many
SELECT id, account, note
FROM account_notes
ORDER BY account ASC;

-- name: GetAccountNote :one
SELECT id, account, note
FROM account_notes
WHERE account = ?1
LIMIT 1;

-- name: UpsertAccountNote :one
INSERT INTO account_notes (account, note)
VALUES (?1, ?2)
ON CONFLICT(account) DO UPDATE SET note = excluded.note
RETURNING id, account, note;

-- name: DeleteAccountNote :exec
DELETE FROM account_notes
WHERE account = ?1;

-- name: ListPresets :many
SELECT id, name, column_mappings, date_format, default_accounts, delimiter
FROM presets
ORDER BY name ASC;

-- name: UpsertPreset :one
INSERT INTO presets (name, column_mappings, date_format, default_accounts, delimiter)
VALUES (?1, ?2, ?3, ?4, ?5)
ON CONFLICT(name) DO UPDATE SET
    column_mappings = excluded.column_mappings,
    date_format = excluded.date_format,
    default_accounts = excluded.default_accounts,
    delimiter = excluded.delimiter
RETURNING id, name, column_mappings, date_format, default_accounts, delimiter;

-- name: DeletePreset :exec
DELETE FROM presets
WHERE name = ?1;

-- name: ListFindingDismissals :many
SELECT id, fingerprint, rule_id, note, created_at
FROM finding_dismissals;

-- name: UpsertFindingDismissal :exec
INSERT INTO finding_dismissals (fingerprint, rule_id, note, created_at)
VALUES (?1, ?2, ?3, ?4)
ON CONFLICT(fingerprint) DO UPDATE SET note = excluded.note;

-- name: DeleteFindingDismissal :exec
DELETE FROM finding_dismissals
WHERE fingerprint = ?1;

-- name: ListDuplicateSuppressions :many
SELECT id, posting_id_1, posting_id_2, created_at
FROM duplicate_suppressions;

-- name: CountDuplicateSuppression :one
SELECT COUNT(*)
FROM duplicate_suppressions
WHERE posting_id_1 = ?1 AND posting_id_2 = ?2;

-- name: InsertDuplicateSuppression :exec
INSERT INTO duplicate_suppressions (posting_id_1, posting_id_2, created_at)
VALUES (?1, ?2, ?3);

-- name: DeleteDuplicateSuppression :exec
DELETE FROM duplicate_suppressions
WHERE posting_id_1 = ?1 AND posting_id_2 = ?2;

-- name: ListImportRules :many
SELECT
    id, name, priority, enabled, payee_pattern, payee_match_type,
    memo_pattern, memo_match_type, tx_type, min_amount, max_amount,
    target_account, tags, flag_for_review
FROM import_rules
ORDER BY priority ASC, id ASC;

-- name: ListActiveImportRules :many
SELECT
    id, name, priority, enabled, payee_pattern, payee_match_type,
    memo_pattern, memo_match_type, tx_type, min_amount, max_amount,
    target_account, tags, flag_for_review
FROM import_rules
WHERE enabled = 1
ORDER BY priority ASC, id ASC;

-- name: InsertImportRule :one
INSERT INTO import_rules (
    name, priority, enabled, payee_pattern, payee_match_type,
    memo_pattern, memo_match_type, tx_type, min_amount, max_amount,
    target_account, tags, flag_for_review
) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13)
RETURNING id;

-- name: UpdateImportRule :exec
UPDATE import_rules SET
    name = ?2,
    priority = ?3,
    enabled = ?4,
    payee_pattern = ?5,
    payee_match_type = ?6,
    memo_pattern = ?7,
    memo_match_type = ?8,
    tx_type = ?9,
    min_amount = ?10,
    max_amount = ?11,
    target_account = ?12,
    tags = ?13,
    flag_for_review = ?14
WHERE id = ?1;

-- name: DeleteImportRule :exec
DELETE FROM import_rules
WHERE id = ?1;

-- name: GetAccountReconciliation :one
SELECT id, account, last_reconciled_date, frequency_days
FROM account_reconciliation
WHERE account = ?1
LIMIT 1;

-- name: ListAccountReconciliations :many
SELECT id, account, last_reconciled_date, frequency_days
FROM account_reconciliation
ORDER BY account ASC;

-- name: UpsertAccountReconciliation :one
INSERT INTO account_reconciliation (account, last_reconciled_date, frequency_days)
VALUES (?1, ?2, ?3)
ON CONFLICT(account) DO UPDATE SET
    last_reconciled_date = excluded.last_reconciled_date,
    frequency_days = excluded.frequency_days
RETURNING id, account, last_reconciled_date, frequency_days;

-- name: DeleteAllCIIs :exec
DELETE FROM ciis;

-- name: InsertCII :exec
INSERT INTO ciis (financial_year, cost_inflation_index)
VALUES (?1, ?2);

-- name: GetCIIByFinancialYear :one
SELECT cost_inflation_index
FROM ciis
WHERE financial_year = ?1
LIMIT 1;

-- name: GetLatestCII :one
SELECT cost_inflation_index
FROM ciis
ORDER BY cost_inflation_index DESC
LIMIT 1;

-- name: CountMFSchemes :one
SELECT COUNT(*) FROM schemes;

-- name: DeleteAllMFSchemes :exec
DELETE FROM schemes;

-- name: InsertMFScheme :exec
INSERT INTO schemes (amc, code, name, type, category, nav_name)
VALUES (?1, ?2, ?3, ?4, ?5, ?6);

-- name: ListMFSchemeAMCs :many
SELECT DISTINCT amc FROM schemes WHERE amc IS NOT NULL AND amc != '';

-- name: ListOpenEndedMFSchemesByAMC :many
SELECT code, nav_name
FROM schemes
WHERE amc = ?1 AND type = 'Open Ended';

-- name: CountNPSSchemes :one
SELECT COUNT(*) FROM nps_schemes;

-- name: DeleteAllNPSSchemes :exec
DELETE FROM nps_schemes;

-- name: InsertNPSScheme :exec
INSERT INTO nps_schemes (pfm_name, scheme_id, scheme_name)
VALUES (?1, ?2, ?3);

-- name: ListNPSSchemePFMs :many
SELECT DISTINCT pfm_name FROM nps_schemes WHERE pfm_name IS NOT NULL AND pfm_name != '';

-- name: ListNPSSchemesByPFM :many
SELECT scheme_id, scheme_name
FROM nps_schemes
WHERE pfm_name = ?1;

-- name: InsertParserTrainingLog :exec
INSERT INTO parser_training_log (
    created_at, input_text, predicted_date, predicted_amount, predicted_currency,
    predicted_payee, predicted_from_account, predicted_to_account, predicted_direction,
    confidence_date, confidence_amount, confidence_currency, confidence_payee,
    confidence_from_account, confidence_to_account, confidence_direction, confidence_overall,
    actual_date, actual_amount, actual_currency, actual_payee,
    actual_from_account, actual_to_account, actual_direction,
    user_corrected, correction_notes, suggestions_shown, suggestion_used, time_to_confirm
) VALUES (
    ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
    ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17,
    ?18, ?19, ?20, ?21, ?22, ?23, ?24,
    ?25, ?26, ?27, ?28, ?29
);

-- name: ListParserTrainingLogs :many
SELECT
    id, created_at, input_text, predicted_date, predicted_amount, predicted_currency,
    predicted_payee, predicted_from_account, predicted_to_account, predicted_direction,
    confidence_date, confidence_amount, confidence_currency, confidence_payee,
    confidence_from_account, confidence_to_account, confidence_direction, confidence_overall,
    actual_date, actual_amount, actual_currency, actual_payee,
    actual_from_account, actual_to_account, actual_direction,
    user_corrected, correction_notes, suggestions_shown, suggestion_used, time_to_confirm
FROM parser_training_log
WHERE created_at >= ?1 AND created_at <= ?2
ORDER BY created_at DESC
LIMIT ?3 OFFSET ?4;

-- name: ListCorrectedParserTrainingLogs :many
SELECT
    id, created_at, input_text, predicted_date, predicted_amount, predicted_currency,
    predicted_payee, predicted_from_account, predicted_to_account, predicted_direction,
    confidence_date, confidence_amount, confidence_currency, confidence_payee,
    confidence_from_account, confidence_to_account, confidence_direction, confidence_overall,
    actual_date, actual_amount, actual_currency, actual_payee,
    actual_from_account, actual_to_account, actual_direction,
    user_corrected, correction_notes, suggestions_shown, suggestion_used, time_to_confirm
FROM parser_training_log
WHERE user_corrected = 1 AND created_at >= ?1 AND created_at <= ?2
ORDER BY created_at DESC;

-- name: DeleteOldParserTrainingLogs :exec
DELETE FROM parser_training_log
WHERE created_at < ?1;

-- name: GetDashboardSnapshot :one
SELECT name, schema_version, payload, updated_at
FROM dashboard_snapshots
WHERE name = ?1
LIMIT 1;

-- name: UpsertDashboardSnapshot :exec
INSERT INTO dashboard_snapshots (name, schema_version, payload, updated_at)
VALUES (?1, ?2, ?3, ?4)
ON CONFLICT(name) DO UPDATE SET
    schema_version = excluded.schema_version,
    payload = excluded.payload,
    updated_at = excluded.updated_at;

-- name: GetReportSnapshot :one
SELECT name, schema_version, payload, updated_at
FROM report_snapshots
WHERE name = ?1
LIMIT 1;

-- name: UpsertReportSnapshot :exec
INSERT INTO report_snapshots (name, schema_version, payload, updated_at)
VALUES (?1, ?2, ?3, ?4)
ON CONFLICT(name) DO UPDATE SET
    schema_version = excluded.schema_version,
    payload = excluded.payload,
    updated_at = excluded.updated_at;

-- name: GetInvestmentIncomeSnapshot :one
SELECT name, schema_version, payload, updated_at
FROM investment_income_snapshots
WHERE name = ?1
LIMIT 1;

-- name: UpsertInvestmentIncomeSnapshot :exec
INSERT INTO investment_income_snapshots (name, schema_version, payload, updated_at)
VALUES (?1, ?2, ?3, ?4)
ON CONFLICT(name) DO UPDATE SET
    schema_version = excluded.schema_version,
    payload = excluded.payload,
    updated_at = excluded.updated_at;

-- name: GetProjectionSnapshot :one
SELECT name, schema_version, current_networth, monthly_contribution, savings_rate, annual_expenses, journal_hash, last_price_sync, updated_at
FROM projection_snapshots
WHERE name = ?1
LIMIT 1;

-- name: UpsertProjectionSnapshot :exec
INSERT INTO projection_snapshots (name, schema_version, current_networth, monthly_contribution, savings_rate, annual_expenses, journal_hash, last_price_sync, updated_at)
VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9)
ON CONFLICT(name) DO UPDATE SET
    schema_version = excluded.schema_version,
    current_networth = excluded.current_networth,
    monthly_contribution = excluded.monthly_contribution,
    savings_rate = excluded.savings_rate,
    annual_expenses = excluded.annual_expenses,
    journal_hash = excluded.journal_hash,
    last_price_sync = excluded.last_price_sync,
    updated_at = excluded.updated_at;

-- name: ListDistinctPostingAccounts :many
SELECT DISTINCT account
FROM postings
WHERE account IS NOT NULL AND account != ''
ORDER BY account ASC;

-- name: ListDistinctPostingCommodities :many
SELECT DISTINCT commodity
FROM postings
WHERE commodity IS NOT NULL AND commodity != ''
ORDER BY commodity ASC;

-- name: CountPostings :one
SELECT COUNT(*) FROM postings;

-- name: ListAllPostingsOrdered :many
SELECT
    id, transaction_id, date, payee, account, commodity,
    quantity, amount, original_amount, quantity_num, amount_num, original_amount_num,
    status, tag_recurring, tag_period, transaction_begin_line, transaction_end_line,
    file_name, forecast, note, transaction_note, transaction_hash
FROM postings
ORDER BY date ASC, transaction_begin_line ASC, id ASC;

-- name: ListPendingPostings :many
SELECT
    id, transaction_id, date, payee, account, commodity,
    quantity, amount, original_amount, quantity_num, amount_num, original_amount_num,
    status, tag_recurring, tag_period, transaction_begin_line, transaction_end_line,
    file_name, forecast, note, transaction_note, transaction_hash
FROM postings
WHERE status = 'pending'
ORDER BY date DESC, transaction_begin_line ASC, id ASC;

-- name: ListCapitalGainsPostingsByTxIDs :many
SELECT
    id, transaction_id, date, payee, account, commodity,
    quantity, amount, original_amount, quantity_num, amount_num, original_amount_num,
    status, tag_recurring, tag_period, transaction_begin_line, transaction_end_line,
    file_name, forecast, note, transaction_note, transaction_hash
FROM postings
WHERE json_array_length(?1) > 0
  AND transaction_id IN (SELECT value FROM json_each(?1))
  AND account LIKE 'Income:CapitalGains:%'
  AND forecast = 0;

-- name: ListDistinctPostingDatesUntil :many
SELECT DISTINCT date
FROM postings
WHERE date <= ?1;

-- name: ListAllPrices :many
SELECT id, date, commodity_type, commodity_id, commodity_name, quote_commodity, value, source
FROM prices;

-- name: ListPricesByCommodityDesc :many
SELECT id, date, commodity_type, commodity_id, commodity_name, quote_commodity, value, source
FROM prices
WHERE commodity_name = ?1
ORDER BY date DESC, quote_commodity ASC;

-- name: ListPriceDatesInRange :many
SELECT date
FROM prices
WHERE json_array_length(?1) > 0
  AND commodity_name IN (SELECT value FROM json_each(?1))
  AND date >= ?2
  AND date <= ?3;

-- name: ListDistinctPriceCommodities :many
SELECT DISTINCT commodity_name
FROM prices
WHERE commodity_name IS NOT NULL AND commodity_name != '';

-- name: ListDistinctPriceQuotes :many
SELECT DISTINCT quote_commodity
FROM prices
WHERE quote_commodity IS NOT NULL AND quote_commodity != '';

-- name: ListDistinctPriceSources :many
SELECT DISTINCT source
FROM prices
WHERE source IS NOT NULL AND source != '';
