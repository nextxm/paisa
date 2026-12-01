---
description: "Comprehensive financial planning in Paisa: Financial DNA profiling, Monte Carlo life projections, milestone life goals, what-if scenario testing, and tax-aware drawdown strategies"
---

# Financial Planning & Life Projections

Paisa features a **Planning** workspace (`/planning`) that turns your historical double-entry accounting records into deterministic projections, stochastic Monte Carlo life simulations, life-goal tracking, scenario stress-testing, and tax-aware drawdown strategies.

The Planning workspace contains five tabs (with **Tax** shown when `default_currency` is `INR`):

1. **Projection** (`/planning?tab=projection`) — Unified **Simple** (Conservative, Expected, Optimistic) and **Monte Carlo** projection workspace with Financial DNA calibration, FIRE Year drawdown, Real CAGR / Actual Return toggle, life-goal outflow integration, and year-by-year breakdown tables.
2. **Goals** (`/planning?tab=goals`) — Config-backed Retirement & Savings goal trackers (see [Goals](./goals/index.md)) alongside an interactive **Milestone & Recurring Life Goals** editor (`goals.life[]`).
3. **What-If** (`/planning?tab=whatif`) — Comparative Monte Carlo stress testing against your baseline plan.
4. **Drawdown** (`/planning?tab=drawdown`) — Priority-bucketed withdrawal ordering and capital-gains tax optimization over FIFO lots.
5. **Tax** (`/planning?tab=tax`, when `default_currency` is `INR`) — **Tax Harvesting**, **Capital Gains**, and **Schedule AL** (see [Tax](./tax/index.md)).

---

## 1. Projection (Simple & Monte Carlo)

Tab: **Planning → Projection** (`/planning?tab=projection`)

Use the **Simple / Monte Carlo** toggle in the tab header to switch between deterministic multi-curve projections and stochastic Monte Carlo simulations (`POST /api/projection/simulate`):

### Financial DNA Calibration

Paisa extracts your **Financial DNA** (`GET /api/projection/dna`) from historical ledger data (annual income & growth rate, trailing living expenses excluding `Expenses:Tax`, savings rate, monthly contribution, and historical return/volatility $\sigma$). Expand **Your Financial DNA** and click **Apply to Sliders** (or **Calibrate**) to populate the projection levers from your ledger history. A trailing 12-month ledger baseline strip summarizes your historical baseline.

### Core Levers & Assumptions

