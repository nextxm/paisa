# Paisa Product Roadmap Tracker (2027–2028)

Live execution tracker for the [Product Roadmap](./roadmap.md) and [Architectural Implementation Plan](./design/implementation_roadmap.md).

**Status Legend:** `✅ Done` · `🚧 In Progress` · `📋 Planned` · `⏸️ Deferred`

---

## Recommended Next Queue

1. **1.4** — `fsnotify` file-watcher auto-sync + Git diff/commit panel in `/ledger` (with opt-in auto-commit on UI writes).
2. **1.6** — Refunds, Reimbursements & Receivable Matching (`Assets:Receivable:*` / `#reimbursable` / `^link` + **Net Spend** toggle).
3. **3.7** — Advance Tax / Quarterly Estimated Tax & Tax-Bucket Limit Tracker (India-first).
4. **6.1** — Investable vs. Total Net Worth (excluding primary home/illiquid assets from FIRE) & Financial Health Scorecard.
5. **4.1** — Lightweight Setup / Health Check Banner.

---

## Summary Progress

| Theme | Done | Planned | Deferred |
| :--- | :---: | :---: | :---: |
| **1. Plain-Text Power & Daily Workflow Parity** | 3 | 3 | 0 |
| **2. Intelligent Automation & Low-Friction Capture** | 3 | 1 | 0 |
| **3. Deeper Wealth, Tax & Multi-Entity Scale** | 5 | 4 | 1 |
| **4. Onboarding, Explainability & Companion Sync** | 1 | 1 | 1 |
| **5. Developer & Platform Architecture** | 2 | 1 | 2 |
| **6. Personal Finance Resilience & Planning** | 0 | 3 | 0 |

---

## Theme 1: Plain-Text Power & Daily Workflow Parity

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **1.1** | First-Class `#tags`, `^links` & Metadata | ✅ Done | Now | Added `ExtractAnnotations` (`internal/ledger/tags.go`) across `ledger`/`hledger`/`beancount`, `posting_attributes` persistence (`internal/model/posting_tag`, migration `v23`), `GET /api/tags`, `?tag=` filters on `/api/transaction`, `/api/cash_flow`, and `/api/expense`, plus `#tag`/`^link` pills & filters in `/transactions` and `/cash-flow`. |
| **1.2** | Dialect-Safe Structured Editing & Register Drawer | ✅ Done | Now | Exposed `runtime.ledgerCli`, added `serializeStructuredTransaction` (`transaction_serializer.ts`), wired Status/Narration/Tags into `TransactionDrawer.svelte`, aligned `QuickAddModal.svelte` snake_case keys with `AddTransactionRequest`, and wired `TransactionDrawer` into `accounts/[name]/+page.svelte`. |
| **1.3** | Classic Bank Reconciliation & Inline `balance` Assertions | ✅ Done | Now | Added `GET /api/account/assertions`, `buildRegisterTimeline`, inline `balance`/`pad` pass/fail badges, `Last reconciled` date, and live `Cleared` / `Pending` / `Selected` / `Projected` / `Difference` counters in `accounts/[name]/+page.svelte`. |
| **1.4** | File-Watcher Auto-Sync & Built-In Git Versioning | 📋 Planned | **Now** | Optional `fsnotify` watcher on `journal_path` + included files; Git status, diff, commit panel in `/ledger`, plus opt-in Git auto-commit on UI journal writes (Quick Add, Import, Reconcile, Bulk Triage, Close Account). ([`implementation_roadmap.md` Step 4.8](./design/implementation_roadmap.md)) |
| **1.5** | Receipt & Document Attachments (`document` Directive) | 📋 Planned | Next | Parse `document` directives & `receipt:` metadata; authenticated preview + upload in `TransactionDrawer`. ([`implementation_roadmap.md` Step 4.9](./design/implementation_roadmap.md)) |
| **1.6** | Refunds, Reimbursements & Receivable Matching | 📋 Planned | Next | Track `Assets:Receivable:*` / `#reimbursable` / `^link` pairs + **Net Spend** toggle. ([`implementation_roadmap.md` Step 4.10](./design/implementation_roadmap.md)) |

