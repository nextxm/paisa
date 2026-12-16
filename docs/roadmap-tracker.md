# Paisa Product Roadmap Tracker (2027–2028)

Live execution tracker for the [Product Roadmap](./roadmap.md) and [Architectural Implementation Plan](./design/implementation_roadmap.md).

**Status Legend:** `✅ Done` · `🚧 In Progress` · `📋 Planned` · `⏸️ Deferred`

---

## Recommended Next Queue

1. **1.4** — `fsnotify` file-watcher auto-sync + Git diff/commit panel in `/ledger` (with opt-in auto-commit on UI writes).
2. **1.6** — Refunds, Reimbursements & Receivable Matching (`Assets:Receivable:*` / `#reimbursable` / `^link` + **Net Spend** toggle).
3. **4.1** — Lightweight Setup / Health Check Banner.
4. **2.3** — Proactive Alerts & Digests (budget pace, CC due dates, Advance Tax deadlines, LTCG harvest windows, FD maturities, drift bands).

---

## Summary Progress

| Theme | Done | Planned | Deferred |
| :--- | :---: | :---: | :---: |
| **1. Plain-Text Power & Daily Workflow Parity** | 3 | 3 | 0 |
| **2. Intelligent Automation & Low-Friction Capture** | 3 | 1 | 0 |
| **3. Deeper Wealth, Tax & Multi-Entity Scale** | 9 | 0 | 1 |
| **4. Onboarding, Explainability & Companion Sync** | 1 | 1 | 1 |
| **5. Developer & Platform Architecture** | 2 | 1 | 2 |
| **6. Personal Finance Resilience & Planning** | 3 | 0 | 0 |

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
| **2.3** | Proactive Alerts & Digests | 🚧 In Progress | Next | Phase A (Dashboard **Needs Attention** Action Center via `GET /api/alerts`) shipped (`internal/server/alerts.go`, `frontend/src/routes/+page.svelte`) aggregating liquidity overdrafts, CC >30% utilization, Advance Tax checkpoints, LTCG headroom, FD maturities, stale/error prices, and Doctor findings; external webhook/email/ntfy digests remain planned. |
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
| **3.7** | Advance Tax / Quarterly Estimated Tax & Tax-Bucket Limit Tracker | ✅ Done | Next | Added `tax.buckets`/`tax.tax_paid_accounts` config, `GET /api/tax/summary` (`internal/server/tax_summary.go`) with India quarterly Advance Tax checkpoints (Jun/Sep/Dec/Mar), Old vs. New Regime breakeven comparison, and 80C/80CCD(1B)/80D cap tracking, plus `TaxSummaryPanel.svelte` in `/planning?tab=tax`. ([`implementation_roadmap.md` Step 5.2](./design/implementation_roadmap.md)) |
| **3.8** | Portfolio Risk Analytics & Unified Look-Through | ✅ Done | Next | Added `computeRiskMetrics` (Max Drawdown, recovery days, Volatility, Sharpe/Sortino, 1Y/3Y/5Y Rolling Returns) in `gain_analytics.go`, merged direct `Stock` holdings with MF look-through + `concentration_warnings` + `asset_location` (`accounts[].tax_wrapper`) in `portfolio.go`, and wired into `/wealth` & `PortfolioTab.svelte`. ([`implementation_roadmap.md` Step 5.3](./design/implementation_roadmap.md)) |
| **3.9** | Tax-Aware Rebalancing & Explicit Lot Matching (SpecID) | ✅ Done | Next | Added `EnrichRebalancePlanWithTax` (`allocation.go`) with tax-optimal lot selection & `Est. Tax Drag` column on `/wealth`, plus `matchSellAgainstLots` (`lot_matching.go`) honoring Beancount `{cost, date}` / metadata SpecID hints before FIFO fallback and unified `?jurisdiction=` FY support across `/api/capital_gains` & `/api/tax_lots`. ([`implementation_roadmap.md` Step 5.4](./design/implementation_roadmap.md)) |
| **3.10** | Foreign Asset Disclosure (Schedule FA) & Fixed-Income Maturity Ladder | ✅ Done | Later | Added `GET /api/tax/schedule_fa` (`schedule_fa.go`, CSV export + Tax Pack ZIP bundling) for India Calendar-Year foreign asset peak/closing/proceeds/dividends, `maturity_date`/`lock_in_until`/`interest_rate`/`expense_ratio` config, `GET /api/wealth/maturity_and_fees` (`maturity_and_fees.go`) for Maturity Ladder, TER Fee Drag, Idle Cash Drag & Passive Yield-on-Cost, plus `ScheduleFAPanel.svelte` & `MaturityAndFeesPanel.svelte`. ([`implementation_roadmap.md` Step 5.5](./design/implementation_roadmap.md)) |

---