- **Horizon (Years)**: Projection window (`1` to `40+` years).
- **Monthly Contribution**: Ongoing monthly savings additions (clamped to $\ge 0$ when initializing from negative baselines).
- **Monthly Expenses**: Living expenses baseline used to compute **Target Corpus** (`Annual Expenses / (SWR / 100)`).
- **FIRE Year** *(Simple mode)*: Year after which monthly contributions stop and **Living Withdrawn** (yearly expenses) begins drawing down from the portfolio.
- **Expected Return (%)** & **Real CAGR / Actual Return** *(Simple mode)*: Toggle between **Real CAGR** (inflation-adjusted today's money) and **Actual Return** (nominal returns with expenses and life goals growing at the configured inflation rate).
- **Assumptions** *(collapsible)*: Configure **SWR (%)**, **Inflation Rate (%)**, **CAGR Spread (%)**, and **Volatility (%)** / **Iterations** (`Monte Carlo` mode, cached in memory and invalidated on sync).

### Year-by-Year Table, Life Goals & CSV Export

- Configured `goals.life[]` milestone and recurring outflows are automatically factored into Simple-mode projections alongside yearly expenses.
- The **Year-by-Year Projection** table displays **Year**, **Starting**, **Contribution**, **Return**, **Yearly Expenses**, **Living Withdrawn**, **Goal Expenses**, **Ending**, and **FIRE** status, with an **Export CSV** button.
- In **Monte Carlo** mode, the fan chart plots **P10**, **P25**, **P50 (Median)**, **P75**, and **P90** percentile bands alongside configured goal markers and funding probabilities.

---

## 2. Milestone & Recurring Life Goals

Tab: **Planning → Goals** (`/planning?tab=goals`)

On the **Goals** tab, you can track Retirement & Savings goals and add, edit, reorder, or remove life goals stored under `goals.life[]` in `paisa.yaml`:

- **Goal Types** (two supported types):
  - **`milestone`**: One-time lump-sum outflow requiring **Target Amount** (in today's money) and **Target Month/Year** (`YYYY-MM`).
  - **`recurring`**: Repeated outflow requiring **Start Month/Year** (`YYYY-MM`), **End Month/Year** (`YYYY-MM`), **Frequency** (`monthly`, `quarterly`, or `yearly`), and **Amount Per Occurrence** (`monthly_allocation`).
- **Additional Parameters**: **Name**, **Icon**, optional per-goal **Inflation %** override (defaults to the global inflation rate), **Priority** (list order), and **Funded By** accounts.

```yaml
goals:
  life:
    - name: House Down Payment
      icon: mdi:home
      type: milestone
      target_amount: 2000000
      target_date: "2029-06"
      priority: 2
      funded_by:
        - Assets:Debt:*
    - name: College Tuition
      icon: mdi:school
      type: recurring
      start_date: "2032-06"
      end_date: "2036-05"
      frequency: yearly
      inflation_rate: 8
      priority: 1
      monthly_allocation: 400000
      funded_by:
        - Assets:Equity:*
```

---

## 3. What-If Scenario Stress Testing

Tab: **Planning → What-If** (`/planning?tab=whatif`, backed by `POST /api/projection/whatif`)

The **What-If** tab runs your baseline plan side-by-side against up to **five** alternate scenarios using the same goal-aware Monte Carlo engine.

- **Prebuilt Templates**: **Increase SIP (+10k)**, **Job Loss / Pause**, and custom scenarios.
- **Summary Cards & Overlay Chart**: Displays **Baseline FIRE (%)**, **Target Corpus**, **Median FIRE Year** (`fire_year_p50`), and **Active Goals**, alongside interactive scenario toggles overlaid on the Baseline fan chart and a comparison table.

---

## 4. Tax-Aware Drawdown Strategy

Tab: **Planning → Drawdown** (`/planning?tab=drawdown`, backed by `POST /api/projection/drawdown`)

The **Drawdown** tab ranks which asset lots to liquidate first to meet a target withdrawal amount while minimizing estimated capital gains tax.

Only asset accounts holding commodities configured with a supported `tax_category` (`equity`, `equity65`, `equity35`, `debt`, `unlisted_equity`) appear in the eligible assets pool.

### Priority Buckets, Drag-and-Drop & Auto-Grouping

- **Strategy Buckets**: Order priority buckets (`Priority 1`, `Priority 2`, …). Each bucket supports:
  - **Explicit Assigned Assets**: Drag asset chips from **Unassigned Assets** directly into buckets (or click **Clear** to revert to rule matching).
  - **Account Glob**: Pattern filter such as `Assets:Equity:*` (used when explicit accounts are not set on the bucket).
  - **Match Tax Category**: Filter lots matching a specific commodity tax category.
  - **Apply Tax As** (`override_tax_category`): Override how matched lots in this bucket are taxed during drawdown analysis without changing global `paisa.yaml` commodity definitions.
  - **Min Holding Period (Months)**: Require lots to meet a minimum age before becoming eligible for the bucket.
- **One-Click Auto-Group**: Seed buckets automatically with live bucket-count previews via **Auto-group: Account Family**, **Auto-group: Tax Category**, or **Auto-group: Current Rules**.

### Lot Selection & Projection Impact

For a target withdrawal amount:

1. Paisa inspects open FIFO lots across eligible asset accounts and evaluates buckets in priority order.
2. Within each bucket, eligible lots are sorted by lowest effective tax rate, then lowest total tax amount, then longest holding duration.
3. Withdrawals cascade from higher-priority buckets into subsequent buckets until the requested amount is covered (reporting any uncovered shortfall if insufficient eligible lots exist).
4. The UI shows covered vs. uncovered amounts, total estimated tax, post-tax net proceeds, optional Monte Carlo **Projection Impact**, and per-lot sale recommendations (units, purchase date, holding days, tax breakdown, and effective rate).

## Related Guides

- [Goals (Retirement & Savings)](./goals/index.md)
- [Tax Harvesting, Capital Gains & Schedule AL](./tax/index.md) *(INR journals)*
