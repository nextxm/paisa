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

#### Step 4.5: First-Class `#tags`, `^links` & Custom Metadata End-to-End (#1) ✅

- [x] **Backend (`internal/ledger/tags.go`, `internal/ledger/ledger.go`, `internal/model/posting_tag/`, `internal/model/transaction/transaction.go`)**:
  - [x] Parse and persist general `#tags`, Beancount `^links`, and key-value `metadata` (migration `v23`) across `ledger`, `hledger`, and `beancount` dialects.
  - [x] Populate `tags` on `GET /api/transaction` and add `GET /api/tags` + `?tag=` filtering to `/api/cash_flow` and `/api/expense`.
- [x] **Frontend**:
  - [x] Wire `allTags` and `tagFilter` in `frontend/src/routes/transactions/+page.svelte` and `/cash-flow` to real backend tags and add tag/link pills on transaction rows and `TransactionDrawer.svelte`.

#### Step 4.6: Dialect-Safe Structured Editing, Quick-Add Fix & Register Drawer (#2)

- [x] **Frontend (`TransactionDrawer.svelte`, `QuickAddModal.svelte`, `accounts/[name]/+page.svelte`)**:
  - [x] Update `serializeStructured()` in `TransactionDrawer.svelte` to respect `runtime.ledgerCli` (`beancount` quotes + `*`/`!` flag) and preserve `#tags`, `^links`, status, and posting comments/lot costs.
  - [x] Align `QuickAddModal.svelte` payload keys (`from_account`, `to_account`, `to_amount`, `to_commodity`, `exchange_rate`) with `AddTransactionRequest` in `internal/server/add.go` and add status/`#tags` inputs.
  - [x] Wire `TransactionDrawer` into `frontend/src/routes/accounts/[name]/+page.svelte` so clicking a register row opens the edit drawer directly.

#### Step 4.7: Classic Bank Reconciliation & Inline `balance` Assertion Visibility (#3)

- [x] **Backend & Frontend (`internal/server/reconcile.go`, `accounts/[name]/+page.svelte`)**:
  - [x] Surface existing `balance` / `pad` assertions inline in the account register with pass/fail status and last-reconciled date.
  - [x] Add live **Cleared Balance**, **Pending/Uncleared Total**, and **Statement Difference** counters in the Reconcile Statement panel while toggling items.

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

---

## 🧭 Phase 5: Advisory, Tax & Personal Finance Intelligence (India-First)

**Focus**: Elevating Paisa from historical bookkeeping to advisor-grade tax optimization, portfolio risk diagnostics, and personal finance resilience, with India-first defaults and config-driven templates for other jurisdictions.

### Step 5.1: Tax Harvesting v2 — Annual LTCG Exemption, Loss Set-Off & Wash-Sale Guard (`3.6`) ✅

- [x] **Config & Backend (`internal/config/config.go`, `internal/taxation/`, `internal/server/tax_lots.go`, `internal/server/harvest.go`)**:
  - [x] Add optional `tax` config for annual LTCG exemption (India default: Sec 112A `125000`) and per-FY carried-forward STCL/LTCL balances.
  - [x] Compute **FY Exemption Headroom** (realized LTCG vs. annual allowance) and **Net Taxable Capital Gain** after applying set-off rules (STCL offsets STCG + LTCG; LTCL offsets LTCG only).
  - [x] Flag tax-gain harvesting opportunities (up to remaining exemption headroom) and optional 30-day wash-sale / bed-and-breakfast warnings.
- [x] **Frontend (`TaxLotExplorer.svelte`, `/planning?tab=tax`)**:
  - [x] Add an FY **LTCG Exemption Headroom** progress bar, Net Taxable Gain after Set-Off summary, and tax-gain vs. tax-loss harvest recommendation badges.

### Step 5.2: Advance Tax / Quarterly Estimated Tax & Tax-Bucket Limit Tracker (`3.7`) ✅

- [x] **Config & Backend (`internal/config/config.go`, `internal/server/routes_planning.go`)**:
  - [x] Add config-driven `tax.buckets` mapping ledger accounts/tags to annual deduction/contribution caps (India presets: `80C`, `80CCD(1B)`, `80D`; extensible to `401k`/`IRA`/`HSA`/`ISA`).
  - [x] Add `GET /api/tax/summary?fy=...` aggregating realized capital gains, taxable dividends/interest, and configured tax-paid accounts (`Expenses:Tax:TDS:*`, `Expenses:Tax:AdvanceTax:*`) against India quarterly Advance Tax installments (Jun 15 `15%`, Sep 15 `45%`, Dec 15 `75%`, Mar 15 `100%`) plus an Old vs. New Regime breakeven helper.
- [x] **Frontend (`/planning?tab=tax`)**:
  - [x] Render quarterly Advance Tax checkpoint cards and deduction/contribution cap progress bars with remaining FY headroom.

### Step 5.3: Portfolio Risk Analytics & Unified Look-Through (`3.8`) ✅

- [x] **Backend (`internal/server/gain_analytics.go`, `internal/server/portfolio.go`, `internal/config/config.go`)**:
  - [x] Extend `gain_analytics.go` to compute **Max Drawdown %** (and recovery duration), **Annualized Volatility**, **Sharpe / Sortino Ratio**, and **1Y/3Y/5Y Rolling Returns** from the daily TWR series.
  - [x] Merge direct `Stock` postings with mutual-fund look-through holdings in `portfolio.go` to surface unified single-issuer and sector concentration warnings (e.g., >5–10% issuer, >25% sector).
  - [x] Add optional account `tax_wrapper` (`taxable` | `tax_deferred` | `tax_exempt`) metadata for Asset Location reporting.
