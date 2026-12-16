<script lang="ts">
  import { formatMoney } from "$lib/api";
  import StackedBarChart, { type StackedBarColumn } from "$lib/components/StackedBarChart.svelte";
  import MaturityAndFeesPanel from "$lib/components/wealth/MaturityAndFeesPanel.svelte";

  export interface InvestmentIncomeHolding {
    holding?: string;
    account?: string;
    name?: string;
    type?: string;
    total_income?: number;
    ttm_income?: number;
    current_balance?: number;
    ttm_yield?: number;
    yield?: number;
    yearly_income?: Record<string, number>;
  }

  export interface AggregatedIncomeRow {
    label: string;
    dividend: number;
    interest: number;
    distribution: number;
    total: number;
  }

  let {
    investmentIncomeTotal,
    dividendTTM,
    interestTTM,
    distributionTTM,
    investmentIncomeColumns,
    invIncomeGranularity = $bindable<"monthly" | "yearly">("monthly"),
    investmentIncomeHoldings,
    aggregatedInvestmentIncome,
    holdingSparklinePoints
  }: {
    investmentIncomeTotal: number;
    dividendTTM: number;
    interestTTM: number;
    distributionTTM: number;
    investmentIncomeColumns: StackedBarColumn[];
    invIncomeGranularity?: "monthly" | "yearly";
    investmentIncomeHoldings: InvestmentIncomeHolding[];
    aggregatedInvestmentIncome: AggregatedIncomeRow[];
    holdingSparklinePoints: (yearlyIncome?: Record<string, number>) => string;
  } = $props();
</script>

