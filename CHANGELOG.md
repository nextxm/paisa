# CHANGELOG

### Unreleased — Future changes

- **Native OIDC Authentication & Server-Side Security Hardening**:
  - Added native OpenID Connect (Authorization Code + PKCE) support (`internal/server/oidc.go`, `OIDCConfig` in [`config.go`](internal/config/config.go) and [`schema.json`](internal/config/schema.json)) with `GET /api/auth/providers`, `GET /api/auth/oidc/login`, `GET /api/auth/oidc/callback`, `allowed_users`/`allowed_emails` allowlisting, `PAISA_OIDC_ENABLED`/`PAISA_OIDC_CLIENT_SECRET` env overrides, and Wails desktop auth bypass (`BuildDesktop` in [`server.go`](internal/server/server.go)).
  - Updated [`login/+page.svelte`](frontend/src/routes/login/+page.svelte) to support OIDC login alongside break-glass local accounts, and removed the legacy `localStorage` token fallback from `authHeaders()` in [`api.ts`](frontend/src/lib/api.ts).
  - Added secret redaction for `GET /api/config` and [`backup.go`](internal/server/backup.go) (preserving `[REDACTED]` on save), hashed session tokens in [`session.go`](internal/model/session/session.go), `bcrypt` password verification in [`auth.go`](internal/server/auth.go), API token restrictions on admin/backup-secret endpoints, non-loopback startup guard (`--insecure-no-auth` / `PAISA_INSECURE_NO_AUTH`) in [`serve.go`](cmd/serve.go), HTTP security headers, `local-json` path containment ([`local/provider.go`](internal/scraper/local/provider.go)), SSRF IP/host checks ([`generic/provider.go`](internal/scraper/generic/provider.go)), and query-parameter/header redaction in [`httpclient/client.go`](internal/scraper/httpclient/client.go).