---

## Theme 2: Intelligent Automation & Low-Friction Capture

> Note: Natural-language quick entry (`POST /api/parser/parse` + `QuickAddModal.svelte`) was already shipped prior to this tracker; remaining payload alignment is tracked in **1.2**.

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **2.1** | Mobile-First PWA & Quick-Capture Mode | ✅ Done | Next | Added `frontend/src/service-worker.ts` (app-shell precache, `/api/*` network-only), `Quick Capture` shortcut in `manifest.webmanifest`, `/capture` route with NLP bar + 1-tap account chips + offline `localStorage` outbox (`8a8447c9`), and mobile **More** overflow menu (`48a0de7c`). |
| **2.3** | Proactive Alerts & Digests | 📋 Planned | Next | Budget pace overrun, spending anomaly, upcoming recurring bill, credit card due date, Advance Tax deadline, LTCG harvest window, FD/bond maturity, allocation drift, stale price sync, and target price alerts + local webhook/email/ntfy dispatch. |
| **2.4** | Price History Export to Ledger Formats | ✅ Done | Next | Backend `GET /api/price/export` (`internal/model/price/export.go`, `internal/server/price.go`) + Market Data UI dialect (`ledger`/`hledger`/`beancount`), date-range, and filter-aware authenticated export (`frontend/src/routes/market-data/+page.svelte`). |
| **2.5** | Price Sync Health & Fallback Provider | ✅ Done | Next | Added `fallback_provider`/`fallback_code` config (`internal/config/config.go`, `schema.json`), automatic fallback & `price_sync_health` tracking (`internal/model/model.go`), `GET /api/price/health` (`internal/server/price.go`), and the Price Sync Health table in `Market Data` (`frontend/src/routes/market-data/+page.svelte`). |

---