- [x] **Frontend (`frontend/src/routes/wealth/+page.svelte`, `PortfolioTab.svelte`)**:
  - [x] Display risk metrics alongside TWR/XIRR/Alpha, add a Unified Exposure & Concentration Warnings panel, and show Asset Location breakdown.

### Step 5.4: Tax-Aware Rebalancing & Explicit Lot Matching (`3.9`) ✅

- [x] **Backend (`internal/server/allocation.go`, `internal/server/capital_gain.go`, `internal/server/tax_lots.go`)**:
  - [x] Wire `taxation.EstimateSale` into `ComputeRebalancePlan` (`full_rebalance`) to estimate capital-gains tax drag per `SELL` action and prefer LTCG/loss lots.
  - [x] Respect explicit Beancount `{cost, date}` lot matches where present before falling back to FIFO, and unify jurisdiction/FY helpers across `/api/capital_gains` and `/api/tax_lots`.
- [x] **Frontend (`frontend/src/routes/wealth/+page.svelte`)**:
  - [x] Show `Est. Tax Drag` column and cash-injection vs. sell-tax comparison in the Rebalance table.

### Step 5.5: Foreign Asset Disclosure (Schedule FA) & Fixed-Income Maturity Ladder (`3.10`) ✅

- [x] **Config & Backend (`internal/server/schedule_fa.go`, `internal/config/config.go`)**:
  - [x] Add `GET /api/tax/schedule_fa?year=YYYY` computing Calendar-Year (Jan 1 – Dec 31) initial value, daily **peak balance**, closing balance, gross sale proceeds, and dividend/interest income for non-base-currency foreign holdings (exportable as CSV and bundled in Tax Pack ZIP).
  - [x] Add optional `maturity_date`, `interest_rate`, `lock_in_until`, and `expense_ratio` metadata on accounts/commodities to compute a **Maturity & Lock-in Calendar**, **Idle Cash Drag**, **Annual TER Fee Drag**, and **Passive Income Yield-on-Cost**.
- [x] **Frontend (`/planning?tab=tax`, `/wealth`)**:
  - [x] Add Schedule FA view/export and a Fixed-Income Maturity & Fee Drag panel.

### Step 5.6: Investable vs. Total Net Worth & Financial Health Scorecard (`6.1`) ✅

- [x] **Config & Backend (`internal/config/config.go`, `internal/projection/dna/dna.go`, `internal/server/dashboard.go`, `internal/server/report_summary.go`)**:
  - [x] Add optional account liquidity classification (`liquid` | `investable` | `illiquid` | `primary_residence`) and expense classification (`essential` | `discretionary`).
  - [x] Compute **Investable Net Worth** separately from **Total Net Worth** and use Investable Net Worth as the default starting corpus in `dna.ExtractProfile` / FIRE projections.
  - [x] Add a Financial Health Ratios payload: Emergency Fund Runway (months of essential expenses), 50/30/20 Needs/Wants/Savings split, DTI, Debt-to-Asset, Lifestyle Creep (expense vs. income CAGR), Passive Income Coverage %, and Investable FIRE %.
- [x] **Frontend (`+page.svelte`, `/reports`, `/planning`)**:
  - [x] Surface the Financial Health Scorecard widget on Dashboard and `/reports`, and show Total vs. Investable Net Worth toggle in Wealth/Planning.

### Step 5.7: Debt Payoff Planner & 30/60/90-Day Liquidity Forecast (`6.2`) ✅

- [x] **Config & Backend (`internal/config/config.go`, `internal/server/liabilities/`, `internal/server/recurring.go`)**:
  - [x] Add optional `interest_rate` and `min_payment` (`emi`) on liability accounts; build a Debt Payoff simulator comparing **Avalanche** vs. **Snowball**, extra prepayment interest savings, and **"Prepay Loan vs. Invest"** post-tax comparison.
  - [x] Add Credit Card utilization % (`balance / credit_limit`) warnings (`>30%`).
  - [x] Build a **30/60/90-Day Liquidity Forecast** endpoint projecting checking account balances using `Recurring` bills, upcoming CC due dates, and expected income.
- [x] **Frontend (`/wealth?tab=liabilities`, `/cash-flow`)**:
  - [x] Add the Debt Payoff & Prepayment tab/panel and the 30/60/90-day checking balance runway chart.

### Step 5.8: Retirement & Monte Carlo v2 + Protection/Estate Checklist (`6.3`) ✅

- [x] **Backend (`internal/projection/simulator/simulator.go`, `internal/config/config.go`)**:
  - [x] Add **Real (inflation-adjusted) Returns** mode, **Withdrawal Tax Drag %**, **Glide-Path** return/volatility schedule, **Post-FIRE Income Streams** (pension, rental, NPS annuity), and **Historical Stress Tests** (2000/2008 sequence-of-returns paths).
  - [x] Add lightweight local config for **Protection & Estate Readiness** (Term Life & Health cover amounts/renewals, account `nominee_verified` status).
- [x] **Frontend (`/planning`, `/reports`)**:
  - [x] Expose Real vs. Nominal toggle, post-FIRE income streams, stress-test overlays in Planning, and a Protection & Nominee Readiness card in `/reports`.
