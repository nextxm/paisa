---
description: "Track and analyze spending across Monthly Expenses, Yearly Expenses, Spending Heatmap, MoM, YoY, and Expense Breakdown in Paisa"
---

# Expenses

Paisa provides multiple dedicated views under **Cash Flow → Expenses** (`/cash-flow?tab=expenses`) to track day-to-day spending, spot seasonality, compare month-over-month and year-over-year changes, and trace where outflows go.

Switch between the three sub-views using the **Breakdown**, **Heatmap**, and **MoM / YoY** toggle in the tab header.

## Breakdown (Monthly & Yearly)

View: **Cash Flow → Expenses → Breakdown** (`/cash-flow?tab=expenses`)

The **Breakdown** view combines summary metrics, interactive visualizations, spending trends, and the transaction list for the selected month:

- **Month Selector & KPIs**: Select any month on the **Total Spent** card to inspect **Total Spent** and category-level totals.
- **Daily Expense Calendar & Category Breakdown**: Shows daily spending totals and ranks expense categories (supports Level 1, Level 2, or All levels).
- **Spending Trends**: Compares category-level spending over time with monthly or yearly granularity.
- **Monthly Expenses Timeline**: Stacked monthly bar chart; clicking any bar selects that month across the breakdown and expense list.

`Expenses:Tax` postings are excluded from expense trend calculations so tax payments do not distort living-cost trends.

For an outflow-only Sankey focused strictly on `Expenses:*` accounts, open **Cash Flow → Money Flow** (`/cash-flow?tab=sankey`) and enable **Expenses Only**.

## Spending Heatmap & Seasonality

View: **Cash Flow → Expenses → Heatmap**

The **Heatmap** sub-view visualizes daily and seasonal spending patterns using `GET /api/expense/daily`:

- **Filters**: Choose a calendar **Year** and filter by **Category** (or **All categories**).
- **KPI Cards**: Shows **Total spend**, **Active spend days** (with average spend per calendar day), **Peak day**, and **Strongest pattern**.
- **Seasonality Charts**: Highlights **Average spend by weekday** and **Seasonality by month** across January–December.

## MoM / YoY Trends

View: **Cash Flow → Expenses → MoM / YoY**

The **MoM / YoY** diagnostic sub-view analyzes short- and medium-term spending trajectory and year-over-year comparisons:

- **Month-over-Month (MoM)**: Inspects rolling spending trajectory, **Latest Month** vs. previous month, range highlights, volatility, top movers, and MoM deltas.
- **Year-over-Year (YoY)**: Compares calendar years side-by-side (**Spending YoY**, **Income YoY**, **Category Movers**, and **Monthly Net Profile**) with CSV export.

## Related

- Track planned vs. actual monthly allocations in [Budget](./budget.md).
- Inspect full cash movements in [Cash Flow](./cash-flow.md).