<div class="space-y-5">
  <MaturityAndFeesPanel />
  <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] border-l-2 border-l-[var(--accent)] p-4"
    >
      <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
        TTM Investment Income
      </div>
      <div class="mt-1.5">
        <span
          class="inline-flex items-center px-2 py-0.5 rounded-md text-xl font-bold tracking-tight tabular-nums bg-[var(--gain)]/12 text-[var(--gain)]"
        >
          {formatMoney(investmentIncomeTotal)}
        </span>
      </div>
    </div>
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
        Dividend (TTM)
      </div>
      <div class="text-2xl font-semibold tabular-nums mt-1">
        {formatMoney(dividendTTM)}
      </div>
    </div>
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
        Interest (TTM)
      </div>
      <div class="text-2xl font-semibold tabular-nums mt-1">
        {formatMoney(interestTTM)}
      </div>
    </div>
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
        Distribution (TTM)
      </div>
      <div class="text-2xl font-semibold tabular-nums mt-1">
        {formatMoney(distributionTTM)}
      </div>
    </div>
  </div>

  {#if investmentIncomeColumns.length > 0}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          {invIncomeGranularity === "monthly" ? "Monthly" : "Yearly"} Investment Income Timeline
        </span>
        <div class="flex flex-wrap items-center gap-3">
          <div class="flex items-center gap-3 text-[11px] text-[var(--muted)]">
            <span class="inline-flex items-center gap-1"
              ><span class="w-2.5 h-2.5 rounded-sm bg-[#3b82f6]"></span>Dividend</span
            >
            <span class="inline-flex items-center gap-1"
              ><span class="w-2.5 h-2.5 rounded-sm bg-[#10b981]"></span>Interest</span
            >
            <span class="inline-flex items-center gap-1"
              ><span class="w-2.5 h-2.5 rounded-sm bg-[#f59e0b]"></span>Distribution</span
            >
          </div>
          <div
            class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-xs"
          >
            <button
              type="button"
              onclick={() => (invIncomeGranularity = "monthly")}
              class="px-2.5 py-1 rounded-md cursor-pointer {invIncomeGranularity === 'monthly'
                ? 'bg-[var(--surface)] font-semibold'
                : 'text-[var(--muted)]'}"
            >
              Monthly
            </button>
            <button
              type="button"
              onclick={() => (invIncomeGranularity = "yearly")}
              class="px-2.5 py-1 rounded-md cursor-pointer {invIncomeGranularity === 'yearly'
                ? 'bg-[var(--surface)] font-semibold'
                : 'text-[var(--muted)]'}"
            >
              Yearly
            </button>
          </div>
        </div>
      </div>
      <StackedBarChart columns={investmentIncomeColumns} />
    </div>
  {/if}

  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
    {#if investmentIncomeHoldings.length === 0}
      <div class="p-8 text-center text-sm text-[var(--muted)]">No investment income recorded.</div>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              <th class="py-2.5 px-4 font-medium">Holding</th>
              <th class="py-2.5 px-3 font-medium">Type</th>
              <th class="py-2.5 px-3 text-right font-medium">Total Income</th>
              <th class="py-2.5 px-3 text-right font-medium">TTM Income</th>
              <th class="py-2.5 px-3 text-right font-medium">Balance</th>
              <th class="py-2.5 px-3 text-right font-medium">TTM Yield</th>
              <th class="py-2.5 px-4 text-right font-medium">Yearly Trend</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each investmentIncomeHoldings as h}
              {@const spark = holdingSparklinePoints(h.yearly_income)}
              <tr class="hover:bg-[var(--surface-elevated)]/50">
                <td class="py-2.5 px-4 font-medium">{h.holding || h.account || h.name || "—"}</td>
                <td class="py-2.5 px-3 text-xs text-[var(--muted)]">{h.type || "—"}</td>
                <td class="py-2.5 px-3 text-right"
                  >{formatMoney(h.total_income ?? h.ttm_income ?? 0)}</td
                >
                <td class="py-2.5 px-3 text-right font-semibold text-[var(--gain)]">
                  {formatMoney(h.ttm_income || 0)}
                </td>
                <td class="py-2.5 px-3 text-right">{formatMoney(h.current_balance || 0)}</td>
                <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                  {(h.ttm_yield ?? h.yield)
                    ? `${Number(h.ttm_yield ?? h.yield ?? 0).toFixed(2)}%`
                    : "—"}
                </td>
                <td class="py-2.5 px-4 text-right">
                  {#if spark}
                    <svg viewBox="0 0 100 26" class="w-24 h-6 inline-block text-[var(--gain)]">
                      <polyline
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.75"
                        points={spark}
                      />
                    </svg>
                  {:else}
                    <span class="text-xs text-[var(--muted)]">—</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  {#if aggregatedInvestmentIncome.length > 0}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div
        class="px-4 py-3 border-b border-[var(--border)] text-xs font-semibold uppercase tracking-wider text-[var(--muted)]"
      >
        Investment Income Timeline ({aggregatedInvestmentIncome.length}
        {invIncomeGranularity === "monthly" ? "months" : "years"})
      </div>
      <div class="overflow-x-auto max-h-80 overflow-y-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50 sticky top-0"
          >
            <tr>
              <th class="py-2 px-4 font-medium"
                >{invIncomeGranularity === "monthly" ? "Month" : "Year"}</th
              >
              <th class="py-2 px-3 text-right font-medium">Dividend</th>
              <th class="py-2 px-3 text-right font-medium">Interest</th>
              <th class="py-2 px-3 text-right font-medium">Distribution</th>
              <th class="py-2 px-4 text-right font-medium">Total</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each [...aggregatedInvestmentIncome].reverse() as pt}
              <tr class="hover:bg-[var(--surface-elevated)]/50">
                <td class="py-2 px-4 font-medium">{pt.label}</td>
                <td class="py-2 px-3 text-right">{formatMoney(pt.dividend)}</td>
                <td class="py-2 px-3 text-right">{formatMoney(pt.interest)}</td>
                <td class="py-2 px-3 text-right">{formatMoney(pt.distribution)}</td>
                <td class="py-2 px-4 text-right font-semibold text-[var(--gain)]">
                  {formatMoney(pt.total)}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
