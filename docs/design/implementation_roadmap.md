# Detailed Architectural Implementation Plan: Paisa v2.0

This document is the granular execution roadmap for the Paisa architecture evolution. It breaks down the high-level goals into atomic developer tasks.

---

## ⚡ Phase 1: High-Performance Sync & Responsiveness ✅

**Focus**: Performance optimization and non-blocking user experience.

### Step 1.1: Incremental File Hashing (Sync Optimization) ✅

- [x] **Core Utility**: `internal/utils/hash.go` implements `SHA256File` and `SHA256Files`.
- [x] **Data Model & Persistence**: `internal/model/metadata/metadata.go` + migrations store key/value metadata (`GetOrDefault`, `Set`).
- [x] **Sync Logic**: `model.SyncJournal` hashes journal files, skips CLI re-parsing when unchanged, and persists the hash only after a successful sync.

### Step 1.2: Asynchronous Task Runner (Go Backend) ✅

- [x] **Job Manager**: `internal/service/worker/worker.go` implements `Job` state machine and recoverable `Registry`.
- [x] **API Refactor**: `POST /api/sync` returns `202 Accepted` with `job_id`, paired with `GET /api/jobs/:id` and `GET /api/jobs/stream` (SSE).
- [x] **Long-Running Process Handling**: `Sync` runs journal sync, price scrapers, and `service.WarmXIRRCache` inside the background worker.

### Step 1.3: Svelte Interactive Progress UI ✅

- [x] **Reactivity & Components**: Implemented in `frontend/src/routes/+layout.svelte` and `frontend/src/lib/api.ts` (SSE/polling job tracking, header `v2 · Syncing/Synced` indicator, and Background Jobs popover). _(Legacy `src/lib/stores/jobs.ts` path is no longer relevant since `frontend/` is primary at `/`.)_

---

## 🔌 Phase 2: Refactoring & Svelte 5 Modernization ✅ _(Superseded / Completed in `frontend/`)_

**Focus**: Maintenance, extensibility, and modern frontend paradigms.

### Step 2.1: Scraper Interface & Decoupling

- [x] **Core Abstraction**: `price.PriceProvider` interface (`internal/model/price/provider.go`) implemented by Yahoo, MFAPI, FinBodhi, NPS, SIF, Metal, AlphaVantage, and Local providers (`internal/scraper/scraper.go`).
- [~] **Plugin System Prototype (Custom CSV/JSON Adapter)**: _Superseded / Not Relevant_ — custom statement parsing is now handled by Smart Ingestion (`frontend/src/lib/statement_parsers.ts`, `import_preset`, `ColumnMapperModal`, `RuleStudioModal`).

### Step 2.2 & 2.3: Design System, Svelte 5 & Store Modernization ✅ _(Completed via `frontend/`)_

- [x] **Svelte 5 + Tailwind v4**: `frontend/` (`svelte ^5.20.2`, `@tailwindcss/vite ^4.0.9`) is built natively with Svelte 5 Runes (`$state`, `$derived`, `$effect`) and Tailwind CSS with zero Bulma, and is served as the primary UI at `/`.
- [~] **Legacy `src/` (`/v1`) Migration**: _Not Relevant_ — migrating legacy Bulma components and `src/store.ts` in `/v1` is unnecessary now that `frontend/` is the primary application.

---

## 🔗 Phase 3: Scalability & Modernization

**Focus**: Network efficiency and native Go capabilities.

### Step 3.1: Typed API Prototype (Connect/Protobuf) _(Partially Done)_

- [x] **Schema & Backend & Client Prototype**: `proto/`, `internal/gen/paisa/v1/paisav1connect/`, `internal/server/connect_service.go` (`GetConfig`, `UpdateConfig`, `GetAccountTree`), and `frontend/src/lib/connect.ts` are implemented.
- [ ] **Remaining Endpoints**: Migrate remaining REST endpoints beyond `Config` and `AccountTree` to Connect-RPC if desired.

### Step 3.2: Native Parsing & Incremental Logic

