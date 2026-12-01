---
description: "Overview of the Paisa dashboard, its customizable widgets, presets, and quick navigation tools"
---

# Dashboard

The **Dashboard** (`/`) is the landing page of Paisa. It provides an at-a-glance overview of your financial health through a customizable two-column collection of widgets.

When you launch Paisa with an empty journal, the Dashboard displays a first-run guide with a **Setup Demo** button that loads a sample journal and configuration so you can explore every view immediately.

## Dashboard Widgets

All nine built-in widgets can be reordered, toggled on or off, and customized:

### Left Column (Default)

- **Net Worth** *(visible by default)*: Displays total **Net worth**, **Net Investment**, unrealized **Gain / Loss**, and overall **XIRR** (links to [Wealth Overview](./assets.md#net-worth-history)).
- **Checking Balances** *(visible by default)*: Shows current balances for accounts matching `checking_accounts` in `paisa.yaml` (default `Assets:Checking`).
- **Investment Income (TTM)** *(visible by default)*: Displays trailing 12-month (**TTM Dividend** and **TTM Interest**) figures (links to [Investment Income](./income.md#investment-income)).
- **Cash Flow** *(visible by default)*: Renders a 3-month income vs. expense bar chart in your default currency (links to [Cash Flow](./cash-flow.md)).
- **Budget** *(optional, off by default)*: Displays compact progress bars for the current month's budget accounts (links to [Budget](./budget.md)).
- **Goals** *(optional, off by default)*: Lists configured retirement and savings goals (links to [Goals](./goals/index.md)).

### Right Column (Default)

- **Monthly Expenses** *(visible by default)*: Shows total expenses for the selected month along with an interactive **3-month switcher** and a category breakdown bar chart (links to [Monthly Expenses](./expenses.md#monthly-expenses)).
- **Recurring** *(optional, off by default)*: Displays upcoming and due recurring bill cards (links to [Recurring](./recurring.md)).
- **Recent Transactions** *(visible by default)*: Displays compact cards for your latest journal transactions (links to [Transactions](./bulk-edit.md)).

The backing `GET /api/transaction` endpoint also supports optional `limit` (up to `500`), `offset`, `q`, `account`, `commodity`, `amount_min`, `amount_max`, `date_from`, and `date_to` query parameters.

## Customizing the Dashboard

Click the **Customize** button at the top right of the Dashboard to open the layout editor:

- **Visibility Toggles**: Toggle any of the 9 widgets on or off.
- **Drag-and-Drop Reordering**: Drag widgets within or between the Left and Right columns to change their display order, or click **Reset** to restore defaults.
- **Persistence**: Preferences are saved automatically in browser storage (`localStorage` keys `paisa-v2-dashboard-widgets` and `paisa-v2-dashboard-layout`).

## Account Drill-Down

Clicking on any account balance card on the Dashboard (such as in **Checking Balances**) opens `/accounts/[name]`, displaying a filtered transaction history, net flow summary, and any saved account note for that account and its sub-accounts. See [Accounts](./accounts.md#account-level-transaction-history) for details.

## Global Navigation & Top Action Bar

Across the Dashboard and every page, the top horizontal navigation bar provides quick access to all workspaces and productivity tools:

- **Workspaces**: **Dashboard** (`/`), **Transactions** (`/transactions`), **Cash Flow** (`/cash-flow`), **Wealth** (`/wealth`), **Planning** (`/planning`), **Ledger** (`/ledger`), **Market Data** (`/market-data`), and **Settings** (`/settings`). *(The legacy v1 interface remains accessible under `/v1`.)*
- **Command Palette (++ctrl+k++ / ++cmd+k++)**: Search and jump to any workspace, sub-tab, or account.
- **Quick Add (++ctrl+shift+a++ / `+ Quick Add`)**: Create transactions manually or via [Natural Language Quick Add](./parser.md).
- **Sync Controls & Background Jobs**: Trigger **Sync Journal**, **Sync Prices**, or **Sync Portfolios** from the sync menu, and inspect live progress or clear completed jobs in the background jobs panel. See [Data Synchronization](./sync.md).
- **Theme & Privacy Mode**: Switch between light and dark themes or click the eye icon to obscure monetary figures on screen.

## Forward Projections

For FIRE target corpus, years to FIRE, and multi-scenario compounding projections, see [Financial Planning & Life Projections](./planning.md).