## Theme 4: Onboarding, Explainability & Companion Sync

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **4.1** | Lightweight Setup / Health Check Banner | ✅ Done | Next | Added `GET /api/system/setup_check` (`internal/server/setup_check.go`) verifying `journal_path`, dialect CLI availability (`ledger`/`hledger`/`beancount`), `default_currency`, and synced postings, surfaced via a dismissible **Setup & Diagnostics** banner on Dashboard (`frontend/src/routes/+page.svelte`). |
| **4.2** | Explainable Numbers ("Show Your Work") | ✅ Done | Later | Added `GET /api/explain` (`internal/server/explain.go`, `routes_wealth.go`), `buildBudgetPaceExplain` (`frontend/src/lib/explain.ts`), `ExplainDrawer.svelte`, and clickable audit triggers on Net Worth, XIRR, TWR, Alpha, and Budget Pace across Dashboard, `/wealth`, and `BudgetTab.svelte`. |
| **4.3** | Optional Encrypted Multi-Device Sync | ⏸️ Deferred | Later | Custom E2EE sync & conflict resolution is high-risk to maintain; rely on **Git (`1.4`)**, **Syncthing**, or **Tailscale + PWA (`2.1`)** plus a short setup guide instead. |

---

## Theme 5: Developer & Platform Architecture

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **5.1** | Retire Legacy `/v1` (`src/`) UI | ✅ Done | Now | Removed legacy `src/` UI, root `svelte.config.js`/`vite.config.ts`, `web/static/v1`, `/v1/*` routes in `server.go`/`web.go`, and dual-frontend build stages across `Makefile`, Dockerfiles, and GitHub Actions workflows. |
| **5.2** | Native Go Incremental Ledger Parser | ⏸️ Deferred | Later | Reproducing `ledger`, `hledger`, and `beancount` booking/directives in Go is a multi-year compiler project; rely on real CLIs + **`1.4` (`fsnotify`)** + SQLite caching and targeted directive parsers instead. |
| **5.3** | Typed API Consolidation (Connect-RPC) | ⏸️ Deferred | Later | Rewriting 40+ working Gin REST endpoints has high churn for low user value; standardized new endpoints on Gin REST (`internal/server/`) and froze the partial Connect-RPC prototype. |
| **5.4** | Scoped API Keys & Webhooks | 📋 Planned | Later | Scoped personal API keys, local webhooks (`sync.completed`, `sync.failed`), and provider plugin contracts. |
| **5.5** | Playwright E2E Smoke Suite | ✅ Done | Next | Added `frontend/playwright.config.ts`, 6 Chromium smoke tests in `frontend/e2e/smoke.spec.ts` (Dashboard, Transactions running balance, Wealth closed toggle, Quick Capture payload, Journal Editor tree, Mobile nav/FAB), `test:e2e` script, and CI step in `.github/workflows/test.yml`. |

---

## Theme 6: Personal Finance Resilience & Planning

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **6.1** | Investable vs. Total Net Worth & Financial Health Scorecard | ✅ Done | **Now** | Added `accounts[].liquidity` & `expense_class` config + classifiers (`config.go`), `InvestableNetworth` in `dna.go`, `GET /api/health/scorecard` (`health_scorecard.go`) with Emergency Runway, 50/30/20 split, DTI, Passive Coverage, Investable FIRE % & composite Health Score, and `FinancialHealthScorecard.svelte` on `/reports`. ([`implementation_roadmap.md` Step 5.6](./design/implementation_roadmap.md)) |
| **6.2** | Debt Payoff Planner & 30/60/90-Day Liquidity Forecast | ✅ Done | Next | Added `accounts[].min_payment`, `GET /api/liabilities/payoff` (`debt_payoff.go`) for Avalanche vs. Snowball simulation, Prepay vs. Invest trade-off & >30% CC utilization alerts, `GET /api/cash_flow/liquidity_forecast` (`liquidity_forecast.go`) projecting 30/60/90-day checking balances with low-balance alerts, plus `DebtPayoffPanel.svelte` & `LiquidityForecastPanel.svelte`. ([`implementation_roadmap.md` Step 5.7](./design/implementation_roadmap.md)) |
| **6.3** | Retirement & Monte Carlo v2 | ✅ Done | Later | Upgraded `simulator.go` & `/api/projection/simulate` with Investable NW toggle, Real (inflation-adjusted) bands, withdrawal tax drag %, post-FIRE income, glide-path & historical crash stress tests (2000/2008/Stagflation) wired into `/planning`. ([`implementation_roadmap.md` Step 5.8](./design/implementation_roadmap.md)) |

---

## Unplanned / Quality-of-Life Improvements Shipped Alongside Tracker

- **Account-filtered running balances & credit-first same-date ordering (`4487e2c7`, `c998ecda`):** Pagination-safe actual-currency `running_balances` / `running_balance_by_commodity` on `GET /api/transaction` and `/transactions` (Transactions & Postings views).
- **Closed account detection & "Include closed" toggle (`a8299a1f`, `1460b64b`):** Detect Beancount `close`, Ledger `; closed ... on ...`, and `inactive` config, filter out by default, and expose `<IncludeClosedToggle />` on Wealth and Transactions.
- **Journal Editor layout polish (`b62f88e8`):** Collapsed folders by default (root level only) and `20% / 50% / 30%` 3-pane split.
- **Dashboard Cash Flow month labels (`3f5f8812`):** Replaced `"Last Month In/Out"` with actual month (`MMM YYYY In/Out`).
