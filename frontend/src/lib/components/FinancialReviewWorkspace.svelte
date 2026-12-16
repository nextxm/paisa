<script lang="ts">
  import dayjs from "dayjs";
  import { onMount } from "svelte";
  import { FileText, Printer } from "lucide-svelte";
  import { apiGet, formatMoney, runtime } from "$lib/api";
  import { globalAsOfDate } from "$lib/as_of_date";
  import TaxPackExportButton from "$lib/components/planning/TaxPackExportButton.svelte";
  import FinancialHealthScorecard from "$lib/components/FinancialHealthScorecard.svelte";

  interface CategoryTotal {
    category: string;
    amount: number;
  }

  interface ReportSummary {
    period: string;
    from: string;
    to: string;
    currency: string;
    networth: {
      start: number;
      end: number;
      change: number;
      change_pct: number;
    };
    cash_flow: {
      income: number;
      expenses: number;
      tax: number;
      investment: number;
      liabilities: number;
      net_savings: number;
      savings_rate_pct: number;
      top_expenses: CategoryTotal[];
      top_income: CategoryTotal[];
    };
    tax: {
      tax_expenses: number;
      realized_stcg: number;
      realized_ltcg: number;
      taxable_capital_gains: number;
    };
  }

  type Mode = "month" | "year" | "custom";

  let mode = $state<Mode>("month");
  let selectedMonth = $state(dayjs().format("YYYY-MM"));
  let selectedYear = $state(dayjs().format("YYYY"));
  let customFrom = $state(dayjs().startOf("month").format("YYYY-MM-DD"));
  let customTo = $state(dayjs().format("YYYY-MM-DD"));

  let loading = $state(true);
  let error = $state<string | null>(null);
  let summary = $state<ReportSummary | null>(null);

  async function loadSummary() {
    loading = true;
    error = null;
    try {
      const params = new URLSearchParams();
      if (mode === "month") {
        params.set("period", selectedMonth);
      } else if (mode === "year") {
        params.set("period", selectedYear);
      } else {
        params.set("from", customFrom);
        params.set("to", customTo);
      }
      summary = await apiGet<ReportSummary>(`/api/report/summary?${params.toString()}`);
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to load financial review";
    } finally {
      loading = false;
    }
  }

  let lastAsOf = $state<string | null>(null);

  function syncAnchorFromAsOf(asOf: string) {
    const anchor = asOf ? dayjs(asOf) : dayjs();
    if (!anchor.isValid()) return;
    selectedMonth = anchor.format("YYYY-MM");
    selectedYear = anchor.format("YYYY");
    customFrom = anchor.startOf("month").format("YYYY-MM-DD");
    customTo = anchor.format("YYYY-MM-DD");
  }

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    syncAnchorFromAsOf($globalAsOfDate);
    void loadSummary();
  });

  $effect(() => {
    const asOf = $globalAsOfDate;
    if (lastAsOf !== null && asOf !== lastAsOf) {
      lastAsOf = asOf;
      syncAnchorFromAsOf(asOf);
      void loadSummary();
    }
  });

  const curr = $derived(summary?.currency || runtime.defaultCurrency || "INR");

  function pctShare(amount: number, total: number): string {
    if (!total || total <= 0) return "0.0%";
    return `${((amount / total) * 100).toFixed(1)}%`;
  }
</script>

