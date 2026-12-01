---
description: "Understanding Monthly Cash Flow, Yearly Cash Flow, Income Statement, and Money Flow (Sankey) in Paisa"
---

# Cash Flow

The **Cash Flow** workspace (`/cash-flow`) provides a comprehensive view of your inflows, outflows, taxes, and net savings over time, helping you monitor your savings rate and trace how money moves across your accounts.

## Cash Flow (Monthly & Yearly)

Tab: **Cash Flow** (`/cash-flow?tab=cashflow`)

The **Cash Flow** tab combines an interactive timeline with a currency-accurate period breakdown:

- **Granularity Toggle**: Switch between **Monthly** and **Yearly** views, and adjust the trailing window (`12`, `24`, `36` months, or `All`).
- **Cash Flow Chart**: Compares Income, Expenses, Investment/Net Cashflow, and Checking Balance over time.
- **Monthly Breakdown**: Use the **Month Picker** to inspect any month. Summary cards display **Income**, **Expenses**, **Taxes**, and **Net Flow** using original ledger quantities broken down by native currency (avoiding mark-to-market distortion in multi-currency setups).
- **Inflows & Outflows Tables**: Lists per-account Income, Liabilities Inflow, Expenses, and Taxes alongside a **Monthly Net Flow** summary footer.

## Income Statement

Tab: **Income Statement** (`/cash-flow?tab=statement`)

The **Income Statement** tab provides a financial-year breakdown of revenues, expenses, taxes, and net change. It accounts for liabilities and computes starting and ending net worth directly from the balance sheet (assets at market value plus liabilities at book value), mirroring the [Net Worth](./assets.md#net-worth-history) calculation so liability-funded transactions and foreign-currency mark-to-market movements reconcile cleanly.

## Money Flow (Sankey)

Tab: **Money Flow** (`/cash-flow?tab=sankey`)

**Money Flow** visualizes end-to-end money paths across Income, Assets, Liabilities, and Expenses for a selected period:

- **Period Selector**: Switch between **Month**, **Quarter**, **Year**, or custom date ranges.
- **Account Depth & Expense-Only Filtering**: Collapse sub-accounts to a chosen depth or toggle **Expenses Only** to focus strictly on `Expenses:*` outflows.
- **FX Warnings**: Alerts you if any multi-currency flows cannot be converted due to missing exchange rates.

## Related Tabs & Views

- [Expenses](./expenses.md) (`/cash-flow?tab=expenses`) — Monthly/Yearly Expenses Breakdown, Spending Heatmap, and MoM / YoY diagnostics.
- [Income](./income.md) (`/cash-flow?tab=income` & `/wealth?tab=income`) — Income Timeline and TTM Investment Income (dividends, interest, distributions).
- [Budget](./budget.md) (`/cash-flow?tab=budget`) — Monthly envelope budgeting tracker.
- [Recurring](./recurring.md) (`/cash-flow?tab=recurring`) — Upcoming recurring bills and scheduled transactions.
- [Dashboard](./dashboard.md) — 3-month Cash Flow overview widget.
