<script lang="ts">
  import dayjs from "dayjs";
  import { formatMoney } from "$lib/api";
  import BarTrendChart, { type MonthlyBarPoint } from "$lib/components/BarTrendChart.svelte";

  export interface CashFlowRowItem {
    date: string;
    income: number;
    expenses: number;
    investment: number;
    tax: number;
    liabilities: number;
    balance: number;
  }

  export interface BreakdownRowItem {
    account: string;
    quantity: number;
    commodity: string;
  }

  let {
    cfGranularity,
    avgIncome,
    avgExpenses,
    avgSavingsRate,
    totalIncome,
    totalExpenses,
    totalInvestments,
    totalNetSavings,
    chartPoints,
    activeFlowRows,
    availableMonths,
    selectedMonth = $bindable(""),
    breakdownLevel = $bindable<1 | 2 | "all">(1),
    monthlyNetByCurrency,
    monthlyBreakdown,
    sumByCommodity
  }: {
    cfGranularity: "monthly" | "yearly";
    avgIncome: number;
    avgExpenses: number;
    avgSavingsRate: number;
    totalIncome: number;
    totalExpenses: number;
    totalInvestments: number;
    totalNetSavings: number;
    chartPoints: MonthlyBarPoint[];
    activeFlowRows: CashFlowRowItem[];
    availableMonths: string[];
    selectedMonth?: string;
    breakdownLevel?: 1 | 2 | "all";
    monthlyNetByCurrency: Array<{ commodity: string; amount: number }>;
    monthlyBreakdown: {
      incomes: BreakdownRowItem[];
      expenses: BreakdownRowItem[];
      investments: BreakdownRowItem[];
      taxes: BreakdownRowItem[];
      liabilities: BreakdownRowItem[];
    };
    sumByCommodity: (rows: BreakdownRowItem[]) => Array<{ commodity: string; amount: number }>;
  } = $props();
</script>

<div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Avg {cfGranularity === "yearly" ? "Yearly" : "Monthly"} Income
    </div>
    <div class="text-2xl font-bold tracking-tight tabular-nums text-[var(--gain)] mt-1.5">
      {formatMoney(avgIncome)}
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Avg {cfGranularity === "yearly" ? "Yearly" : "Monthly"} Expenses
    </div>
    <div class="text-2xl font-bold tracking-tight tabular-nums text-[var(--loss)] mt-1.5">
      {formatMoney(avgExpenses)}
    </div>
  </div>
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] border-l-2 border-l-[var(--accent)] p-4"
  >
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Avg Savings Rate
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2.5 py-0.5 rounded-md text-xl font-bold tracking-tight tabular-nums {avgSavingsRate >=
        0
          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {avgSavingsRate > 0 ? "+" : ""}{avgSavingsRate.toFixed(1)}%
      </span>
    </div>
  </div>
</div>

<!-- Period Cash Flow Summary -->
<div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Total Income
    </div>
    <div class="text-lg font-semibold tabular-nums text-[var(--gain)] mt-1.5">
      {formatMoney(totalIncome)}
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Total Expenses
    </div>
    <div class="text-lg font-semibold tabular-nums text-[var(--loss)] mt-1.5">
      {formatMoney(totalExpenses)}
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Total Invested
    </div>
    <div class="text-lg font-semibold tabular-nums mt-1.5">
      {formatMoney(totalInvestments)}
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Net Cash Flow
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2 py-0.5 rounded-md text-base font-semibold tabular-nums {totalNetSavings >=
        0
          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {totalNetSavings > 0 ? "+" : ""}{formatMoney(totalNetSavings)}
      </span>
    </div>
  </div>
</div>

<div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
  <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]">
    <span class="font-semibold uppercase tracking-wider">Cash Flow Trend</span>
    <div class="flex flex-wrap items-center gap-4">
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--gain)] inline-block"></span>
        Income
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--loss)] inline-block"></span>
        Expenses
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--accent)] inline-block"></span>
        Investments
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--warning)] inline-block"></span>
        Liabilities
      </span>
    </div>
  </div>
  <BarTrendChart data={chartPoints} granularity={cfGranularity} />
</div>

