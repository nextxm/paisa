# Detailed Architectural Implementation Plan: Paisa v2.0

This document is the granular execution roadmap for the Paisa architecture evolution. It breaks down the high-level goals into atomic developer tasks.

---

## ⚡ Phase 1: High-Performance Sync & Responsiveness

**Focus**: Performance optimization and non-blocking user experience.

### Step 1.1: Incremental File Hashing (Sync Optimization)

- [ ] **Core Utility**: Create `internal/utils/hash.go` with a `SHA256File(path string) (string, error)` helper.
- [ ] **Data Model**:
  - [ ] Define a `Metadata` struct in `internal/model/model.go` (Key: string, Value: string).
  - [ ] Run migration for the `metadata` table.
- [ ] **Persistence Layer**:
  - [ ] Implement `GetMetadata(db, key)` and `SetMetadata(db, key, value)`.
- [ ] **Sync Logics**:
  - [ ] Update `SyncJournal` to fetch the cached hash from the database.
  - [ ] Skip the Ledger CLI validation and parsing if the file hash matches.
  - [ ] Only update the stored hash in SQLite _after_ a successful full sync.

### Step 1.2: Asynchronous Task Runner (Go Backend)

- [ ] **Job Manager**:
  - [ ] Create `internal/service/worker/` package.
  - [ ] Define a `Job` state machine (Pending, Running, Completed, Failed).
  - [ ] Implement a thread-safe `JobRegistry` to store current and historical job states.
- [ ] **API Refactor**:
  - [ ] Update `POST /api/sync` in `internal/server/sync.go` to return a `202 Accepted` with a `job_id`.
  - [ ] Add `GET /api/jobs/:id` for the frontend to poll status.
- [ ] **Long-Running Process Handling**:
  - [ ] Wrap XIRR calculations and price scrapers into the new Job system.

### Step 1.3: Svelte Interactive Progress UI

- [ ] **Reactivity**:
  - [ ] Create `src/lib/stores/jobs.ts` to manage global task state in the frontend.
  - [ ] Implement a polling mechanism (or SSE client) that starts when a `job_id` is received.
- [ ] **Components**:
  - [ ] Design a subtle "Syncing Records..." loader for the main header.
  - [ ] Implement a "Sync History" or "Log Viewer" overlay to see background job outcomes.
  - [ ] Add toast notifications for critical failures (e.g., "Ledger Parsing Error at line 142").

---

## 🔌 Phase 2: Refactoring & Svelte 5 Modernization

**Focus**: Maintenance, extensibility, and modern frontend paradigms.

### Step 2.1: Scraper Interface & Decoupling

- [ ] **Core Abstraction**:
  - [ ] Define a `PriceProvider` interface in `internal/scraper/`.
  - [ ] Refactor existing providers (Google Finance, Yahoo, MFAPI) to strictly implement this interface.
- [ ] **Plugin System Prototype**:
  - [ ] Explore a directory-based "adapter" approach for custom CSV/JSON importers.
  - [ ] Document the "External Provider" JSON format for local custom rates.

### Step 2.2: Design System & Svelte 5 Migration

- [ ] **Svelte 5 Bridge**:
  - [ ] Bump `svelte` and `@sveltejs/kit` versions in `package.json`.
  - [ ] Enable the Svelte 4 compatibility layer for existing components.
- [ ] **CSS Modernization**:
  - [ ] Identify and replace Bulma specific classes (e.g., `is-primary`, `level`, `columns`) with **Tailwind/DaisyUI** equivalents.
  - [ ] Port the `Modal` and `Tab` logic from Bulma JavaScript to pure Svelte 5 Runes.
- [ ] **Component Refactoring**:
  - [ ] Rewrite `AccountTree.svelte` to use **Svelte 5 Runes** (`$state`, `$derived`) for hierarchical rendering.

### Step 2.3: Global State (Stores) Modernization

