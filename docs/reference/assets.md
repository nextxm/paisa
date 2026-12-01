---
description: "Managing and analyzing your net worth, balances, investments, gains, and projections in Paisa"
---

# Assets & Net Worth

The **Wealth** workspace (`/wealth`) provides tools to inspect net worth history and FX impact, asset balances, investment performance, target/rebalance your portfolio, unwrap mutual fund holdings, and track debt & credit cards.

## Net Worth Overview

Tab: **Wealth → Overview** (`/wealth?tab=overview`)

Tracks your portfolio valuation over time with multi-currency attribution and optional range selection (`1Y`, `3Y`, `5Y`, `10Y`, `All`):

- **Summary Metrics**: Displays **Net worth**, **Net Investment**, **Gain / Loss**, **Contribution**, **Investment Return**, **FX Impact**, and overall **XIRR**.
- **FX Impact Decomposition**: Separates cumulative foreign-exchange movements from local investment returns for holdings denominated in non-default currencies, with an FX impact overlay toggle on the chart.
- **Report Currency**: Re-value the timeline in another configured currency.

## Asset Balances

Tab: **Wealth → Assets** (`/wealth?tab=assets`)

The **Assets** tab provides a complete breakdown of your asset accounts, units, average cost, market prices, and current valuations:

- **View as of**: Pick any historical date (`as_of_date`) to inspect balances as of the end of that day.
- **Report Currency**: Switch between your default currency and other configured currencies when multiple currencies exist.
- **Flat Accounts**: Toggle between the hierarchical rollup tree and a flat list of accounts.
- **Filter Inactive & Filter 0**: Hide accounts marked inactive (`inactive_accounts` / `accounts[].inactive`) or zero-balance accounts.
- **Exports**: Export the current view (respecting hierarchy vs. flat mode) to **CSV** or **Excel**.

## Investments & Performance (XIRR)

Tab: **Wealth → Investments** (`/wealth?tab=investments`)

Calculates **Internal Rate of Return (XIRR)**, total investment, unrealized/realized price appreciation, and total return using historical market prices across currencies.

The gain breakdown table also integrates passive payouts from [Investment Income](./income.md#investment-income) (`Income:Dividend:*`, `Income:Interest:*`, `Income:Distribution:*`), showing per-account:

- **Price Appreciation**
- **Income Received**
- **Total Return** (`Price Appreciation + Income Received`)
- **TTM Yield** (trailing 12-month yield)

Click any account row to inspect its detailed timeline and breakdown.

## Target Asset Allocation & Rebalancing

Tab: **Wealth → Allocation** (`/wealth?tab=allocation`)

Configure target weights, drift bands, and calculate cash deployment or full buy/sell rebalance plans, plus inspect currency exposure. See [Target Asset Allocation & Rebalancing](./allocation-targets.md).

## Underlying Portfolio

Tab: **Wealth → Portfolio** (`/wealth?tab=portfolio`)

Unwraps commodity containers (such as mutual funds) and categorizes underlying securities by type, industry, and credit rating. See [Underlying Portfolio](./analysis.md) for details.

## Projection (FIRE)

Tab: **Planning → Projection** (`/planning?tab=projection`)

The **Projection** tab maps out your long-term net worth trajectory and calculates key Financial Independence, Retire Early (FIRE) metrics. It supports both deterministic **Simple** projections (Conservative, Expected, and Optimistic) and stochastic **Monte Carlo** simulations. See [Financial Planning & Life Projections](./planning.md) for full details.

### Key Metrics & Calculations

#### 1. Target Corpus (FIRE Number)
The **Target Corpus** is the total asset valuation required to sustain your current living expenses indefinitely, computed using the Safe Withdrawal Rate (SWR):

$$\text{Target Corpus} = \frac{\text{Annual Expenses}}{\text{SWR} / 100}$$

* **Annual Expenses**: Derived from the cost sum of all transaction postings matching the `Expenses:*` prefix (excluding `Expenses:Tax` so tax liabilities do not distort long-term sustainable living costs) over the trailing 12 months (TTM), annualized proportionally across active months:
  $$\text{Annual Expenses} = \frac{\text{Total Expenses in TTM}}{\text{Active Months}} \times 12$$
  * *Active Months* is the number of months between the earliest expense posting within the TTM window and the current month (clamped to `[1, 12]`).
* **SWR (Safe Withdrawal Rate)**: The withdrawal rate percentage (defaults to **4.0%**, representing the 25x expenses rule), adjustable in the UI via slider or numeric input.

#### 2. Years to FIRE
The estimated time (in years) until your projected net worth in the **Expected** scenario meets or exceeds your **Target Corpus**:

$$\text{Years to FIRE} = \frac{\text{Months to Target}}{12}$$

If the target is not crossed within the selected projection window (default: 15 years), the UI displays `"Not in projection window"`.

#### 3. FIRE Progress
Your current progress toward achieving financial independence:

$$\text{FIRE Progress} = \min\left(100\%,\, \frac{\text{Current Net Worth}}{\text{Target Corpus}} \times 100\%\right)$$

### Net Worth Projection Engine & Interactive Controls

Paisa models three deterministic compounding curves (defaults: **6.0% Conservative**, **9.0% Expected**, **12.0% Optimistic** CAGR) over your chosen timeframe (`1–40` via slider, or arbitrary precision values via the numeric input field next to every control):

$$\text{Balance}_i = \text{Balance}_{i-1} \times (1 + r) + \text{Monthly Contribution}, \quad r = (1 + \text{CAGR})^{1/12} - 1$$

The **Your Financial DNA** panel automatically extracts your historical **Annual Income**, **Annual Expenses**, **Savings Rate**, and **Historical Return / Volatility**, and lets you click **Apply to Sliders** to calibrate the projection controls from your ledger history.

### Year-by-Year Projection Breakdown

Below the chart, Paisa renders expandable year-by-year scenario tables for Conservative, Expected, and Optimistic trajectories, each with an **Export CSV** button:

| Year | Starting Corpus | Annual Contribution | Return | Ending Corpus | Inflated Expenses |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | $C_0$ | $12 \times \text{PMT}$ | $\sum \text{monthly return}$ | $C_1$ | $E_0$ |
| 2 | $C_1$ | $12 \times \text{PMT}$ | $\sum \text{monthly return}$ | $C_2$ | $E_0 \times (1 + \text{inf})^{1}$ |
| 3 | $C_2$ | $12 \times \text{PMT}$ | $\sum \text{monthly return}$ | $C_3$ | $E_0 \times (1 + \text{inf})^{2}$ |

The projection curve compounds your starting corpus with ongoing monthly contributions without subtracting annual expenses; **Inflated Expenses** shows your inflation-adjusted annual cost of living and FIRE benchmark alongside each year.

### Deriving Historical Inputs

Paisa analyzes your last 12 months of journal history to pre-populate projection defaults (`GET /api/networth/projection`):

1. **Current Net Worth**: Valuation sum of postings in `Assets:*` (excluding checking accounts), `Income:CapitalGains:*`, and `Liabilities:*` up to today with historical market prices applied.
2. **Net Investment**: Cost sum of postings to `Assets:*`, excluding checking accounts and liability-linked transactions (non-cash adjustments such as stock splits are filtered out).
3. **Monthly Contribution**: Computed from your **Net Income** (`Income:*`) and **Savings Rate** ($\text{Net Investment} / \text{Net Income}$), falling back to $\text{Net Investment} / \text{Active Months}$ if net income is zero or negative.