## Theme 3: Deeper Wealth, Tax & Multi-Entity Scale

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **3.1** | Multi-Workspace Isolation | ⏸️ Deferred | Later | High refactor cost across global config/DB/cache singletons; running separate `paisa serve -c <config>.yaml --port <port>` or Docker instances already provides hard isolation. Revisit only if daily in-app switching becomes essential. |
| **3.2** | Corporate Actions & Portfolio Integrity | ✅ Done | Next / Later | Added `POST /api/corporate_action/{preview,apply}` (`internal/server/corporate_action.go`), `CorporateActionModal.svelte` on `/wealth` (splits, bonus issues, mergers, ticker renames across dialects), and `evaluateLotIntegrity` (`lot_oversold`, `lot_zero_cost_basis`) in `internal/server/doctor.go`. |
| **3.3** | Tax-Lot Explorer & Optimization Insights | ✅ Done | Next / Later | Added `GET /api/tax_lots` (`internal/server/tax_lots.go`) with unified realized/unrealized FIFO lots, `days_to_ltcg` countdowns, `approaching_ltcg`/`tax_loss_harvest` insights, and `IN`/`US`/`UK`/`AU` jurisdiction presets, plus `TaxLotExplorer.svelte` in `/planning?tab=tax`. |
| **3.4** | Multi-Currency Cost-Basis Depth | ✅ Done | Later | Added `decomposeMultiCurrencyGain` (`internal/server/fx_decomposition.go`), wired source-vs-base currency `asset_gain_base` / `fx_gain_base` into `/api/tax_lots` and `/api/capital_gains`, and displayed FX splits in `TaxLotExplorer.svelte`. |
| **3.5** | Financial-Year Tax / CA Export Pack | ✅ Done | Next | Added `GET /api/export/tax_pack` (`internal/server/tax_pack.go`) bundling `income_statement.csv`, `balance_sheet.csv`, `capital_gains.csv`, and `open_lots.csv` into a 1-click ZIP, wired via `TaxPackExportButton.svelte` on `/reports` and `/planning?tab=tax`. |
| **3.6** | Tax Harvesting v2: Annual LTCG Exemption, Loss Set-Off & Wash-Sale Guard | ✅ Done | **Now** | Added `tax` config (`annual_ltcg_exemption`, `wash_sale_window_days`, `carry_forward_losses`), India-first Sec 112A ₹1.25L LTCG exemption headroom, STCL/LTCL set-off & carry-forward absorption, `tax_gain_harvest` & `wash_sale_warning` insights in `internal/server/tax_lots.go`, and headroom/set-off UI in `TaxLotExplorer.svelte`. ([`implementation_roadmap.md` Step 5.1](./design/implementation_roadmap.md)) |
| **3.7** | Advance Tax / Quarterly Estimated Tax & Tax-Bucket Limit Tracker | 📋 Planned | Next | **India-first** quarterly Advance Tax checkpoints (Jun 15 / Sep 15 / Dec 15 / Mar 15) comparing estimated FY tax on capital gains + dividend/interest/other income against `Expenses:Tax:TDS:*`/`AdvanceTax:*`, plus config-driven deduction/contribution cap tracker (80C, 80CCD(1B), 80D, Old vs. New Regime breakeven; extensible to 401k/IRA/HSA/ISA). ([`implementation_roadmap.md` Step 5.2](./design/implementation_roadmap.md)) |
| **3.8** | Portfolio Risk Analytics & Unified Look-Through | 📋 Planned | Next | Extend `gain_analytics.go` with Max Drawdown (peak-to-trough % & recovery), Annualized Volatility, Sharpe/Sortino, and 1Y/3Y/5Y Rolling Returns; merge direct `Stock` postings with mutual-fund look-through in `portfolio.go` for true single-issuer/sector concentration warnings + asset-location (`taxable`/`tax_deferred`/`tax_exempt`) breakdown. ([`implementation_roadmap.md` Step 5.3](./design/implementation_roadmap.md)) |
| **3.9** | Tax-Aware Rebalancing & Explicit Lot Matching (SpecID) | 📋 Planned | Next | Wire `taxation.EstimateSale` into `ComputeRebalancePlan` (`allocation.go`) to display estimated tax drag on `SELL` actions and prefer tax-optimal lots; respect Beancount explicit `{cost, date}` lot matches before FIFO fallback and unify FY/jurisdiction handling across `/api/capital_gains` and `/api/tax_lots`. ([`implementation_roadmap.md` Step 5.4](./design/implementation_roadmap.md)) |
| **3.10** | Foreign Asset Disclosure (Schedule FA) & Fixed-Income Maturity Ladder | 📋 Planned | Later | **India-first** Calendar-Year (Jan–Dec) Schedule FA CSV export (initial, peak, closing balance, gross proceeds, dividends for foreign holdings using daily prices + FX); optional `maturity_date`/`interest_rate`/`lock_in_until`/`expense_ratio` metadata powering a Maturity Calendar, Idle Cash Drag, Annual TER Fee Drag, and Passive Income Yield-on-Cost view. ([`implementation_roadmap.md` Step 5.5](./design/implementation_roadmap.md)) |

---

## Theme 4: Onboarding, Explainability & Companion Sync

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **4.1** | Lightweight Setup / Health Check Banner | 📋 Planned | Next | Right-sized from a full wizard: show actionable checks and quick fixes when `journal_path`, dialect CLI, or config is missing/misconfigured. |
| **4.2** | Explainable Numbers ("Show Your Work") | ✅ Done | Later | Added `GET /api/explain` (`internal/server/explain.go`, `routes_wealth.go`), `buildBudgetPaceExplain` (`frontend/src/lib/explain.ts`), `ExplainDrawer.svelte`, and clickable audit triggers on Net Worth, XIRR, TWR, Alpha, and Budget Pace across Dashboard, `/wealth`, and `BudgetTab.svelte`. |
| **4.3** | Optional Encrypted Multi-Device Sync | ⏸️ Deferred | Later | Custom E2EE sync & conflict resolution is high-risk to maintain; rely on **Git (`1.4`)**, **Syncthing**, or **Tailscale + PWA (`2.1`)** plus a short setup guide instead. |

---