- [ ] **Go Parser Evaluation**:
  - [ ] Write a prototype native Go parser targeting the subset of Ledger format used in Paisa.
  - [ ] Target a 10x speed improvement over external CLI calls.
- [ ] **Incremental Logic**:
  - [ ] Read only the "trailing" lines of the ledger file (newest transactions) if the header hash matches.

### Step 3.3: Multi-Workspace Isolation

- [ ] **Configuration Expansion**: Update `paisa.yaml` to allow defining an array of workspace directories.
- [ ] **Session & State**:
  - [ ] Implement a workspace switcher in the UI.
  - [ ] Ensure the SQLite database remains scoped or namespaced per workspace.

---

## 🎯 Phase 4: Plaintext Accounting & Personal Finance Power-User Gaps

**Focus**: Closing high-impact daily workflow, analytical, and data-integrity gaps for Ledger/hledger/Beancount users.

### Wave 1 — Immediate Priority (Order: #10 → #8 → #7 → #6)

#### Step 4.1: Global "As-Of Date" Time Travel & Consolidated Financial Reports (#10)

- [x] **Backend (`as_of_date` Coverage)**:
  - [x] Extend `internal/server/as_of_date.go` usage across `/api/dashboard`, `/api/networth`, `/api/cash_flow`, and `/api/income_statement` (bypassing `report_snapshots` when `as_of_date` is non-today).
  - [x] Add `GET /api/report/summary?from=...&to=...` (or `?period=YYYY-MM|YYYY`) returning combined Net Worth, Income Statement, Cash Flow, and Tax Summary for printable/exportable reports.
- [x] **Frontend**:
  - [x] Add a global **As-Of Date** picker in the top bar / workspace header (persisted in URL/store) wired into Dashboard, `/wealth`, and `/cash-flow`.
  - [x] Add a printable / PDF **Monthly & Annual Financial Review** view with clean `@media print` styling.

#### Step 4.2: Budgeting — Hierarchy Rollups & Sinking Funds / Annual Targets (#8)

- [x] **Backend (`internal/budget/budget.go`, `internal/server/budget.go`)**:
  - [x] Support hierarchical parent/child account rollups so budgeting `Expenses:Food` aggregates actuals across `Expenses:Food:*` unless overridden by a more specific child target.
  - [x] Extend `budget.targets` config (`internal/config/config.go`) to support `cadence` (`monthly` | `quarterly` | `annual`) and `sinking_fund: true` (prorated monthly accrual + carried-forward reserve).
- [x] **Frontend (`frontend/src/lib/components/cash-flow/BudgetTab.svelte`)**:
  - [x] Render expandable parent/child budget trees showing rolled-up actuals vs. leaf targets.
  - [x] Add cadence (`Monthly` / `Quarterly` / `Annual`) and sinking-fund controls in the **Edit Budgets** editor, adjusting `evaluateBudgetPace` so annual bills do not trigger false mid-month overrun alerts.

#### Step 4.3: Server-Side Transaction Pagination & Advanced Querying (#7)

- [x] **Backend (`internal/server/transaction.go`)**:
  - [x] Return `total_count` alongside `transactions` in `GET /api/transaction` so the UI knows total matching rows when `limit`/`offset` are passed.
  - [x] Add `?status=cleared|pending|unmarked` and `?tag=<name>` filters to `GetTransactionsHandler`.
- [x] **Frontend (`frontend/src/routes/transactions/+page.svelte`)**:
  - [x] Replace the full-journal fetch + client-side `slice(0, 250)` with server-side paginated queries (`limit`/`offset` or cursor) and explicit "Load more" / page controls.
  - [x] Expose `amount_min`, `amount_max`, `commodity`, and `status` filters in the filter bar and persist them in Saved Searches.

#### Step 4.4: Investment Benchmarking, TWR & FX vs. Price Attribution (#6)

