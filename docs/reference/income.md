---
description: "Track salary, passive income, dividends, interest, distributions, and trailing yields in Paisa"
---

# Income

The **Income** views track your earnings over time and separate passive investment payouts (dividends, interest, and distributions) from earned income.

## Income Timeline

Tab: **Cash Flow → Income Timeline** (`/cash-flow?tab=income`)

The **Income Timeline** tab shows:

- **Summary KPIs**: **Gross Income**, **Net Tax** (`Expenses:Tax:*`), and **TTM Investment Income** (trailing 12 months).
- **Monthly Income Timeline**: Interactive bar chart across all `Income:*` accounts with range selectors (`1Y`, `3Y`, `5Y`, `10Y`, `All`) and hover tooltips.
- **Financial Year Income Timeline**: Side-by-side yearly totals for total income, net income (after taxes), and net taxes.

## Investment Income

Tab: **Wealth → Inv. Income** (`/wealth?tab=income`)

The **Investment Income** tab (backed by `GET /api/income/investment`) analyzes passive returns by holding and income category:

- **Financial Year Picker**: View trailing 12-month (TTM) metrics as of the current date or the end of a historical financial year.
- **KPI Strip**: Displays **TTM Investment Income**, **Dividend (TTM)**, **Interest (TTM)**, and **Distribution (TTM)**.
- **Per-Holding Breakdown Table**: Lists each holding and payout type along with **Total Income**, **TTM Income**, **Current Balance**, **TTM Yield** (`TTM Income / Current Balance`), and yearly income history.
- **Monthly Timeline**: Visualizes investment income payouts over time.

A compact **Investment Income (TTM)** widget (showing **TTM Dividend** and **TTM Interest**) is also available on the [Dashboard](./dashboard.md).

## Account Naming Conventions

Paisa classifies investment income automatically from standard account prefixes (see [Accounts](./accounts.md)):

- `Income:Dividend:*` — stock and fund dividends
- `Income:Interest:*` — savings, fixed deposit, EPF, or bond interest
- `Income:Distribution:*` or `Income:Distributions:*` — REIT/fund distributions

Investment income also feeds into **Wealth → Investments** (`/wealth?tab=investments`) to compute **Income Received**, **Total Return** (`Price Appreciation + Income Received`), and per-account **TTM Yield**.