- **Statement of Assets (Phase 3 — `report_currency` Parity Across Wealth)**:
  - Added optional `report_currency` conversion to `GET /api/gain` (`GetGainWithCurrency` in [`gain.go`](internal/server/gain.go)), `GET /api/gain/trades` (`ConvertTradesToCurrency` in [`gain_trades.go`](internal/server/gain_trades.go)), and `GET /api/taxonomies/:id/evaluate` (`ConvertTaxonomyEvaluationCurrency` in [`taxonomy_eval.go`](internal/service/taxonomy_eval.go) and [`taxonomy.go`](internal/server/taxonomy.go)).
  - Wired `reportCurrency` into `buildGainUrl`, `buildTradesUrl`, and [`TaxonomyTab.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyTab.svelte) from [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Statement of Assets (Phase 2 — Group by Taxonomy & Saved Views)**:
  - Added `group_by=taxonomy:<id>` rollup in [`statement.go`](internal/server/assets/statement.go) (tested in [`statement_test.go`](internal/server/assets/statement_test.go)) resolving split-weight assignments, category subtotals, *Without Classification*, and value-weighted category XIRR.
  - Added `flattenStatementRows`, `sortStatementRows`, and `SavedStatementView` in [`assets_statement_helpers.ts`](frontend/src/lib/assets_statement_helpers.ts) (tested in [`assets_statement_helpers.test.ts`](frontend/src/lib/assets_statement_helpers.test.ts)), and wired Taxonomy grouping, recursive column sorting, and Saved Views into [`AssetsTab.svelte`](frontend/src/lib/components/wealth/AssetsTab.svelte).

- **Statement of Assets (Phase 1 — Multi-Horizon Columns & Custom Column Picker)**:
  - Added `MarketValueInCurrencyAt` and `XIRRForRangeAt` in [`xirr.go`](internal/service/xirr.go) and `GET /api/assets/statement` (`GetStatementAsOf` in [`statement.go`](internal/server/assets/statement.go) and [`routes_wealth.go`](internal/server/routes_wealth.go)) supporting holding-level and account-tree rows, `report_currency` conversion, preset horizons (`1d`, `1m`, `2m`, `6m`, `ytd`, `1y`, `3y`, `5y`, `10y`), and arbitrary custom date/period specs (`val:YYYY-MM-DD`, `since:YYYY-MM-DD`, `irr:start..end`, `abs:start..end`), with unit tests in [`statement_test.go`](internal/server/assets/statement_test.go).
  - Added [`assets_statement_helpers.ts`](frontend/src/lib/assets_statement_helpers.ts) (tested in [`assets_statement_helpers.test.ts`](frontend/src/lib/assets_statement_helpers.test.ts)), [`AssetsColumnPicker.svelte`](frontend/src/lib/components/wealth/AssetsColumnPicker.svelte), and a **Simple | Statement of Assets** toggle in [`AssetsTab.svelte`](frontend/src/lib/components/wealth/AssetsTab.svelte) wired to [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Bug Fixes, Calculation Accuracy & Edge-Case Hardening**:
  - **Backend Handlers & Security**: Guarded `NaN`/`Inf` in `parseTransactionFilters` ([`transaction.go`](internal/server/transaction.go)); added symlink resolution in `resolveCommitTargetFile`, serialized journal file mutations via `journalFileMu`, preserved split signs, and counted raw transactions in [`import_api.go`](internal/server/import_api.go); guarded empty `journal_path` globs in [`editor.go`](internal/server/editor.go) and [`editor_bulk.go`](internal/server/editor_bulk.go); hardened [`reconcile.go`](internal/server/reconcile.go) with backups, permission preservation, and temp-file validation; fixed [`transaction_bulk.go`](internal/server/transaction_bulk.go) tag helpers and [`transaction_patch.go`](internal/server/transaction_patch.go) `normalizeEndLine`.
  - **Accounting, Pricing & XIRR**: Fixed zero-value price descent in [`market.go`](internal/service/market.go) and [`commodity.go`](internal/service/commodity.go); fixed same-day zero-sum (`0%`) and degenerate cashflows plus Newton residual check in [`xirr.go`](internal/xirr/xirr.go) and terminal value / currency mixing in [`service/xirr.go`](internal/service/xirr.go); fixed multi-commodity `Register`, `FilterByGlob` positive OR + negative AND, closed-position `RunningBalance` in [`accounting.go`](internal/accounting/accounting.go), and zero-quantity `balancePostings` in [`pnl.go`](internal/accounting/pnl.go).
  - **Tax Lots, Gains & Projections**: Allowed zero-cost SpecID lots ([`lot_matching.go`](internal/server/lot_matching.go)), resolved `Income:CapitalGains` proceeds in [`gain_trades.go`](internal/server/gain_trades.go), preserved explicit zero-proceeds write-offs, excluded splits from wash-sale dates, and used indexed `Tax.Taxable` in [`tax_lots.go`](internal/server/tax_lots.go); cross-offset STCG/SLAB losses in [`capital_gain.go`](internal/server/capital_gain.go); fixed double FX division in [`gain.go`](internal/server/gain.go) and foreign cash / missing FX labeling in [`fx_decomposition.go`](internal/server/fx_decomposition.go); fixed credit card `PaidDate` ([`credit_card.go`](internal/server/credit_card.go)), incremental CC liquidity forecast ([`liquidity_forecast.go`](internal/server/liquidity_forecast.go)), non-convergent debt payoff ([`debt_payoff.go`](internal/server/debt_payoff.go)), budget target backfill ([`server/budget.go`](internal/server/budget.go)), liability sub-account interest ([`interest.go`](internal/server/liabilities/interest.go), [`balance.go`](internal/server/liabilities/balance.go)), networth/what-if/simulator/DNA/Sankey edge cases.
  - **Frontend**: Guarded `Infinity`/`NaN` and case-insensitive `INR` in `formatMoney`, preserved ISO calendar dates in `formatShortDate` ([`api.ts`](frontend/src/lib/api.ts)), fixed `parseCSVText` mid-field quotes, `generateLedgerText` double-negatives/split signs/integer-cents `clubByDate`, and template helpers ([`import_helpers.ts`](frontend/src/lib/import_helpers.ts)), fixed non-numeric ID sorting and commodity mixing in [`account_register_helpers.ts`](frontend/src/lib/account_register_helpers.ts), and guarded `NaN`/missing metrics in [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Generic JSONPath / HTML Table Quote Providers (`json-url`, `html-table`)**:
  - Added [`internal/scraper/generic/provider.go`](internal/scraper/generic/provider.go) and [`internal/scraper/generic/provider_test.go`](internal/scraper/generic/provider_test.go), and registered `json-url` and `html-table` in [`scraper.go`](internal/scraper/scraper.go) so users can configure custom HTTP/HTTPS JSON endpoints (dot/bracket/`[*]` paths) or HTML tables directly in `paisa.yaml` without writing Go code.
  - Added `local-json`, `json-url`, and `html-table` to `commodities[].price.provider` and `fallback_provider` enums in [`schema.json`](internal/config/schema.json) (and synced `tests/fixture/*/config.json`) so they are selectable in **Settings → Commodities**.

- **"All Securities" Master View + 52W / ATH Drawdown**:
  - Added `GET /api/price/securities` (`GetSecuritiesOverviewHandler` / `computeSecurityOverview` in [`price_securities.go`](internal/server/price_securities.go) and [`server.go`](internal/server/server.go)) returning latest price, 1D change %, 52-week high/low, All-Time High & drawdown %, 30-point sparkline series, held units, and market value per commodity, with unit tests in [`price_securities_test.go`](internal/server/price_securities_test.go).
  - Added [`AllSecuritiesPanel.svelte`](frontend/src/lib/components/AllSecuritiesPanel.svelte) with inline SVG sparklines, 52W range indicators, ATH drawdown badges, and a *Held only* filter, wired into [`MarketDataWorkspace.svelte`](frontend/src/lib/components/MarketDataWorkspace.svelte).

- **Global `[Start, End]` Reporting Period Selector in Wealth**:
  - Added optional `start_date` query parameter to `GET /api/gain` (`GetGainForRange` / `computePeriodSummary` in [`gain.go`](internal/server/gain.go), [`gain_analytics.go`](internal/server/gain_analytics.go), and [`routes_wealth.go`](internal/server/routes_wealth.go)) and `GET /api/gain/trades` (`filterTradesByStartDate` in [`gain_trades.go`](internal/server/gain_trades.go)) with unit tests in [`gain_analytics_test.go`](internal/server/gain_analytics_test.go) and [`gain_trades_test.go`](internal/server/gain_trades_test.go).
  - Added `computePeriodStartDate` and `PortfolioPeriodSummary` to [`gain_helpers.ts`](frontend/src/lib/gain_helpers.ts) (tested in [`gain_helpers.test.ts`](frontend/src/lib/gain_helpers.test.ts)), wired `1M | 3M | 6M | YTD | 1Y | 3Y | 5Y | ALL | Custom` period controls and a Period Summary banner into [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte), and synced custom ranges with [`PerformanceWaterfallPanel.svelte`](frontend/src/lib/components/wealth/PerformanceWaterfallPanel.svelte).

- **Round-Trip "Trades" Report (Open & Closed, FIFO)**:
  - Added `GET /api/gain/trades` (`GetPortfolioTradesAsOf` / `computePortfolioTradesFromPostings`) in [`gain_trades.go`](internal/server/gain_trades.go) and [`routes_wealth.go`](internal/server/routes_wealth.go) reusing `matchSellAgainstLots` and split adjustments to pair buys and sells into closed and open trades with holding duration, win rate, realized/unrealized P&L, and return %, tested in [`gain_trades_test.go`](internal/server/gain_trades_test.go).
  - Added `PortfolioTrade`, `PortfolioTradesSummary`, and `filterPortfolioTrades` to [`gain_helpers.ts`](frontend/src/lib/gain_helpers.ts) (tested in [`gain_helpers.test.ts`](frontend/src/lib/gain_helpers.test.ts)), created [`TradesPanel.svelte`](frontend/src/lib/components/wealth/TradesPanel.svelte), and wired it into [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Period Performance Waterfall ("Calculation" Bridge)**:
  - Added `PerformanceWaterfallPeriod` and `computePerformanceWaterfalls` in [`gain_analytics.go`](internal/server/gain_analytics.go) (exposed as `portfolio_waterfalls` in `GetGainAsOf` in [`gain.go`](internal/server/gain.go)) covering `1M`, `3M`, `6M`, `YTD`, `1Y`, `3Y`, `5Y`, and `ALL` with `Starting Value + Net Flows + Price Gain (Market + FX) = Ending Value` plus cash income attribution, tested in [`gain_analytics_test.go`](internal/server/gain_analytics_test.go).
  - Added `PerformanceWaterfallPeriod` and `buildWaterfallBars` to [`gain_helpers.ts`](frontend/src/lib/gain_helpers.ts) (tested in [`gain_helpers.test.ts`](frontend/src/lib/gain_helpers.test.ts)), created [`PerformanceWaterfallPanel.svelte`](frontend/src/lib/components/wealth/PerformanceWaterfallPanel.svelte), and wired it into [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Monthly & Yearly Returns Heatmap (TWR)**:
  - Added `MonthlyReturnYear` and `computeMonthlyReturnsHeatmap` in [`gain_analytics.go`](internal/server/gain_analytics.go) (exposed as `portfolio_monthly_returns` in `GetGainAsOf` in [`gain.go`](internal/server/gain.go)), aggregating daily cashflow-adjusted TWR sub-returns into a `Year × Month (Jan–Dec) + YTD` matrix with unit tests in [`gain_analytics_test.go`](internal/server/gain_analytics_test.go).
  - Added `getHeatmapCellStyle` and `MonthlyReturnYear` to [`gain_helpers.ts`](frontend/src/lib/gain_helpers.ts) (tested in [`gain_helpers.test.ts`](frontend/src/lib/gain_helpers.test.ts)), created [`ReturnsHeatmapPanel.svelte`](frontend/src/lib/components/wealth/ReturnsHeatmapPanel.svelte), and wired it into [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte).

- **Taxonomy Treemap "Color by Performance" Mode**:
  - Added FIFO cost basis (`CostAmount` / `DirectCostAmount` / `TotalCostAmount`), `GainAmount`, and `ReturnPct` rollup to [`taxonomy_eval.go`](internal/service/taxonomy_eval.go) (with unit tests in [`taxonomy_eval_test.go`](internal/service/taxonomy_eval_test.go)).
  - Added `getPerformanceTileStyle` and performance fields to [`taxonomy_helpers.ts`](frontend/src/lib/taxonomy_helpers.ts) (with unit tests in [`taxonomy_helpers.test.ts`](frontend/src/lib/taxonomy_helpers.test.ts)) and a **Category | Performance** toggle + color legend to the Portfolio Treemap in [`TaxonomyCharts.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyCharts.svelte).

- **Taxonomy Feature (Edit Taxonomy & Target % Modal)**:
  - Added [`EditTaxonomyModal.svelte`](frontend/src/lib/components/wealth/taxonomy/EditTaxonomyModal.svelte) and wired an **Edit Taxonomy** button next to **New Taxonomy** in [`TaxonomyTab.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyTab.svelte) so users can edit taxonomy name, description, and all category names, colors, and `Target %` values in one place with a live top-level target sum indicator.

- **Taxonomy Feature (Phase 5 — Documentation & Verification)**:
  - Documented `taxonomies` configuration syntax, category tree, and split-weight assignment specificity rules in [`docs/reference/config.md`](docs/reference/config.md).
  - Removed duplicate handler definitions in [`taxonomy.go`](internal/server/taxonomy.go) and verified all affected Go packages (`internal/config`, `internal/taxonomy`, `internal/service`, `internal/server`) and frontend unit tests (`18 pass`).

- **Taxonomy Feature (Phase 4 — Charts & Tax-Aware Rebalancing UI)**:
  - Added [`TaxonomyCharts.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyCharts.svelte) with an SVG Allocation Donut chart, proportional Leaf Treemap, and 12-month Historical Stacked Area chart driven by `evaluation.timeline`.
  - Added [`TaxonomyRebalancePanel.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyRebalancePanel.svelte) supporting Full Rebalance and Cash Injection modes with estimated tax drag via `POST /api/taxonomies/:id/rebalance` and [`rebalance_helpers.ts`](frontend/src/lib/rebalance_helpers.ts).
  - Wired **Tree & Classification**, **Charts**, and **Rebalance & Drift** sub-views into [`TaxonomyTab.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyTab.svelte).

- **Taxonomy Feature (Phase 3 — Wealth → Taxonomies Tab, Tree & Split Assignment UI)**:
  - Added [`taxonomy_helpers.ts`](frontend/src/lib/taxonomy_helpers.ts) and [`taxonomy_helpers.test.ts`](frontend/src/lib/taxonomy_helpers.test.ts) with TypeScript contracts, tree flattening, split-weight validation, drift badge formatting, and unclassified filtering.
  - Added [`TaxonomyTab.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyTab.svelte), [`TaxonomyTreeTable.svelte`](frontend/src/lib/components/wealth/taxonomy/TaxonomyTreeTable.svelte), [`WithoutClassificationPanel.svelte`](frontend/src/lib/components/wealth/taxonomy/WithoutClassificationPanel.svelte), and [`AssignmentSplitModal.svelte`](frontend/src/lib/components/wealth/taxonomy/AssignmentSplitModal.svelte) supporting multi-lens switching, template/import creation, collapsible category hierarchies, *Without Classification* discovery, and live split-weight assignment.
  - Wired **Taxonomies** as a top-level tab under **Wealth** (`wealth?tab=taxonomy`, gated by `wealth.taxonomy` in [`features.ts`](frontend/src/lib/features.ts), [`+layout.svelte`](frontend/src/routes/+layout.svelte), [`wealth/+page.svelte`](frontend/src/routes/wealth/+page.svelte), and [`config_sections.ts`](frontend/src/lib/config_sections.ts)).

- **Taxonomy Feature (Phase 2 — Evaluation, Unclassified Detection & Rebalance Engine)**:
  - Added [`taxonomy_eval.go`](internal/service/taxonomy_eval.go) and [`taxonomy_eval_test.go`](internal/service/taxonomy_eval_test.go) to evaluate `paisa.yaml` taxonomies against `Assets:%` postings as of any date (with inactive-account filtering), resolving assignments by specificity (`holding > commodity > longest account prefix`), distributing split weights, flagging over-assigned (`>100%`) and sibling target-sum mismatches, listing *Without Classification* (`<100%`) items, and computing 12-month historical category timelines.
  - Added `GET /api/taxonomies/:id/evaluate` and `POST /api/taxonomies/:id/rebalance` in [`taxonomy.go`](internal/server/taxonomy.go) and [`routes_wealth.go`](internal/server/routes_wealth.go), reusing `ComputeRebalancePlan` and `EnrichRebalancePlanWithTax` for tax-aware hierarchical rebalancing, with handler tests in [`taxonomy_test.go`](internal/server/taxonomy_test.go).

- **Taxonomy Feature (Phase 1 — Config Schema, Templates & CRUD API)**:
  - Added `TaxonomyConfig`, `TaxonomyCategoryConfig`, and `TaxonomyAssignmentConfig` to [`config.go`](internal/config/config.go) and Draft 2020-12 recursive schema definitions in [`schema.json`](internal/config/schema.json) so hierarchical portfolio taxonomies and split-weight assignments persist directly in `paisa.yaml`.
  - Added `internal/taxonomy` (`taxonomy.go`, `templates.go`, `taxonomy_test.go`) with tree/assignment validation, cycle-safe reparenting, atomic split-weight replacement, built-in templates (`asset_classes`, `regions`, `gics_sectors`, `risk_profile`, `blank`), and `ImportFromAllocationTargets`.
  - Mounted taxonomy CRUD endpoints (`GET/POST/PATCH/DELETE /api/taxonomies`, category CRUD, and `PUT /api/taxonomies/:id/assignments`) in [`taxonomy.go`](internal/server/taxonomy.go) and [`routes_wealth.go`](internal/server/routes_wealth.go) gated by `wealth.taxonomy`, with handler tests in [`taxonomy_test.go`](internal/server/taxonomy_test.go).

- **Fix Mobile Settings Access & PWA Install Prompting**:
  - Updated [`+layout.svelte`](frontend/src/routes/+layout.svelte) so the **Settings** link remains visible in the mobile header even when desktop navigation is set to Left Sidebar (`useLeftSidebar`), and grouped secondary header actions into a mobile overflow menu (`MoreHorizontal`) to prevent header overflow on narrow viewports.
  - Fixed [`server.go`](internal/server/server.go) to serve `/manifest.webmanifest` and `/site.webmanifest` with `Content-Type: application/manifest+json; charset=utf-8` and `/service-worker.js` / `/sw.js` with `Content-Type: application/javascript; charset=utf-8` and `Service-Worker-Allowed: /`; restored PWA meta tags in [`app.html`](frontend/src/app.html); and wired `beforeinstallprompt` / `appinstalled` handling in [`+layout.svelte`](frontend/src/routes/+layout.svelte) with a dismissible **Install Paisa** banner and mobile menu action.

- **Android App: Separate Pull-to-Reload from Explicit Server Sync**:
  - Changed pull-to-refresh on [`DashboardScreen`](android/app/src/main/java/com/paisa/android/ui/screens/dashboard/DashboardScreen.kt) to perform a fast read-only API reload instead of triggering `/api/sync`, and added consistent pull-to-refresh reload across `AccountsScreen`, `TransactionsScreen`, and `BudgetsScreen` (removing the one-off refresh icon in Budgets).
  - Added a global top-bar **Sync** dropdown menu (`MainShellViewModel`, `PaisaNavHost`) showing relative last journal/price sync timestamps, dirty-journal badge, and explicit actions for **Reload Data**, **Sync All**, **Sync Journal**, and **Sync Prices** (respecting read-only servers and using incremental price sync `force_prices: false` instead of full historical scrapes), with automatic cross-tab reload and Snackbar feedback; tucked Fingerprint Lock, Open Web UI, and Disconnect into an overflow menu.

- **3-Bucket Strategy Fixes, Atomic Config Persistence & Navigation Polish**:
  - **Classification & Holding Lookup**: Updated `ClassifyHolding` (`internal/projection/buckets/buckets.go`) to exclude `primary_residence` alongside `illiquid`, map `listed_debt` to Bucket 2, prefer longest-prefix account lock-in/maturity settings, and run token-bounded name heuristics before generic `comm.Type` fallbacks (preventing false positives on `HDFCBANK`/`BANKBEES`/`FDX` while classifying Liquid/Gilt funds accurately); simplified `collectBucketHoldings` (`internal/server/projection_buckets.go`) to compute balances directly via `accounting.CurrentBalance` instead of running per-holding XIRR.
  - **Simulation Math & Go/TS Parity**: Updated `Simulate` (`buckets.go`) and `simulateBucketsLocal` (`bucket_helpers.ts`) to compute cascading balance-aware `SetupTransfers` (no phantom transfers or underfunded B2), preserve `B2→B1` alongside `B3 Protected` and label forced equity withdrawals as `B3 Drawdown`, differentiate `annual` (mechanical annual rebalance) from `opportunistic` (B3 crash protection), honor `0%` returns and `horizonYears <= 0` identically, validate override keys in TS, and use currency-aware fallback expenses.
  - **Atomic Persistence & Inflation Rate**: Added `inflation_rate` to `BucketStrategyConfig` and `schema.json` (plus fixture snapshots and `docs/reference/config.md`), mounted `PUT`/`DELETE /api/projection/buckets/config` (`config.UpdateConfig` under `ReadonlyMiddleware`), updated `BucketStrategyWorkspace.svelte` to persist `inflation_rate` atomically without clobbering unrelated config or invalidating snapshots, fixed the save/reset race and unmount cleanup, and made `paisa.yaml` authoritative over stale `localStorage`.
  - **Feature Gating, Navigation & UX**: Included `planning.buckets` in `FeatureAnyMiddleware` for `/api/networth/projection` and `/api/projection/dna`, unblocked `BucketStrategyWorkspace` mounting in `PlanningWorkspace.svelte`, mapped `/planning?tab=buckets` in `ui_layout.ts`, added 3-Bucket Strategy to Command Palette and sidebar `anyFeature` gating (`+layout.svelte`), fixed the legacy `/wealth?tab=overview&view=assets` redirect (`wealth/+page.svelte`), and polished `BucketStrategyWorkspace.svelte` with compact SVG Y-axis labels, per-year tooltips and crash/shortfall markers, a Shortfall table column, currency-aware expense stepping, inflation-floor guidance, neutral B3 excess styling when B1/B2 are underfunded, and Escape/ARIA drawer accessibility.

- **3-Bucket Retirement Strategy Planner & Visualizer (`Plan & Tax → Projection → 3-Bucket Strategy`)**: Added `internal/projection/buckets` (`buckets.go`, `buckets_test.go`) and `POST /api/projection/buckets` (`internal/server/projection_buckets.go`, `routes_planning.go`, gated by `planning.buckets`) to auto-classify active `(Account, Commodity)` holdings into Cash (`b1`), Income (`b2`), Growth (`b3`), or Excluded using account liquidity, lock-in dates, maturity dates, and commodity metadata, compute setup transfers, and run 30-year withdrawal/refill simulations (including early bear-market stress tests). Added `BucketStrategyWorkspace.svelte`, `bucket_helpers.ts`, `bucket_helpers.test.ts`, and wired the `3-Bucket Strategy` sub-view into `PlanningWorkspace.svelte` with a right-hand slide-over Configure drawer featuring an account-grouped Visual Pill Picker, filter chips, and bulk assignment.

- **Fix Boolean Schema Default Rendering in Settings (`auto_sync_on_change`)**: Updated `ConfigSchemaField.svelte` to use `Boolean(value ?? schema.default)` for boolean checkboxes so settings with `"default": true` (like `auto_sync_on_change`) render checked when omitted from `paisa.yaml` instead of falsely appearing unchecked.

- **Unique Icons Across Left Sidebar Navigation**: Differentiated duplicate icons in `pillarSubItems` (`frontend/src/routes/+layout.svelte`) so every parent pillar and sub-item has a distinct icon (`Inv. Timeline` → `Calendar`, `Investment Income` → `Briefcase`, `Projection` → `LineChart`, `Sheets` → `FileSpreadsheet`, `Market Prices` → `Globe`).

- **Stamp Actual Price Provider Name Instead of `"provider"`**: Updated `syncCommodities` (`internal/model/model.go`) to stamp `fetched.activeProvider` (e.g. `com-yahoo`, `amfi`) on persisted price rows instead of generic `"provider"`, and backfill/deduplicate existing `"provider"` rows on sync.

- **Per-Commodity Missing FX Gap Logging (`Warn` vs `Info`)**: Updated `synthesizeDefaultCurrencyPrices` and `loadPriceCache` (`internal/service/market.go`, `market_test.go`) to track missing FX pairs (`fx_pair`, `commodity`, `missing_fx_count`, `earliest_missing`, `latest_missing`) and log `Warn` only when the commodity actually has postings between `[earliest_missing, latest_missing]`, downgrading pre-transaction historical gaps (e.g. 1980–2007 prices with 2011+ transactions) to `Info`.

- **Fix `fsnotify` Sync Loop on Shared Journal/DB Directory**: Restricted `internal/server/watcher.go` (`isWatchedJournalEvent` / `shouldIgnoreWatchEvent`) to only trigger on resolved journal/include files or journal extensions (`.journal`, `.ledger`, `.hledger`, `.beancount`, `.bean`) while ignoring SQLite DB/WAL/SHM, log, and config files in the same directory so writing `last_journal_sync` to `paisa.db` never re-triggers a sync loop.

- **Backup Housekeeping (`max 5`) & Account Reconcile Polish (Workstream 5)**: Added `createBackupSnapshot` (`internal/server/backup_housekeeping.go`, `backup_housekeeping_test.go`) to prune `.backup.*` snapshots to the 5 most recent per file across `editor.go`, `editor_bulk.go`, `sheet.go`, `transaction_bulk.go`, and `transaction_patch.go`; fixed `buildAccountRegister` (`frontend/src/lib/account_register_helpers.ts`, `account_register_helpers.test.ts`) to recognize backend `"pending"` status alongside `"!"`; and polished `frontend/src/routes/accounts/[name]/+page.svelte` with 5-pillar `/spend?tab=activity` links, a `✓ Balanced` pill, `Select All Pending` / `Clear Pending Selection`, and action-count submit state.

- **Adaptive Full-Width Bank Import Workspace (Workstream 3)**: Redesigned `Smart Ingestion` in `frontend/src/lib/components/LedgerImportPanel.svelte` from a permanent 4/8 split into an adaptive 1-screen workspace—showing a focused centered upload & source card before a statement is loaded (with collapsible format/delimiter options and Undo Last Import), then collapsing the upload/account/profile controls into a compact 1-row context bar so the staging table uses 100% width with a bottom commit bar (`Save to`, `Options ▾`, `Undo Last Import`, `Review / Edit Ledger`, `Quick Commit`).

- **Notification Bell Grouping & Persistent Snooze/Dismiss (Workstream 6)**: Added `GET /api/alerts/state` and `POST /api/alerts/state` (`internal/server/alert_state.go`, `alert_state_test.go`, `internal/server/server.go`) storing dismissed and snoozed alert states in SQLite `metadata` (`alert_states`) with automatic expiry pruning; upgraded the header Notification Bell popover (`frontend/src/routes/+layout.svelte`) to group alerts into **Action Needed** vs **Reminders**, added **Snooze 7d** and **Restore hidden** controls, synced state with the backend (with `localStorage` migration/fallback), and respected read-only mode.

- **Align Settings → Features With Refined 5-Pillar Navigation**: Updated `getPillarFeatureGroups()` and `CORE_PILLAR_STATIC_MODULES` in `frontend/src/lib/features.ts` so `Inv. Timeline` sits under **Wealth** (not **Spend & Budget**), `Income` sits beside `Expenses`/`Budgets`/`Recurring`, `Wealth` uses `Overview`, `Inv. Timeline`, and `Investment Income`, `Plan & Tax` uses `Projection → ...` and `Goals` (not `FIRE & Goals`), `Data & Ledger` separates `Import` and `Sheets`, and `Today` is labeled `Dashboard`.

- **Settings "Essentials First" Reorganization & Search (Workstream 4)**: Reorganized `CONFIG_GROUPS` (`frontend/src/lib/config_sections.ts`) into `Essentials`, `Personalization`, and `Optional & Advanced` without removing any config keys or section IDs; marked `Schedule AL (*Alpha)`; added `filterConfigGroups` and a sidebar search input in `ConfigPanel.svelte`; tucked `add_journal_path`, `db_path`, and `sheets_directory` under a collapsible **Advanced Paths** section (persisted in `localStorage`); removed a duplicated unsaved-raw-JSON confirm block; and expanded `frontend/src/lib/config_sections.test.ts`.

- **5-Pillar Navigation Refinements (Workstream 2)**: Moved `Inv. Timeline` from `Spend & Budget → Cash Flow` back to a direct tab in `Wealth` (with redirect for `?tab=cashflow&view=inv_timeline`), promoted `Income Timeline` to a dedicated `Income` tab beside `Expenses` with a cross-link to `Wealth → Investment Income` (renamed from `Income & Maturity` and `Overview & Assets` simplified to `Overview`), promoted `Goals` out of `FIRE & Goals` beside `Projection` (adding `hideGoalsTab` / `hideTabBar` to `PlanningWorkspace.svelte`), split `Import & Sheets` into peer `Import` and `Sheets` tabs in `Data & Ledger`, and updated `resolveLayoutHref`, sidebar/hover menus, `ui_layout.test.ts`, and `frontend/e2e/smoke.spec.ts` with backwards-compatible deep-link redirects.

- **Auto-Sync on Journal Change (`fsnotify`) & Header Sync Status Pill**: Added `auto_sync_on_change` (defaults to `true`) in `internal/config/config.go`, `internal/config/schema.json`, and `frontend/src/lib/config_sections.ts`; added a debounced `fsnotify` journal file watcher (`internal/server/watcher.go`, `watcher_test.go`) wired into `BuildDesktop`, `Listen`, and live config reload (`POST /api/config`) that ignores backup/temp files and skips overlapping syncs; persisted `last_journal_sync` (`internal/model/model.go`, `internal/server/sync.go`) and exposed `last_journal_sync` + `journal_watcher` status in `GET /api/config`; and upgraded the header Sync button (`frontend/src/routes/+layout.svelte`, `frontend/src/lib/api.ts`) into a compact live status pill with auto-sync watch state, relative sync timestamps, SSE refresh on sync completion, and a link to Sync Settings.

- **Remove Classic Layout & Make 5-Pillar Navigation Permanent**: Removed the `Classic` / `5-Pillar` layout toggle from Settings (`frontend/src/routes/settings/+page.svelte`) and `ConfigPanel.svelte`, removed `uiLayout` / `setUiLayout` / `toggleUiLayout` from `frontend/src/lib/ui_layout.ts`, simplified `frontend/src/routes/+layout.svelte`, `FeaturesConfigSection.svelte`, `wealth/+page.svelte`, and `+page.svelte` to use the 5-pillar navigation permanently, deleted the obsolete classic route directories (`cash-flow`, `ledger`, `market-data`, `planning`, `reports`, `tax`, `transactions`), and updated `ui_layout.test.ts` and `frontend/e2e/smoke.spec.ts`.

- **Application-Wide Bug, Security & Edge-Case Remediation**:
  - **Desktop & Server Security**: Initialized config, DB, and migrations before `server.Build` in `desktop/main.go` (`BuildDesktop` with scheduled sync and snapshot warm-up), guarded nil `Ctx`/`Caller` in `desktop/logger/hook.go`, enforced `.paisa` extension in `SaveSheetFile` (`internal/server/sheet.go`), returned `400` on invalid file names (`editor.go`, `sheet.go`, `routes_import.go`) and `404` JSON for unknown `/api/*` routes, hardened `BuildSubPath` symlink and `..` checks (`internal/utils/utils.go`), set `SetTrustedProxies(nil)`, normalized `sha256:` hash comparisons (`auth.go`, `server.go`), invalidated sessions on `user_accounts` updates, added `config.UpdateConfig` atomic read-modify-write locking and `0600` config file permissions, prioritized `--config` over `PAISA_CONFIG` (`cmd/root.go`), and sanitized newlines + rolled back failed journal validations in `add.go` and `reconcile.go`.
  - **Sync, Cache, Accounting & Scrapers**: Acquired `loadMu` in `accounting.ClearCache` and `transaction.ClearCache`, cleared caches and dirtied snapshots on `SyncCII`/`SyncPortfolios` failures (`internal/server/sync.go`), inferred `QuoteCommodity` in `FinBodhiPriceProvider`, checked HTTP status codes across price/CII scrapers (`mutualfund/*`, `nps/*`, `metal/provider.go`, `india/cii.go`), handled AlphaVantage `"Note"`/`"Error Message"` responses and missing FX dates, validated `schemeCode` in `mutualfund/portfolio.go`, sorted `accounting.FIFO` stably and prevented cross-commodity summing in `Register`, guarded `n <= 0` in `query.BeforeNMonths`/`LastNMonths`, and fixed `ledger.go` cross-drive `filepath.Rel`, `HLedgerCLI.Prices` precision, empty `Files()` output, and Beancount CSV/include edge cases.
  - **Frontend Auth, Routing & Components**: Cleared `localStorage` auth state on `401`, forwarded `AbortSignal` in `apiGet`, refreshed `loadRuntimeConfig()` in `handleSync()`, hid mobile bottom nav on `/login`, gated `/wealth` and `/data`/`/plan` tabs on feature flags, highlighted default sub-nav tabs, extended `dayjs` `customParseFormat` and guarded `new RegExp` in `import_helpers.ts`, preserved persisted `volatility` in `PlanningWorkspace.svelte`, added `onDestroy` cleanup in `LedgerEditorPanel.svelte` and `TransactionsWorkspace.svelte`, added delete confirmation in `TransactionDrawer.svelte`, clamped 50/30/20 bars in `FinancialHealthScorecard.svelte`, and fixed `ConfigPanel.svelte`, `QuickAddModal.svelte`, `LedgerImportPanel.svelte`, and `accounts/[name]/+page.svelte` edge cases.

- **Expose Tax Schedules in 5-Pillar `/plan` (Disabled by Default) & Fix FX Deep-Link**: Wired `tax_planner` ("Advance Tax & Deductions") and `schedule_al` ("Schedule AL") into the 5-pillar `/plan` page as a `Tax Schedules` tab (`frontend/src/routes/plan/+page.svelte`, `frontend/src/lib/ui_layout.ts`) and marked both tabs `defaultDisabled` in `internal/config/features.go`, `frontend/src/lib/features.ts`, and `FeaturesConfigSection.svelte` so they remain hidden until opted in; also preserved `?view=fx` when routing `/market-data?tab=fx` to `/data` in 5-pillar mode (`MarketDataWorkspace.svelte`, `frontend/src/routes/data/+page.svelte`).

- **Switchable Top/Left Collapsible Navigation, Notification Center & Collections Support**: Added a `Top | Left` navigation position toggle (`navPosition` & `sidebarCollapsed` stores in `frontend/src/lib/ui_layout.ts`, `frontend/src/routes/+layout.svelte`, and `frontend/src/routes/settings/+page.svelte`) supporting both Classic and 5-Pillar modes; added a global header **Notification Bell** popover backed by expanded `GET /api/alerts` sources (`setup`, `budget`, `recurring`, `credit`, `pending`, `liquidity`, `maturity`, `prices`, `health` in `internal/server/alerts.go`) with per-source `notifications.*` toggles in `paisa.yaml` (`internal/config/config.go`, `schema.json`, `frontend/src/lib/config_sections.ts`); and added **Collections** (`collections` in `paisa.yaml`, `internal/server/collection.go`, `frontend/src/lib/collection.ts`, `api.ts`, and header `All accounts` scope selector) to filter the app by named account subsets.

- **Include Life Milestones & Unallocated Assets in Dashboard Goals Widget**: Updated `GetGoalSummaries` / `GetGoalSummariesAsOf` (`internal/server/goal/goal.go`) to include `goals.life` milestones (with `funded_by` balances) and an `Unallocated` summary line item, and updated the Dashboard Goals widget (`frontend/src/routes/+page.svelte`) to display all items with amounts and percentages.

- **Expose Monthly Expenses Lever in Monte Carlo Projection**: Added `annual_expenses` override to `/api/projection/simulate` (`internal/server/projection_simulate.go`) and made the `Monthly Expenses` slider visible and wired to `runMonteCarlo()` in `PlanningWorkspace.svelte`.

- **Persist Planning Projection Settings**: Saved projection settings (`mode`, `activeScenario`, `years`, `monthlyContribution`, `monthlyExpenses`, `expectedCagr`, `fireYear`, `swr`, `inflationRate`, `cagrSpread`, `adjustForInflation`, `volatility`) in `localStorage` (`PlanningWorkspace.svelte` + `projection_helpers.ts`) and added a `Reset` button to restore baseline defaults.

- **Drag-and-Drop Asset Allocation & Milestone Growth Projections on Goals**: Added an allocatable assets sidebar on Planning → Goals (`PlanningWorkspace.svelte`) supporting full-allocation drag-and-drop onto Retirement, Savings, and Life Milestone goals (hiding assets once allocated until unlinked), and added `computeMilestoneProjection` (`frontend/src/lib/projection_helpers.ts`) to display current funded progress and growth projections by each milestone's due date.

- **Consolidate Daily Spending Breakdown into Expense Heatmap**: Added top-category labels to the expense heatmap cells in `CashFlowWorkspace.svelte`, wired `/api/expense/daily` (`GetDailyExpense` in `internal/server/expense.go`) with `report_currency` FX conversion as a fallback for older months outside `monthWiseExpenses`, and removed the redundant Daily Spending Breakdown section.

- **Preserve Decimals on Account Register Page**: Added `formatAccountMoney` (`frontend/src/lib/account_register_helpers.ts`) and updated `frontend/src/routes/accounts/[name]/+page.svelte` to format configured currencies (`runtime.currencies` / `defaultCurrency`) with 2 decimal places and investment units with up to 4 decimal places instead of rounding to integers.

- **Asset Register Zero Filter Uses Units & Asset Currency**: Updated `Filter 0` on `frontend/src/routes/wealth/+page.svelte` (via `hasNonZeroAssetBalance`) and `filterNormalizedGains` (`frontend/src/lib/gain_helpers.ts`) to check `balanceUnits` and asset-currency values (`originalBalances` / `assetValues.marketAmount`) instead of only default-currency `marketAmount`.

- **Re-run Import Duplicate Detection with Source Account**: Updated `LedgerImportPanel.svelte` to resolve the guessed `baseAccount` before the initial `/api/import/statement` call and re-run duplicate detection when `Source / Bank Account` is committed or changed.

- **Show Closed Date & Hide Close Button on Closed Account Page**: Returned `closed_account_dates` from `/api/config` and `/api/account/closed` (`internal/server/account_lifecycle.go`, `internal/server/server.go`), displayed the closed date in the `Closed` badge on `frontend/src/routes/accounts/[name]/+page.svelte`, and hid the `Close Account` button when the account is already closed.

- **Improve Consolidated Transaction Duplicate Detection**: Included posting `quantity` in `importer.Ingest` / `postingAbsAmount` for foreign-currency matching and avoided penalizing `findBestDuplicateMatch` when the destination/category account, date, and amount match on consolidated entries where the base account posting is absent (e.g., zero-net `GroupByDate` entries).

- **Display Actual Account Currency on Account Register Page**: Updated `buildAccountRegister` (`frontend/src/lib/account_register_helpers.ts`) to use posting `quantity` instead of default-currency `amount`, and updated `frontend/src/routes/accounts/[name]/+page.svelte` to format amounts, running balances, and reconcile totals in the account's actual commodity.

- **Speed Up Import Category Account Autocomplete**: Replaced the native `<datalist>` in `LedgerImportPanel.svelte` with `AutocompleteInput`, made `AutocompleteInput` filter lazily only when open with viewport-aware fixed positioning, optimized `filterSuggestions`, consolidated stage filter counts, and debounced `localStorage` draft serialization.

- **Optimize `ListLatestPrices` Query & Add Covering Index (Migration v25)**: Replaced the quadratic `NOT EXISTS` self-join in `ListLatestPrices` (`internal/db/queries.sql`) with a `ROW_NUMBER()` window query and added `idx_prices_commodity_latest` on `prices(commodity_name, date DESC, quote_commodity ASC, source ASC, id DESC)` to eliminate multi-minute `/api/price/health` and `/api/alerts` snapshot bottlenecks.

- **Replace GORM `AutoMigrate` with Explicit SQL DDL Migrations**: Replaced all `db.AutoMigrate`, `db.Migrator()`, and GORM model queries in `internal/model/migration/migration.go` with pure SQLite DDL (`CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, `PRAGMA table_info` + `ALTER TABLE ... ADD COLUMN`) and `database/sql` tracking in `schema_versions`.

- **Remove Legacy GORM Query Fallback in `internal/query/posting.go`**: Removed `q.context` GORM query-builder allocations, `Where`, and `legacyAllE`/`legacyGroupSumE`/`legacyFirstE` from `internal/query/posting.go` so all `query.Init(db)` calls execute exclusively via `sqlc`.

- **Migrate Remaining Direct `postings` & `prices` Queries to `sqlc`**: Added `ListDistinctPostingAccounts`, `ListDistinctPostingCommodities`, `CountPostings`, `ListAllPostingsOrdered`, `ListPendingPostings`, `ListCapitalGainsPostingsByTxIDs`, `ListDistinctPostingDatesUntil`, `ListAllPrices`, `ListPricesByCommodityDesc`, `ListPriceDatesInRange`, and `ListDistinctPrice*` to `internal/db/queries.sql` (plus `posting.FromSQLCRow` and `price.FromSQLCRow`), and migrated all remaining direct GORM queries in `accounting/account.go`, `service/market.go`, `doctor.go`, `editor.go`, `import_api.go`, `lot_matching.go`, `price.go`, `schedule_fa.go`, `setup_check.go`, and `tax_summary.go` to `sqlc`.

- **Route Server `query.Init` Filters Through `sqlc`**: Added `FromDate`, `ToDate`, `BeforeDate`, `DateRange`, `Account`, `RecurringOnly`, and `SearchText` to `internal/query/posting.go` (backed by `recurring_only` and `search_like` in `internal/db/queries.sql`) and updated `cash_flow.go`, `corporate_action.go`, `credit_card.go`, `dashboard.go`, `expense.go`, `health_scorecard.go`, `liquidity_forecast.go`, `recurring.go`, `report_summary.go`, `tax_summary.go`, and `transaction.go` to use typed `sqlc` filters instead of falling back to legacy GORM `.Where(...)`.

- **Migrate All 4 Snapshot Models to `sqlc`**: Added `dashboard_snapshots`, `report_snapshots`, `investment_income_snapshots`, and `projection_snapshots` tables and typed `sqlc` queries (with `decimal.Decimal` overrides) to `internal/db/schema.sql`, `sqlc.yaml`, and `internal/db/queries.sql`, and migrated `dashboard_snapshot`, `report_snapshot`, `investment_income_snapshot`, and `projection_snapshot` from GORM to `sqlc`.

- **Migrate `cii`, `mutualfund/scheme`, `nps/scheme`, & `parser_training_log` to `sqlc`**: Added `ciis`, `schemes`, `nps_schemes`, and `parser_training_log` tables and typed `sqlc` queries to `internal/db/schema.sql` and `internal/db/queries.sql`, and migrated `internal/model/cii`, `internal/model/mutualfund/scheme`, `internal/model/nps/scheme`, and `internal/model/parser_training_log.go` from GORM to `sqlc`.

- **Migrate `import_rule` & `account_reconciliation` to `sqlc`**: Added `import_rules` and `account_reconciliation` tables and typed `sqlc` queries to `internal/db/schema.sql` and `internal/db/queries.sql`, and migrated `internal/model/import_rule` and `internal/model/account_reconciliation` from GORM to `sqlc`.

- **Migrate `account_note`, `import_preset`, `finding_dismissal`, & `duplicate_suppression` to `sqlc`**: Added `account_notes`, `presets`, `finding_dismissals`, and `duplicate_suppressions` tables and typed queries to `internal/db/schema.sql` and `internal/db/queries.sql`, and migrated `internal/model/account_note`, `internal/model/import_preset`, and `internal/server/doctor.go` dismissal/suppression queries from GORM to `sqlc`.

- **Migrate `cache`, `posting_tag`, & `session` to `sqlc`**: Added `caches`, `posting_attributes`, and `sessions` tables and typed queries to `internal/db/schema.sql` and `internal/db/queries.sql`, and migrated `internal/model/cache`, `internal/model/posting_tag`, and `internal/model/session` from GORM queries to `sqlc`.

- **Migrate `metadata` & `jobs` (`worker`) to `sqlc`**: Added `metadata` and `jobs` table definitions and typed queries (`GetMetadata`, `UpsertMetadata`, `ListJobsAsc`, `DeleteTerminalJobsBefore`, `DeleteAllTerminalJobs`, `UpsertJob`) to `internal/db/schema.sql` and `internal/db/queries.sql`, and migrated `internal/model/metadata` and `internal/service/worker` from GORM queries to `sqlc`.

- **Migrate `account_balances` & `monthly_account_balances` to `sqlc`**: Added `account_balances` and `monthly_account_balances` tables, decimal overrides, and typed queries (`ListAccountBalances`, `ListAccountBalancesByAccount`, `DeleteAllAccountBalances`, `InsertAccountBalance`, `ListMonthlyAccountBalances`, `DeleteAllMonthlyAccountBalances`, `InsertMonthlyAccountBalance`) to `internal/db/schema.sql`, `sqlc.yaml`, and `internal/db/queries.sql`, and migrated `internal/model/account_balance` and `internal/model/monthly_account_balance` from GORM queries to `sqlc`.

- **Indexed Numeric Columns on `postings` (`sqlc` & Migration v24)**: Added `quantity_num`, `amount_num`, and `original_amount_num` (`REAL`) plus `idx_postings_forecast_date_amount` to `internal/db/schema.sql` and `internal/model/migration/migration.go` (`v24AddPostingNumericColumns`), populated them in `insertPostingParams`, and updated `ListPostingsAsc`, `ListPostingsDesc`, and `GroupPostingSums` in `internal/db/queries.sql` to filter, sum, and sort on native numeric columns instead of `CAST(amount AS REAL)`.

- **Expand OpenAPI Schema & Replace Hand-Written `api.ts` Types**: Added `/api/jobs/{id}`, `/api/dashboard`, and `/api/transaction` (plus `Posting`, `Transaction`, `AssetBreakdown`, `DashboardResponse`, `Job`, `TransactionsResponse`) to `api/openapi.yaml`, regenerated `frontend/src/lib/api.gen.ts`, and replaced the hand-written interfaces in `frontend/src/lib/api.ts` with generated schema aliases.

- **Retire Connect-RPC & Add OpenAPI → TypeScript Codegen**: Removed the frozen Connect-RPC/Protobuf stack (`connect_service.go`, `proto/`, `buf.yaml`, `internal/gen/`, `frontend/src/lib/connect.ts`), exposed `GET /api/account/tree` on Gin (`internal/server/account_tree.go`), added `api/openapi.yaml` + `openapi-typescript` generation (`make api-generate` / `npm --prefix frontend run generate:api` → `frontend/src/lib/api.gen.ts`), and updated `loadRuntimeConfig`/`updateConfig` (`frontend/src/lib/api.ts`) to use Gin REST directly with generated types.

- **Clean Up Legacy Root JS Stack & Tooling**: Stripped unused v1 frontend dependencies, scripts, and overrides from root `package.json` (regenerated `package-lock.json`), removed stale root config/lock files (`vite.config.js`, `tsconfig.json`, `tailwind.config.js`, `postcss.config.js`, `.eslintrc.cjs`, `.eslintignore`, `bun.lock`), and removed dead `src/` targets (`watch`, `parser`, `--es_out=src/lib/gen`) from `Makefile`.

- **Optimize `liabilities/interest` & Add In-Memory Snapshot Payload Cache**: Eliminated the `O(days × postings)` triple-reduce loop in `computeOverviewTimelineAsOf` (`internal/server/liabilities/interest.go`) in favor of `O(1)` running sums; added a per-DB in-memory snapshot payload cache (`snapshotMemCache` in `internal/server/snapshot_policy.go`, `report_snapshot.go`, `dashboard_snapshot.go`) so warm snapshot reads avoid SQLite disk I/O; and added snapshots for `/api/liabilities/interest`, `/api/liabilities/balance`, `/api/investment`, and `/api/expense` (`routes_wealth.go`, `server.go`).

- **Streamline Alerts, Reorder Snapshot Warm-Up & Filter SSE Telemetry**: Removed `GetLiquidityForecastAsOf` (overdraft) and `GetDebtPayoffAsOf` (credit-card utilization) from `GetAlertsAsOf` (`internal/server/alerts.go`), reused the `doctor` snapshot inside `GetAlertsAsOf`, reordered `warmRemainingSnapshots` (`internal/server/snapshot_policy.go`) fastest/highest-traffic first with `alerts` last, and excluded `/api/jobs/stream` SSE from `perfMetricsMiddleware` (`internal/server/perf_telemetry.go`).

- **Separate Journal Sync & Price Refresh Schedules**: Added `price_sync_interval` (`internal/config/config.go`, `schema.json`, `frontend/src/lib/config_sections.ts`) alongside `sync_interval` (both supporting `""`, `1h`, `2h`, `4h`, `6h`, `12h`, `24h`) and split `StartScheduledSync` (`internal/server/sync.go`) into independent journal (`Journal: true`) and price (`Prices: true`) tickers with live reload on config save.

- **Scheduled Journal + Price Autosync (`1h`–`6h`) & Expanded Snapshot Precalculation**: Added `""` / `1h` / `2h` / `4h` / `6h` `sync_interval` enum options (`internal/config/schema.json`) with live scheduler reload on config save (`RestartScheduledSync` in `internal/server/sync.go`, `server.go`, `connect_service.go`); added snapshot backing for `/api/assets/balance` (`assets_balance` & `assets_balance_flat`), `/api/doctor/findings`, `/api/tax_lots`, and `/api/capital_gains` (`internal/server/report_snapshot.go`, `snapshot_policy.go`, `routes_wealth.go`, `routes_planning.go`, `server.go`); warmed `AssetXIRR` in `WarmXIRRCache` (`internal/service/xirr.go`), extended deterministic cashflow cache TTL (`internal/model/cache/cache.go`), and added startup background snapshot warm-up (`Listen` in `internal/server/server.go`).

- **Performance Telemetry Aggregator (`/api/system/metrics`)**: Added in-memory per-route latency/SQL/snapshot-hit aggregation (`p50_ms`, `p95_ms`, `max_ms`, `avg_sql_count`, `avg_sql_ms`, `snapshot_hits`/`snapshot_misses`), snapshot refresh timings, and slow-request (`>= 500ms`) logging + ring buffer in `internal/server/perf_telemetry.go`, `snapshot_policy.go`, and `server.go`, exposed at `GET /api/system/metrics` and `POST /api/system/metrics/reset`.

- **Remove Jurisdiction UI & Tax Alerts; Rename Schedule FA to Foreign Assets**: Removed the Jurisdiction selectors and state from `TaxWorkspace.svelte`, `TaxLotExplorer.svelte`, `TaxPackExportButton.svelte`, and `config_sections.ts`; renamed `Schedule FA` to `Foreign Assets` across the UI (`TaxWorkspace.svelte`, `ScheduleFAPanel.svelte`, `features.ts`, `+layout.svelte`) and extended `GetScheduleFA` (`internal/server/schedule_fa.go`) to also detect foreign holdings via non-base-currency `Income:CapitalGains` postings when price history is absent; and removed Advance Tax and LTCG exemption headroom alerts from `GetAlertsAsOf` (`internal/server/alerts.go`).

- **Plan & Tax: Move Schedule FA to Tax & Lots, Remove Filing & Schedules**: Moved `schedule_fa` into `LOTS_MODE_TABS` (`frontend/src/lib/components/TaxWorkspace.svelte`), removed the **Filing & Schedules** tab from `/plan` (`frontend/src/routes/plan/+page.svelte`), and updated `resolveLayoutHref` (`frontend/src/lib/ui_layout.ts`, `ui_layout.test.ts`) to route `/tax?tab=schedule_fa` to `/plan?tab=tax_lots&view=schedule_fa`.

- **Service Worker Route Fix (`/service-worker.js`)**: Added `GET /service-worker.js` in `internal/server/server.go` (serving `/static/service-worker.js` with `no-cache` headers) so SvelteKit's service worker registration does not fall through to the `text/html` SPA fallback.

- **Dashboard Alerts Snapshot & Background Snapshot Warm-Up**: Added snapshot caching (`snapshotKindAlerts`) for `GET /api/alerts` (`internal/server/report_snapshot.go`, `snapshot_policy.go`, `server.go`) with invalidation on Doctor dismiss/undismiss; added background warm-up (`warmRemainingSnapshots`) after sync (`internal/server/sync.go`) so all report snapshots (`dashboard`, `alerts`, `networth`, `gain`, `allocation`, `investment_income`, `projection`) are pre-computed asynchronously; and warmed portfolio-wide XIRR in `WarmXIRRCache` (`internal/service/xirr.go`).

- **Money Flow (Sankey) Numeric Coercion Fix**: Normalized `SankeyLink.value` with `Number(l.value)` in `CashFlowWorkspace.svelte` (`loadSankey`) and `SankeyChart.svelte` so JSON-serialized `decimal.Decimal` strings do not concatenate into `NaN` SVG coordinates.

- **Asset XIRR Explain & Closed Terminal Cashflow Fix**: Added `metric=asset_xirr` support to `/api/explain` (`internal/server/explain.go`, `explain_test.go`, `service.BuildXIRRCashflowsInCurrencyAt`) and wired clickable Asset XIRR / secondary XIRR explain drawers in Wealth → Investments (`frontend/src/lib/explain.ts`, `frontend/src/routes/wealth/+page.svelte`); also zeroed terminal XIRR cashflows for closed non-default-currency positions without price history in `buildXIRRCashflowsWithValue` (`internal/service/xirr.go`).

- **Closed Position Market Value & Asset Currency Inference Fix**: Fixed `computeNetworthDirect`, `computeNetworthTimeline` (`internal/server/networth.go`), and `computeAssetCurrencyMetrics` (`internal/server/gain.go`) to return `0` market value for non-currency commodities when `balanceUnits` is zero instead of falling back to accumulated `rs.balance` when price history is missing; updated `service.AssetCurrency` (`internal/service/xirr.go`) to fall back to a single foreign currency on `Income:CapitalGains` / investment-income postings when no native commodity price exists in `prices` (`TestGetGain_ClosedPositionWithoutPriceHistory` in `internal/server/gain_analytics_test.go`).

- **Setup Check Relative `journal_path` Fix**: Updated `GetSetupCheck` (`internal/server/setup_check.go`, `setup_check_test.go`) to resolve relative `journal_path` values via `config.GetJournalPath()` (relative to `paisa.yaml`'s directory) instead of the process working directory.

- **5-Pillar Polish (`/data` Open-in-Editor, Dashboard Links & `?view=` Persistence)**: Wired `onOpenEditor` from `LedgerWorkspace.svelte` into `/data` (`frontend/src/routes/data/+page.svelte`) so Doctor **Open in Editor** switches `/data` to **Journal Editor** with `?file=&line=`; routed Dashboard widget, setup, and Needs Attention links (`frontend/src/routes/+page.svelte`) through `resolveLayoutHref(..., $uiLayout)`; and added `setViewParam` (`frontend/src/lib/tab_url.ts`) to persist `?view=` across `/wealth`, `/data`, and `/plan` sub-views.

- **5-Pillar Parity Fixes (`Inv. Timeline`, `?view=` Deep-Linking & Jurisdiction Tab Gating)**: Added `selfLoad` mode to `InvTimelineTab.svelte` and wired **Inv. Timeline** into `/spend?tab=cashflow` (`frontend/src/routes/spend/+page.svelte`); fixed `TaxWorkspace.svelte` (`mode="lots"`) to default to `Tax-Lot Explorer` instead of `Tax Harvesting`; added `?view=` sub-view deep-linking across `/spend`, `/wealth`, `/plan`, `/data`, and `resolveLayoutHref` (`frontend/src/lib/ui_layout.ts`, `ui_layout.test.ts`); auto-hid `/plan` **Filing & Schedules** when Tax Jurisdiction is non-`IN`; and added `/spend`, `/plan`, `/data` to `currentRouteDisabled` (`+layout.svelte`) plus `sheets`-only fallback in `/data`.

- **5-Pillar Consolidation Step 4 (Layout-Aware Command Palette & E2E Coverage)**: Added `resolveLayoutHref` (`frontend/src/lib/ui_layout.ts`, `ui_layout.test.ts`) and wired it into `frontend/src/routes/+layout.svelte` so the `Ctrl+K` Command Palette routes to `/spend`, `/plan`, `/data`, and 5-tab `/wealth` when **5-Pillar** mode is active; added Playwright E2E smoke test (`frontend/e2e/smoke.spec.ts`) covering the **5-Pillar** switcher, `/spend`, `/plan`, `/data`, 5-tab `/wealth`, and 5-item mobile bottom navigation.

- **5-Pillar Consolidation Step 3 (`/spend` & 5-Tab Wealth Mode)**: Extracted `TransactionsWorkspace.svelte` and `CashFlowWorkspace.svelte` (`frontend/src/lib/components/`) shared between Classic routes and `/spend`; created `/spend` (`frontend/src/routes/spend/+page.svelte`) with 5 focused tabs (`Activity`, `Cash Flow` with `Timeline & Liquidity | P&L Statement | Money Flow | Income Timeline` pills, `Expenses`, `Budgets`, `Recurring`); wired **Spend & Budget** in `+layout.svelte` to `/spend`; and added a 5-tab `5-Pillar` mode (`Overview & Assets`, `Investments`, `Allocation & Risk`, `Income & Maturity`, `Debt & Credit`) to `frontend/src/routes/wealth/+page.svelte` while preserving the 8-tab `Classic` mode.

- **5-Pillar Consolidation Step 2 (`/plan` & `/data` Workspaces)**: Extracted `PlanningWorkspace.svelte`, `TaxWorkspace.svelte`, `FinancialReviewWorkspace.svelte`, `LedgerWorkspace.svelte`, and `MarketDataWorkspace.svelte` (`frontend/src/lib/components/`) shared between Classic routes and the new 5-Pillar routes; added `/plan` (`frontend/src/routes/plan/+page.svelte` consolidating Health & Review, FIRE & Goals, Tax & Lots, and Filing & Schedules) and `/data` (`frontend/src/routes/data/+page.svelte` consolidating Import & Sheets, Journal Editor, Data Health, and Market Prices) and wired them into the 5-Pillar nav in `frontend/src/routes/+layout.svelte`.

- **Dual-Layout Navigation Toggle (Classic ↔ 5-Pillar) & Mobile KPI Polish**: Added `uiLayout` store (`frontend/src/lib/ui_layout.ts`, `ui_layout.test.ts`) persisted in `localStorage` with a **Classic / 5-Pillar** switcher in the header (`frontend/src/routes/+layout.svelte`) and Settings (`frontend/src/routes/settings/+page.svelte`), allowing instant switching between the 10-item Classic nav and the 5-pillar (`Today`, `Spend & Budget`, `Wealth`, `Plan & Tax`, `Data & Ledger`) top-bar & 5-item mobile bottom nav; also updated Dashboard Net Worth and Investment Income KPI cards (`frontend/src/routes/+page.svelte`) to stack as full-width horizontal rows on mobile (`< sm`) so large currency numbers never wrap.

- **Milestone 4 (Frontend Tab Decomposition & API Standardization)**: Extracted `OverviewTab.svelte`, `AssetsTab.svelte`, `InvTimelineTab.svelte`, and `IncomeTab.svelte` from `frontend/src/routes/wealth/+page.svelte` (~600 lines reduced), and extracted `CashFlowTimelineTab.svelte` and `IncomeTimelineTab.svelte` from `frontend/src/routes/cash-flow/+page.svelte` (~410 lines reduced); documented Gin REST standardization and Connect-RPC freeze (`5.3`) in `docs/roadmap-tracker.md`.

- **Milestone 2 (Setup Diagnostics Banner & Dashboard Action Center)**: Added `GET /api/system/setup_check` (`internal/server/setup_check.go`, `setup_check_test.go`) checking `journal_path`, dialect CLI availability, `default_currency`, and synced postings; added `GET /api/alerts` (`internal/server/alerts.go`, `alerts_test.go`) aggregating 90-day checking overdraft risk, >30% credit card utilization, India Advance Tax checkpoints, final-quarter LTCG exemption headroom, fixed-income maturities, stale/error price syncs, and Doctor findings while respecting `features` toggles; and wired a dismissible **Setup & Diagnostics** banner plus a **Needs Attention** Action Center into the Dashboard (`frontend/src/routes/+page.svelte`).

- **Expert Review Remediation (Phases 1–5)**: Fixed `SyncJournal` silently ignoring `ValidateFile` errors (`internal/model/model.go`), added `TagRecurring`/`TagPeriod`/`FileName`/`OriginalAmount` to posting `contentHash` (`internal/model/posting/posting.go`), fixed `TEXT` affinity comparisons/sorting in `queries.sql`/`queries.sql.go`, fixed `balancePostings` early loop termination and zero-quantity `BuildBalancedPostings` direction (`internal/accounting/pnl.go`), and logged warnings on missing FX conversions (`internal/ledger/ledger.go`); synchronized `BeancountBinaryPath`/`LedgerBinaryPath` and staged writable binaries (`internal/binary/embed.go`), fixed `ClearCache` locking (`internal/prediction/tf_idf.go`), added `configMu.RLock()` to feature-flag helpers (`internal/config/features.go`), preserved explicit empty config slices (`internal/config/config.go`), propagated `paisa update` errors (`cmd/update.go`), and skipped `InitConfig()` on `--help` (`cmd/root.go`); added `normalizeEndLine`, validation, and `.backup.*` snapshots to `BulkTriageHandler` (`internal/server/transaction_bulk.go`), added backend `/api/editor/bulk_replace` (`internal/server/editor_bulk.go`, `routes_import.go`) honoring `rename_payee`/`rename_account`, moved backup-deletion routes under `writeGroup`, fixed `HLedgerCLI.Prices` quoting and `parseAmount` regex (`internal/ledger/ledger.go`), fixed Yahoo incremental FX empty-response handling (`internal/scraper/stock/yahoo.go`), hardened `Query` builder (`internal/query/posting.go`), and fixed `Parser` concurrency, `SpanMask` sorting, `KeywordScore`, word-boundary transfer detection, and currency-stripping (`internal/parser/`); fixed Wealth `as_of_date` cross-tab reloads (`wealth/+page.svelte`), Tax FIFO per-unit fallback (`tax/+page.svelte`), `ConfigPanel` invalid-JSON data loss, `LedgerEditorPanel` save status, async race guards in `accounts/[name]`, `planning`, and `transactions`, and unhandled rejections across frontend routes; and added defensive bounds/readonly/`nil`-DB guards in `accounting.go`, `xirr.go`, `interest.go`, `posting.go`, `template.go`, and `importer.go`.

- **Milestone 1 UX & Configurability Polish (Tax Settings, Jurisdiction & Cross-Links)**: Exposed `tax` configuration in Settings → Finance (`frontend/src/lib/config_sections.ts`, `config_sections.test.ts`) and added `?section=` URL deep-linking in `ConfigPanel.svelte`; added `tax.jurisdiction` (`IN`/`US`/`UK`/`AU`) to `TaxConfig` (`internal/config/config.go`, `internal/config/schema.json`, `internal/server/tax_lots.go`), a header Jurisdiction selector + Tax Settings link on `/tax` (`frontend/src/routes/tax/+page.svelte`, `TaxLotExplorer.svelte`, `TaxSummaryPanel.svelte`) that auto-hides India-only schedules (`tax_planner`, `schedule_al`, `schedule_fa`) for non-IN jurisdictions and adjusts default harvest targets; and added actionable cross-links on `FinancialHealthScorecard.svelte`, `DebtPayoffPanel.svelte`, and `MaturityAndFeesPanel.svelte`.

- **Investments Asset-Currency Toggle & Layout Fixes**: Added `asset_values` (`AssetCurrencyMetrics`: invested, market value, asset return, income, total return, TTM yield, TWR) to `/api/gain` and `/api/gain/:account` (`internal/server/gain.go`) and per-lot asset-currency cost/market values to `HoldingLot` (`internal/server/gain_lots.go`); added a **Default / Asset Currency** toggle to Wealth → Investments (`frontend/src/routes/wealth/+page.svelte`, `frontend/src/lib/gain_helpers.ts`, `frontend/src/lib/holding_lots_helpers.ts`) so all table columns, sorting, and holding lot details switch together; fixed the `Portfolio Risk` card being nested inside the filter bar, unified `reloadGainsForBenchmark` sorting, and formatted zero income as `—` and sub-milliunit quantities up to 8 decimals.

- **Investments Quantity & Asset-Currency XIRR**: Added holding quantity (`networth.balanceUnits`) and native asset-currency XIRR (`asset_xirr` / `asset_currency` via `service.AssetCurrency` and `service.XIRRInCurrencyAsOf`) to `/api/gain` (`internal/server/gain.go`, `internal/service/xirr.go`, `internal/server/networth.go`), and added sortable **Quantity** and **Asset XIRR** columns to the Wealth → Investments table (`frontend/src/routes/wealth/+page.svelte`, `frontend/src/lib/gain_helpers.ts`).

- **Audit Remediation Batch 4 (FIRE Projections, DNA Profile, Health Scorecard, Sync/Snapshots & Doctor)**: Added `HasInflationRate` on `GoalCashflow` to respect explicit `0%` goal inflation (`internal/projection/simulator/simulator.go`, `internal/projection/goals/goals.go`); stopped post-FIRE monthly contributions and deducted inflation-adjusted living expenses in `simulator.Run`, `runHistoricalStressTests`, and `runMonthlySimulation` (`frontend/src/lib/projection_helpers.ts`); honored `asOfDate` in `dna.computeSavingsMetrics` and annualized partial current-year (`>= 7` months) metrics in `dna.groupByYear` (`internal/projection/dna/dna.go`); computed after-tax `SavingsPct` excluding `Expenses:Tax` in `health_scorecard.go`; guarded `conf.SWR > 0` in `internal/server/goal/retirement.go`; persisted `LastPriceSyncKey` only on zero-error commodity syncs (`internal/model/model.go`) and invalidated caches/snapshots on partial price sync errors (`internal/server/sync.go`); added calendar-date snapshot rollover in `internal/server/snapshot_policy.go`; fixed dead-code `ExchangePriceMissing` checks in `internal/server/doctor.go`; and displayed `slabGain` in the `/wealth` FIFO sell simulator (`frontend/src/routes/wealth/+page.svelte`).

- **Audit Remediation Batch 3 (XIRR Convergence, Return Accounting, Risk Annualization & Exit-Day FX)**: Cloned caller cashflow slices before sorting, added `dfxs == 0`/`NaN`/`Inf`/`<= -1.0` guards, extended high-return guesses (`1.5..50`), and added a bisection fallback in `internal/xirr/xirr.go` (fixing >100% multi-bagger convergence); aligned `BuildXIRRCashflowsAt` terminal date (`utils.ToDate(asOfDate)`), deterministic cashflow sorting, and `WarmXIRRCache` account filtering (`Assets:%`, `Income:CapitalGains:%`, excluding checking/inactive) with `GetGainAsOf` (`internal/service/xirr.go`); prevented double-counting reinvested interest in `TotalReturn` across `GetGainAsOf` and `GetAccountGain` (`internal/server/gain.go`); switched calendar-day risk annualization (`365.0` / `math.Sqrt(365.0)`) and active-invested-days TWR annualization in `internal/server/gain_analytics.go`; computed exit-day FX impact on full liquidation before clearing commodity FX state (`internal/server/networth.go`); updated `computeInvestmentIncomeByHolding` to pass `asOfDate` to `computeNetworthAsOf` and match holdings consistently (`internal/server/investment_income.go`); excluded checking and interest postings from `GetInvestmentAsOf` (`internal/server/investment.go`); and resolved `CapitalGainsSourceAccount` before checking/inactive filters in `loadExplainPostings` (`internal/server/explain.go`).

- **Audit Remediation Batch 2 (Indian Tax Rules, Timezones, Schedule FA/AL & Drawdown FIFO)**: Zero-padded pre-2010 `FY`/`FYHuman`/`YearHumanCutOffAt` keys (`internal/utils/utils.go`); scoped Sec 50AA SLAB classification to `Debt` (excluding `ListedDebt`) and clamped pre-Apr-2001 CII base lookups to `2001-02` (`internal/taxation/tax.go`); made FY/CY windows and Advance Tax due dates `config.TimeZone()`-aware across `tax_summary.go`, `schedule_fa.go`, and `tax_pack.go`; added `Metal`/`SIF` inclusion, zero-quantity skip, and FY loss set-off (`netFYCapitalGainsTax`) in `capital_gain.go`; updated `tax_lots.go` Sec 112A FY exemption (₹1L pre-FY24-25 vs ₹1.25L FY24-25+), `SLAB` `daysToLTCG` suppression, self-lot wash-sale exclusion, and past-FY gain-harvest suppression; added FY-aware New Regime slabs/rebates, exempt PPF/EPF/SSY interest filtering, `IsInterest` bucket exclusions, and realized-lot-rate `estCGTax` in `tax_summary.go`; switched Schedule FA foreign currency cash detection to `service.IsForeignCurrency` and FIFO cost-basis `initial_value` (`schedule_fa.go`); fixed Schedule AL vehicle section code (`B (1) (iii)`) and `refDate` clamping (`schedule_al.go`); fixed Drawdown `sellDate` holding-period calculation and FIFO lot ordering within `(account, commodity)` (`drawdown.go`); and updated `tax/+page.svelte` to default `targetHarvestGain` to `125000` with FIFO lot-breakdown estimation.

- **Audit Remediation Batch 1 (Ingestion, Sale Proceeds, Stock Splits & Valuation)**: Fixed hledger `@@` (`TotalPrice`) negative-quantity sell sign inversion (`internal/ledger/ledger.go`); fixed Beancount/Ledger `{cost}` sale proceeds resolution via paired `Income:CapitalGains` postings and preserved original acquisition dates/cost basis across stock splits in `capital_gain.go`, `tax_lots.go`, `harvest.go`, `gain_lots.go`, `schedule_fa.go`, `gain_analytics.go`, and `corporate_action.go` (`internal/server/lot_matching.go`); fixed `corporate_action.go` merger excess cash-in-lieu balancing leg and exact account matching; fixed `IsStockSplit` foreign-currency handling and `IsInterest` TDS-deducted interest matching by `TransactionID` (`internal/service/interest.go`); fixed `assets.ComputeBreakdownAt` historical `asOfDate` XIRR and `balanceUnits` reset on default-currency postings (`internal/server/assets/balance.go`); fixed `Posting.WithAmount` zero-price guard and `INCOME_CAPITAL_GAINS` behaviour name (`internal/model/posting/posting.go`); fixed `accounting.RunningBalance` valuation fallback and `PopulateBalance` per-commodity keying (`internal/accounting/accounting.go`); and normalized Yahoo Finance sub-unit currencies (`GBp`/`ZAc`/`ILA`) and FX-pair `IsSecurity` classification (`internal/scraper/stock/yahoo.go`, `internal/service/commodity.go`).

- **Full-Application Audit Round 2 Remediation (Passes 5–8)** — Resolved 47 additional bugs, data races, contract mismatches, and dialect edge cases:
  - **Core Infra, Auth, Sync & Backup (`c1182269`)**: Protected `ClassifyAccountLiquidity`, `ClassifyExpenseAccount`, and `GetDeprecatedConfigKeys` with `configMu.RLock()` (`config.go`); added `loadMu` locking in `ClearInterestCache` (`interest.go`); cleared in-memory caches *after* sync/price-clear and config updates (`sync.go`, `price.go`, `server.go`, `connect_service.go`); added 30s HTTP timeout in `httpclient`; validated credentials before charging auth rate-limiter and exempted `/api/auth/logout`; added atomic `SubmitUniqueRecoverable` for `/api/sync` and subscribe-before-list in `/api/jobs/stream`; resolved symlinks and failed closed on config sanitization errors in `backup.go`; fixed `local` price provider test timezone assertion; and fixed Connect-RPC camelCase/`commodities` handling, `triggerSync` failure returns, and active-job retention on Clear.
  - **Wealth, Portfolio, Tax & Planning (`bd6cc3e8`)**: Fixed `drawdown` treating 100% of `tax.Slab` as tax (weighted by 30% slab rate across `drawdown.go`, `projection_drawdown.go`, and `PlanningSubtools.svelte`), added `ListedDebt` support and `UntilToday()` filtering, fixed `lot.estimated_tax` table key, and rendered `impact` summary; grouped `accounting.CostBalance` by `(Account, Commodity)` before chronological `FIFO`; added `as_of_date` and chronological sorting in `allocation.go`; unified `GetAccountGain` income attribution with `GetGainAsOf`; fixed `computeRiskMetrics` max-drawdown `RecoveryDays`; guarded `dna.computeCAGR` and `simulator.Run` inflation `NaN`/`Inf`; fixed Planning goal `probability` key, Wealth Allocation Timeline monthly aggregation, and Tax FY reset on backward `as_of_date`.
  - **Cash Flow, Budgets, Reports & Dashboard (`cb72862b`)**: Normalized Dashboard Recurring items via `normalizeRecurringItems`, preserved signed Cash Flow values (removing destructive `Math.abs` in `+page.svelte` and `cash-flow/+page.svelte`), included `tax` in Cash Flow KPI savings cards, and propagated `as_of_date` / `$globalAsOfDate` across Dashboard, `BudgetTab.svelte`, `RecurringTab.svelte`, `reports/+page.svelte`, `health_scorecard.go` (`dna.ExtractProfileAsOf`), and `goal.GetGoalSummariesAsOf`; converted foreign-currency credit card bills and projected 90-day balances in `liquidity_forecast.go`; fixed `cash_flow.go` month-end boundary and timezone parsing; converted `expense.go` hierarchy graph to `report_currency` and used `EndOfDay` in `GetDailyExpense`; fixed Sankey self-link index advancement (`sankey.go`); and anchored `mergeConfiguredBudgetTargets` to `endMonth` (`budget.go`).
  - **Transactions, Ledger, Importer, Doctor & Reconciliation**: Updated `parseEditorTargetUrl` for both `/ledger?tab=editor&file=...` and legacy URLs and replaced remaining legacy `/ledger/editor` URLs in `doctor.go`; removed duplicate `baseAccount` posting in `import_helpers.ts` and added `Splits` support, Beancount `+1 day` closing balance, pre-validation trailing-newline check, and empty narration `""` in `import_api.go`; added `catch` error display in `LedgerImportPanel.svelte`; normalized Beancount `TransactionEndLine` overshoot, CRLF preservation, and standalone sub-file validation in `transaction_patch.go` and `editor.go`; fixed `add.go` trailing newline and empty Beancount narration; made `addTagToHeaderLine` quote-aware for `;` in `transaction_bulk.go`; fixed Sheets Revert payload in `LedgerToolsPanels.svelte`, `^links` preservation in `TransactionDrawer.svelte`, and higher-precision unit costs + pre-write validation in `corporate_action.go`.

- **Full-Application Bug & Edge-Case Remediation (4 Passes)** — Resolved 56 verified bugs, panics, race conditions, and UI/API contract mismatches across all modules:
  - **Core Infra, Auth & Market Data (`a1ec3913`)**: Added `configMu` RWMutex and atomic `parseAndValidateConfig` in `internal/config/config.go`; added panic recovery in `internal/service/worker/worker.go`; prevented cache-resurrection races in `internal/service/market.go`; fixed `ClearPriceCache` (`forceJournal=true`, `markAllSnapshotsDirty`) and single-digit `month` parsing in `internal/server/price.go`; added path-separator boundary checks and `.paisa` sheet backups in `internal/server/backup.go`; bounded `sessionCache` in `internal/server/auth.go`; fixed infinite `$effect` loops in `LedgerToolsPanels.svelte` and `ledger/+page.svelte`; fixed `PAISA_BASE` subpath routing across `api.ts`, `connect.ts`, and `+layout.svelte`; and fixed `/login` rate-limit lockout and post-login reload.
  - **Wealth & Planning (`98c5f34c`)**: Fixed What-If & Drawdown JSON contracts and infinite retry loops in `PlanningSubtools.svelte`; fixed Drawdown FIFO sell stripping and multi-commodity grouping (`drawdown.go`); sorted `includedPostings` chronologically (`gain.go`); excluded `Income:CapitalGains` from Net Worth and fixed 1st-of-month return double-counting (`dna.go`); added `NaN`/`Inf` and div-by-zero guards (`portfolio.go`, `simulator.go`, `debt_payoff.go`, `explain.go`, `dna.go`); fixed zero-value overrides in What-If/Simulate, out-of-horizon goal percentages, real-terms stress-test min balance, `FilterByGlob` empty guard, `EnrichRebalancePlanWithTax` commodity filtering, `ttm_yield` 100x bug, Edit Targets filter preservation (`wealth/+page.svelte`), `CorporateActionModal.svelte` input resets, and `$globalAsOfDate` reactivity.
  - **Cash Flow, Budgets & Reports (`d5dfa93e`)**: Fixed Sankey `DefaultCurrency` conversion and transaction-level `toCopy` allocation (`sankey.go`) plus "Expenses only" toggle and `to` date bounds; fixed `expense.go` pointer mutation and sign; fixed Daily Spending Breakdown API keys (`cash-flow/+page.svelte`); grouped Report Summary capital gains by `(Account, Commodity)`; sorted merged budget targets (`budget.go`); respected `checking_accounts` config; fixed Health Scorecard expense refunds and zero-asset debt score; and added `$globalAsOfDate` reactivity and budget month selector completeness.
  - **Transactions, Ledger, Import & Doctor**: Fixed Bulk Replace (`name` vs `file_name` and `saved` check), Rules (`payee_pattern`), postings `:` boundary filter, and `TransactionDrawer.svelte` date/status/note/quantity rendering; fixed non-UTC exact duplicate detection and `DR.`/`CR.` parsing (`importer.go`); skipped same-transaction duplicate pairs, preserved dismissed duplicates for restoration, and updated legacy routes (`doctor.go`); guarded `HLedgerCLI.ValidateFile`, `parseHLedgerCommodities`, `TSourcePos`, and `journalPath` usage (`ledger.go`); hardened `import_api.go` trailing newline, validation errors, `unitPrice` precision, and `GroupByDate` cent-exact balancing; fixed `transaction_bulk.go` Ledger `; #tag` comments, Beancount `txn` headers, and cache invalidation; fixed Beancount `balance` assertion `+1 day` (`reconcile.go`); and parsed transaction date filters in `config.TimeZone()`.

- **Tax Engine Bug Fixes & Edge-Case Hardening** — Fixed CII index division-by-zero panic, leap-year exact-anniversary Equity LTCG boundary, package-init timezone freeze, and negative tax on capital losses in `internal/taxation/tax.go` (added `ClassifyTerm` and `internal/taxation/tax_test.go`); fixed multi-commodity account lot mixing and hydrated `posting_tag.EnrichPostings` across `capital_gain.go`, `harvest.go`, `tax_lots.go`, and `tax_summary.go`; restricted India Sec 112A ₹1.25L exemption to equity categories and added numeric 8-year Sec 74 carry-forward expiry in `tax_lots.go`; wired `tax.buckets[].tags`, historical FY discovery, Sec 87A marginal relief, and pre-Jul-2024 CG rates in `tax_summary.go`; fixed `asOfDate` clamping and multi-commodity dividend de-duplication in `schedule_fa.go`; deduplicated `GetTaxLots` in `tax_pack.go`; and fixed authenticated CSV/ZIP downloads (`authHeaders`, `appPath`) plus `$globalAsOfDate` reactivity in `TaxLotExplorer.svelte`, `TaxSummaryPanel.svelte`, `ScheduleFAPanel.svelte`, and `TaxPackExportButton.svelte`.

- **Dedicated Top-Level Tax Menu (`/tax`)** — Promoted Tax out of `/planning` into its own top-level sidebar menu item and `/tax` route (`frontend/src/routes/tax/+page.svelte`) with URL-synced tabs for Tax Harvesting, Tax-Lot Explorer, Advance Tax & Deductions, Capital Gains, Schedule AL, and Schedule FA, plus a header Tax Pack export button and backwards-compatible `/planning?tab=tax` → `/tax` redirect; added a dedicated `tax` feature module (`internal/config/features.go`, `internal/config/schema.json`, `internal/server/routes_planning.go`, `frontend/src/lib/features.ts`) with legacy fallback for `features.planning.tabs` tax toggles, and updated command palette and Settings → Features presets.

- **Retirement & Monte Carlo v2 (`6.3`)** — Upgraded `internal/projection/simulator/simulator.go` and `/api/projection/simulate` (`internal/server/projection_simulate.go`) with `use_investable_networth`, `real_terms` (inflation-adjusted bands), `withdrawal_tax_drag_pct`, `post_fire_monthly_income`, post-FIRE glide-path return/volatility, and deterministic historical crash `stress_tests` (2000 Dot-Com, 2008 GFC, Stagflation Shock), and wired the Monte Carlo v2 levers & Stress Tests into `/planning`.

- **Debt Payoff Planner & 30/60/90-Day Liquidity Forecast (`6.2`)** — Added optional `min_payment` (monthly EMI) on account config (`internal/config/config.go`, `internal/config/schema.json`); added `GET /api/liabilities/payoff` (`internal/server/debt_payoff.go`, `routes_wealth.go`) simulating Baseline, Avalanche, and Snowball debt payoff schedules with extra prepayment interest savings, Prepay vs. Invest post-tax comparison, and >30% Credit Card utilization warnings; added `GET /api/cash_flow/liquidity_forecast` (`internal/server/liquidity_forecast.go`, `server.go`) projecting liquid checking balances 30/60/90 days forward from recurring entries and upcoming CC due dates with low-balance alerts (tested in `internal/server/debt_and_liquidity_test.go`); and wired `DebtPayoffPanel.svelte` into `/wealth?tab=liabilities` and `LiquidityForecastPanel.svelte` into `/cash-flow`.

- **Investable vs. Total Net Worth & Financial Health Scorecard (`6.1`)** — Added optional `liquidity` (`liquid`/`investable`/`illiquid`/`primary_residence`) and `expense_class` (`essential`/`discretionary`) account metadata plus auto-inference helpers `ClassifyAccountLiquidity` and `ClassifyExpenseAccount` (`internal/config/config.go`, `internal/config/schema.json`); added `InvestableNetworth` (excluding primary home/illiquid assets) to `dna.FinancialProfile` (`internal/projection/dna/dna.go`); added `GET /api/health/scorecard` (`internal/server/health_scorecard.go`, `routes_wealth.go`, tested in `internal/server/health_scorecard_test.go`) computing composite Health Score, Total vs. Investable Net Worth, Emergency Fund Runway, 50/30/20 Needs/Wants/Savings split, DTI, Debt-to-Asset, Lifestyle Creep, Passive Income Coverage, and Investable FIRE %; and created `FinancialHealthScorecard.svelte` wired into `/reports` (`frontend/src/routes/reports/+page.svelte`).

- **Foreign Asset Disclosure (Schedule FA) & Fixed-Income Maturity Ladder / TER Fee Drag (`3.10`)** — Added optional `maturity_date`, `lock_in_until`, `interest_rate`, and `expense_ratio` metadata to accounts and commodities (`internal/config/config.go`, `internal/config/schema.json`); added `GET /api/tax/schedule_fa` (`internal/server/schedule_fa.go`, `routes_planning.go`) computing Calendar-Year (Jan–Dec) initial, peak (with date), closing balance, gross sale proceeds, and dividends for non-base-currency foreign holdings with CSV export and automatic bundling into the FY Tax Pack ZIP (`internal/server/tax_pack.go`); added `GET /api/wealth/maturity_and_fees` (`internal/server/maturity_and_fees.go`, `routes_wealth.go`) computing the Fixed-Income Maturity & Lock-In Ladder, annual TER fee drag, idle cash drag, and passive income Yield-on-Cost (tested in `internal/server/schedule_fa_and_maturity_test.go`); and wired `ScheduleFAPanel.svelte` into `/planning?tab=tax` (`PlanningSubtools.svelte`) and `MaturityAndFeesPanel.svelte` into `/wealth?tab=income` (`wealth/+page.svelte`).

- **Tax-Aware Rebalancing & Explicit Lot Matching (`3.9`)** — Added `EnrichRebalancePlanWithTax` (`internal/server/allocation.go`) estimating capital-gains tax drag on `SELL` rebalance actions using tax-optimal lot order (loss/LTCG lots first via `taxation.EstimateSale`) and surfaced `Est. Tax` and `Total Estimated Tax Drag` in `frontend/src/lib/rebalance_helpers.ts` and `/wealth` (`frontend/src/routes/wealth/+page.svelte`); added `matchSellAgainstLots` (`internal/server/lot_matching.go`, tested in `internal/server/lot_matching_test.go`) honoring explicit Beancount `{cost, date}` / metadata SpecID lot hints before FIFO fallback across `/api/tax_lots` and `/api/capital_gains`, and wired `?jurisdiction=` FY support into `/api/capital_gains` (`internal/server/capital_gain.go`, `internal/server/routes_planning.go`).

- **Portfolio Risk Analytics & Unified Look-Through (`3.8`)** — Added `computeRiskMetrics` (`internal/server/gain_analytics.go`, wired into `/api/gain` and `/api/gain/:account` in `internal/server/gain.go`) computing Max Drawdown %, recovery duration, annualized volatility, Sharpe/Sortino ratios, and 1Y/3Y/5Y rolling returns; merged direct `Stock` postings with mutual-fund look-through holdings in `internal/server/portfolio.go` with single-issuer/sector/top-5 `concentration_warnings` and `asset_location` (`taxable`/`tax_deferred`/`tax_exempt`, configurable via `accounts[].tax_wrapper` in `internal/config/config.go` & `schema.json`), tested in `internal/server/portfolio_risk_test.go`; and surfaced the Portfolio Risk strip on `/wealth` (`wealth/+page.svelte`) plus Concentration Warnings and Asset Location in `PortfolioTab.svelte`.

- **Advance Tax / Quarterly Estimated Tax & Tax-Bucket Limit Tracker (`3.7`)** — Extended `tax` config with `buckets` and `tax_paid_accounts` (`internal/config/config.go`, `internal/config/schema.json`), added `GET /api/tax/summary` (`internal/server/tax_summary.go`, `internal/server/routes_planning.go`, tested in `internal/server/tax_summary_test.go`) computing India quarterly Advance Tax schedules (Jun/Sep/Dec/Mar checkpoints vs. TDS/AdvanceTax paid), Old vs. New Tax Regime comparison with breakeven deductions, and deduction/contribution cap tracking (auto-detecting 80C/80CCD(1B)/80D when unconfigured), and added `TaxSummaryPanel.svelte` wired as the **Advance Tax & Deductions** sub-tab in `/planning?tab=tax` (`PlanningSubtools.svelte`).

- **Tax Harvesting v2: Annual LTCG Exemption, Loss Set-Off & Wash-Sale Guard (`3.6`)** — Added `tax` configuration (`annual_ltcg_exemption`, `wash_sale_window_days`, `carry_forward_losses` in `internal/config/config.go` and `internal/config/schema.json`), implemented `computeTaxHarvestAnalysis` with India-first Section 112A ₹1.25L annual LTCG exemption headroom, STCL/LTCL set-off & carry-forward absorption, `tax_gain_harvest` recommendations, and wash-sale window risk flags in `internal/server/tax_lots.go` (tested in `internal/server/tax_lots_test.go`), and added the FY LTCG Exemption Headroom bar, Loss Set-Off summary, Gain Harvest filter, and Wash-Sale badges to `frontend/src/lib/components/planning/TaxLotExplorer.svelte`.

- **Advisory, Tax & Personal Finance Roadmap Update (2027–2028)** — Updated [docs/roadmap-tracker.md](docs/roadmap-tracker.md), [docs/roadmap.md](docs/roadmap.md), and [docs/design/implementation_roadmap.md](docs/design/implementation_roadmap.md) with India-first tax optimization (`3.6`–`3.7`, `3.10`), portfolio risk & unified look-through analytics (`3.8`–`3.9`), and personal finance resilience initiatives (`6.1`–`6.3`, Theme 6 / Phase 5), while syncing completed `1.1`/`2.5` status and Step 4.5 checkboxes.

- **Explainable Numbers / "Show Your Work" (`4.2`)** — Added `GET /api/explain` (`internal/server/explain.go`, `internal/server/routes_wealth.go`, tested in `internal/server/explain_test.go`) returning structured formulas, date windows, calculation steps, FX rates, and dated cashflows for `networth`, `xirr`, `twr`, and `alpha` (exporting `BuildXIRRCashflowsAt` in `internal/service/xirr.go`); added `frontend/src/lib/explain.ts` (`explain.test.ts`) with `buildBudgetPaceExplain` and `ExplainDrawer.svelte`; and wired clickable audit triggers onto Net Worth and XIRR on Dashboard (`frontend/src/routes/+page.svelte`), Net Worth, Portfolio XIRR, Portfolio Alpha, and per-holding TWR/XIRR/Alpha on Wealth (`frontend/src/routes/wealth/+page.svelte`), and Budget Pace badges in Cash Flow (`frontend/src/lib/components/cash-flow/BudgetTab.svelte`).

- **First-Class `#tags`, `^links` & Metadata (`1.1`)** — Added dialect-safe `ExtractAnnotations` (`internal/ledger/tags.go`, tested in `internal/ledger/tags_test.go`) parsing `#tags`, `^links`, `:tag1:tag2:` groups, and `key: value` metadata across `ledger`, `hledger`, and `beancount` (`internal/ledger/ledger.go`); persisted via `PostingAttribute` (`internal/model/posting_tag/posting_tag.go`, migration `v23` in `internal/model/migration/migration.go`, synced in `internal/model/model.go`) and exposed on `posting.Posting` and `transaction.Transaction`; added `GET /api/tags` and `?tag=` filtering on `/api/transaction`, `/api/cash_flow`, and `/api/expense` (tested in `internal/server/tags_test.go`); and wired clickable `#tag`/`^link` pills and tag filters into `/transactions` and `/cash-flow`.

- **Price Sync Health & Fallback Provider (`2.5`)** — Added `fallback_provider` and `fallback_code` to commodity price configuration (`internal/config/config.go`, `internal/config/schema.json`), automatic fallback provider execution and per-commodity `price_sync_health` persistence in `syncCommodities` (`internal/model/model.go`, tested in `internal/model/price_health_test.go`), `GET /api/price/health` (`internal/server/price.go`, `internal/server/server.go`, tested in `internal/server/price_health_test.go`), and a **Price Sync Health** status table in `Market Data` (`frontend/src/routes/market-data/+page.svelte`).

- **Price History Export to Ledger Formats (`2.4`)** — Upgraded the export control in `Market Data` (`frontend/src/routes/market-data/+page.svelte`) to support authenticated `GET /api/price/export` downloads with `ledger` (`P`), `hledger` (`P`), and `beancount` (`price`) dialect selection, optional `from`/`to` date bounds, and active `base`/`quote`/`source` filters.

- **Financial-Year Tax / CA Export Pack (`3.5`)** — Added `GET /api/export/tax_pack` (`internal/server/tax_pack.go`, `internal/server/routes_planning.go`, tested in `internal/server/tax_pack_test.go`) generating a 1-click ZIP archive (`README.txt`, `income_statement.csv`, `balance_sheet.csv`, `capital_gains.csv`, `open_lots.csv`) for a chosen FY and jurisdiction (`IN`/`US`/`UK`/`AU`); added `TaxPackExportButton.svelte` wired into `/reports` (`frontend/src/routes/reports/+page.svelte`) and `/planning?tab=tax` (`TaxLotExplorer.svelte`).

- **Multi-Currency Cost-Basis Depth (`3.4`)** — Added `decomposeMultiCurrencyGain` (`internal/server/fx_decomposition.go`, tested in `internal/server/fx_decomposition_test.go`) decomposing base-currency capital gains into source-currency asset price return (`asset_gain_base`) and realized/unrealized FX gain/loss (`fx_gain_base`) across `/api/tax_lots` (`internal/server/tax_lots.go`) and `/api/capital_gains` (`internal/server/capital_gain.go`), and surfaced source-vs-base FX splits in `TaxLotExplorer.svelte`.

- **Tax-Lot Explorer & Optimization Insights (`3.3`)** — Added `GET /api/tax_lots` (`internal/server/tax_lots.go`, `internal/server/routes_planning.go`, tested in `internal/server/tax_lots_test.go`) returning unified realized and unrealized FIFO lots, `days_to_ltcg` countdowns, `approaching_ltcg` and `tax_loss_harvest` optimization insights, and `IN`/`US`/`UK`/`AU` jurisdiction FY/LTCG presets; added `TaxLotExplorer.svelte` wired as a sub-tab in `/planning?tab=tax` (`PlanningSubtools.svelte`).

- **Corporate Actions & Portfolio Integrity (`3.2`)** — Added guided corporate action preview/apply handlers (`POST /api/corporate_action/preview` and `POST /api/corporate_action/apply` in `internal/server/corporate_action.go`, `internal/server/routes_wealth.go`, tested in `internal/server/corporate_action_test.go`) supporting stock splits, bonus issues, mergers/demergers (with optional cash-in-lieu), and ticker renames across `ledger`, `hledger`, and `beancount` dialects; added `evaluateLotIntegrity` (`lot_oversold` and `lot_zero_cost_basis` checks in `internal/server/doctor.go`) to Doctor findings; and added `CorporateActionModal.svelte` wired into `/wealth` (`frontend/src/routes/wealth/+page.svelte`).

- **Doctor negative balance check grouped by commodity** — Extracted `findNegativeAssetBalances` (`internal/server/doctor.go`, tested in `internal/server/doctor_test.go`) to group asset postings by `(account, commodity)` with deterministic ordering and per-commodity finding IDs (`negative_balance:<account>:<commodity>`), preventing multi-commodity accounts from mixing quantities across currencies/securities in `evaluateAssetRegisterNonNegative` and `ruleAssetRegisterNonNegative`.

- **Playwright E2E smoke suite (`5.5`)** — Added `frontend/playwright.config.ts`, `frontend/e2e/smoke.spec.ts` (6 headless Chromium smoke tests covering Dashboard, Transactions account-filtered running balance, Wealth closed-account toggle, Quick Capture snake_case submission, Journal Editor collapsed tree, and Mobile bottom nav **More** overflow + Quick Capture FAB), `"test:e2e"` in `frontend/package.json`, and CI execution in `.github/workflows/test.yml`.

- **Retire legacy `/v1` (`src/`) UI (`5.1`)** — Removed the legacy `src/` Svelte/Bulma app, root `svelte.config.js`/`vite.config.ts`, embedded `web/static/v1` (`web/web.go`), `/v1/*` asset/fallback routes (`internal/server/server.go`), `v1Prefix` service-worker bypass (`frontend/src/service-worker.ts`), and dual-frontend build stages from `Makefile`, `Dockerfile`, `Dockerfile.all`, `Dockerfile.beancount`, and `.github/workflows/{test,linux-app,linux-cli,mac,windows,release}.yml`.

- **Dialect-safe structured editing, QuickAdd payload fix & Account Register drawer (`1.2`)** — Exposed `runtime.ledgerCli` in `frontend/src/lib/api.ts`, extracted dialect-safe `serializeStructuredTransaction` (`frontend/src/lib/transaction_serializer.ts`, tested in `transaction_serializer.test.ts`) supporting Beancount quotes/flags (`*`/`!`), `#tags`/`^links`, and posting comments/actual quantities, updated `TransactionDrawer.svelte` with Status, Narration, and Tags/Links editors, aligned `QuickAddModal.svelte` payload keys (`from_account`, `to_account`, `to_amount`, `to_commodity`, `exchange_rate`) with `AddTransactionRequest`, and wired `TransactionDrawer` into `frontend/src/routes/accounts/[name]/+page.svelte` register rows.

- **Journal Editor tree depth & pane widths** — Updated `frontend/src/lib/components/LedgerEditorPanel.svelte` so all folders start collapsed by default (showing only root folders and files) and set the default resizable 3-pane split to `20%` (file panel), `50%` (editor), and `30%` (summary).

- **Closed account detection & "Include closed" toggle** — Added `collectClosedAccounts` (`internal/server/account_lifecycle.go`, `internal/server/account_lifecycle_test.go`) to detect Beancount `close` directives, Ledger `; closed ... on ...` markers, and configured `inactive_accounts` / `accounts[].inactive`, exposed `GET /api/account/closed` and `closed_accounts` in `GET /api/config` (`internal/server/server.go`), added `includeClosedAccounts` / `isAccountClosed` (`frontend/src/lib/closed_accounts.ts`, `closed_accounts.test.ts`) and `IncludeClosedToggle.svelte`, filtered closed/inactive accounts out by default across Dashboard Checking Balances (`frontend/src/routes/+page.svelte`), Wealth Assets & Liabilities (`frontend/src/routes/wealth/+page.svelte`), and Transactions account filter (`frontend/src/routes/transactions/+page.svelte`), and added a **Closed** badge on `frontend/src/routes/accounts/[name]/+page.svelte` (with the toggle shown on Wealth and Transactions).

- **Mobile PWA & Quick-Capture (`/capture`)** — Added a SvelteKit service worker (`frontend/src/service-worker.ts`) that precaches the app shell while keeping `/api/*` and `/connect/*` network-only, added a `Quick Capture` app shortcut to `frontend/static/manifest.webmanifest`, created `frontend/src/lib/capture_helpers.ts` (`capture_helpers.test.ts`) and `frontend/src/routes/capture/+page.svelte` with natural-language parsing, 1-tap account chips, and an offline `localStorage` outbox queue with auto-sync, and updated `frontend/src/routes/+layout.svelte` with a mobile Quick-Capture FAB, a **More** overflow menu in the mobile bottom navigation (exposing Planning, Reports, Ledger, Market Data, and Settings on small screens), `env(safe-area-inset-bottom)` bottom-nav padding, and mobile main bottom clearance.

- **Account-filtered running balance on `/transactions` & `/api/transaction`** — Added chronological `running_balances`, `running_balance_by_commodity`, `running_balance_commodity`, `filtered_total`, `filtered_totals`, and `running_balance_mode` (`account` vs. `filtered`) to `GET /api/transaction` (`internal/server/transaction.go`, tested in `internal/server/transaction_test.go`) computed in actual posting currency/quantity prior to `offset`/`limit` pagination, and wired a live **Balance** / **Running Total** column plus summary total into both Transactions and Postings views in `frontend/src/routes/transactions/+page.svelte`.

- **Two-level feature toggles (`features` config, backend gating, and Settings UI)** — Added `features` configuration (`internal/config/features.go`, `internal/config/config.go`, `internal/config/schema.json`, tested in `internal/config/features_test.go`) supporting module-level (`enabled`) and tab/sub-feature-level (`tabs`) toggles while locking core modules (`Dashboard`, `Transactions`, `Reports`, `Settings`) and core tabs (`cash_flow.cashflow`, `wealth.overview`, `wealth.liabilities`) on; gated backend API routes with `FeatureMiddleware`/`FeatureAnyMiddleware` (`403 FEATURE_DISABLED`) and skipped/re-ran sync precomputations on disable/re-enable (`internal/server/features.go`, `sync.go`, `connect_service.go`, `server.go`, `routes_wealth.go`, `routes_planning.go`, `routes_import.go`, tested in `internal/server/features_test.go`); added `frontend/src/lib/features.ts`, `featuresStore` in `frontend/src/lib/api.ts`, UI/nav/tab/widget gating across `+layout.svelte`, `+page.svelte`, `cash-flow`, `wealth`, `planning`, `ledger`, `market-data`, `transactions`, `accounts/[name]`, `settings`, `PlanningSubtools.svelte`, and `TransactionDrawer.svelte`, and a **Features** section in Settings (`FeaturesConfigSection.svelte`, `ConfigPanel.svelte`, `config_sections.ts`).

- **Wealth Investments fixes: Market Value, TTM Yield, income matching, and wildcard checking/inactive exclusions** — Fixed `normalizeGainRow` (`frontend/src/lib/gain_helpers.ts`, `gain_helpers.test.ts`) and `wealth/+page.svelte` sorting to read `networth.balanceAmount` for Market Value and render `ttm_yield` without double-multiplying by 100; improved `GetGainAsOf` income-to-holding matching in `internal/server/gain.go` (prefix, unique-suffix, and same-transaction fallbacks for `Income:Dividend:*`/`Income:Interest:*`/`Income:Distribution:*`); and added `*` wildcard support to `utils.MatchAccount` (`internal/utils/utils.go`) plus `portfolio_benchmark` filtering in `GetGainAsOf` (`internal/server/gain.go`, `gain_analytics_test.go`).
- **Wealth Investments tab UX: separate Inv. Timeline tab & holding search/filter** — Moved the Monthly Investment Timeline (Last 24 Months) and Financial Year Investment Timeline / yearly summary cards out of `Wealth -> Investments` into a dedicated **Inv. Timeline** (`?tab=inv_timeline`) tab (`frontend/src/routes/wealth/+page.svelte`, `frontend/src/routes/+layout.svelte`), added `filterNormalizedGains` and `sortNormalizedGains` (`frontend/src/lib/gain_helpers.ts`, `gain_helpers.test.ts`) with a holding search box, **Hide 0** filter, and sortable column headers on the Investments Holding table, and excluded configured checking accounts (`checking_accounts`) and inactive accounts (`inactive_accounts`, `accounts[].inactive`) from `GET /api/gain` (`internal/server/gain.go`, tested in `internal/server/gain_analytics_test.go`).

- **Investment Benchmarking (PME), TWR & FX vs. Price Return attribution** — Added `computeTWR` (cashflow-adjusted Time-Weighted Return), `computeBenchmarkPME` (`?benchmark=<commodity>` Public Market Equivalent XIRR, Alpha, simulated value, and timeline), and `asset_return`/`fx_return` attribution (`internal/server/gain_analytics.go`, `internal/server/gain.go`, `internal/server/routes_wealth.go`, tested in `internal/server/gain_analytics_test.go`), added `normalizeGainRow` and `buildBenchmarkChartPaths` (`frontend/src/lib/gain_helpers.ts`, `gain_helpers.test.ts`), and updated the Investments tab in `frontend/src/routes/wealth/+page.svelte` with a Benchmark selector, Portfolio Alpha strip, `TWR`, `Asset Return`, `FX Return`, and `Bench / Alpha` columns, plus a Holding vs. Benchmark overlay chart.
- **Server-side transaction pagination & advanced filters** — Added `total_count`, `?status=cleared|pending|unmarked`, `?tag=<name>`, and account-inclusive `?q=` search to `GET /api/transaction` (`internal/server/transaction.go`, tested in `internal/server/transaction_test.go`), added `commodities` to `RuntimeState` (`frontend/src/lib/api.ts`), and updated `frontend/src/routes/transactions/+page.svelte` with server-side `limit`/`offset` pagination (**Load next 100**), `amount_min`/`amount_max`/`commodity`/`status` filters, and Saved Searches persistence.
- **Budget hierarchy rollups & sinking-fund / annual targets** — Fixed deepest-first `PopExpenses` matching in `internal/budget/budget.go` so child targets claim their own postings before parent targets roll up remaining sub-accounts, extended `budget.targets` (`internal/config/config.go`, `internal/config/schema.json`) and `internal/server/budget.go` with `cadence` (`monthly` | `quarterly` | `annual` prorated monthly) and `sinking_fund` carry-forward reserve, added `buildBudgetTree`, `proratedMonthlyAmount`, and sinking-fund-aware `evaluateBudgetPace` (`frontend/src/lib/budget_helpers.ts`, `budget_helpers.test.ts`), and updated `BudgetTab.svelte` with expandable parent/child budget trees and cadence/sinking-fund controls.
- **Complete `as_of_date` coverage across `/wealth`, `/cash-flow` & URL sync** — Extended `as_of_date` support to `/api/allocation` (`GetAllocationAsOf`), `/api/currency-exposure` (`GetCurrencyExposureAsOf`), `/api/portfolio_allocation` (`GetPortfolioAllocationAsOf`), `/api/liabilities/*` (`GetBalanceAsOf`, `GetInterestAsOf`, `GetRepaymentAsOf`), `/api/expense`, `/api/expense/daily`, `/api/income` (`GetIncomeAsOf`), `/api/budget` (`GetBudgetAsOf`), and `/api/recurring` (`GetRecurringTransactionsAsOf`), wired all remaining tabs in `wealth/+page.svelte` and `cash-flow/+page.svelte`, and synced `?as_of_date=` into the browser URL via `setGlobalAsOfDate` (`frontend/src/lib/as_of_date.ts`).
- **As-Of Date time-travel fixes & `GetGainAsOf`** — Fixed Dashboard `selectedMonth`/`last3Months` anchoring when `globalAsOfDate` is active (`frontend/src/routes/+page.svelte`), fixed 3-month `AddDate` window calculation in `GetCurrentCashFlowAsOf`/`GetCurrentExpenseAsOf` (`internal/server/cash_flow.go`, `internal/server/expense.go`), added `GetCurrentBudgetAsOf` (`internal/server/budget.go`, `internal/server/dashboard.go`) and `GetGainAsOf` (`internal/server/gain.go`, `internal/server/routes_wealth.go`), made the header As-Of Date picker visible at `md+` with a responsive historical banner (`frontend/src/routes/+layout.svelte`), and wired two-way `asOfDate` sync + `/api/gain` + `/api/income/investment` on `/wealth` (`frontend/src/routes/wealth/+page.svelte`).
- **Global As-Of Date time travel & Financial Review (`/reports`)** — Extended `as_of_date` support across `GET /api/dashboard`, `GET /api/networth` (`GetNetworthAsOf`), `GET /api/cash_flow` (`GetCashFlowAsOf`), and `GET /api/income_statement` (`GetIncomeStatementAsOf`), added `GET /api/report/summary` (`internal/server/report_summary.go`, tested in `internal/server/report_summary_test.go`), added a global **As-Of Date** picker (`frontend/src/lib/as_of_date.ts`, wired into `+layout.svelte`, `+page.svelte`, `wealth/+page.svelte`, and `cash-flow/+page.svelte`), and added a printable/PDF **Financial Review** page at `frontend/src/routes/reports/+page.svelte`.
- **Prioritized Phase 4 implementation roadmap** — Added Wave 1 (`#10` As-Of Date & consolidated reports, `#8` budget hierarchy/sinking funds, `#7` server-side transaction pagination/filters, `#6` TWR/benchmarking/FX attribution) and Wave 2 (`#1`–`#5`, `#9`) plaintext-accounting power-user gaps to [docs/design/implementation_roadmap.md](docs/design/implementation_roadmap.md) and [docs/roadmap.md](docs/roadmap.md).
- **Account lifecycle management (`open` / `close` directives)** — Added `POST /api/account/lifecycle` (`internal/server/account_lifecycle.go`, `internal/server/server.go`, tested in `internal/server/account_lifecycle_test.go`), a **+ New Account** (`open`) panel in `frontend/src/routes/transactions/+page.svelte`, and a **Close Account** (`close`) workflow in `frontend/src/routes/accounts/[name]/+page.svelte`.
- **Actionable recurring bills & 1-click Post Now** — Added `normalizeRecurringItems` (`frontend/src/lib/recurring_helpers.ts`, unit-tested in `frontend/src/lib/recurring_helpers.test.ts`) and updated `frontend/src/lib/components/cash-flow/RecurringTab.svelte` and `frontend/src/routes/cash-flow/+page.svelte` to normalize `/api/recurring` sequences, highlight due items, and post recurring transactions directly via `/api/transaction/add`.
- **Inline budget editing on the Budget tab** — Added `budget.targets` config support (`internal/config/config.go`), `POST /api/budget/targets` + target merging in `GetBudget`/`GetCurrentBudget` (`internal/server/budget.go`, `internal/server/server.go`, tested in `internal/server/budget_test.go`), and an inline **Edit Budgets** editor in `frontend/src/lib/components/cash-flow/BudgetTab.svelte` and `frontend/src/routes/cash-flow/+page.svelte`.
- **Lot-level cost basis & FIFO sell tax-impact drilldown** — Added `lots` (`computeHoldingLots` in `internal/server/gain_lots.go`, tested in `internal/server/gain_lots_test.go`) to `GetAccountGain` (`internal/server/gain.go`), added `normalizeHoldingLots` and `simulateFifoSell` (`frontend/src/lib/holding_lots_helpers.ts`, tested in `frontend/src/lib/holding_lots_helpers.test.ts`), and replaced the raw JSON holding detail in `frontend/src/routes/wealth/+page.svelte` with an open FIFO lots table and interactive FIFO sell tax-impact simulator.
- **Multi-select bulk triage on Transactions** — Added `POST /api/transaction/bulk-triage` (`internal/server/transaction_bulk.go`, `internal/server/server.go`, tested in `internal/server/transaction_bulk_test.go`) and row checkboxes + a contextual triage bar in `frontend/src/routes/transactions/+page.svelte` to bulk-mark cleared (`*`) / pending (`!`), add or remove `#tags`, and move posting accounts for selected transactions.
- **Account running balance & interactive reconciliation** — Added `POST /api/account/reconcile` (`internal/server/reconcile.go`, `internal/server/server.go`, tested in `internal/server/reconcile_test.go`), `buildAccountRegister` (`frontend/src/lib/account_register_helpers.ts`, tested in `frontend/src/lib/account_register_helpers.test.ts`), and Status + Running Balance columns plus an interactive Reconcile Statement panel in `frontend/src/routes/accounts/[name]/+page.svelte`.
- **Table view for Cash Rebalance Calculator** — Updated the Allocation tab in `frontend/src/routes/wealth/+page.svelte` (with `normalizeRebalancePlan` and `formatRebalanceMode` in `frontend/src/lib/rebalance_helpers.ts`, unit-tested in `frontend/src/lib/rebalance_helpers.test.ts`) to render `/api/allocation/rebalance` results as a summary strip and structured table (`Asset Class`, `Current`, `Target`, `Action`, `Amount`, `After`) instead of raw JSON.
- **Expose `sync_interval` in Settings (Core Setup)** — Added `"sync_interval"` to the `core-setup` section in `frontend/src/lib/config_sections.ts` (and `frontend/src/lib/config_sections.test.ts`) so it can be edited directly in the Settings UI.
- **Backup archive preview & Smart Ingestion split-posting editor** — Added `InspectBackup` / `GET /api/backup/preview` (`internal/server/backup.go`, `internal/server/server.go`, tested in `internal/server/backup_test.go`) and a **Preview Contents** manifest viewer in `ConfigPanel.svelte`, plus inline multi-account `splits` editing in `LedgerImportPanel.svelte` and `generateLedgerText` (`frontend/src/lib/import_helpers.ts`).
- **Spending anomaly highlights in Cash Flow Expenses** — Added `detectCategoryAnomalies` (`frontend/src/lib/expense_anomalies.ts`, unit-tested in `frontend/src/lib/expense_anomalies.test.ts`) comparing current-month category spend against trailing 6-month averages and standard deviation, and surfaced `+% vs 6m avg` badges in `frontend/src/routes/cash-flow/+page.svelte`.
- **Scheduled background sync & stale-price indicators** — Added optional `sync_interval` configuration (`internal/config/config.go`, `internal/config/schema.json`) and `StartScheduledSync` (`internal/server/sync.go`, `internal/server/server.go`, tested in `internal/server/sync_test.go`), plus last-sync and >2-day stale-price badges in `frontend/src/routes/market-data/+page.svelte` via `runtime.lastPriceUpdate` (`frontend/src/lib/api.ts`).
- **Typed Connect-RPC client module for `frontend/`** — Added `frontend/src/lib/connect.ts` defining typed `PaisaService` contracts (`GetConfig`, `UpdateConfig`, `GetAccountTree`) and wired `loadRuntimeConfig` and `updateConfig` in `frontend/src/lib/api.ts` to use Connect-RPC with REST fallback.
- **Split `server.go` routes into domain-grouped registration files** — Extracted `registerWealthRoutes` (`internal/server/routes_wealth.go`), `registerPlanningRoutes` (`internal/server/routes_planning.go`), and `registerImportRoutes` (`internal/server/routes_import.go`) from `internal/server/server.go`.
- **Extract `ClassicTemplateEditor` and `RecurringTab` components** — Extracted `ClassicTemplateEditor.svelte` from `LedgerImportPanel.svelte` into `frontend/src/lib/components/import/` and `RecurringTab.svelte` from `frontend/src/routes/cash-flow/+page.svelte` into `frontend/src/lib/components/cash-flow/`.
- **Organize root design & roadmap docs under `docs/design/`** — Moved 16 root-level parser, architecture, and roadmap markdown files into `docs/design/` to keep the repository root clean.
- **`HttpOnly` cookie session authentication** — Updated `Login` and `Logout` (`internal/server/auth.go`) and `TokenAuthMiddleware` (`internal/server/server.go`) to issue, accept, and clear an `HttpOnly`, `SameSite=Lax` (`paisa_session`) cookie alongside `X-Auth`, updated `frontend/src/lib/api.ts`, `frontend/src/routes/login/+page.svelte`, and `frontend/src/routes/+layout.svelte` to stop storing session tokens in `localStorage`, and added regression tests in `internal/server/auth_test.go`.
- **Remove `log.Fatal` from `internal/query/posting.go`** — Added error-returning `AllE()`, `GroupSumE()`, and `FirstE()` query methods, replaced `log.Fatal` in `parseDecimal`, `All`, `GroupSum`, `First`, and legacy query paths with error/warning logs, and added regression tests in `internal/query/posting_test.go`.
- **Budget burn-rate pace & variance indicators** — Added `getMonthProgress` and `evaluateBudgetPace` (`frontend/src/lib/budget_helpers.ts`, unit-tested in `frontend/src/lib/budget_helpers.test.ts`), and updated `BudgetTab.svelte` to display month-elapsed pace markers, projected month-end spend, and `On Track` / `Ahead of Pace` / `Over Budget` status pills.
- **Migrate remaining frontend `fetch()` calls to shared API helpers** — Replaced raw `fetch()` calls across `LedgerImportPanel.svelte`, `LedgerEditorPanel.svelte`, `LedgerToolsPanels.svelte`, `PlanningSubtools.svelte`, `market-data/+page.svelte`, `planning/+page.svelte`, `transactions/+page.svelte`, `wealth/+page.svelte`, `+layout.svelte`, and `+page.svelte` with `apiGet`/`apiPost`/`apiDelete` from `frontend/src/lib/api.ts` for consistent `X-Auth` headers, `401` redirects, and error-envelope handling.
- **Remove `log.Fatal` from runtime scraper, market cache, and credit card handlers** — Replaced `log.Fatal` with graceful error handling in `scraper.GetProviderByCode` (`internal/scraper/scraper.go`), `syncCommodities` (`internal/model/model.go`), `ClearPriceProviderCache` and `GetPriceAutoCompletions` (`internal/server/price.go`), `buildCreditCard` and `computeBills` (`internal/server/credit_card.go`), and `loadPriceCache`/`loadRateCache` (`internal/service/market.go`), with regression test coverage in `internal/scraper/scraper_test.go`.
- **Modularize `LedgerImportPanel` modals and `wealth`/`cash-flow` tabs** — Extracted `ColumnMapperModal.svelte`, `RuleStudioModal.svelte`, `PendingQueueModal.svelte`, and `ReviewLedgerModal.svelte` from `LedgerImportPanel.svelte` into `frontend/src/lib/components/import/`, extracted `PortfolioTab.svelte` from `frontend/src/routes/wealth/+page.svelte` into `frontend/src/lib/components/wealth/`, and extracted `SankeyTab.svelte` and `BudgetTab.svelte` from `frontend/src/routes/cash-flow/+page.svelte` into `frontend/src/lib/components/cash-flow/`.
- **Unify `frontend/` lint/test targets and standardize mutating API helpers** — Extended `Makefile` `lint` and `jstest` targets to run Prettier, `svelte-check`, and Bun unit tests on `frontend/`, added `apiRequest`/`apiPost`/`apiPut`/`apiPatch`/`apiDelete` with standardized backend error-envelope parsing in `frontend/src/lib/api.ts` (with unit tests in `frontend/src/lib/api.test.ts`), and migrated `TransactionDrawer.svelte`, `ConfigPanel.svelte`, `QuickAddModal.svelte`, `ledger/+page.svelte`, `accounts/[name]/+page.svelte`, and `login/+page.svelte` to use the shared helpers.
- **Enforce readonly mode on Connect-RPC `UpdateConfig` and rate-limit `/api/auth/login`** — Added readonly enforcement to `paisaServiceServer.UpdateConfig` (`internal/server/connect_service.go`), added per-IP GCRA rate limiting to `Login` (`internal/server/auth.go`), shared `newAuthRateLimiter` with `TokenAuthMiddleware` (`internal/server/server.go`), and added regression tests in `internal/server/connect_service_test.go` and `internal/server/auth_rate_limit_test.go`.
- **Tab URL persistence, per-tab loading spinners, and Allocation snapshot caching** — Persisted the active `?tab=` query parameter across `/wealth`, `/cash-flow`, `/planning`, `/ledger`, `/market-data`, and `/settings` (`frontend/src/lib/tab_url.ts`) so refreshing preserves the selected tab, added per-tab loading spinners (`frontend/src/lib/components/TabLoading.svelte`) when switching to tabs still loading in the background, and sped up `GET /api/allocation` with per-day commodity price caching in `computeAggregateTimeline`, cached `MarketAmount` reuse in `computeAggregate`, and `report_snapshots` caching (`internal/server/allocation.go`, `internal/server/report_snapshot.go`, `internal/server/snapshot_policy.go`, `internal/server/server.go`).
- **Target allocation amounts & unallocated breakdown** — Added `target_amount` to `AllocationTarget` and an `unallocated` account breakdown to `GET /api/allocation` (`internal/server/allocation.go`), and updated the **Target Allocation vs Current** section in `frontend/src/routes/wealth/+page.svelte` to display exact current and target amounts per allocation plus an **Unallocated** list of accounts/assets not covered by any allocation target.

- **Reference documentation updated for primary UI & latest features** — Updated `docs/reference/` pages (`dashboard.md`, `accounts.md`, `cash-flow.md`, `expenses.md`, `income.md`, `budget.md`, `recurring.md`, `assets.md`, `allocation-targets.md`, `analysis.md`, `credit-cards.md`, `planning.md`, `goals/*`, `tax/*`, `import.md`, `bulk-edit.md`, `editor.md`, `sheets.md`, `doctor.md`, `commodities.md`, `fx-rates.md`, `sync.md`, `config.md`, `journal.md`, `user-authentication.md`) to reflect the primary `/` workspace tabs, Planning Projection & Life Goals enhancements, Smart Ingestion Phases 1–4, `listed_debt`, and `com-finbodhi-*` price providers.

- **Empty commodity filter fix in Tax & Drawdown** — Guarded empty filtered commodity slices in `GetHarvest`, `GetCapitalGains`, and `drawdown.loadEligibleAssetPostings` (`internal/server/harvest.go`, `internal/server/capital_gain.go`, `internal/projection/drawdown/drawdown.go`) so accounts without matching commodities (such as bank checking accounts when no commodity has `harvest > 0`) are not returned.
- **Goal outflows & yearly expenses in Planning Projection** — Integrated configured `goals.life` milestone and recurring outflows into Simple-mode projections (`frontend/src/lib/projection_helpers.ts`, `frontend/src/routes/planning/+page.svelte`), added **Monthly Expenses**, **FIRE Year**, and **Real CAGR / Actual Return** levers, reordered the Year-by-Year Projection table to show `Yearly Expenses` (withdrawn after the chosen FIRE year) and `Goal Expenses` before `Ending`, clarified the trailing 12-month ledger baseline strip, and added `Target Month` (`YYYY-MM`), `(today's)` amount hint, and per-goal `Inflation %` to the Life Milestones editor.
- **Power-user UX & performance (Phase 4)** — Scoped `Ingest` duplicate detection to a `±7d` statement date window (`filterPostingsByCandidateWindow`), added bulk actions (**Accept ≥ 80%**, **Accept All Suggested**, **Skip All Dups**, **Clear Staged**), inline rule-creation prompts on manual overrides, Rule Studio live dry-run & overlap checks (`evaluateRuleDryRun`), multi-file batch upload, `localStorage` draft persistence, `Rule`/`Suggested` filter pills, and `j`/`k`/`Enter`/`s` keyboard navigation.
- **Format & parser robustness (Phase 3)** — Added wrapped multi-line continuation description stitching (`isContinuationRow`), ambiguous date order detection & UI warning (`DateFormatAmbiguous`), European number format (`1.234,56`) auto-detection & per-preset configuration, and investment/broker statement parsing (`units`, `price`, `commodity`, `action`) with Beancount/Ledger lot postings.
- **Import review queue & reconciliation (Phase 2)** — Added a **Pending Review Queue (`!`)** (`GET /api/import/pending`, `POST /api/import/approve`) with 1-click & bulk `!` → `*` approval, statement closing `balance` assertion extraction & commit support, cross-account transfer/CC-payment pairing (`duplicate_status: "transfer"`), and per-account last-imported date watermarks (`Skip ≤ YYYY-MM-DD`).
- **Import safety & data integrity (Phase 1)** — Added intra-batch duplicate detection (`in_batch` badge in `LedgerImportPanel.svelte`), pre-commit validation (`validateBeforeCommit` in `internal/server/import_api.go`) so invalid entries are not written to disk, and 1-click undo for the last import (`GET /api/import/last`, `POST /api/import/undo`, and **Undo Last Import** button).
- **Smart Ingestion bug fixes (review flag, consolidated dedup, journal include check)** — Fixed `resolveTxFlag` and `generateLedgerText` so batch `flag_for_review` (`!`) is not overridden by per-row `false`, updated `findBestDuplicateMatch` in `internal/importer/importer.go` to detect duplicates inside consolidated 1-entry-per-date transactions, and added `ledger.IsFileIncluded` with a UI warning when the commit target file (e.g. `import.beancount`) is not yet included in the main journal.
- **Confidence score badge in Smart Ingestion** — Added `confidence_score` to `StagedTransaction` (`internal/importer/importer.go` and `frontend/src/lib/import_helpers.ts`) and rendered color-coded confidence percentages (`100%` for rules, `85%` historical, `70%` taxonomy, `55%` heuristic, and TF-IDF %) in the `Rule` column of `LedgerImportPanel.svelte`.
- **Clickable matched-rule badge & edit in Rule Studio** — Displayed `rule: <name>` (or `rule`) in the Smart Ingestion `Rule` column and updated `openRuleStudio` in `LedgerImportPanel.svelte` so clicking the rule badge or Rule Studio icon on a rule-matched row opens that matched rule for editing.
- **Strict existing-account category prediction** — Raised the frontend TF-IDF suggestion threshold (`>= 0.15`/`0.20`) on cleaned payee names, prevented `ResolveBestMatchingAccount` and `pickBestAccount` in `internal/importer/suggester.go` from inventing non-existent accounts or matching <5-char partial payees, and left unpredictable category accounts empty while still allowing manual override.
- **UPI VPA fallback & bank hash stripping in payee cleaner** — Updated `CleanPayee` (`internal/importer/cleaner.go`) and `cleanPayee` (`frontend/src/lib/import_helpers.ts`) to strip lowercase/mixed-case bank reference hashes (`PTM...`), `PTY`, `DELE-PaytmUser`, and bank-name noise, and fall back to the UPI VPA handle (e.g. `XX8833@okbizax`) when no merchant name is present.
- **Rule indication in Smart Ingestion table** — Moved the matched rule badge (`matched_rule_name`) into the dedicated `Rule` column alongside suggestion-source badges (`historical`, `taxonomy`, `heuristic`, `tf-idf`), and updated `quickSaveRule` in `LedgerImportPanel.svelte` to immediately stamp `matched_rule_name` on the saved row and matching rows.
- **Dedicated Duplicate column & ICICI payee cleanup** — Added a dedicated `Duplicate` column (`Full Dup` / `Possible` / `New` + `Compare`) to the Smart Ingestion staging table in `LedgerImportPanel.svelte`, and improved slash-delimited UPI/NEFT/CMS payee cleaning in `internal/importer/cleaner.go` and `frontend/src/lib/import_helpers.ts`.
- **Smart Ingestion statement account autocomplete & best-guess** — Replaced the `<datalist>` input with `AutocompleteInput` backed by a reactive `availableAccounts` list (`runtime.accounts` + TF-IDF + preset defaults), and added `rankStatementAccounts` / `guessStatementAccount` in `frontend/src/lib/import_helpers.ts` to auto-guess bank vs credit card accounts per uploaded statement.
- **Ledger/Import load speed & ICICI Excel parsing fixes** — Lazy-loaded Data Health (`/api/doctor/findings`) and Duplicate Diagnosis (`/api/diagnosis/duplicates`) in `frontend/src/routes/ledger/+page.svelte` until the Health tab is opened, marked `LedgerImportPanel.svelte` metadata fetches as background requests, added `Transaction Remarks`/`Remarks` header matching in `internal/importer/importer.go`, preserved empty leading cells (`defval: ""`) in `statement_parsers.ts`, and prevented builtin credit-card presets from overriding auto-detected bank statements.
- **Excel & PDF support in Smart Ingestion** — Added client-side `.xlsx`/`.xls` (including password-protected workbooks) and `.pdf` table extraction in `frontend/src/lib/statement_parsers.ts`, wired into `LedgerImportPanel.svelte`, and increased `detectHeaderRow` scan depth to 150 rows in `internal/importer/importer.go` so statements with leading name/address/account metadata are skipped automatically.
- **Backend concurrency, caching & load-speed improvements** — Replaced `sync.Once` cache reset races with `sync.RWMutex` guards (`account`, `transaction`, `interest`, `tf_idf`), added a unique index and upsert hygiene for SQLite computation `caches` (`v20`), coalesced lazy snapshot refreshes, added SQLite `busy_timeout(5000)` + pool tuning, scoped auth rate-limiting per client IP with an in-memory session cache, added graceful `http.Server` shutdown, throttled worker progress persistence and deduplicated `/api/sync` jobs, optimized `computeStatement` (`O(N log N)`) and `computeCashFlow` (single-pass + `monthly_account_balances` `v21`), added `report_snapshots` (`v22`) with populate-on-miss for `/api/networth` and `/api/gain`, pushed `/api/transaction?q=` filtering to SQLite, and added `X-Paisa-Perf-*` telemetry headers across read endpoints.
- **Primary UI layout, tab-loading & KPI refinements** — Replaced the desktop left sidebar with a full-width top horizontal navigation bar (`+layout.svelte`), switched `/cash-flow`, `/wealth`, and `/planning` to render the active tab immediately while prefetching remaining tabs in the background without triggering the global loading overlay, fixed Dashboard widget links to target the matching sub-tabs, added hierarchy/colored numbers/delta pills to KPI cards, and injected `GIT_COMMIT`/`GIT_BRANCH` into the `Dockerfile.all` frontend build for the About page.

- **Import automation & Beancount workflow enhancements** — Added reusable bank/CC/broker profile presets (`import_preset.FindByName`, date format & column mapping persistence in Smart Ingestion), enabled 1-entry-per-date consolidation for Beancount, added `!` review flag support (`flag_for_review`, enabled by default in Smart Ingestion), added configurable commit target file defaulting to `import.beancount`, and upgraded duplicate detection to verify date, account, amount, description, and expense category with side-by-side comparison in `LedgerImportPanel.svelte`.
- **Switch new UI to primary (`/`) and existing UI to `/v1` subpath** — Updated `frontend/svelte.config.js`, `svelte.config.js`, `web/web.go`, `internal/server/server.go`, Dockerfiles, and CI workflows to serve the new `frontend/` UI at `/` and the legacy `src/` UI under `/v1` with base-path-aware routing and asset serving.

### 0.96-beta (2026-11-22) — Future changes

#### Features

- **System theme mode (`59ce2d52`)** — Added a `system` theme preference (`prefers-color-scheme`) alongside light and dark modes in `ThemeSwitcher.svelte` and `src/lib/theme.ts`, with pre-render initialization in `src/app.html`.
- **FinBodhi price providers (`e49877e6`, `1364d979`, `da832abc`, `e871b3fe`)** — Renamed `com-purifiedbytes-*` providers to `com-finbodhi-*` (with automatic legacy config normalization) and added `com-finbodhi-sif`, `com-finbodhi-stock`, and `com-finbodhi-mutualfund` providers.
- **Beancount 3 support (`b22cf74e`)** — Added `bean-query` balance preview and `#prices` import support for Beancount 3 / standalone `beanquery` while keeping Beancount 2 `bean-report` compatibility.
- **Configurable server host & loopback default (`ba96af1e`, `4989a662`)** — Added `--host` flag to `paisa serve` and defaulted binding to `127.0.0.1` (Dockerfiles updated to pass `--host 0.0.0.0`).
- **CSV transaction ID export & embedded timezone data (`960995f2`, `36c43d6f`)** — Included `TransactionID` in transaction CSV exports and embedded `time/tzdata` in the Go binary.

#### Fixes

- **Path traversal & journal editor validation (`03594935`, `74a9dd00`, `e570d955`)** — Enforced `utils.BuildSubPath` and `utils.Glob` in editor/sheet file and backup endpoints, rejected mismatched journal file extensions on save, and fixed validation of nested journal files with relative includes.
- **Indian capital gains & `listed_debt` (`d718cd78`)** — Updated capital gains calculations for July 2024 tax rules (12.5% LTCG / 20% STCG, Section 50AA cutoff, equity grandfathering FMV) and added the `listed_debt` tax category.
- **Accounting & price sync fixes (`1e28a307`, `e0436556`, `b731eae3`, `7c3a332d`, `ca312424`, `3e375142`, `fcfd0451`, `cb00dd31`)** — Fixed double-counted budget rollover in projected balances, skipped investment return calculations for checking accounts, marked rounded credit-card bills (`< 1` unit) as paid, normalized `silver-999` prices from kg to grams, included file/line numbers in ledger validation errors, fixed quoted commodity regex parsing in price sync, handled Beancount commodities containing digits, and improved Yahoo Finance HTTP error reporting.
- **Frontend & import fixes (`462fdaf0`, `3fb683d3`, `1d31895e`)** — Added locale-aware `BigNumber` parsing for import template helpers (`src/lib/amount.ts`), fixed spreadsheet column naming beyond `Z`, and prevented expense breakdown bars from overlapping long amount labels.

### 0.95-beta (2026-11-22) — Future changes

#### Features

- **Monthly Expenses mobile widget-first layout & Calendar Month Spending Trends** — Improved mobile ergonomics and trend comparison flexibility on `/expense/monthly`.
  - Reordered `/expense/monthly` using CSS Grid (`monthly-expense-grid`) so summary KPIs and analytical charts appear above the individual expense list on mobile while preserving the desktop two-column layout.
  - Added a persisted **Last 30 Days** vs. **Calendar Month** comparison toggle (`expenseTrendMode` in `localStorage`) synced with the navbar Month Picker and timeline bar clicks, including month-to-date (`MTD`) cues and sparkline month capping (`src/lib/expense/trends.ts`).
  - Added focused unit test coverage in `src/lib/expense/trends.test.ts` and fixed broken in-app help links (`expenses`, `tax/tax-harvesting`, `tax/capital-gains`, `tax/schedule-al`) in `Navbar.svelte`.

#### Documentation

- **Complete user documentation review and overhaul** — Audited all user-facing docs (`docs/` and `mkdocs.yml`) against the current application.
  - Added dedicated user guides for [Expenses](docs/reference/expenses.md) and [Income](docs/reference/income.md) and reorganized `mkdocs.yml` so user reference guides lead ahead of developer architecture docs.
  - Updated onboarding, FAQ, dashboard, cash flow, assets, allocation targets, planning/goals, smart import, doctor, configuration, sync, editor, transaction filtering, commodities/FX, deployment, authentication, and Indian tax guides with Grouped vs. Classic navigation paths, current workflows, and factual corrections.

### 0.94-beta (2026-11-21)

#### Features

- **Smart Importer custom field mapping & Kotak bank statement preset** — Extended the Smart Importer (`Map Statement Columns`) with flexible column/field mapping, added the `Kotak Account Statement` CSV preset with payee cleanup rules, and refined generated transaction output formatting.
- **Dashboard data fetching & widget ergonomics** — Included investment income directly in dashboard snapshots/payloads to eliminate redundant startup round-trips and refined customizable widget layout presets (`src/lib/dashboard_layout.ts`).
- **Financial DNA precision inputs & projection CSV export** — Improved financial profile extraction (`internal/projection/dna`) and updated `/planning/projection` with precision numeric inputs and Year-by-Year CSV export.
- **Improved mobile responsiveness** — Enhanced mobile layouts and table readability across Navigation, Dashboard widgets, Monthly Cash Flow, Asset Balances, Postings, Transactions, Logs, and Liabilities pages.

#### Performance

- **Faster startup, navigation, and journal status checks** — Memoized journal dirty checks (`internal/server/journal_dirty.go`) via file stat fingerprinting, removed redundant per-navigation `/api/config` refetches, prevented layout remount thrashing, lazy-loaded heavy export libraries, modularized Bulma SCSS imports, and optimized backend net-worth/market query paths.

### 0.91-beta (2026-10-25) — Future changes

#### Features

- **Tighten statement-import duplicate matching and expense categorization** — Updated the spreadsheet import utility to avoid false duplicate merges caused by equal amounts alone and to improve best-effort expense guessing for bank/credit-card statements.
  - Duplicate detection in statement imports now requires the same account, same amount, and a sufficiently close date plus matching payee text to suppress accidental merges across different merchants.
  - Expense account guesses now map common merchants to categories like groceries, transportation, utilities, shopping, and health with a safe fallback to `Expenses:Unknown`.
  - Monthly statement consolidation keeps category totals grouped by month and account in a Beancount-friendly output for faster review.
  - Added focused regression coverage for duplicate matching, merchant guessing, and month aggregation in the import test suite.

- **Add smart per-bucket tax applicability overrides for Life Drawdown** — Added strategy-level tax rules so users can decide how selected assets are taxed during drawdown simulations.
  - Extended drawdown buckets with an optional `override_tax_category` that applies tax treatment overrides to matching lots without changing global commodity configuration.
  - Added named buckets and explicit account assignment (`accounts`) support so users can drag/drop asset accounts into strategy buckets for direct inclusion control.
  - Updated lot collection and ordering logic to preserve bucket priority and use bucket-applied tax categories for sale-tax estimation.
  - Added Drawdown UI controls for "Match Tax Category" and "Apply Tax As" plus an unassigned asset tray for drag/drop bucket assignment from planning.
  - Added one-click auto-group actions to seed buckets by account family or tax category before fine-tuning with drag/drop.
  - Added "Auto-group: Current Rules" to convert existing bucket rule filters into explicit per-bucket account assignments using bucket priority.
  - Added preview bucket counts on all auto-group actions so users can see expected grouping size before applying.
  - Added focused backend test coverage for override behavior and bucket-priority ordering.

- **Add Doctor V2 triage workspace** — Added a parallel Doctor page with a clearer review flow for large diagnosis result sets.
  - Added `/more/doctor-v2` with a queue-first overview, compact findings cards, and single-focus duplicate/outlier review modes.
  - Reimagined `/more/doctor-v3` as a ranked single-item triage studio with keyboard navigation and a focused queue rail, replacing the section-dashboard pattern.
  - Added quick filters in Doctor V3 for account, date range, and amount range (absolute) with account chips for faster narrowing of duplicate/outlier queues.
  - Added a multi-card review mode and refreshed visual styling in Doctor V3 so users can scan many findings at once instead of single-item-only review.
  - Removed loop-prone state synchronization in Doctor V3 that could trigger constant refresh-like rerender churn during review.
  - Added Doctor V2 helper logic and focused Bun coverage for queue ordering and filtering behavior.
  - Exposed the new page from the More navigation, command palette, and the legacy Doctor page so both versions can be compared before replacing the original.

- **Complete Phase 6 caching and polish for Life Projection** — Added simulation-level caching and navigational/mobile refinements across life-planning pages.
  - Added in-memory Monte Carlo result caching in `internal/projection/simulator` keyed by normalized simulation config to reduce repeated recomputation.
  - Wired simulation cache invalidation into `cache.Clear()` so `/api/sync` and price-refresh flows invalidate cached projection runs.
  - Improved life-planning navigation by adding direct links between What-If, Goals, Drawdown, and the main Life Plan dashboard.
  - Polished drawdown mobile responsiveness by adjusting metric-card column behavior for compact viewports.

- **Complete Phase 5 tax-aware drawdown strategy** — Added a full drawdown strategy flow that optimizes withdrawal recommendations by ordered strategy buckets and estimated tax burden using FIFO lots and existing capital-gains logic.
  - Extended `internal/projection/drawdown` to honor bucket priority with `account_glob`, `tax_category`, and `holding_period_months` filters before tax-cost sorting.
  - Added focused unit coverage for bucket matching rules, strategy ordering, and deterministic optimization behavior.
  - Upgraded `/planning/life/drawdown` with a reorderable strategy bucket editor and richer recommendation cards (coverage, uncovered amount, holding period, purchase date, and tax totals).

- **Add Phase 4 what-if scenario comparisons for Life Plan** — Added a scenario comparison API and a dedicated planning UI for testing alternative trajectories against the goal-aware projection engine.
  - Added `internal/projection/whatif` to clone baseline simulation configs, apply scenario overrides, and return comparable Monte Carlo outputs.
  - Added `POST /api/projection/whatif` with baseline + up to five named scenarios using the same life-goal assumptions as the baseline simulation.
  - Added `/planning/life/whatif` with prebuilt templates, editable scenario overrides, and an overlay comparison chart.

- **Add Phase 3 life-goal support to the life projection engine** — Added config-backed milestone and recurring life goals, integrated them into Monte Carlo simulations, and surfaced probabilities in the planning UI.
  - Extended `paisa.yaml` and `internal/config/schema.json` with `goals.life[]` for milestone and recurring goals, including optional per-goal inflation overrides and priority.
  - Added `internal/projection/goals/goals.go` to expand configured life goals into simulation cashflows with focused unit coverage.
  - Updated projection simulation responses and added `GET /api/projection/goals` so the frontend can render configured goals with probability scores.
  - Added a new `/planning/life/goals` editor route and goal markers/probability cards on `/planning/life`.

- **Fix /site.webmanifest fallback to SPA HTML in Go server mode** — Added an explicit static route for `/site.webmanifest` so manifest requests return JSON instead of `index.html`.
  - Updated Gin routing in `internal/server/server.go` to serve `web/static/site.webmanifest`.
  - Added integration coverage in `internal/server/integration_test.go` to assert `/site.webmanifest` is valid JSON and not HTML.

- **Fix PWA manifest fetch under auth-proxy deployments** — Changed the manifest link to `/site.webmanifest` and added a compatibility manifest file for deployments where auth gateways or Nginx rules only exempt `site.webmanifest`.
  - Updated app shell manifest href in `src/app.html`.
  - Updated embedded static shell manifest href in `web/static/index.html`.
  - Added `static/site.webmanifest` and `web/static/site.webmanifest`.

- **Harden Ledger Import route against invalid select-prop states** — Prevented runtime failures on Import page load when template/preset payloads are missing or select values are uninitialized.
  - Normalized `templates` and `importPresets` in route load to always return arrays.
  - Switched Import page `selectedTemplate`/`selectedPreset` state to null-safe defaults and guarded assignment from route data.
  - Added null-safe selection rendering in template/preset selectors.
  - Added regression coverage in `src/routes/(app)/load_functions.test.ts` for missing template/preset payloads.

- **Improve dashboard first paint by deferring investment income fetch** — Reduced startup blocking on the home route.
  - `src/routes/(app)/+page.ts` now preloads only `/api/dashboard` in route `load`.
  - `/api/income/investment` is fetched after first paint from `onMount` as a background request.
  - Investment Income widget keeps placeholder values until the deferred request completes.

- **Doctor page data-quality UX redesign for large journals** — Reworked the Doctor page to stay navigable with hundreds of findings.
  - Added a summary workspace with quick focus modes (All, Duplicates, Outliers) and visible per-section counts.
  - Replaced unbounded Diagnosis Findings rendering with search + pagination to prevent very large single-page lists.
  - Added shared search and confidence filters across duplicate and outlier findings.
  - Added configurable page sizes and independent pagination for duplicates/outliers to remove endless-scroll workflows.
  - Added sticky controls on desktop for faster triage while reviewing long result sets.

- **Duplicate & Anomaly Transaction Detection** — Added a Data Quality section to the Doctor page with backend duplicate detection and outlier detection algorithms.
  - `GET /api/diagnosis/duplicates` returns duplicate posting pairs (same account + amount within 2 days) and statistical outliers (>3σ from per-account mean), each with a confidence score.
  - `POST /api/diagnosis/duplicates/suppress` marks a pair as a false positive so it is excluded from future results (stored in new `duplicate_suppressions` DB table, schema v17).
  - Doctor page shows duplicate pairs side-by-side with dismiss buttons and outlier cards with sigma/mean/stddev context.
  - Doctor nav link displays a red count badge when data quality issues are detected.

- **Transaction and posting search/filter bar with saved transaction searches** — Added richer transaction filtering across backend and frontend.
  - Extended `GET /api/transaction` with `q`, `amount_min`, `amount_max`, `account`, `commodity`, `date_from`, and `date_to`.
  - Added reusable `TransactionFilterBar` and integrated it into **Ledger → Transactions** and **Ledger → Postings**.
  - Added saved transaction searches in localStorage and a command palette entry to open transaction search with focused input.

- **Document and implement year-by-year FIRE projection breakdown** — Expanded the projection reference docs with a clearer explanation of how annual expenses feed the FIRE target corpus and added year-by-year scenario tables for conservative, expected, and optimistic projections on the Projection page, including inflation-adjusted annual expense rows.

- **Fix PWA blank white page on load from Workbox fallback mismatch** — Bound Workbox navigation fallback to `/index.html` and explicitly precached `index.html`.
  - Prevents runtime `non-precached-url` errors in `sw.js` during app load/navigation.
  - Reduces cases where the SPA boots to a blank white screen due to a failed service-worker navigation response.

- **Add pre-hydration boot splash to avoid initial white flash** — Added an inline startup splash in `app.html` that displays immediately and fades out once Svelte content is mounted.
  - Prevents a pure white frame while the client-only app (`ssr = false`) downloads and hydrates.
  - Uses a MutationObserver/load fallback so the splash is removed quickly when the app shell appears.
  - Adjusted splash teardown to wait until `window.load` (with timeout fallback) to avoid hiding too early on script-only shell nodes.

- **Add dashboard latency breakdown headers for slow-request diagnosis** — `GET /api/dashboard` now returns extra profiling headers to pinpoint whether time is spent in snapshot refresh or live aggregation stages.
  - Added `X-Paisa-Perf-Dashboard-Source` (`snapshot` or `live`) and `X-Paisa-Perf-Dashboard-Snapshot-Ms`.
  - Added `X-Paisa-Perf-Dashboard-Stages-Ms` for live-path stage timings (`checkingBalances`, `networth`, `expenses`, `cashFlows`, `transactionSequences`, `transactions`, `budget`, `goalSummaries`).

- **Customizable dashboard widgets and layout persistence** — Added a widget registry-driven dashboard customization flow.
  - Users can open a dashboard customize modal (gear button), drag-and-drop widget order, and toggle widget visibility per column.
  - Dashboard layout state persists in `localStorage` under `dashboard-layout` and is normalized against a typed widget registry.
  - Added per-widget configuration controls for item counts (goals, recurring, recent transactions, budget accounts, checking balances) with focused layout persistence tests.

- **Lazy snapshot refresh with active-view prioritization** — Reduced sync wall-clock latency by avoiding eager rebuilds of all read-model snapshots after every data-changing sync.
  - Sync now marks dashboard, projection, and investment-income snapshots as dirty when journal/prices change.
  - The sync request can include an `active_snapshot` hint; only that snapshot is refreshed eagerly during the sync job.
  - Snapshot-backed endpoints now refresh their own snapshot lazily on first access when dirty, then clear the dirty marker.
  - Sync History durations now update live every second for running jobs instead of appearing static until terminal state.

- **Add Expenses → Heatmap for daily spend patterns and seasonality** — Introduced a calendar-style spending heatmap plus weekday/month seasonality views.
  - Added backend `GET /api/expense/daily` with configurable `from`/`to` bounds and optional category grouping for daily spend totals.
  - Added **Expenses → Heatmap** with a year selector, category filter, GitHub-style spend intensity grid, weekday averages, and month-of-year seasonality bars.
  - Added focused backend aggregation tests and frontend heatmap utility tests for date-range padding and seasonality calculations.

- **Optimize commodity price sync network payload and database upsert speeds** — Solved a performance bottleneck where price synchronization could take over 2 minutes by implementing incremental scraper requests and GORM bulk inserts.
  - **Yahoo Finance delta queries**: Modified `YahooPriceProvider` to accept the sync `since` timestamp and dynamically supply Yahoo's `period1` URL query parameter, restricting network payload download to the daily price/FX delta rather than downloading a full 50-year dataset on every run.
  - **Alpha Vantage compact mode**: Programmed the Alpha Vantage provider to conditionally request `outputsize=compact` (returning only the last 100 data points) when the incremental sync date is within the last 80 days.
  - **Bulk database inserts**: Refactored the `UpsertAllByTypeNameAndID` GORM pipeline to use a single `CreateInBatches` query in SQLite instead of executing a slow, row-by-row `INSERT ON CONFLICT DO UPDATE` loop, speeding up SQLite database write performance by 100x.

- **Fix projection snapshot refresh and journal Files() fallback** — Resolved two issues preventing projection recalculation after journal sync.
  - Fixed sync handler to only refresh projection snapshot when journal sync actually runs (not when skipped due to unchanged hash). Previously, requesting a journal sync that was skipped would still trigger unnecessary projection recalculation.
  - Added warning when `ledger files` fails to list included files, causing hash to be computed on main file only. This could prevent changes to included files from being detected until a forced sync. Operators should investigate the `ledger files` failure and consider forcing a sync if included files may have changed.

- **SvelteKit route-level data loading for core SPA views** — Moved primary API fetches from component lifecycle hooks to idiomatic `+page.ts` load functions.
  - Added page `load` prefetching for Dashboard, Assets Networth, Assets Investment, Planning Goals, Ledger Import, and goal detail pages (retirement/savings), and expanded Ledger Editor detail load data.
  - Updated affected pages to consume typed `data` props for initial render and kept `onMount` focused on DOM/chart initialization only.
  - Added a navigation-state loading pill in app layout using SvelteKit `$navigating` to surface route transitions during load.

- **Connect-RPC config contract expansion** — Added typed Connect methods for config reads/writes and migrated frontend config consumers away from `/api/config` REST calls.
  - Extended `proto/api.proto` with `GetConfig` and `UpdateConfig` RPCs and regenerated Go/TypeScript stubs.
  - Implemented Connect handlers in `internal/server/connect_service.go` with journal-dirty and schema/config payload parity.
  - Added `src/lib/config_client.ts` and switched config-loading/saving paths in app shell, command palette quick add, goals, config editor, and reconciliation UI to `paisaClient`.
  - Removed legacy `/api/config` AJAX overloads from `src/lib/utils.ts`.

- **SQLc-backed posting, price, and portfolio persistence hot paths** — Added a typed raw-SQL query layer for the highest-traffic SQLite reads and writes.
  - Added `sqlc.yaml` plus `internal/db/schema.sql` / `internal/db/queries.sql`, and checked in generated Go clients under `internal/db/sqlc/`.
  - Refactored posting queries (`internal/query`), price reads/writes, portfolio reads/writes, and posting upserts to execute through SQLc-generated code while preserving the existing package APIs and focused GORM fallback for unsupported ad-hoc predicates.
  - Integrated `sqlc generate` into the `Makefile` build pipeline and added focused regression coverage for SQLc-backed posting filters and portfolio persistence.

- **Stabilize `/api/editor/files` metadata ordering across environments** — Fixed flaky regression snapshots for ledger file metadata.
  - `accounts`, `payees`, and `commodities` are now derived from postings ordered by `(date, transaction_begin_line, id)` and deduplicated in first-seen order, removing dependence on SQL `DISTINCT` row-order behavior.
  - Added focused `internal/server/editor_test.go` coverage for first-seen metadata order and file-name sorting.

- **Phase 5: Query plan tuning and posting index optimization for long-history journals** — Added migration-backed posting indexes and query-plan validation for dashboard/projection hot filters.
  - Added migration v12 to create `idx_postings_forecast_date` and `idx_postings_forecast_account_date`, applied safely with `CREATE INDEX IF NOT EXISTS` for existing databases.
  - Added migration tests that verify index creation and assert `EXPLAIN QUERY PLAN` uses the new indexes for representative projection/dashboard-style predicates.
  - Documented the migration/rollback strategy and phase-5 validation workflow in `docs/reference/performance-phase5-query-plan.md`.

- **Phase 4: Home page load-shaping and deferred secondary fetches** — Improved time-to-interactive for the home page.
  - `onMount` now awaits only the critical `/api/dashboard` payload before rendering the first paint; the expensive `/api/income/investment` and `/api/networth/projection` calls are deferred.
  - Deferred requests are fired concurrently (`Promise.all`) as background calls after the first paint, so the global loading spinner is not re-triggered.
  - Investment Income TTM and FIRE metrics widgets show `—` placeholders while their deferred data loads, providing graceful loading states without layout shift.
  - Added `performance.mark`/`performance.measure` telemetry around both load phases (`paisa-home-phase1-dashboard` and `paisa-home-phase2-secondary`) so the API waterfall is visible in browser DevTools Performance panel.

- **Phase 3 projection-input snapshot** — `GET /api/networth/projection` now reads precomputed sync-time base inputs instead of rescanning history on the hot path.
  - Added a `projection_snapshots` SQLite read-model table plus migration v11 for current net worth, derived monthly contribution, annual expenses, and savings rate.
  - Successful journal/price syncs now refresh the projection snapshot alongside other warmed read models, while request-time query params and response schema remain unchanged.
  - Added focused migration, snapshot persistence, and projection parity tests plus perf-harness seeding for the new snapshot.

- **Phase 2 dashboard materialized snapshot** — `GET /api/dashboard` now serves a persisted sync-time snapshot instead of recomputing every section on the hot path.
  - Added a `dashboard_snapshots` SQLite read-model table plus migration v10.
  - Successful journal/price syncs now rebuild the dashboard JSON snapshot after cache/XIRR warming and write it atomically so failed refreshes cannot leave a half-written payload behind.
  - `GET /api/dashboard` now reads the snapshot first and falls back to the live query path only when the snapshot is missing, invalid, or schema-mismatched.
  - Added focused migration, snapshot transaction, and dashboard handler regression tests.

- **Out-of-band journal change detection** — The app now detects when ledger files are edited externally (outside the app) and immediately reflects the dirty state in the sync icon without waiting for the user to manually trigger a sync.
  - Added a background `JournalWatcher` goroutine that polls file modification times every 10 seconds. When any watched file's mtime advances it performs a SHA256 hash comparison; on a real content change it persists `JournalDirtyKey = "true"` in metadata.
  - `GET /api/config` now reads `is_journal_dirty` from the persisted metadata entry instead of computing a full SHA256 at request time (Phase 1: remove hot-path hashing).
  - Added `GET /api/journal/status` — a lightweight endpoint (`{"is_dirty": bool}`) backed by a single DB metadata read. Used by the frontend's background poll.
  - The frontend polls `/api/journal/status` every 30 seconds and also on `visibilitychange` (when the user returns to the tab). On a dirty-state change it updates the sync icon colour without triggering a full page reload.
  - After a successful journal sync the watcher resets its file list (via ledger CLI) and clears the dirty flag. After a failed journal sync the dirty flag is set so the warning remains visible.

- **Phase 0 performance baseline telemetry for config/dashboard/projection** — Added request-scope performance instrumentation and a reproducible benchmark harness for key slow paths.
  - `GET /api/config`, `GET /api/dashboard`, and `GET /api/networth/projection` now emit per-request telemetry headers: `X-Paisa-Perf-Latency-Ms`, `X-Paisa-Perf-SQL-Count`, and `X-Paisa-Perf-SQL-Time-Ms`.
  - Added `cmd/perfbaseline` to seed a synthetic long-history dataset and report p50/p95 latency plus SQL query/time totals for each endpoint.
  - Added `docs/reference/performance-baseline-phase0.md` with baseline numbers, run steps, and a reusable before/after comparison checklist.

- **Net worth projection and FIRE calculator** — Added forward-looking wealth planning across backend and UI.
  - Added backend `GET /api/networth/projection` with conservative/expected/optimistic CAGR scenarios, historical savings-rate-derived monthly contribution defaults, FIRE target corpus (`annual_expenses / SWR`), years-to-FIRE estimation, and milestone markers.
  - Added **Assets → Projection** page with interactive CAGR/monthly contribution/SWR controls and a scenario-band chart over historical net worth.
  - Added a compact FIRE progress widget to the dashboard Assets tile and a **Project Forward** toggle on **Assets → Networth** to overlay projected lines and milestones.
  - Added focused backend projection math tests.

- **Clarify Sankey views: Money Flow vs Expense Breakdown** — Kept both Sankey pages but made their scope explicit after investigating parameter and rendering differences.
  - **Cash Flow → Money Flow** (`/cash_flow/sankey`) continues to query `/api/sankey` with a period selector and supports account-depth aggregation plus optional asset-transfer hiding for full-path flow analysis.
  - **Expenses → Expense Breakdown** (`/expense/sankey`) continues to use date-range bounds but now renders only links that terminate in expense accounts, producing a focused outflow view.
  - Updated navigation and command palette labels to remove ambiguous "Sankey/Flow" naming, and added inline help text on both pages to explain each view.

- **Create top-level Planning navigation for Goals and Tax** — Promoted planning workflows out of the More section for better discoverability.
  - Moved routes from `/more/goals` to `/planning/goals` and from `/more/tax/*` to `/planning/tax/*`.
  - Added a new top-level **Planning** navbar section (between Income and Ledger) with **Goals**, plus INR-gated **Tax** submenu entries.
  - Removed Goals/Tax links from **More** and updated internal links (dashboard and command palette) to point to `/planning/*`.
  - Added legacy redirects from `/more/goals` and `/more/tax/*` to the new planning routes.
  - Added focused navbar-selection tests for `Planning > Goals` and `Planning > Tax > Harvest`.

- **Move YoY and MoM analysis under Expenses navigation** — Removed the top-level Analysis section and relocated both pages under Expenses.
  - Moved routes from `/analysis/yoy` and `/analysis/mom` to `/expense/yoy` and `/expense/mom`.
  - Added legacy redirects from old analysis URLs to the new expense URLs.
  - Updated navbar hierarchy so Expenses now includes **Monthly, Yearly, Budget, Flow, YoY, MoM** and removed alpha tags for YoY/MoM.
  - Breadcrumbs now resolve as `Expenses > YoY` and `Expenses > MoM`.

- **Rename Assets → Analysis to Assets → Portfolio** — Eliminated the naming collision between the top-level Analysis section and the Assets child page.
  - Renamed the navbar entry under Assets from **Analysis** to **Portfolio** (route `/assets/portfolio`).
  - Moved the route from `src/routes/(app)/assets/analysis/` to `src/routes/(app)/assets/portfolio/`.
  - Added a 301 redirect from `/assets/analysis` to `/assets/portfolio` for backward compatibility.
  - Breadcrumb now renders as `Assets > Portfolio`; the `alpha` tag is preserved.

- **Income section polish: Timeline label, Investment year picker, and cross-link summary** — Completed the Income navigation and historical investment-income polish.
  - Renamed **Income → Overview** to **Income → Timeline** so navbar and breadcrumb labels match the page semantics.
  - Enabled the financial-year picker on **Income → Investment** and wired the page to request `/api/income/investment?year=<FY>`.
  - Updated backend `GET /api/income/investment` to accept both `as_of_date` and `year` query parameters for historical trailing-12-month yield calculations.
  - Added a **TTM Investment Income** summary card to the Income Timeline page, sourced from `/api/income/investment`.
  - Added focused tests for Income navbar route selection and investment-income year/as_of_date query handling.

- **Investment income tracking and total-return enhancements** — Added dedicated investment income aggregation and surfaced trailing yield/total return across backend and UI.
  - Added backend `GET /api/income/investment` to classify investment income (`Dividend`, `Interest`, `Distribution`) by holding, return monthly timeline data, and compute per-holding trailing 12-month yield.
  - Extended gain computations so investment income is included in total return; `/api/gain` and `/api/gain/:account` now return `income_received`, `price_appreciation`, `total_return`, and `ttm_yield`.
  - Updated UI navigation with **Income → Overview / Investment**, added a new **Income → Investment** page with holding/type breakdown and timeline, added a gain breakdown table with a new trailing yield column in **Assets → Gain**, and added an investment-income compact card on the dashboard assets tile.
  - Added focused backend tests for investment income grouping, yield calculation, and gain total-return composition.

- **FX impact decomposition and currency exposure surfaces** — Added multi-currency attribution across net worth and asset views.
  - Backend `/api/networth` timeline points now include `contribution`, `investment_return`, and `fx_impact`, with decomposition logic that separates cumulative FX movement from local investment return for non-default-currency holdings.
  - Added backend `GET /api/currency-exposure` to return denomination-level portfolio exposure (`currency`, `amount`, `percentage`).
  - Updated assets net worth UI with FX overlay toggle, added decomposition metrics cards, and surfaced FX/contribution details in timeline tooltips.
  - Added currency exposure donut widget on **Assets → Allocation** and **Ledger → FX Rates** pages.
  - Added backend-focused tests validating FX decomposition consistency and currency exposure grouping totals.

- **Fix More → Logs runtime errors** — Resolved a Logs page failure caused by Workbox navigation fallback and fragile client rendering.
  - Updated PWA `navigateFallback` to `/index.html` so Workbox always serves a precached navigation shell (avoids `non-precached-url` for `/`).
  - Hardened `/more/logs` rendering by removing direct `window` access in markup, guarding virtualized rows, and safely formatting log timestamps.
  - Wrapped logs fetch in error handling to avoid unhandled promise rejections when the API request fails.

- **Svelte 5 state management: complete class-based adapters and decouple UI/persisted state (P2.3)** — Completed the remaining Svelte 5 state modernisation tasks (#231 #232 #233):
  - Added `commandPaletteOpen`, `cashflowExpenseDepthAllowed`, and `cashflowIncomeDepthAllowed` to the `UIState` class in `src/lib/state/ui.svelte.ts` so all transient UI state is accessible via a single rune-compatible entry point (`uiState.<prop>.current`).
  - Added `editorLeftWidth`, `editorRightWidth`, `editorLeftCollapsed`, `editorRightCollapsed`, and `configSidebarCollapsed` to the `PersistedState` class in `src/lib/state/persisted.svelte.ts`, completing coverage of every persisted store.
  - Moved the non-persisted `cashflowExpenseDepthAllowed`, `cashflowIncomeDepthAllowed`, and `setCashflowDepthAllowed` from `persisted_store.ts` to `store.ts`, enforcing a clear boundary: `persisted_store.ts` contains only localStorage-backed stores while `store.ts` owns all transient runtime state.
  - Updated `Navbar.svelte` and the yearly cash-flow page to import the moved stores from `store.ts`.

- **YoY Analysis: aligned top controls and denser KPI cards** — Fixed the `/analysis/yoy` top-bar control alignment so both dropdowns and the CSV action align cleanly on the same baseline. Tightened KPI card spacing/padding to reduce empty whitespace, expanded the KPI strip with new standalone cards for biggest category mover and efficiency snapshot (expense load + best net month), and tuned card heights/type scale for a more balanced 6-card layout on desktop and tablet.

- **Cash Flow Monthly: aligned multi-currency summary card numbers** — Refined the Monthly Cash Flow summary cards (Income, Expenses, Taxes, Net Flow) so each value now uses a consistent amount-and-currency grid with tabular numerals. This improves readability for mixed-commodity months by lining up figures cleanly across rows and cards.

- **YoY Analysis: richer dashboard layout with deeper insights** — Revamped the `/analysis/yoy` page with a stronger visual hierarchy and additional analytical elements. Added headline KPI cards (spending, income, net savings, savings rate), a hero summary band for selected comparison range, a category movers table (YoY change + expense share), and a monthly net profile panel that highlights highest expense and best net months. Existing YoY line/bar charts and CSV export remain intact, now presented within a more polished, responsive layout.

- **Cash Flow Monthly: polished inflow/outflow breakdown layout** — Fixed the vertical divider spacing regression in the monthly cash-flow page so the outflow section no longer crowds the divider. Also refined inflow/outflow breakdown tables with improved row spacing, clearer amount alignment, and subtle hover treatment for better readability.

- **Dev server: fixed Svelte virtual CSS parsing regression** — Adjusted Vite polyfill configuration to avoid intercepting Svelte virtual style modules in development, preventing PostCSS errors like `Unknown word` on `.svelte?type=style` requests.

- **Navigation: breadcrumb alpha tag spacing fix** — Fixed breadcrumb label/tag overlap by aligning breadcrumb items with inline-flex layout and dedicated alpha tag spacing, preventing the `alpha` badge from colliding with menu text.

- **MoM Analysis: negative trajectory values bounded correctly** — Fixed the MoM expense trajectory chart so windows containing negative values no longer spill outside the chart area. The y-axis now uses real min/max series bounds (with padding), the filled area anchors to the zero baseline, and values are clamped to chart space.

- **MoM Analysis: actual-currency filtering dropdown** — In actual currency mode, a new currency dropdown now allows filtering all MoM visuals and tables to a single selected currency (for example, CAD). When a currency is selected, charts, summary cards, timeline, variance/composition, and breakdown rows all render only that currency's data. Leaving it as `All currencies` preserves the current multi-currency behavior.

- **MoM Analysis: toggle between default and actual currency view** — Modified the MoM analysis page to support viewing expense data in two modes:
  - **Default Currency**: All amounts converted to and displayed in the default currency (INR by default). Reflects how much was spent in default currency terms.
  - **Actual Currency**: Amounts displayed in their original transaction currencies (USD, EUR, etc.). When multiple currencies exist for the same dimension (e.g., "Groceries USD" and "Groceries EUR"), they appear as separate rows in the breakdown table so you can track spending by original commodity.
  - Backend now returns `original_amount` field on each posting, preserving the amount in the original commodity before any conversion. Frontend toggles between using `amount` (converted to default) and `original_amount` (native commodity) for all calculations and charts.
  - In actual currency view, dimensions are grouped by both category/payee/account AND commodity, so mixed-currency spending is shown separately — e.g., "Groceries" becomes "Groceries (USD)" and "Groceries (EUR)" if both exist.
  - No server roundtrip on currency toggle — all amounts are pre-calculated and sent with each posting.

- **MoM Analysis: client-side currency conversion** — Added a "Currency" selector to the MoM analysis page control panel. On load, the page fetches latest FX rates for all configured currency pairs from the new `GET /api/expense/latest-rates` endpoint and stores them locally. Switching currencies instantly re-derives all charts and tables via a `$derived` converted postings layer — no extra network request on each switch. The new backend endpoint (`GetLatestRates`) returns a `rates[base][quote]` map plus the default currency so the UI can build the selector and apply conversions without server-side re-processing.

- **Month-on-Month (MoM) Analysis – Phase 5 & Layout Polish** — Continued improvements to the MoM analysis page:
  - **MoM Delta Chart** — New D3 diverging bar chart (right of the Monthly Timeline) showing month-over-month change as positive (red) or negative (green) bars. Includes hover tooltips, percentage labels on large bars, and a zero baseline, making directional month changes immediately visible at a glance.
  - **Monthly Timeline compacted to left half** — The timeline table now occupies 5/12 columns with a `white-space: nowrap` style to prevent wrapping, while the MoM Delta chart fills the freed 7/12 columns to the right. The table now shows percentage-only MoM column (hover for absolute value) for better scannability.
  - **Signals sidebar removed** — Redundant "Largest Movers" and "30-Day Momentum" sidebar replaced by the richer Dimension Variance Chart above (added in Phase 3). Breakdown table promoted to full width.
  - **Breakdown table MoM column** — Now shows percentage change (e.g. `+12.3%`) as primary value with absolute amount on hover, matching the Timeline table style.
  - **Help tooltips on metrics** — Volatility card now explains Coefficient of Variation via title attribute with thresholds (Low <15%, Medium 15-30%, High >30%). 3M Avg and MoM column headers carry descriptive `title` attributes. Volatility value includes a ✓ or ⚠ indicator.
  - **Volatility card expanded** — Added trend direction ("Up/Down this month") and 3M Avg directly into the Volatility card, replacing the previous sparse layout.

- **Month-on-Month (MoM) Analysis Page – Phase 1-4 Complete** — Launched a sophisticated month-on-month analysis page with advanced visualizations and compact layout:
  - **Phase 1: Compact Layout** — Redesigned control panel (single-row flexbox), 3-column summary cards (Latest Month, Range Highlights, Volatility & Trend), reduced padding/fonts throughout for dense information display.
  - **Phase 2: Expense Trajectory Chart (Hero)** — Interactive D3 line chart showing actual expense trajectory + 3-month moving average overlay, with hover tooltips displaying month, expense, 3M avg, and MoM % change. Includes area fill for visual depth, grid lines, and responsive sizing.
  - **Phase 3: Dimension Variance Chart** — Grouped bar chart (Previous vs Current month) for top movers (categories/payees/accounts), sorted by absolute change. Color-coded by direction (red=increase, green=decrease), with value labels and interactive hover details. Helps identify what drove month-over-month changes.
  - **Phase 4: Dimension Composition Chart** — Stacked area chart showing how category/payee/account breakdown shifts over selected month window. Interactive legend for toggling visibility. Answers "How has spending distribution changed?"
  - **Multi-currency Support** — All charts and tables respect the `report_currency` dropdown; data is converted server-side via `/api/expense` with `report_currency` parameter using available FX rates.
  - **Supporting Tables** — Compact Monthly Timeline (month, total, MoM change, 3M avg) and Breakdown table (by selected dimension) with sparkline trends for each category.
  - **Design Philosophy** — Charts are primary; tables are supporting reference. Opposite of YoY's basic approach. Delivers rich trend analysis for detailed expense insights.

- **MoM analysis currency controls** — The MoM analysis page now supports dual display modes: original transaction currency and report currency. Users can pick currencies from configured settings (`currencies`) via selectors. In report-currency mode, `/api/expense` now accepts `report_currency` and returns expense amounts/trends converted from the default currency using available FX rates.

- **Avoid app refresh after Quick Add and Editor save** — Saving via Quick Add transaction creation or Ledger Editor no longer triggers a global app refresh/remount. This prevents the perceived page refresh right after writes while keeping the existing explicit sync workflow (`Please sync to see changes`).

- **Frontend typing fix for `/api/config` quick-add fetch** — Fixed `ajax("/api/config", { background: true })` typing so GET calls with options retain the config response shape (including `accounts`), resolving `svelte-check` failures in quick-add launch paths.

- **Global Command Palette (Ctrl+K)** — Added a global command palette accessible via `Ctrl+K` (or `Cmd+K` on Mac) that allows quick navigation between all pages, launching the Quick Add Transaction modal, and searching currency-related views. The palette features fuzzy search, keyboard navigation (arrow keys, Enter to select, Escape to close), and a search button in the navbar for mouse users.

- **Natural Language Transaction Parser (Phase 1)** — New `internal/parser` package enables parsing natural language text input into structured transactions with confidence scoring and interactive suggestions.
  - **Core Parser** — 8-step extraction pipeline: normalize → date → amount → payee → hints → account matching → direction → confidence. Handles 10+ transaction scenarios (expenses, income, transfers, refunds, etc.).
  - **Regex-based Extraction** — High-performance pattern matching for dates (ISO 8601, month names, relative), amounts (currency symbols, codes, word forms), account hints (from/to/via), and payment methods. <1ms per parse operation.
  - **TF-IDF Account Matching** — Cosine similarity-based account disambiguation against known accounts in ledger, providing top 3 suggestions for low-confidence matches.
  - **Confidence Scoring** — Per-field scoring (date, amount, payee, from/to accounts, direction) with weighted average (amount 30%, from/to 25% each, payee 15%, date 5%). Auto-create threshold: 0.85 (configurable).
  - **Configurable Keywords** — Expense/income/transfer markers and payment method hints loaded from `paisa.yaml` for user customization without code changes.
  - **Unit Tests** — 18+ test cases covering all 10 transaction scenarios plus edge cases (empty input, long input, missing fields, special characters). All tests passing.
  - **Phase 2 backend APIs** — Added `POST /api/parser/parse` for parser preview and `POST /api/parser/create-transaction` for parse + append + sync flow with optional user overrides.
  - **Training log persistence** — Added schema migration v8 to create `parser_training_log` and log parser predictions plus user-confirmed values for future model training.
  - **Phase 2 frontend quick-add polish** — Added explicit “Clear Parsed State” action in Quick Add modal and extracted parser submit/suggestion helpers for focused parser-assisted quick-add tests (parse mapping, suggestion selection, create payload path). - **Parser Enhancements for Compact Formats** — Improved parsing of compact transaction descriptions (e.g., "20 cad groceries bmo cc at no frills") with:
    - **Category hint extraction** — Detects expense/income markers in text and uses them as "to" account hints for better category matching (e.g., "groceries" → "Expenses:Groceries").
    - **Payment method expansion** — Enhances payment method hints by extracting bank/card names (e.g., "bmo cc" → "bmo credit card") for improved TF-IDF account matching (+0.5 similarity boost for matching bank names).
    - **Robust amount extraction** — Fixed regex patterns for both prefix ($15) and suffix (15$, 15 CAD) amount formats, with case-insensitive currency matching (cad, CAD, etc.).
    - **Improved account matching** — Enhanced similarity scoring with substring matching (+0.4 boost) and explicit bank/card keyword matching for better identification of financial accounts.
    - **Cleaner payee extraction** — Payee field now excludes currencies, categories, payment methods, bank names, dates, and prepositions, returning only the merchant name (e.g., "no frills" instead of "cad no frills, bmo credit card").
- **QuickAdd Modal Enhancements** — Improved the QuickAdd modal with the following updates:
  - Added a "Clear Parsed State" button to reset the parser-assisted flow.
  - Extracted parser submit and suggestion helpers for better modularity and testing.
  - Added focused UI tests for parser-assisted quick-add behavior, including parse mapping, suggestion selection, and create payload path.

- **Quick Add account selection and Neo card matching improvements** — Quick Add now uses explicit account dropdowns for From/To account selection, and parser account matching now retains card context in hints with token alias matching (`cc` ↔ `credit card`) so multi-token matches like "neo cc" rank above single-token matches (preventing cases like "neo cc" matching `Assets:Crypto:Neo` over Neo card liabilities).

- **Span-masking architecture for NLP parser** — Refactored the transaction parser to use non-destructive span tracking instead of text mutation, improving maintainability and auditability.
  - **Immutable source text** — Original input text is preserved throughout extraction; consumed regions are tracked via byte offset ranges instead of modifying the text.
  - **Ordered extraction pipeline** — Extractions happen in dependency order (date → amount → from account → to account → payee → narration), with each step recording which spans have been consumed.
  - **Unconsumed text fallback** — Each extraction step can access full source text if needed for context, but downstream steps skip previously consumed spans to prevent double-counting tokens.
  - **Span tracking data structures** — Added `Span` (start/end byte offsets) and `SpanMask` (source + consumed spans list) types with helper methods (`RecordSpan()`, `GetUnconsumedText()`).
  - **Span-aware extractors** — `extractDate()` and `extractAmount()` now use `FindStringSubmatchIndex()` to locate and record consumed byte ranges, preparing the pipeline for full span-masked extraction.
  - **5 new tests** — Comprehensive validation of span initialization, recording, unconsumed text extraction, and prevention of token double-counting across extraction steps. All 34 parser tests passing.

- **Compact bare-token matching for from/to accounts** — Improved hint fallback for keyword-less inputs (e.g., "15 inr icici hyd for shopping clothing") by extracting tokens directionally from account roots.
  - **From hint fallback** now considers only `Assets:` / `Liabilities:` token sets.
  - **To hint fallback** now considers only `Expenses:` / `Income:` token sets.
  - Prevents missing category matches such as `Expenses:Shopping` when explicit markers or "to"/"from" keywords are absent.

- **Payee extraction order fix for compact phrases** — Parser now prefers explicit merchant segments (`at <merchant>`) when initial payee extraction resolves to payment-method text.
  - Fixes cases like "20 cad from bmo cc for groceries at no frills" incorrectly returning "bmo credit card".
  - Both orderings now resolve payee consistently to "no frills":
    - "20 cad from bmo cc at no frills for groceries"
    - "20 cad from bmo cc for groceries at no frills"

- **Joint role-aware account matching** — Parser now selects account pairs using full remaining text plus role hints instead of relying only on explicit from/to phrase captures.
  - Scores from-account candidates from `Assets:`/`Liabilities:` (or `Income:` for income direction) and to-account candidates from role-appropriate account roots.
  - Blends role hint score with full-text score so compact phrases still map correctly when explicit markers are missing.
  - Prevents fragile behavior where only one side (from or to) is inferred from bare tokens.

- **Transfer phrase support (`transfer` and `xfer`)** — Parser now reliably handles compact transfer phrasing such as "transfer 20 cad from icici hyd to hdfc" and "xfer 20 cad from icici hyd to hdfc".
  - Added `xfer -> transfer` normalization.
  - Added explicit `from <account> to <account>` hint extraction.
  - Direction detection now considers full text context (not only extracted hints), improving transfer classification.

- **Quick Add parser create payload type fix** — Fixed parser-assisted Quick Add submission to coerce form values to strings before POSTing to `/api/parser/create-transaction`.
  - Prevents `400 Bad Request` errors like `cannot unmarshal number into go struct CreateParsedTransactionRequest` when parser-returned numeric amounts were sent back as JSON numbers.
  - Added frontend regression tests for numeric parser amount coercion in quick add parser utilities.

- **Epic 6: Account balance snapshots as-of date** — Assets balance and account detail flows now support historical as-of views for reconciliation.
  - **Subtask 6.1 (Backend – Date filter on balance endpoints)** — Added `as_of_date` (`YYYY-MM-DD`) support to `GET /api/assets/balance`, `GET /api/gain/:account`, and new `GET /api/account/:account/balance`. Date defaults to today, rejects invalid format/future dates with `400 INVALID_REQUEST`, and excludes postings after the selected date.
  - **Subtask 6.2 (Frontend – Date picker on balance pages)** — Added "View as of" date pickers on Assets → Balance and account detail pages; changing the date reloads balance data without page reload and displays the selected as-of date.
  - **Subtask 6.3 (Frontend – Historical balance trend view)** — Added account-level "View Trend" with 6M/12M presets, custom start/end date filters, responsive SVG trend line, and current-balance marker.

- **Granular progress reporting for sync jobs** — Users can now see per-commodity progress during long price sync operations instead of a static "Syncing…" spinner.
  - `Job` (worker package) gains `items_completed` and `total_items` integer fields, serialised as JSON and exposed via `GET /api/jobs/:id`.
  - `DetailedJobFn` now receives a thread-safe `progress func(completed, total int)` callback. `runDetailed` creates the callback and updates the job fields under the registry lock, eliminating any data race.
  - `syncCommodities` accepts a `progressFn func(completed, total int)` parameter and calls it after each commodity result is processed (the results loop is sequential, so the counter is exact).
  - The navbar `SyncingIndicator` switches from "Syncing…" to an "X / Y" label while the price-scraper stage is active.
  - The Sync History overlay shows a Bulma `<progress>` bar labelled "X of Y commodities" for any running job that has reported `total_items > 0`.
  - The TypeScript `Job` interface in `utils.ts` mirrors the new `items_completed` and `total_items` fields. The `runningJob` derived store (in `src/lib/stores/jobs.ts`) exposes the active non-terminal job for consumption by `SyncingIndicator`.

- **Year-over-Year "Until year" selector** — The Year-over-Year analysis page now includes an "Until year" dropdown alongside "Years to compare". Users can select an end year (e.g. 2025) so the comparison covers the N years up to and including that year (e.g. last 3 years until 2025 = 2023, 2024, 2025). Defaults to the current year, preserving existing behaviour. The `/api/expense` and `/api/income` endpoints now accept an optional `until_year` query parameter.

- **Month-over-Month analysis page (`/analysis/mom`)** — Added a dedicated Analysis view for MoM expense trends across multiple angles.
  - Selectable analysis window (6/12/24 months) and end month.
  - Breakdown switches for category, payee, and account views.
  - Monthly timeline table with MoM deltas and 3-month moving averages.
  - Top contributors with share-of-month and compact sparklines.
  - Additional insight cards for range highs/lows, biggest movers, and strongest 30-day momentum signals.

- **Incremental price sync (delta updates)** — `SyncCommodities` now performs incremental syncs instead of fetching and replacing the full price history on every run.
  - `PriceProvider.GetPrices` accepts a new `since time.Time` parameter. Providers use it to filter returned prices to those on or after the start-of-day of `since`; a zero value means fetch the full history (first run).
  - `syncCommodities` reads the `last_price_sync` metadata timestamp and forwards it to every provider as `since`, enabling incremental fetches after the first sync.
  - The sync API now accepts `force_prices: true` to bypass `last_price_sync` and fetch the full commodity price history on demand. The Prices page exposes this via a new **Force Refresh** action.
  - `UpsertAllByTypeNameAndID` now uses a pure UPSERT (INSERT … ON CONFLICT DO UPDATE) without first deleting existing rows. Historical prices are preserved across syncs; the same date's value is updated in place if the provider returns a corrected figure.
  - New `price.FilterSince(prices, since)` helper: filters a `[]*Price` slice to entries on or after the start-of-day of `since` (UTC). Zero `since` returns the slice unmodified.

- **Incremental journal sync with transaction-level change tracking** — `SyncJournal` now performs delta updates to the `postings` table instead of a full DELETE + INSERT on every sync run, significantly reducing I/O for frequent small journal edits.
  - **File-level hash skip** — before invoking the ledger CLI at all, `SyncJournal` computes a combined SHA-256 hash of all included journal files (`ledger.Cli().Files()`) and compares it against the value stored in `metadata` under `journal_hash`. If the hash matches the sync returns `SyncResult{Skipped: true}` immediately, eliminating all CLI and database work when nothing has changed.
  - **Transaction-level content hash** — each posting now carries a `transaction_hash` column (schema migration v9) containing a deterministic SHA-256 hash of the full set of postings belonging to the same `TransactionID`. Postings within a transaction are sorted by account name before hashing so that re-ordering within a transaction does not produce a spurious "changed" signal.
  - **`posting.DeltaUpsert`** — new function that replaces `posting.UpsertAll` in the sync path. It loads the existing `(transaction_id, transaction_hash)` pairs with a lightweight indexed query, classifies each incoming transaction as added / updated / removed / unchanged, and issues only the SQL writes that are necessary. Unchanged transactions — the common case when only one or two transactions are appended to a large journal — are skipped entirely.
  - **`force_journal: true` sync option** — the `POST /api/sync` request body now accepts `force_journal: true` to bypass both the file-level hash check and the transaction-level delta path and instead perform a full `DELETE all + INSERT all` replace. This mirrors the existing `force_prices` flag and is the recommended escape hatch when the `transaction_hash` index may be stale (e.g. after a manual DB edit, data import, or migration from an older build). `SyncJournal` also clears the cached journal hash before attempting the work so a subsequent ordinary sync will not silently skip.
  - **Post-sync actions are unaffected** — `cache.WarmCache`, `service.WarmXIRRCache`, and `account_balance.RefreshFromPostings` all operate on the full `postings` table after the delta write completes, so XIRR calculations, balance computations, and market-price cache warming always see a fully consistent picture regardless of whether an incremental or full-replace sync was used.
  - **`SyncResult` delta counters** — `SyncResult` now includes `PostingsAdded`, `PostingsUpdated`, `PostingsRemoved`, and `PostingsUnchanged` counts so operators can observe the incremental-sync efficiency at a glance.
  - **`posting.StampTransactionHash` / `posting.ComputeTransactionHash`** — exported helpers for stamping and computing per-transaction hashes, available for use in tests and future tooling.

#### Documentation

- **Reference documentation updated** — All new features from this release cycle are now documented in the reference section:
  - [Parser API](docs/reference/parser.md) — natural-language parse/create endpoints, override fields, confidence handling, readonly behavior, and error envelope.
  - [Journal](docs/reference/journal.md) — added Natural Language Quick Add section with parser workflow and link to parser API reference.
  - MkDocs navigation now includes parser docs under Reference.
  - [Dashboard](docs/reference/dashboard.md) — new page covering the recent-transactions widget, monthly cashflow widget, reconciliation widget, and account drill-down.
  - [Accounts](docs/reference/accounts.md) — account notes, account reconciliation (badges, dashboard widget, API), and account-level transaction history.
  - [Analysis](docs/reference/analysis.md) — Year-over-Year comparison charts (`/analysis/yoy`).
  - [Cash Flow](docs/reference/cash-flow.md) — 30-day spending trends with sparklines and the monthly cashflow widget.
  - [Commodities](docs/reference/commodities.md) — price export feature (Ledger / hLedger / Beancount formats, single-file and ZIP).
  - [Import](docs/reference/import.md) — import preview (dry-run), import presets (save / load / delete), and built-in presets.
  - [Sync](docs/reference/sync.md) — async sync with job polling, sync history overlay, price & journal freshness indicators, Firefly III webhook integration, and Firefly III reconciliation (Labs).
  - [Configuration](docs/reference/config.md) — `add_journal_path`, `enable_reconciliation`, `firefly` block, and `labs` block.

#### Performance

- **Parallel commodity price fetching in sync** — `SyncCommodities` now fetches price histories using a bounded worker pool (5 concurrent fetches) with goroutines and `sync.WaitGroup`, reducing end-to-end sync time when many commodities are configured while avoiding unbounded provider request fan-out.

- **Materialized account balance summary table** — Introduces `account_balances` table (migration v7) that stores pre-computed per-`(account, commodity)` balance totals updated atomically on every journal sync.
  - `account_balance.RefreshFromPostings(tx, postings)` — computes sums in-memory from the already-loaded postings slice and atomically replaces the entire `account_balances` table within the sync transaction. Forecast postings are excluded.
  - `account_balance.ByAccount(db, account)` — O(1) index lookup for a single account's balance rows, replacing the previous O(N) full `postings` table scan.
  - `account_balance.All(db)` — returns all materialized balance rows ordered by account and commodity.
  - `SyncJournal` now calls `RefreshFromPostings` inside the same DB transaction as `posting.UpsertAll`, guaranteeing the summary table is always consistent with the postings table.
  - Unit tests added for `RefreshFromPostings`, `All`, and `ByAccount` covering aggregation, forecast exclusion, idempotent replacement, and empty-slice clearing.

- **SQL-level aggregation for balance queries** — Introduces `query.GroupSum()` as a reusable SQL aggregation primitive and improves the `ComputeBreakdowns` algorithm.
  - `query.GroupSum()` — new method on `Query` that returns per `(account, commodity)` aggregated `SUM(amount)` and `SUM(quantity)` rows directly from the database, as a lightweight alternative to `All()` when only totals are needed.
  - `ComputeBreakdowns` — internal O(A × N) loop replaced with a two-phase O(N + A × C) approach: postings are first grouped by effective account in O(N), then each breakdown group collects from the pre-built index (O(A × C) where C is the number of distinct leaf accounts).
  - Unit tests added for `GroupSum` and `ComputeBreakdowns`.

#### New features

- **Epic 12: Account Reconciliation Status Tracker** — Added account reconciliation metadata storage, reconciliation status badges, and a dashboard reconciliation summary widget.
  - **Subtask 12.1 (Backend – Account Reconciliation Metadata)** — Added schema migration v6 with new `account_reconciliation` table (`account`, `last_reconciled_date`, `frequency_days`) and new APIs: `GET /api/accounts/reconciliation`, `GET /api/accounts/:account/reconciliation`, and `PATCH /api/accounts/:account/reconciliation`. Responses include computed `days_since` and `is_overdue`.
  - **Subtask 12.2 (Frontend – Reconciliation Status Badge)** — Assets balance rows and account detail pages now show color-coded reconciliation badges ("Last reconciled: ..."). Clicking a badge opens reconciliation actions on the account detail page.
  - **Subtask 12.3 (Frontend – Reconciliation Dashboard Widget)** — Dashboard now includes an "Account Reconciliation" widget with up-to-date/overdue counts and quick links to reconcile overdue accounts.
  - **Subtask 12.4 (Frontend & Backend – Optional Feature Toggle)** — Reconciliation is now disabled by default and can be enabled via `enable_reconciliation` in the configuration. All reconciliation-related UI components and API fetches are gated by this flag.
  - **Subtask 12.5 (Frontend – Navigation-free Reconciliation)** — Reconciliation badges now open a global modal in-place rather than navigating away, preserving page state across Dashboard, Assets, and Account detail pages.

- **Epic: Import feature improvements (Subtask 1)** — Added `POST /api/import/preview` to parse CSV content in dry-run mode and return row-by-row preview data with validation status/error messages before committing anything to journal files.
  - **Subtask 2 (Frontend preview table)** — Added reusable `ImportPreviewTable.svelte` with per-row valid/invalid badges, error messages, and include/exclude checkboxes (plus select-all) for import previews.
  - **Subtask 3 (Confirm-and-write flow)** — Import page now saves only selected preview rows via `POST /api/editor/save` and shows loading state while confirming/writing.
  - **Subtask 4 (Import preset CRUD API)** — Added `GET/POST/DELETE /api/import/presets` backed by a new SQLite model + migration for reusable import presets (name, column mappings, date format, default accounts, delimiter).
  - **Subtask 5 (Preset selector UI)** — Added `PresetSelector.svelte` on the import page with preset dropdown and “Save Current” action.
  - **Subtask 6 (Built-in presets)** — Added built-in import presets for common formats: Generic Bank CSV, Chase Credit Card CSV, SBI Account Statement CSV, and ICICI Credit Card CSV.

- **Epic 11: Year-over-Year Comparison Charts** — Added backend multi-year series support and a new YoY analysis experience for comparing spending and income trends across calendar years.
  - **Subtask 11.1 (Backend – Multi-Year Expense/Income Data)** — `GET /api/expense` and `GET /api/income` now accept an optional `years` query parameter (default `1`, max `10`) and return `multi_year` data shaped as `{ "<year>": { month: { "YYYY-MM": amount }, total } }`. Leap-day transactions are naturally included in February aggregates.
  - **Subtask 11.2 (Frontend – YoY Comparison Chart)** — Added reusable `YoYChart.svelte` component supporting line and grouped-bar modes with Jan–Dec alignment, year legends, and month-level hover tooltips across all selected years.
  - **Subtask 11.3 (Frontend – YoY Analysis Page)** — Added `/analysis/yoy` page with configurable year range (2–5 years), spending + income YoY charts, category YoY chart (line/bar toggle), computed YoY insights, and CSV export.

- **Epic 4: Month-over-Month Spending Trends** — Added rolling 30-day spending trend comparison to the Monthly Expenses page. Each expense category now shows its current 30-day total alongside the previous 30-day total, a variance amount, a colour-coded percentage change (↑ red / ↓ green), and a 6-month sparkline bar chart.
  - **Subtask 4.1 (Backend – Monthly Expense Trends)** — `GetExpense()` in `internal/server/expense.go` now computes and returns a `trends` array. Each entry contains `category`, `current_month`, `previous_month`, `variance`, and `variance_pct` (null when there are no previous-period expenses). Rolling windows: today−30 to today (current) and today−60 to today−30 (previous). `Expenses:Tax` postings are excluded. Six unit tests added in `internal/server/expense_test.go`.
  - **Subtask 4.2 (Frontend – Trend Indicators)** — New `ExpenseTrendCard.svelte` component renders the category name, current amount, previous amount, and a coloured arrow + percentage badge. The Monthly Expenses page now displays a "30-Day Spending Trends" grid below the calendar using this component.
  - **Subtask 4.3 (Frontend – Monthly Trend Sparkline)** — New `SparklineChart.svelte` component renders a compact SVG bar chart for up to 6 months of per-category spending history. The last bar (current month) is highlighted in the category colour; a dashed red average line is overlaid. Sparklines are embedded inside each `ExpenseTrendCard` when more than one month of history is available.

- **Epic 3: Simple Account Notes / Metadata** — Users can now attach free-text notes to any account (e.g. "Emergency fund", "Company 401k") without editing the ledger file.
  - **Subtask 3.1 (Backend – DB)** — New `account_notes` SQLite table with a unique index on `account` name. Added as schema migration v4 via `internal/model/account_note` package.
  - **Subtask 3.2 (Backend – API)** — Four new REST endpoints: `GET /api/account_notes` (list all notes), `GET /api/account_notes/:account` (fetch one note), `POST /api/account_notes/upsert` (create/update), `POST /api/account_notes/delete` (remove). All write endpoints require the `ReadonlyMiddleware` guard.
  - **Subtask 3.3 (Frontend – Detail Page)** — New `/accounts/[name]/` overview page with a textarea for composing and saving a note, plus a delete button. Notes are persisted immediately via the new API.
  - **Subtask 3.4 (Frontend – List Widget)** — The `/accounts/[name]/transactions` page now fetches and displays an existing note inline in the page header as a highlighted tag, and includes a "Notes" button to navigate to the notes editor.

- **Epic 2: Recent Transactions Widget on Dashboard** — Added a feed of the 15 most recent transactions to the main dashboard for at-a-glance activity overview.
  - **Subtask 2.1 (Backend)** — `GET /api/transaction` now accepts optional `limit` and `offset` query parameters for server-friendly pagination. Both parameters are applied at the transaction level (after grouping postings) so every returned transaction includes all of its postings.
  - **Subtask 2.2 (Frontend)** — New `RecentTransactionsWidget.svelte` component encapsulates the recent-transactions feed. It accepts a `transactions` prop and an optional `limit` prop (default 15) and renders each entry via `TransactionCard`.
  - **Subtask 2.3 (Frontend)** — Dashboard (`+page.svelte`) now uses `RecentTransactionsWidget` instead of inline transaction rendering, keeping the layout clean and the widget reusable.

- **Account-Level Transaction Drill-Down** — Users can now click on any account balance widget on the dashboard to view a filtered transaction history for that specific account. A new route `/accounts/[name]/transactions` displays all transactions touching the selected account. The `GET /api/transaction` endpoint now accepts an optional `account` query parameter to return only transactions for the given account prefix.

- **Price & Journal Freshness Tracking** — Added visual indicators to the navigation bar to track the freshness of your financial data. The "Update Prices" icon turns amber after 24 hours and red after 48 hours. The "Sync Journal" icon turns amber if any journal files have been modified since the last sync.

- **Firefly III Webhook Integration** — Added a dedicated `/api/webhooks/firefly` endpoint that automatically parses and imports transactions from Firefly III via webhooks. Supported transactions are appended to the configured `add_journal_path` journal file.

- **Firefly III Reconciliation (Labs)** — Introduced a new balance reconciliation tool to compare Paisa (Ledger) account balances with Firefly III data. The feature is hidden by default and can be enabled under the new "Labs" configuration section. Includes support for ignoring specific accounts and case-insensitive account matching.

- **Price Export Feature** — Users can now export their commodity price history in Ledger, hLedger, or Beancount formats. The export supports filtering by commodity and provides options for single-file or multi-file (ZIP) output.

- **Dynamic Multi-Currency Reporting** — Improved the Income Statement and Market services to use period-end or dynamic exchange rates for foreign currency transactions, ensuring more accurate marked-to-market financial reporting across different timeframes.

- **Monthly Cashflow Widget** — Added a new multi-currency monthly cashflow breakdown widget to the dashboard. The widget provides a high-level view of income vs. expenses using original ledger quantities.

- **Advanced Journal Configuration** — Added `add_journal_path` to the configuration, allowing users to specify a dedicated journal file for transactions added via the API or webhooks, keeping the main journal file clean.

- **Mobile & PWA Enhancements** — Implemented a responsive navigation layout with a mobile-optimized side menu. Improved PWA support with better icon sizing, manifest validation, and consistent theme switching across mobile devices.

- **Assets Balance flat view + exports** — Added a Flat Accounts toggle on the Assets → Balance page and support for exporting the current view to CSV or Excel. Exports now respect the selected display mode (hierarchy or flat), and `/api/assets/balance` accepts `flat=true` to return non-rollup account rows.

- **Epic: Refining Paisa Configuration Interface** — Redesigned the configuration screen to improve navigation and layout. Transitioned from a monolithic JSON form to a structured, sidebar-based interface with categorized sections for better discoverability and user experience.

- **Epic 2: Architectural Alignment & Cleanup** — Finalized structural patterns and removed legacy Svelte 4 compatibility:
  - **Snippet Transition (2.1)** — `Modal.svelte` migrated from named `<slot>` elements to typed snippet props (`head`, `body`, `foot`). All consumers updated to use `{#snippet head(close)}...{/snippet}` blocks: `FileModal`, `PriceCodeSearchModal`, `DiffViewModal`, `SyncHistoryOverlay`, and the import page inline modal.
  - **Callback Prop Migration (2.2)** — `createEventDispatcher` removed from `FileModal.svelte` (replaced with `onsave` callback) and `PriceCodeSearchModal.svelte` (replaced with `onselect` callback). All four `FileModal` call-sites and `JsonSchemaForm`'s `PriceCodeSearchModal` usage updated to pass callback props directly.
  - **Global Store Evolution (2.3)** — New `src/lib/state/ui.svelte.ts` (`UIState`) and `src/lib/state/persisted.svelte.ts` (`PersistedState`) class-based wrappers created using `fromStore`. Components can now access stores via `uiState.<prop>.current` or continue using the existing `$store` syntax.
  - **Lifecycle & Context Update (2.4)** — `Navbar.svelte` `onMount`/`onDestroy` lifecycle hooks replaced with `$effect` (cleanup via returned function). Root `+layout.svelte` and `(app)/+layout.svelte` updated from `<slot />` to `{@render children()}` with typed `Snippet` prop.
  - **Final Switch-Over (2.5)** — `componentApi: 4` compatibility shim removed from `svelte.config.js`. All remaining Svelte 4 deprecation warnings resolved: `Dropzone`, `Spinner`, `ZeroState`, `PostingGroup` slots converted to snippet props; `JsonSchemaForm` `<svelte:self>` replaced with self-import; `LastNMonths` `options` array made `$derived`; `MonthPicker` `selectedYear` initialised from raw prop value; `ThemeSwitcher` initial store call decoupled from reactive variable. `isBurger` in `(app)/+layout.svelte` declared with `$state()`.
  - **prettier-plugin-svelte** bumped to `^3.3` to support `{@render ...}` syntax in formatting.
  - `svelte-check` now reports **0 errors and 0 warnings** across the entire frontend.

- **Epic 1: Component Modernization (Runes & Event Syntax)** — Systematically migrated all Svelte components and route pages from Svelte 4 syntax to Svelte 5 runes:
  - All `export let` props converted to `$props()` / `$bindable()`
  - All `$:` reactive statements converted to `$derived()` or `$effect()`
  - All mutable local state annotated with `$state()`
  - All DOM event attributes (`on:click`, `on:change`, `on:keydown`, etc.) replaced with lowercase equivalents (`onclick`, `onchange`, `onkeydown`, etc.)
  - `on:*|preventDefault` modifiers inlined as `e.preventDefault()` calls
  - `createEventDispatcher` replaced with callback props (`ondrop`, `onselect`, `onpreview`, `onsave`)
  - All callers of modernized components updated to pass callback props instead of `on:event` listeners

- **Svelte 5 runes migration (P2.3)** — Converted 15 remaining `src/lib/components/` files and 5 route pages from Svelte 4 syntax to Svelte 5 runes: `export let` → `$props()` / `$bindable()`, `$:` derived expressions → `$derived()`, `$:` side-effect blocks → `$effect()`, and mutable local state → `$state()`. `createEventDispatcher` in `BulkEditForm`, `DiffViewModal`, and `FileTree` replaced with callback props (`onpreview`, `onsave`, `onselect`); all callers updated. `<svelte:self>` in `FileTree` replaced with an explicit self-import. Goals pages (`savings`, `retirement`) converted all `onMount`-assigned variables to `$state()` for correct reactivity.

- **Svelte 5 upgrade & UI modernization (P2.2)** — Upgrades the frontend framework to Svelte 5 and begins the incremental migration to rune-based reactivity:
  - **Svelte 5** (`^5.0.0`), **svelte-check** (`^4.0.0`), **@sveltejs/vite-plugin-svelte** (`^4.0.0`), and **eslint-plugin-svelte** (`^3.0.0`) bumped in `package.json` (#226).
  - **Svelte 4 compatibility layer** enabled in `svelte.config.js` via `compilerOptions.compatibility.componentApi: 4`, allowing all existing components to keep working while new ones adopt runes (#227).
  - **Modal.svelte migrated to Svelte 5 runes** — props use `$props()` / `$bindable()`; internal state uses `$state()`; `on:click` replaced with `onclick`. Bulma structural classes (`modal`, `modal-background`, `modal-card`, `modal-card-head/body/foot`, `is-active`) replaced with DaisyUI equivalents (`du-modal`, `du-modal-box`, `du-modal-backdrop`, `du-modal-open`) and Tailwind flex utilities (#228 #229).
  - **BoxedTabs.svelte migrated to Svelte 5 runes** — `export let` replaced with `$props()` / `$bindable()`; `$:` block replaced with `$effect()`; `on:click` replaced with `onclick` (#229).
  - **AccountTree.svelte** — new Svelte 5 rune-based component that renders a hierarchical `AccountNode[]` tree with keyboard-accessible expand/collapse and single-node selection via a `$bindable` `selected` prop. Depth-limited auto-expansion (first two levels open by default) and focus ring via DaisyUI/Tailwind utilities (#230).
  - **Modal callers updated** — `FileModal`, `DiffViewModal`, `PriceCodeSearchModal`, and `SyncHistoryOverlay` updated to use DaisyUI button classes (`du-btn`), Tailwind layout utilities, and the new `onclick` event syntax.

- **Local JSON price provider** — A new built-in price provider (`local-json`) allows users to maintain custom commodity prices in a plain JSON file on the local filesystem. No network access is required; the file is read on every price-update run. The code field in `paisa.yaml` is the path to the JSON file (absolute, or relative to the config directory). See [Commodities](docs/reference/commodities.md) for the full JSON format specification and examples.
- **Extensible PriceProvider interface** — `internal/model/price.PriceProvider` is now fully documented with explicit return-value semantics for every method, making it straightforward to implement a custom provider. Compile-time interface-satisfaction checks (`var _ price.PriceProvider = ...`) have been added to every built-in provider package to catch drift early.

#### Bug fixes

- **Frontend jobs store API export hardening** — Added an explicit `JobsStore` type contract in `src/lib/stores/jobs.ts` so the exported `jobs` store is guaranteed to expose `upsert`, `updateById`, `reset`, and `snapshot` in addition to `subscribe`. Also switched reset's `/api/jobs/clear` call to a lazy runtime import of `ajax` and made the store a `globalThis` singleton, preventing duplicated-module test contexts from observing mismatched jobs-store instances (`jobs.reset is not a function` / stale `runningJob` state).

- **Journal sync posting writes optimized** — `posting.UpsertAll` now performs replacement
  inserts using GORM `CreateInBatches` instead of one-row-at-a-time inserts, reducing sync
  time on large journals while preserving atomic replace behavior.

- **Error toast close button fixed** — Removed an unbound inline `delete` button from the global runtime error toast markup in `src/hooks.client.ts` and now rely on Bulma Toast's built-in dismiss control (`dismissible: true`). The visible close X now dismisses error boxes correctly.

- **Config mobile sidebar auto-close on selection** — On mobile widths, choosing a section in More → Configuration now automatically collapses the sidebar overlay so the selected section content is immediately visible.

- **Regression: Configuration schema descriptions** — Updated all regression test fixtures to match the latest configuration schema metadata. This ensures that intentional improvements to configuration documentation (like detailed tooltips and hover text) don't break the regression suite.

- **Income Statement start/end balance fixed** — `startingBalance` and `endingBalance` are now computed directly from the actual balance sheet (assets at market value + liabilities at book value), mirroring how the Networth page works. Previously they were derived from an income-flow reconstruction formula that had two bugs: (1) liabilities were negated with the wrong sign, and (2) the current fiscal year's `endingBalance` was priced at the FY end date (a future date) rather than today. The new approach guarantees that the End Balance row and the Networth page always agree for the current year, and correctly handles liability-funded transactions.

- **Navbar effect recursion fixed** — Reworked breadcrumb/nav selection in `src/lib/components/Navbar.svelte` to resolve selection from the current path in a pure helper (`src/lib/navbar_selection.ts`) instead of reading and mutating the same reactive state inside one `$effect`. This prevents startup/runtime `effect_update_depth_exceeded` crashes on built apps.

- **Embedded static asset routing fixed** — Updated `internal/server/server.go` to serve root-level PWA assets (`/manifest.webmanifest`, `/sw.js`, Workbox files, and `/pwa-*.png`) from embedded `web/static` instead of falling through `NoRoute` to `index.html`. This resolves `Manifest: Line: 1, column: 1, Syntax error` when using the Go-served app.

- **Dashboard startup loop fixed** — Updated `src/routes/(app)/+page.svelte` to remove a read-after-write reactive pattern in the dashboard `$effect` (`selectedExpenses`), preventing a recursive update cycle that could raise `effect_update_depth_exceeded` on load when the current month has no expense bucket.

- **Manifest endpoint syntax error fixed** — Added `static/manifest.webmanifest` so `/manifest.webmanifest` serves valid JSON instead of fallback HTML, resolving browser console errors like `Manifest: Line: 1, column: 1, Syntax error`.

- **Startup effect loop hardening** — Updated `src/lib/components/Actions.svelte` to stabilize the `obscure` store subscription (track previous value correctly and unsubscribe on destroy), preventing repeated `refresh()` cascades that could trigger `effect_update_depth_exceeded` on app load.

- **Assets Analysis render crash fixed** — `src/routes/(app)/assets/analysis/+page.svelte` now initializes the commodity color mapper with a safe fallback function and explicit callable type so the page no longer throws `TypeError: ... is not a function` during first render while async data is still settling.

- **Negative SVG width warnings fixed** — Clamped stacked bar segment widths in `src/lib/gain.ts` and `src/lib/liabilities/interest.ts` to `Math.max(0, ...)` to avoid invalid `<rect width>` values caused by floating-point precision drift.

- **Interest chart null-safety hardening** — `src/lib/liabilities/interest.ts` now guards missing DOM containers and empty timelines, uses safe fallbacks for current overview values, and aligns D3 tick formatter typing with strict TypeScript checks without changing chart behavior.

- **Frontend check dependency resolution** — Installed missing Node packages from `package.json` so generated Connect/Protobuf client modules resolve correctly during `npm run check`.

- **AccountTree compatibility fix** — `src/lib/components/AccountTree.svelte` was migrated from rune-specific APIs to compatible `export let` props + reactive state/effects, restoring type-safe recursive bindings and removing compile errors.

- **Mobile navbar burger alignment fix** — Updated `src/lib/components/Navbar.svelte` to enforce left-aligned burger placement on mobile (`.navbar-brand .navbar-burger.mobile-drawer-toggle`) and replaced invalid self-closing non-void tags in the navbar markup to avoid ambiguous render behavior.

- **UI warning cleanup (actions/sync modal)** — Updated `src/lib/components/SyncHistoryOverlay.svelte` and `src/lib/components/Actions.svelte` to remove ambiguous self-closing non-void icon tags, and improved `src/lib/components/Modal.svelte` backdrop semantics by using a real button instead of a clickable label.

- **Global non-void self-closing cleanup** — Applied a repo-wide Svelte markup normalization pass replacing ambiguous self-closing non-void HTML tags (for example `<i />`, `<div />`, `<span />`) with explicit opening/closing tags across `src/**/*.svelte`.

- **Closeable runtime error toasts** — Updated global client error handling in `src/hooks.client.ts` to show dismissible bottom-right toasts with sanitized stack/message content instead of center-screen modal-style error blocks, so users can always close or ignore transient errors.

- **Remaining Svelte accessibility warnings cleared** — Replaced lingering click-only anchors with semantic buttons, added missing labels to icon-only controls, fixed a remaining self-closing non-void table body, and restored `src/lib/components/BoxedTabs.svelte` to compatible classic Svelte props/reactivity so `svelte-check` now reports 0 errors and 0 warnings.

- **Repo line endings normalized** — Added a repository-level `.gitattributes` policy to keep source files on LF across platforms (with Windows-native script exceptions), preventing recurring Windows/Linux newline churn that was causing `gofmt -l .` lint failures from formatting-only diffs.

- **Client error toast null-safety + mobile navbar action overflow fix** — Hardened `src/hooks.client.ts` to safely format `null`/non-Error runtime exceptions (preventing `Cannot read properties of null (reading 'stack')` while rendering error toasts), updated `src/store.ts` to allow nullable `accountTfIdf` initialization, and adjusted mobile navbar action placement so top-right controls no longer get truncated on narrow screens.

- **Responsive navbar action placement fix** — Updated `src/lib/components/Navbar.svelte` so hamburger-layout breakpoints remain consistent up to tablet width (preventing burger drift before desktop menu switch) and added top-right action icons (`SyncingIndicator`, theme toggle, and `Actions`) in hamburger mode while hiding duplicate drawer-end actions.

- **Docker build fix** — Replaced `svelte-file-dropzone` (incompatible with Svelte 5) with a local self-contained `Dropzone.svelte` component in `src/lib/components/`. The local component matches the same API (`multiple`, `accept`, `inputElement` props; dispatches `drop` event with `{ acceptedFiles, fileRejections }`).

- **Dashboard crash on Svelte 5 fixed** — Removed `@egjs/svelte-grid` usage from dashboard and credit-card detail routes and replaced it with native CSS grid wrappers. This avoids runtime failures like `TypeError: Class constructor ... cannot be invoked without 'new'` caused by legacy class-based Svelte components during route hydration.

- **Frontend build emits sourcemaps** — Enabled `build.sourcemap` in `vite.config.js` so minified hashed chunks can be mapped back to original source during debugging.

- **Mobile navbar accessibility fix** — Closing the burger menu now blurs any focused descendant before hiding the menu, and the closed menu is marked `inert` to prevent focus from remaining inside hidden navigation content.

- **PWA cache/update hardening** — Switched to `registerType: "autoUpdate"`, enabled `skipWaiting`, `clientsClaim`, and `cleanupOutdatedCaches`, and disabled dev-time service worker registration to reduce stale asset/manifest mismatches during local development.

- **Manifest and dashboard action robustness** — Updated the app manifest link to use `%sveltekit.assets%/manifest.webmanifest` and changed the dashboard "Setup Demo" trigger to a semantic `<button>`.

- **Theme toggle duplication on desktop fixed** — The navbar theme switcher was appearing twice on desktop (in both `mobile-top-actions` and `menu-actions-row`) due to missing CSS specificity. Added `display: none !important` to `mobile-top-actions` to ensure it only shows on mobile (≤1023px breakpoint), and explicitly set `display: flex` for `menu-actions-row` to show it on desktop.

- **MonthPicker non-selected month styling improved** — Non-selected month buttons in the month picker dropdown now have a subtle hover background and outline, making them appear clearly interactive and clickable instead of plain text. Selected months remain highlighted in blue with bold text.

- **Local stale-chunk recovery** — Added a client bootstrap safeguard that, on local/dev hosts, unregisters existing service workers, clears Cache Storage, and performs a one-time reload to avoid mixed old/new chunk runtime errors such as `TypeError: ... is not a function`.

- **AutoComplete no longer crashes the server** — The `in-mfapi` (MF API) and `com-purifiedbytes-nps` providers previously called `log.Fatal` when the autocomplete cache could not be populated, killing the server process. They now log the error at `Error` level and return an empty suggestion list instead.

- **Typed API via Protobuf/Connect (P3.1)** — Eliminates hand-maintained TypeScript interfaces and `ajax` fetch wrappers for selected endpoints by driving the API contract from a `.proto` schema, giving compile-time type safety on both sides.
  - `proto/api.proto` — defines `Transaction`, `Posting`, `AccountBalance`, `AccountNode`, and the `PaisaService` service with a `GetAccountTree` RPC. Package name `paisa.v1`; Go package `github.com/ananthakumaran/paisa/internal/gen/paisa/v1;paisav1` (#234).
  - `internal/gen/` — committed generated Go stubs (`api.pb.go`, `paisav1connect/api.connect.go`) produced by `protoc-gen-go` + `protoc-gen-connect-go` (#235).
  - **Connect-Go integrated into Gin** — `connectrpc.com/connect` is added as a dependency; `PaisaService` endpoints are mounted at `/connect/paisa.v1.PaisaService/…` alongside the existing REST routes. `TokenAuthMiddleware` now protects `/connect/` paths with the same session-token logic as `/api/` paths (#235).
  - **`GetAccountTree` endpoint** — `internal/server/connect_service.go` implements `PaisaServiceHandler.GetAccountTree`, which converts the flat `[]string` from `accounting.AllAccounts` into a hierarchical `AccountNode` tree sorted alphabetically at each level. Intermediate-only nodes (not direct leaf accounts) have `is_leaf: false` (#236).
  - `src/lib/gen/api_pb.ts` — committed generated TypeScript types (produced by `protoc-gen-es@2.x`). Regenerate with `npm run generate:proto` or `make proto` (#237).
  - **`src/lib/connect_client.ts`** — typed `PaisaService` Connect transport client. Uses `createConnectTransport` from `@connectrpc/connect-web` targeting `/connect`; injects the same `X-Auth` session token as the REST `ajax` helper (#237, #238).
  - **`src/lib/account_tree.ts`** — `fetchAccountTree()` calls `paisaClient.getAccountTree()` with the same `loading` store behaviour as `ajax`; `flattenAccountTree()` converts the tree back to a flat `string[]` for backward-compatible consumption (#238).
  - `make proto` / `npm run generate:proto` — regeneration targets for both backend and frontend stubs (#237).

- **Sync history/log overlay** — A "Sync History" button (clock-rotate-left icon) is added to the header action bar. Clicking it opens a modal overlay that lists all known background jobs in reverse-chronological order, showing status badge (colour-coded: success/danger/info/warning), truncated job ID, created-at timestamp, started/finished timestamps, wall-clock duration, error message snippet (for failed jobs), and an expandable list of per-step `details`. A "Clear history" button resets the in-memory jobs store. The overlay can be opened and closed at any time without interrupting an in-progress sync. A count badge on the history button shows the total number of tracked jobs (P1.3).
- **Header syncing indicator** — A non-intrusive "Syncing…" badge with a spinning icon appears in the app header (navbar-end) while any background job is active (`isJobRunning` is true) and disappears with a smooth fade once the job completes. The indicator is hidden on mobile via `is-hidden-mobile` to keep the layout stable, and is declared with `aria-live="polite"` for accessibility. No layout shift occurs because the element is not present in the DOM when idle (P1.3).
- **Frontend jobs store** — New `src/lib/stores/jobs.ts` module provides a global Svelte store (`jobs`) that tracks background `Job` objects keyed by their ID. Exposes `upsert` (insert or replace), `updateById` (partial merge; returns `true` when the ID was found), `reset` (clear all), and `snapshot` (synchronous read). Derived stores `jobsList` (sorted by `created_at`) and `isJobRunning` (true while any job is pending or running) are exported for reactive UI consumption. The `jobs`, `jobsList`, and `isJobRunning` names are re-exported from `src/store.ts` for consistency with other app-wide stores (P1.3).
- **`Job` and `JobStatus` types in utils.ts** — Added `JobStatus` union type (`"pending" | "running" | "completed" | "failed"`) and `Job` interface mirroring the Go `worker.Job` struct. Date fields (`created_at`, `started_at`, `finished_at`) are typed as `string` because the ajax reviver only converts keys matching `/Date|date|time|now/`.
- **`POST /api/sync` ajax overload updated** — The TypeScript overload for `/api/sync` now declares the return type as `{ job_id: string }`, matching the `202 Accepted` response the backend already returns. A new overload for `GET /api/jobs/:id` returning `Job` is also added.
- **`src/lib/sync.ts` adapted for async API** — `sync()` now extracts `job_id` from the `202` response and immediately upserts a `pending` job into the jobs store. Network-level failures (non-2xx, connection errors) are surfaced as a Bulma toast; job-level failures will be surfaced via polling (P1.3-12).
- **Persistent SQLite job queue + recovery** — Background jobs are now persisted in a new `jobs` table (migration v16). `worker.Registry` can load persisted jobs on startup, replay interrupted recoverable jobs, and persist status/details/progress updates (`items_completed` / `total_items`) throughout execution.
- **Real-time job stream via SSE** — Added `GET /api/jobs/stream` which emits job snapshots as `text/event-stream`. The frontend sync tracker now consumes the stream for live updates and terminal-state callbacks, eliminating client-side HTTP polling for job progress.
- **`startPolling` now backed by SSE** — For call-site compatibility, `startPolling(jobId, onTerminal?)` remains exported but now registers terminal listeners and ensures the `/api/jobs/stream` SSE connection is active. No periodic `GET /api/jobs/:id` polling is performed by the frontend.
- **`Actions.svelte` updated for async sync** — `syncWithLoader` now calls `startPolling` after `sync()` returns a `job_id`, deferring the data `refresh()` to the `onTerminal` callback rather than running it immediately. This ensures the UI reflects the completed sync result rather than stale data (P1.3).
- **`createJobsStore` exported** — The `createJobsStore` factory in `src/lib/stores/jobs.ts` is now exported so tests and tooling can create isolated store instances without sharing the module-level singleton.
- **Asynchronous POST /api/sync** — `POST /api/sync` now returns `202 Accepted` immediately with `{"job_id": "<uuid>"}` instead of blocking until the sync completes. The sync work is performed in the background via the `worker.Registry`; callers can poll the job status via `GET /api/jobs/:id` (P1.2). Readonly and authentication behaviour are preserved: the endpoint is still guarded by `ReadonlyMiddleware` and `TokenAuthMiddleware`.
- **GET /api/jobs/:id** — New read endpoint that returns the current state of a background job as a JSON object (fields: `id`, `status`, `created_at`, `started_at`, `finished_at`, `error`, `details`). Returns `404` with the standard error envelope when the job ID is unknown.
- **Background worker package** — New `internal/service/worker` package provides a thread-safe `Registry` for submitting and tracking background jobs. Each `Job` progresses through a defined state machine (`Pending → Running → Completed | Failed`) with creation, start, and finish timestamps. Callers submit a `func(context.Context) error` via `Registry.Submit` and receive a unique job ID; status can be polled with `Registry.Get` or enumerated with `Registry.List`. This lays the groundwork for the asynchronous sync API (P1.2).
- **Per-step job details** — `Job` now carries a `Details []string` field that holds per-step diagnostic messages accumulated during job execution. For example, individual commodity fetch failures from a price-scraper job are each recorded as a separate entry rather than collapsed into a single top-level error string. Present on both successful and failed jobs. `Registry.SubmitDetailed` accepts a `func(context.Context) ([]string, error)` callback and stores the returned details in the job.
- **Price scraper failures in job details** — Each commodity price fetch failure from `SyncCommodities` (e.g. network errors, missing quote currency) is now recorded as a separate entry in `Job.Details` so operators can identify the exact failing commodity without inspecting server logs.
- **XIRR pre-computation in sync job** — After a journal or price sync, `service.WarmXIRRCache` pre-computes XIRR for every investment account and stores the results in the SQLite computation cache. Any accounts whose Newton-Raphson XIRR solver does not converge are recorded in `Job.Details` as warnings so operators can identify data problems. Subsequent API calls to `/api/gain` and `/api/networth` are served from cache.
- **`xirr.XIRRWithConvergence`** — New exported function alongside the existing `XIRR` that returns `(decimal.Decimal, bool)`, where the bool reports whether the Newton-Raphson iteration converged. Callers that need to distinguish a genuine zero XIRR from a non-convergent solver can use this variant.
- **Explicit Job state-machine enforcement** — The `worker` package now defines a `validTransitions` map that enumerates every legal `JobStatus` transition. A `transition()` helper validates each state change at runtime and panics on any illegal move (e.g. Completed → Running), making invalid transitions immediately observable. `JobStatus.IsTerminal()` returns true for `Completed` and `Failed`, enabling callers to check whether a job has reached a terminal state without inspecting the status string directly.
- **Deterministic `Registry.List` ordering** — `Registry.List()` now returns jobs sorted by `CreatedAt` ascending (oldest job first), replacing the previous non-deterministic map-iteration order. All concurrent-access tests for `List`, `Get`, and `Submit` pass under `-race`.
- **SHA-256 file hash utility** — Added `SHA256File(path string) (string, error)` in `internal/utils/hash.go`. Streams file content in chunks for efficient large-file handling, and returns descriptive errors on open/read failures. This utility supports upcoming incremental sync checks (P1.1).
- **Metadata key/value table** — New `internal/model/metadata` package adds a `Metadata` model backed by a SQLite table (`metadata`) with a unique index on `key`. A new schema migration (v3) creates the table for both fresh installs and existing databases.
- **Metadata persistence API** — `metadata.Get(db, key)` returns the stored value or `gorm.ErrRecordNotFound` for missing keys; `metadata.GetOrDefault(db, key, default)` returns a caller-supplied fallback for missing keys; `metadata.Set(db, key, value)` performs an atomic `INSERT … ON CONFLICT DO UPDATE` upsert, covering both create and update paths consistently.
- **SyncJournal hash-skip optimisation** — `SyncJournal` now computes the SHA-256 hash of the journal file before invoking any ledger CLI commands. When the hash matches the value stored in the `journal_hash` metadata key from the last successful sync, all CLI validation and parsing work is skipped and the result carries `Skipped: true`. The hash is only persisted after a fully successful sync, so a partial failure never silently suppresses the next run.

### 0.8-beta (2026-04-26) — Multi-currency pricing rollout

#### New features

- **Multi-currency price schema** — `prices` table gains `quote_commodity` and
  `source` columns; a backward-compatible migration (v1 → v2) backfills
  `quote_commodity` from the ledger default currency for all existing rows.
- **Pair-aware rate resolver** — `service.GetRate` resolves exchange rates via
  direct pairs, inverse pairs, and one-hop cross rates through the configured
  default currency (e.g. INR).
- **Extended price API** — `GET /api/price` accepts optional `base`, `quote`,
  `from`, `to`, `source`, and `report_currency` query parameters; unfiltered
  calls continue to return the legacy map-keyed format for backward
  compatibility.
- **Price export endpoint** — `GET /api/price/export` exports the full price
  history as ledger, hledger, or beancount directives.
- **Rollback flag** — set `disable_multi_currency_prices: true` in `paisa.yaml`
  to disable cross-rate resolution and `report_currency` conversion and revert
  to pre-rollout behaviour without downgrading the binary.
- **UI Enhancements** — Improved Actions and Navbar components, added portfolio sync option to dropdown actions. Increased size of navbar action icons on mobile devices for better touchability.
- **Original Balances** — Added currency field and original balance display to Credit Card Summary, Liability breakdown, and asset breakdown for non-equity commodities.
- **New Configuration Fields** — Added `currencies` field to distinguish currencies from securities, and `provider_debug_http` to log provider HTTP requests.
- **FX Rates Page** — Added a new page for tracking exchange rates (FX Rates) with derived rate support.
- **Background Sync** — Implement periodic background sync for backend to improve data freshness, with schedule option for journal and price sync.

#### Bug fixes

- **Assets -> Gain page calculations** — Fixed units-vs-currency mismatch in XIRR, investment, and absolute return calculations by using historical market prices when ledger falls back to units.
- **Same-Day Price/Rate Race Conditions** — Fixed by using EndOfDay pivot.
- **Yahoo Provider Handling** — Fixed handling of nil close values and empty responses.
- **Currency Detection** — Fixed `IsForeignCurrency` detection by normalizing commodity input.
- **Net Worth Timeline** — Reconciled net worth discrepancies between dashboard and timeline by including today's transactions and latest prices.
- **Core Stability** — Fixed server crash in `GetUnitPrice` when prices are missing by replacing `log.Fatal` with a warning, and resolved USD->INR conversion for non-posting commodities and implicit journal quotes.
- **Missing Price & FX Reporting** — Enhanced missing price warnings with dates and added summary counts for missing FX rates during cache warming.
- **Mobile UI** — Re-enabled zoom functionality on mobile devices.
- **Dependencies** — Addressed multiple npm dependency vulnerabilities (kit, axios, handlebars, lodash, pdfjs-dist, vite).

#### Upgrade guide

1. Run `paisa update` (or restart the server) — the database migration runs
   automatically on startup; no manual steps are required.
2. Verify prices with `GET /api/price?base=<COMMODITY>` to confirm
   `quote_commodity` has been backfilled correctly.
3. If unexpected valuation changes are observed, set
   `disable_multi_currency_prices: true` in `paisa.yaml` and restart as a
   rollback measure.

#### Rollback procedure

1. Add `disable_multi_currency_prices: true` to `paisa.yaml`.
2. Restart the Paisa server — no database changes are required.
3. Report the regression so it can be investigated before re-enabling.

### 0.7.4 (2025-02-23)

- Update price data domain
- Fix NixOS build

### 0.7.3 (2025-02-23)

- Fix yahoo price fetcher
- Build fixes

### 0.7.1 (2024-10-20)

- Fix remote code execution [vulnerability](https://github.com/ananthakumaran/paisa/issues/294)

### 0.7.0 (2024-08-26)

- Add [docker image variant](https://github.com/ananthakumaran/paisa/pull/274) for hledger and beancount
- Bug fixes

### 0.6.6 (2024-02-10)

- Improve tables (make it sortable)
- Show tabulated value on allocation page
- Show invested value on goals page
- Bug fixes

### 0.6.5 (2024-02-02)

- Add Liabilities > [Credit Card](https://nextxm.github.io/paisa/reference/credit-cards) page
- Support password protected XLSX file
- Allow user to configure timezone
- Bug fixes

### 0.6.4 (2024-01-22)

- Add checking accounts balance to dashboard
- Improve template management UI
- Improve spinner and page transition
- Bug fixes

### 0.6.3 (2024-01-13)

- Introduce [Sheets](https://nextxm.github.io/paisa/reference/sheets/): A notepad calculator with access to your ledger
- Remove flat option from cashflow > yearly page
- Dockerimage now installs paisa to /usr/bin
- Improve legends rendering on all pages
- Allow user to cancel pdf password prompt
- Add new warning for missing assets accounts from allocation target
- Support hledger's balance assertion
- Bug fixes

### 0.6.2 (2023-12-23)

- New logo
- Allow goals to be reordered
- Show goals on the dashboard page
- Bug fixes

### 0.6.1 (2023-12-16)

- Add new price provider: [Alpha Vantage](https://nextxm.github.io/paisa/reference/commodities/#alpha-vantage)
- Make first day of the week configurable
- Support ledger strict mode
- Add user login support, go to `User Accounts` section in configuration page to enable it
- Show notes associated with a transaction/posting
- Bug fixes

### 0.6.0 (2023-12-09)

- Add individual account balance on goals page
- Add [keyboard shortcuts](https://nextxm.github.io/paisa/reference/editor/) to format/save file on editor page
- Add ability to search posting/transaction by note
- Add option to reverse the order of generated transactions on import page
- Add option to clear price cache
- Bug fixes

### 0.5.9 (2023-11-26)

- Improve postings page
- Add income statement page (Cash Flow > Income Statement)
- Bug fixes

### 0.5.8 (2023-11-18)

- Add ability to specify rate, target date or monthly contribution to
  [savings goal](https://nextxm.github.io/paisa/reference/goals/savings/)
- Improve price page
- Bug fixes

### 0.5.7 (2023-11-11)

- Add [goals](https://nextxm.github.io/paisa/reference/goals)
- Remove retirement page (available under goals)
- Bug fixes

#### Breaking Changes :rotating_light:

Retirement page has been moved under goals. If you have used
retirement, you need to setup a new [retirement goal](https://nextxm.github.io/paisa/reference/goals)

### 0.5.6 (2023-11-04)

- Add support for Income:CapitalGains
- Add option to control display precision
- Add new price provider for gold and silver (IBJA India)
- Add option to disable budget rollover
- Bug fixes

### 0.5.5 (2023-10-07)

- Support account icon customization
- Add beancount ledger client support

### 0.5.4 (2023-10-07)

- Add calendar view to recurring page
- Support [recurring period](https://nextxm.github.io/paisa/reference/recurring/#period) configuration
- Support European number format
- Bug fixes

### 0.5.3 (2023-09-30)

- Add Docker Image
- Add Linux Application (deb package)
- Move import templates to configuration file
- Bug fixes

#### Breaking Changes :rotating_light:

User's custom import templates used to be stored in Database, which is
a bad idea in hindsight. It's being moved to the configuration
file. With this change, all the data in paisa.db would be transient
and can be deleted and re created from the journal and configuration
files without any data loss.

If you have custom template, take a backup before you upgrade and add
it again via new version. If you have already upgraded, you can still
get the data directly from the db file using the following query
`sqlite3 paisa.db "select * from templates";`

### 0.5.2 (2023-09-22)

- Add Desktop app
- Support password protected PDF on import page
- Bug fixes

#### Breaking Changes :rotating_light:

- The structure of price code configuration has been updated to make
  it easier to add more price provider in the future. In addition to
  the code, the provider name also has to be added. Refer the
  [config](https://nextxm.github.io/paisa/reference/config/) documentation for more details

```diff
     type: mutualfund
-    code: 122639
+    price:
+      provider: in-mfapi
+      code: 122639
     harvest: 365
```

### 0.5.0 (2023-09-16)

- Add config page
- Embed ledger binary inside paisa
- Bug fixes

### 0.4.9 (2023-09-09)

- Add [search query](https://nextxm.github.io/paisa/reference/bulk-edit/#search) support in transaction page
- Spends at child accounts level would be included in the budget of
  parent account.
- Fix the windows build, which was broken by the recent changes to
  ledger import
- Bug fixes

### 0.4.8 (2023-09-01)

- Add budget
- Add hierarchial cash flow
- Switch from float64 to decimal
- Bug fixes

### 0.4.7 (2023-08-19)

- Add dark mode
- Add bulk transaction editor