<div class="max-w-5xl mx-auto space-y-6">
  <!-- Controls (hidden when printing) -->
  <div
    class="print:hidden flex flex-wrap items-center justify-between gap-4 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4"
  >
    <div class="flex items-center gap-2.5">
      <FileText class="w-5 h-5 text-[var(--accent)]" />
      <div>
        <h1 class="text-base font-semibold">Financial Review</h1>
        <p class="text-xs text-[var(--muted)]">
          Consolidated monthly or annual summary — print or save as PDF.
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2 text-xs">
      <div class="inline-flex rounded-lg border border-[var(--border)] overflow-hidden">
        {#each [["month", "Monthly"], ["year", "Annual"], ["custom", "Custom"]] as [m, label]}
          <button
            type="button"
            class="px-3 py-1.5 font-medium cursor-pointer {mode === m
              ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
              : 'bg-[var(--surface)] text-[var(--muted)] hover:text-[var(--text)]'}"
            onclick={() => {
              mode = m as Mode;
              if (m !== "custom") void loadSummary();
            }}
          >
            {label}
          </button>
        {/each}
      </div>

      {#if mode === "month"}
        <input
          type="month"
          bind:value={selectedMonth}
          onchange={() => void loadSummary()}
          class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] text-xs"
        />
      {:else if mode === "year"}
        <input
          type="number"
          min="1990"
          max="2100"
          bind:value={selectedYear}
          onchange={() => void loadSummary()}
          class="w-24 px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] text-xs tabular-nums"
        />
      {:else}
        <input
          type="date"
          bind:value={customFrom}
          class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] text-xs"
        />
        <span class="text-[var(--muted)]">to</span>
        <input
          type="date"
          bind:value={customTo}
          class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] text-xs"
        />
        <button
          type="button"
          onclick={() => void loadSummary()}
          class="px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-medium hover:border-[var(--accent)] cursor-pointer"
        >
          Apply
        </button>
      {/if}

      <TaxPackExportButton />

      <button
        type="button"
        onclick={() => window.print()}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium hover:opacity-90 cursor-pointer"
      >
        <Printer class="w-3.5 h-3.5" />
        <span>Print / PDF</span>
      </button>
    </div>
  </div>

  {#if loading}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      Generating financial review…
    </div>
  {:else if error}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--loss)]/40 p-6 text-sm text-[var(--loss)]"
    >
      {error}
    </div>
  {:else if summary}
    <FinancialHealthScorecard />

    <!-- Printable Header -->
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-6 print:border-slate-300"
    >
      <div class="flex items-baseline justify-between gap-4 border-b border-[var(--border)] pb-4">
        <div>
          <p class="text-xs uppercase tracking-wider text-[var(--muted)]">Paisa Financial Review</p>
          <h2 class="text-2xl font-bold mt-1">{summary.period}</h2>
        </div>
        <div class="text-right text-xs text-[var(--muted)]">
          <div>Period: {summary.from} to {summary.to}</div>
          <div>Reporting Currency: {curr}</div>
        </div>
      </div>

      <!-- Net Worth & Cash Flow KPIs -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 pt-4">
        <div class="print:break-inside-avoid">
          <div class="text-xs text-[var(--muted)]">Starting Net Worth</div>
          <div class="text-lg font-semibold tabular-nums mt-0.5">
            {formatMoney(summary.networth.start, curr)}
          </div>
        </div>
        <div class="print:break-inside-avoid">
          <div class="text-xs text-[var(--muted)]">Ending Net Worth</div>
          <div class="text-lg font-semibold tabular-nums mt-0.5">
            {formatMoney(summary.networth.end, curr)}
          </div>
        </div>
        <div class="print:break-inside-avoid">
          <div class="text-xs text-[var(--muted)]">Net Worth Change</div>
          <div
            class="text-lg font-semibold tabular-nums mt-0.5 {summary.networth.change >= 0
              ? 'text-[var(--gain)]'
              : 'text-[var(--loss)]'}"
          >
            {summary.networth.change >= 0 ? "+" : ""}{formatMoney(summary.networth.change, curr)}
            <span class="text-xs font-normal">({summary.networth.change_pct}%)</span>
          </div>
        </div>
        <div class="print:break-inside-avoid">
          <div class="text-xs text-[var(--muted)]">Savings Rate</div>
          <div class="text-lg font-semibold tabular-nums mt-0.5">
            {summary.cash_flow.savings_rate_pct}%
          </div>
          <div class="text-xs text-[var(--muted)] tabular-nums">
            Net: {formatMoney(summary.cash_flow.net_savings, curr)}
          </div>
        </div>
      </div>
    </div>

    <!-- Cash Flow & Tax Summary -->
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <section
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 print:break-inside-avoid print:border-slate-300"
      >
        <h3 class="text-sm font-semibold mb-3">Cash Flow Summary</h3>
        <dl class="space-y-2 text-sm">
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Total Income</dt>
            <dd class="font-medium tabular-nums text-[var(--gain)]">
              {formatMoney(summary.cash_flow.income, curr)}
            </dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Operating Expenses</dt>
            <dd class="font-medium tabular-nums">
              {formatMoney(summary.cash_flow.expenses, curr)}
            </dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Taxes Paid</dt>
            <dd class="font-medium tabular-nums">{formatMoney(summary.cash_flow.tax, curr)}</dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Net Investments</dt>
            <dd class="font-medium tabular-nums">
              {formatMoney(summary.cash_flow.investment, curr)}
            </dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Liabilities Change</dt>
            <dd class="font-medium tabular-nums">
              {formatMoney(summary.cash_flow.liabilities, curr)}
            </dd>
          </div>
          <div class="flex justify-between pt-2 border-t border-[var(--border)] font-semibold">
            <dt>Net Savings</dt>
            <dd
              class="tabular-nums {summary.cash_flow.net_savings >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}"
            >
              {formatMoney(summary.cash_flow.net_savings, curr)}
            </dd>
          </div>
        </dl>
      </section>

      <section
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 print:break-inside-avoid print:border-slate-300"
      >
        <h3 class="text-sm font-semibold mb-3">Tax Summary</h3>
        <dl class="space-y-2 text-sm">
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Tax Expenses (TDS / Advance Tax)</dt>
            <dd class="font-medium tabular-nums">{formatMoney(summary.tax.tax_expenses, curr)}</dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Realized Short-Term Capital Gains</dt>
            <dd class="font-medium tabular-nums">{formatMoney(summary.tax.realized_stcg, curr)}</dd>
          </div>
          <div class="flex justify-between">
            <dt class="text-[var(--muted)]">Realized Long-Term Capital Gains</dt>
            <dd class="font-medium tabular-nums">{formatMoney(summary.tax.realized_ltcg, curr)}</dd>
          </div>
          <div class="flex justify-between pt-2 border-t border-[var(--border)] font-semibold">
            <dt>Taxable Capital Gains</dt>
            <dd class="tabular-nums">{formatMoney(summary.tax.taxable_capital_gains, curr)}</dd>
          </div>
        </dl>
      </section>
    </div>

    <!-- Top Categories -->
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <section
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 print:break-inside-avoid print:border-slate-300"
      >
        <h3 class="text-sm font-semibold mb-3">Top Expense Categories</h3>
        {#if (summary.cash_flow.top_expenses || []).length === 0}
          <p class="text-xs text-[var(--muted)]">No expenses recorded in this period.</p>
        {:else}
          <table class="w-full text-sm">
            <thead>
              <tr class="text-xs text-[var(--muted)] border-b border-[var(--border)]">
                <th class="text-left pb-2 font-medium">Category</th>
                <th class="text-right pb-2 font-medium">Amount</th>
                <th class="text-right pb-2 font-medium">Share</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)]">
              {#each summary.cash_flow.top_expenses as row}
                <tr>
                  <td class="py-1.5">{row.category}</td>
                  <td class="py-1.5 text-right tabular-nums">{formatMoney(row.amount, curr)}</td>
                  <td class="py-1.5 text-right tabular-nums text-[var(--muted)]">
                    {pctShare(row.amount, summary.cash_flow.expenses)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </section>

      <section
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 print:break-inside-avoid print:border-slate-300"
      >
        <h3 class="text-sm font-semibold mb-3">Top Income Sources</h3>
        {#if (summary.cash_flow.top_income || []).length === 0}
          <p class="text-xs text-[var(--muted)]">No income recorded in this period.</p>
        {:else}
          <table class="w-full text-sm">
            <thead>
              <tr class="text-xs text-[var(--muted)] border-b border-[var(--border)]">
                <th class="text-left pb-2 font-medium">Source</th>
                <th class="text-right pb-2 font-medium">Amount</th>
                <th class="text-right pb-2 font-medium">Share</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)]">
              {#each summary.cash_flow.top_income as row}
                <tr>
                  <td class="py-1.5">{row.category}</td>
                  <td class="py-1.5 text-right tabular-nums">{formatMoney(row.amount, curr)}</td>
                  <td class="py-1.5 text-right tabular-nums text-[var(--muted)]">
                    {pctShare(row.amount, summary.cash_flow.income)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </section>
    </div>
  {/if}
</div>
