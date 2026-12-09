# Paisa Product Roadmap Tracker (2027–2028)

Live execution tracker for the [Product Roadmap](./roadmap.md) and [Architectural Implementation Plan](./design/implementation_roadmap.md).

**Status Legend:** `✅ Done` · `🚧 In Progress` · `📋 Planned` · `⏸️ Deferred`

---

## Summary Progress

| Theme | Done | Planned |
| :--- | :---: | :---: |
| **1. Plain-Text Power & Daily Workflow Parity** | 1 | 5 |
| **2. Intelligent Automation & Low-Friction Capture** | 1 | 2 |
| **3. Deeper Wealth, Tax & Multi-Entity Scale** | 0 | 4 |
| **4. Onboarding, Explainability & Companion Sync** | 0 | 3 |
| **5. Developer & Platform Architecture** | 0 | 4 |

---

## Theme 1: Plain-Text Power & Daily Workflow Parity

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **1.1** | First-Class `#tags`, `^links` & Metadata | 📋 Planned | Now | Parse & persist `#tags`, `^links`, and metadata across dialects; wire tag filters into `/api/cash_flow` & `/api/expense`. ([`implementation_roadmap.md` Step 4.5](./design/implementation_roadmap.md)) |
| **1.2** | Dialect-Safe Structured Editing & Register Drawer | 📋 Planned | Now | Make `TransactionDrawer.serializeStructured()` dialect-safe; align `QuickAddModal` keys with `AddTransactionRequest`; open drawer from account register rows. ([`implementation_roadmap.md` Step 4.6](./design/implementation_roadmap.md)) |
| **1.3** | Classic Bank Reconciliation & Inline `balance` Assertions | ✅ Done | Now | Added `GET /api/account/assertions`, `buildRegisterTimeline`, inline `balance`/`pad` pass/fail badges, `Last reconciled` date, and live `Cleared` / `Pending` / `Selected` / `Projected` / `Difference` counters in `accounts/[name]/+page.svelte`. |
| **1.4** | File-Watcher Auto-Sync & Built-In Git Versioning | 📋 Planned | Now | Optional `fsnotify` watcher on `journal_path` + included files; Git status, diff, and commit panel in `/ledger`. ([`implementation_roadmap.md` Step 4.8](./design/implementation_roadmap.md)) |
| **1.5** | Receipt & Document Attachments (`document` Directive) | 📋 Planned | Next | Parse `document` directives & `receipt:` metadata; authenticated preview + upload in `TransactionDrawer`. ([`implementation_roadmap.md` Step 4.9](./design/implementation_roadmap.md)) |
| **1.6** | Refunds, Reimbursements & Receivable Matching | 📋 Planned | Next | Track `Assets:Receivable:*` / `#reimbursable` / `^link` pairs + **Net Spend** toggle. ([`implementation_roadmap.md` Step 4.10](./design/implementation_roadmap.md)) |

---

## Theme 2: Intelligent Automation & Low-Friction Capture

> Note: Natural-language quick entry (`POST /api/parser/parse` + `QuickAddModal.svelte`) was already shipped prior to this tracker; remaining payload alignment is tracked in **1.2**.

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **2.1** | Mobile-First PWA & Quick-Capture Mode | ✅ Done | Next | Added `frontend/src/service-worker.ts` (app-shell precache, `/api/*` network-only), `Quick Capture` shortcut in `manifest.webmanifest`, `/capture` route with NLP bar + 1-tap account chips + offline `localStorage` outbox (`8a8447c9`), and mobile **More** overflow menu (`48a0de7c`). |
| **2.3** | Proactive Alerts & Digests | 📋 Planned | Next | Budget pace overrun, spending anomaly, upcoming recurring bill, stale price sync, and target price alerts + local webhook/email/ntfy dispatch. |
| **2.4** | Price History Export to Ledger Formats | 📋 Planned | Next | Export DB price/FX history to `ledger` (`P`), `hledger`, or `beancount` (`price`) directives ([Multi-Currency Prices RFC](./reference/multi-currency-prices-rfc.md)). |

---

## Theme 3: Deeper Wealth, Tax & Multi-Entity Scale

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **3.1** | Multi-Workspace Isolation | 📋 Planned | Later | Multiple workspaces in `paisa.yaml`, scoped SQLite DBs/caches, and header switcher. ([`implementation_roadmap.md` Step 3.3](./design/implementation_roadmap.md)) |
| **3.2** | Corporate Actions & Portfolio Integrity | 📋 Planned | Next / Later | Guided templates for splits, bonus issues, mergers, and ticker renames; lot-integrity checks in Doctor. |
| **3.3** | Tax-Lot Explorer & Optimization Insights | 📋 Planned | Next / Later | Unified realized/unrealized lot explorer, days-to-LTCG countdown, and FY/jurisdiction-aware presets. |
| **3.4** | Multi-Currency Cost-Basis Depth | 📋 Planned | Later | Source vs. base currency realized FX gain/loss decomposition. |

---

## Theme 4: Onboarding, Explainability & Companion Sync

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **4.1** | Guided First-Run Setup Wizard | 📋 Planned | Next | Auto-detect dialect, validate CLI/journal, create/import starter journal, and pick initial `features` toggles. |
| **4.2** | Explainable Numbers ("Show Your Work") | 📋 Planned | Later | Clickable audit drawers on XIRR, TWR, Alpha, Budget Pace, and Net Worth showing formulas, date windows, and FX rates. |
| **4.3** | Optional Encrypted Multi-Device Sync | 📋 Planned | Later | Conflict-safe Git-over-SSH / Syncthing / WebDAV or optional E2EE snapshot sync. |

---

## Theme 5: Developer & Platform Architecture

| ID | Initiative | Status | Horizon | Notes / References |
| :--- | :--- | :---: | :---: | :--- |
| **5.1** | Retire Legacy `/v1` (`src/`) UI | 📋 Planned | Now / Next | Verify parity, deprecate, and remove `src/` + `/v1` server/Docker/CI wiring. |
| **5.2** | Native Go Incremental Ledger Parser | 📋 Planned | Later | Prototype native Go parser for core Ledger/Beancount subset + trailing-line incremental reads. ([`implementation_roadmap.md` Step 3.2](./design/implementation_roadmap.md)) |
| **5.3** | Typed API Consolidation (Connect-RPC or OpenAPI) | 📋 Planned | Later | Expand Connect-RPC or generate OpenAPI + TS client types from Go handlers. ([`implementation_roadmap.md` Step 3.1](./design/implementation_roadmap.md)) |
| **5.4** | Scoped API Keys & Webhooks | 📋 Planned | Later | Scoped personal API keys, local webhooks (`sync.completed`, `sync.failed`), and provider plugin contracts. |

---

## Unplanned / Quality-of-Life Improvements Shipped Alongside Tracker

- **Account-filtered running balances & credit-first same-date ordering (`4487e2c7`, `c998ecda`):** Pagination-safe actual-currency `running_balances` / `running_balance_by_commodity` on `GET /api/transaction` and `/transactions` (Transactions & Postings views).
- **Closed account detection & "Include closed" toggle (`a8299a1f`, `1460b64b`):** Detect Beancount `close`, Ledger `; closed ... on ...`, and `inactive` config, filter out by default, and expose `<IncludeClosedToggle />` on Wealth and Transactions.
- **Journal Editor layout polish (`b62f88e8`):** Collapsed folders by default (root level only) and `20% / 50% / 30%` 3-pane split.
- **Dashboard Cash Flow month labels (`3f5f8812`):** Replaced `"Last Month In/Out"` with actual month (`MMM YYYY In/Out`).