- [ ] **Store Refactor**:
  - [ ] Migrate `src/store.ts` to a Svelte 5 class-based state manager.
  - [ ] Replace `writable` and `derived` with native `$state` and `$derived` runes.
  - [ ] Decouple UI state from persistent configuration state.

---

## 🔗 Phase 3: Scalability & Modernization

**Focus**: Network efficiency and native Go capabilities.

### Step 3.1: Typed API Prototype (Connect/Protobuf)

- [ ] **Schema Definition**: Create `proto/api.proto` with messages for `Transaction`, `Posting`, and `AccountBalance`.
- [ ] **Backend Implementation**:
  - [ ] Integrate **Connect-Go** into the Gin engine.
  - [ ] Implement a sample gRPC-compatible endpoint for fetching the `Account Tree`.
- [ ] **Frontend Client**:
  - [ ] Use `@bufbuild/connect-web` to generate a typed TypeScript client.
  - [ ] Replace the manual `fetch()` calls in `src/lib/api.ts` with the typed client.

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

- [ ] **Backend (`internal/budget/budget.go`, `internal/server/budget.go`)**:
  - [ ] Support hierarchical parent/child account rollups so budgeting `Expenses:Food` aggregates actuals across `Expenses:Food:*` unless overridden by a more specific child target.
  - [ ] Extend `budget.targets` config (`internal/config/config.go`) to support `cadence` (`monthly` | `quarterly` | `annual`) and `sinking_fund: true` (prorated monthly accrual + carried-forward reserve).
- [ ] **Frontend (`frontend/src/lib/components/cash-flow/BudgetTab.svelte`)**:
  - [ ] Render expandable parent/child budget trees showing rolled-up actuals vs. leaf targets.
  - [ ] Add cadence (`Monthly` / `Quarterly` / `Annual`) and sinking-fund controls in the **Edit Budgets** editor, adjusting `evaluateBudgetPace` so annual bills do not trigger false mid-month overrun alerts.

#### Step 4.3: Server-Side Transaction Pagination & Advanced Querying (#7)

- [ ] **Backend (`internal/server/transaction.go`)**:
  - [ ] Return `total_count` alongside `transactions` in `GET /api/transaction` so the UI knows total matching rows when `limit`/`offset` are passed.
  - [ ] Add `?status=cleared|pending|unmarked` and `?tag=<name>` filters to `GetTransactionsHandler`.
- [ ] **Frontend (`frontend/src/routes/transactions/+page.svelte`)**:
  - [ ] Replace the full-journal fetch + client-side `slice(0, 250)` with server-side paginated queries (`limit`/`offset` or cursor) and explicit "Load more" / page controls.
  - [ ] Expose `amount_min`, `amount_max`, `commodity`, and `status` filters in the filter bar and persist them in Saved Searches.

#### Step 4.4: Investment Benchmarking, TWR & FX vs. Price Attribution (#6)

- [ ] **Backend (`internal/server/gain.go`, `internal/xirr/`)**:
  - [ ] Compute **Time-Weighted Return (TWR)** alongside XIRR on `Gain` and `AccountGain` so returns are measurable independently of deposit/withdrawal timing.
  - [ ] Add **Benchmark Comparison** (`?benchmark=<commodity>`) using historical prices from `prices` to compute a Public Market Equivalent (PME) XIRR/growth series over the exact same cashflow dates.
  - [ ] Decompose `GainAmount` into **Asset Price Return** vs. **FX Return** for non-base-currency holdings (`currency_exposure.go` / `gain.go`).
- [ ] **Frontend (`frontend/src/routes/wealth/+page.svelte`)**:
  - [ ] Add a benchmark selector (e.g., `NIFTY50`, `SPY`) on the Investments tab and overlay benchmark performance on the account/portfolio chart.
  - [ ] Display `TWR %` next to `XIRR %` and show FX vs. Price return columns for foreign-currency holdings.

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