- [x] **Backend (`internal/server/gain.go`, `internal/xirr/`)**:
  - [x] Compute **Time-Weighted Return (TWR)** alongside XIRR on `Gain` and `AccountGain` so returns are measurable independently of deposit/withdrawal timing.
  - [x] Add **Benchmark Comparison** (`?benchmark=<commodity>`) using historical prices from `prices` to compute a Public Market Equivalent (PME) XIRR/growth series over the exact same cashflow dates.
  - [x] Decompose `GainAmount` into **Asset Price Return** vs. **FX Return** for non-base-currency holdings (`currency_exposure.go` / `gain.go`).
- [x] **Frontend (`frontend/src/routes/wealth/+page.svelte`)**:
  - [x] Add a benchmark selector (e.g., `NIFTY50`, `SPY`) on the Investments tab and overlay benchmark performance on the account/portfolio chart.
  - [x] Display `TWR %` next to `XIRR %` and show FX vs. Price return columns for foreign-currency holdings.

---

### Wave 2 — Next Priority (#1, #2, #3, #4, #5, #9)

#### Step 4.5: First-Class `#tags`, `^links` & Custom Metadata End-to-End (#1)

- [ ] **Backend (`internal/ledger/ledger.go`, `internal/model/posting/posting.go`, `internal/model/transaction/transaction.go`)**:
  - [ ] Parse and persist general `#tags`, Beancount `^links`, and key-value `metadata` (with SQLite migration) across `ledger`, `hledger`, and `beancount` dialects.
  - [ ] Populate `tags` on `GET /api/transaction` and add tag filtering to `/api/cash_flow` and `/api/expense`.
- [ ] **Frontend**:
  - [ ] Wire `allTags` and `tagFilter` in `frontend/src/routes/transactions/+page.svelte` to real backend tags and add tag pills on transaction rows and `TransactionDrawer.svelte`.

#### Step 4.6: Dialect-Safe Structured Editing, Quick-Add Fix & Register Drawer (#2)

- [ ] **Frontend (`TransactionDrawer.svelte`, `QuickAddModal.svelte`, `accounts/[name]/+page.svelte`)**:
  - [ ] Update `serializeStructured()` in `TransactionDrawer.svelte` to respect `runtime.ledgerCli` (`beancount` quotes + `*`/`!` flag) and preserve `#tags`, `^links`, status, and posting comments/lot costs.
  - [ ] Align `QuickAddModal.svelte` payload keys (`from_account`, `to_account`, `to_amount`, `to_commodity`, `exchange_rate`) with `AddTransactionRequest` in `internal/server/add.go` and add status/`#tags` inputs.
  - [ ] Wire `TransactionDrawer` into `frontend/src/routes/accounts/[name]/+page.svelte` so clicking a register row opens the edit drawer directly.

#### Step 4.7: Classic Bank Reconciliation & Inline `balance` Assertion Visibility (#3)

- [ ] **Backend & Frontend (`internal/server/reconcile.go`, `accounts/[name]/+page.svelte`)**:
  - [ ] Surface existing `balance` / `pad` assertions inline in the account register with pass/fail status and last-reconciled date.
  - [ ] Add live **Cleared Balance**, **Pending/Uncleared Total**, and **Statement Difference** counters in the Reconcile Statement panel while toggling items.

#### Step 4.8: File Watcher Auto-Sync & Git Integration (#4)

- [ ] **Backend & Frontend**:
  - [ ] Add optional `fsnotify` watcher on `journal_path` and included files to trigger debounced background syncs on external editor saves.
  - [ ] Add read-only/opt-in Git status, diff viewer, and commit action in `/ledger` (`LedgerToolsPanels.svelte`).

#### Step 4.9: Receipt & Document Attachments (`document` Directive) (#5)

- [ ] **Backend & Frontend**:
  - [ ] Support parsing/linking Beancount `document` directives and `receipt:` metadata paths, with an authenticated file-preview endpoint and upload/attach action in `TransactionDrawer.svelte`.

#### Step 4.10: Refunds, Reimbursements & Receivable Matching (#9)

- [ ] **Backend & Frontend**:
  - [ ] Track open reimbursements (`Assets:Receivable:*` or `#reimbursable` / `^link`) and add a **Net Spend** toggle (gross expense minus matched refunds) in Cash Flow & Budgets.