## Theme 5: Developer & Platform Architecture

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **5.1** | Retire Legacy `/v1` (`src/`) UI | ✅ Done | Now | Removed legacy `src/` UI, root `svelte.config.js`/`vite.config.ts`, `web/static/v1`, `/v1/*` routes in `server.go`/`web.go`, and dual-frontend build stages across `Makefile`, Dockerfiles, and GitHub Actions workflows. |
| **5.2** | Native Go Incremental Ledger Parser | ⏸️ Deferred | Later | Reproducing `ledger`, `hledger`, and `beancount` booking/directives in Go is a multi-year compiler project; rely on real CLIs + **`1.4` (`fsnotify`)** + SQLite caching and targeted directive parsers instead. |
| **5.3** | Typed API Consolidation (Connect-RPC) | ⏸️ Deferred | Later | Rewriting 40+ working Gin REST endpoints has high churn for low user value; keep Gin REST as primary API and freeze or retire the partial Connect-RPC prototype. |
| **5.4** | Scoped API Keys & Webhooks | 📋 Planned | Later | Scoped personal API keys, local webhooks (`sync.completed`, `sync.failed`), and provider plugin contracts. |
| **5.5** | Playwright E2E Smoke Suite | ✅ Done | Next | Added `frontend/playwright.config.ts`, 6 Chromium smoke tests in `frontend/e2e/smoke.spec.ts` (Dashboard, Transactions running balance, Wealth closed toggle, Quick Capture payload, Journal Editor tree, Mobile nav/FAB), `test:e2e` script, and CI step in `.github/workflows/test.yml`. |

---

## Theme 6: Personal Finance Resilience & Planning

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **6.1** | Investable vs. Total Net Worth & Financial Health Scorecard | 📋 Planned | **Now** | Add account/asset liquidity classification (`liquid`, `investable`, `illiquid`, `primary_residence`) so FIRE/Monte Carlo (`dna.go`) excludes primary home & illiquid assets; add Dashboard & `/reports` Financial Health Scorecard (Emergency Fund Runway in months of *essential* expenses, Essential vs. Discretionary 50/30/20 split, DTI, Debt-to-Asset, Lifestyle Creep, Passive Income Coverage, Investable FIRE %). ([`implementation_roadmap.md` Step 5.6](./design/implementation_roadmap.md)) |
| **6.2** | Debt Payoff Planner & 30/60/90-Day Liquidity Forecast | 📋 Planned | Next | Add optional `interest_rate` and `min_payment`/`emi` on liability accounts for Avalanche vs. Snowball payoff comparison, extra prepayment interest savings, "Prepay vs. Invest" post-tax trade-off, and Credit Card >30% utilization alerts; project checking balances 30/60/90 days forward using Recurring bills, CC due dates, and expected income. ([`implementation_roadmap.md` Step 5.7](./design/implementation_roadmap.md)) |
| **6.3** | Retirement & Monte Carlo v2 + Protection/Estate Checklist | 📋 Planned | Later | Upgrade `simulator.go` with Real (inflation-adjusted) XIRR/Net Worth toggle, withdrawal tax drag %, glide-path allocation, post-FIRE income streams (pension/rental/NPS annuity), and historical crash stress tests (2000/2008); add lightweight local Protection & Estate Checklist (Term Life/Health cover adequacy, policy renewals, account nominee verification status). ([`implementation_roadmap.md` Step 5.8](./design/implementation_roadmap.md)) |

---

## Unplanned / Quality-of-Life Improvements Shipped Alongside Tracker

- **Account-filtered running balances & credit-first same-date ordering (`4487e2c7`, `c998ecda`):** Pagination-safe actual-currency `running_balances` / `running_balance_by_commodity` on `GET /api/transaction` and `/transactions` (Transactions & Postings views).
- **Closed account detection & "Include closed" toggle (`a8299a1f`, `1460b64b`):** Detect Beancount `close`, Ledger `; closed ... on ...`, and `inactive` config, filter out by default, and expose `<IncludeClosedToggle />` on Wealth and Transactions.
- **Journal Editor layout polish (`b62f88e8`):** Collapsed folders by default (root level only) and `20% / 50% / 30%` 3-pane split.
- **Dashboard Cash Flow month labels (`3f5f8812`):** Replaced `"Last Month In/Out"` with actual month (`MMM YYYY In/Out`).