<!-- Monthly Breakdown by Category -->
<div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h3 class="text-sm font-semibold">
        Monthly Breakdown ({selectedMonth ? dayjs(`${selectedMonth}-01`).format("MMMM YYYY") : "—"})
      </h3>
      <p class="text-xs text-[var(--muted)]">
        Income, Expenses, Investments, Taxes, and Liabilities for the selected month
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2 text-xs">
      {#if availableMonths.length > 0}
        <select
          bind:value={selectedMonth}
          class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
        >
          {#each availableMonths as m}
            <option value={m}>{dayjs(`${m}-01`).format("MMM YYYY")}</option>
          {/each}
        </select>
      {/if}
      <div
        class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5"
      >
        {#each [{ v: 1, l: "Level 1" }, { v: 2, l: "Level 2" }, { v: "all", l: "All" }] as opt}
          <button
            type="button"
            onclick={() => (breakdownLevel = opt.v as 1 | 2 | "all")}
            class="px-2.5 py-1 rounded-md cursor-pointer {breakdownLevel === opt.v
              ? 'bg-[var(--surface)] font-semibold'
              : 'text-[var(--muted)]'}"
          >
            {opt.l}
          </button>
        {/each}
      </div>
    </div>
  </div>

  {#if monthlyNetByCurrency.length > 0}
    <div
      class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/60 px-4 py-3 flex flex-wrap items-center justify-between gap-3"
    >
      <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        Monthly Net Flow (Income − Expenses − Taxes)
      </span>
      <div class="flex flex-wrap items-center gap-4 text-sm font-semibold tabular-nums">
        {#each monthlyNetByCurrency as n}
          <span class={n.amount >= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
            {formatMoney(n.amount, n.commodity)}
          </span>
        {/each}
      </div>
    </div>
  {/if}

  <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
    {#each [{ title: "Income", rows: monthlyBreakdown.incomes, color: "text-[var(--gain)]" }, { title: "Expenses", rows: monthlyBreakdown.expenses, color: "text-[var(--loss)]" }, { title: "Investments", rows: monthlyBreakdown.investments, color: "text-[var(--accent)]" }, { title: "Taxes", rows: monthlyBreakdown.taxes, color: "text-[var(--warning)]" }, { title: "Liabilities", rows: monthlyBreakdown.liabilities, color: "text-[var(--muted)]" }] as sec}
      {#if sec.rows.length > 0}
        {@const secTotals = sumByCommodity(sec.rows)}
        <div
          class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-4 space-y-2.5"
        >
          <div class="flex items-center justify-between gap-2 border-b border-[var(--border)] pb-2">
            <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              {sec.title}
            </span>
            <div class="text-right text-sm font-semibold tabular-nums {sec.color}">
              {#each secTotals as st}
                <div>{formatMoney(st.amount, st.commodity)}</div>
              {/each}
            </div>
          </div>
          <div class="divide-y divide-[var(--border)]/60 text-xs tabular-nums">
            {#each sec.rows as r}
              <div class="py-1.5 flex justify-between gap-2">
                <span class="truncate">{r.account}</span>
                <span class="font-medium shrink-0">
                  {formatMoney(r.quantity, r.commodity)}
                </span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    {/each}
  </div>
</div>

<div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
  <div class="px-5 py-3.5 border-b border-[var(--border)]">
    <h3 class="text-sm font-semibold">
      {cfGranularity === "yearly" ? "Yearly Cash Flow Summary" : "Monthly Cash Flow Summary"}
    </h3>
    <p class="text-xs text-[var(--muted)]">
      Period-by-period income, expenses, investments, and net cash flow
    </p>
  </div>
  <div class="overflow-x-auto">
    <table class="w-full text-sm text-left">
      <thead
        class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
      >
        <tr>
          <th class="py-2.5 px-4 font-medium">Period</th>
          <th class="py-2.5 px-4 text-right font-medium">Income</th>
          <th class="py-2.5 px-4 text-right font-medium">Expenses</th>
          <th class="py-2.5 px-4 text-right font-medium">Investments</th>
          <th class="py-2.5 px-4 text-right font-medium">Net</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[var(--border)] tabular-nums">
        {#each [...activeFlowRows].reverse() as row}
          {@const net = row.income - row.expenses - row.tax}
          <tr class="hover:bg-[var(--surface-elevated)]/50">
            <td class="py-2.5 px-4 font-medium">
              {cfGranularity === "yearly"
                ? dayjs(row.date).format("YYYY")
                : dayjs(row.date).format("MMM YYYY")}
            </td>
            <td class="py-2.5 px-4 text-right text-[var(--gain)]">{formatMoney(row.income)}</td>
            <td class="py-2.5 px-4 text-right text-[var(--loss)]">
              {formatMoney(row.expenses)}
            </td>
            <td class="py-2.5 px-4 text-right">{formatMoney(row.investment)}</td>
            <td
              class="py-2.5 px-4 text-right font-semibold {net >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}"
            >
              {formatMoney(net)}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
