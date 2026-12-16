<script lang="ts">
  import { formatMoney } from "$lib/api";
  import BarTrendChart, { type MonthlyBarPoint } from "$lib/components/BarTrendChart.svelte";

  export interface YearlyIncomeCard {
    year?: string;
    start_date?: string;
    end_date?: string;
    gross_income?: number;
    net_tax?: number;
    net_income?: number;
  }

  let {
    incomeSummary,
    ttmInvestmentIncome,
    monthlyIncomeBarPoints,
    windowedMonthlyIncomeBarPoints,
    incomeMonthsWindow = $bindable(0),
    yearlyIncomeCards,
    formatIncomeCardYear
  }: {
    incomeSummary: { gross: number; tax: number };
    ttmInvestmentIncome: number;
    monthlyIncomeBarPoints: MonthlyBarPoint[];
    windowedMonthlyIncomeBarPoints: MonthlyBarPoint[];
    incomeMonthsWindow?: number;
    yearlyIncomeCards: YearlyIncomeCard[];
    formatIncomeCardYear: (yc: YearlyIncomeCard) => string;
  } = $props();
</script>

<div class="space-y-5">
  <!-- Income Timeline Summary KPIs -->
  <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        Gross Income
      </div>
      <div class="text-2xl font-semibold tabular-nums text-[var(--gain)] mt-1">
        {formatMoney(incomeSummary.gross)}
      </div>
    </div>
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">Net Tax</div>
      <div class="text-2xl font-semibold tabular-nums text-[var(--loss)] mt-1">
        {formatMoney(incomeSummary.tax)}
      </div>
    </div>
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
      <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        TTM Investment Income
      </div>
      <div class="text-2xl font-semibold tabular-nums text-[var(--accent)] mt-1">
        {formatMoney(ttmInvestmentIncome)}
      </div>
    </div>
  </div>

  <!-- Chart 1: Monthly Income Timeline -->
  {#if monthlyIncomeBarPoints.length > 0}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]">
        <span class="font-semibold uppercase tracking-wider">Monthly Income Timeline</span>
        <div class="flex flex-wrap items-center gap-4">
          <span class="inline-flex items-center gap-1.5">
            <span class="w-2.5 h-2.5 rounded-xs bg-[var(--gain)] inline-block"></span>
            Gross Income
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="w-2.5 h-2.5 rounded-xs bg-[var(--loss)] inline-block"></span>
            Tax
          </span>
          {#if monthlyIncomeBarPoints.length > 12}
            <div
              class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-0.5 text-xs"
            >
              {#each [12, 24, 60, 0] as w}
                <button
                  type="button"
                  class="px-2 py-0.5 rounded-md cursor-pointer {incomeMonthsWindow === w
                    ? 'bg-[var(--surface-elevated)] text-[var(--text)] font-semibold'
                    : 'text-[var(--muted)]'}"
                  onclick={() => (incomeMonthsWindow = w)}
                >
                  {w === 0 ? "All" : `${w / 12}Y`}
                </button>
              {/each}
            </div>
          {/if}
        </div>
      </div>
      <BarTrendChart
        data={windowedMonthlyIncomeBarPoints}
        labels={{ income: "Gross Income", expenses: "Tax" }}
      />
    </div>
  {/if}

  <!-- Charts 2, 3, 4: Financial Year Income Timelines -->
  {#if yearlyIncomeCards.length > 0}
    {@const maxGross = Math.max(
      1,
      ...yearlyIncomeCards.map((c) => Math.max(c.gross_income || 0, c.net_tax || 0))
    )}
    {@const maxNet = Math.max(1, ...yearlyIncomeCards.map((c) => c.net_income || 0))}
    {@const maxTax = Math.max(1, ...yearlyIncomeCards.map((c) => c.net_tax || 0))}
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <!-- Chart 2: Yearly Gross vs Tax -->
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Yearly Gross Income vs Tax
        </div>
        <div class="h-44 flex items-end gap-2 pt-4">
          {#each yearlyIncomeCards as yc}
            {@const gH = Math.max(2, ((yc.gross_income || 0) / maxGross) * 130)}
            {@const tH = Math.max(0, ((yc.net_tax || 0) / maxGross) * 130)}
            <div class="flex-1 flex flex-col items-center gap-1 min-w-0">
              <div class="w-full flex items-end justify-center gap-1 h-[130px]">
                <div
                  class="w-3.5 rounded-t bg-[var(--gain)]/85"
                  style="height: {gH}px"
                  title="Gross: {formatMoney(yc.gross_income || 0)}"
                ></div>
                <div
                  class="w-3.5 rounded-t bg-[var(--loss)]/85"
                  style="height: {tH}px"
                  title="Tax: {formatMoney(yc.net_tax || 0)}"
                ></div>
              </div>
              <span class="text-[10px] text-[var(--muted)] truncate"
                >{formatIncomeCardYear(yc)}</span
              >
            </div>
          {/each}
        </div>
      </div>

      <!-- Chart 3: Yearly Net Income -->
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Yearly Net Income
        </div>
        <div class="h-44 flex items-end gap-2 pt-4">
          {#each yearlyIncomeCards as yc}
            {@const nH = Math.max(2, ((yc.net_income || 0) / maxNet) * 130)}
            <div class="flex-1 flex flex-col items-center gap-1 min-w-0">
              <div class="w-full flex items-end justify-center h-[130px]">
                <div
                  class="w-6 rounded-t bg-[var(--gain)]/85"
                  style="height: {nH}px"
                  title="Net Income: {formatMoney(yc.net_income || 0)}"
                ></div>
              </div>
              <span class="text-[10px] text-[var(--muted)] truncate"
                >{formatIncomeCardYear(yc)}</span
              >
            </div>
          {/each}
        </div>
      </div>

      <!-- Chart 4: Yearly Net Tax -->
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Yearly Net Tax
        </div>
        <div class="h-44 flex items-end gap-2 pt-4">
          {#each yearlyIncomeCards as yc}
            {@const txH = Math.max(2, ((yc.net_tax || 0) / maxTax) * 130)}
            <div class="flex-1 flex flex-col items-center gap-1 min-w-0">
              <div class="w-full flex items-end justify-center h-[130px]">
                <div
                  class="w-6 rounded-t bg-[var(--loss)]/85"
                  style="height: {txH}px"
                  title="Net Tax: {formatMoney(yc.net_tax || 0)}"
                ></div>
              </div>
              <span class="text-[10px] text-[var(--muted)] truncate"
                >{formatIncomeCardYear(yc)}</span
              >
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}

  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
    {#if yearlyIncomeCards.length === 0}
      <div class="p-8 text-center text-sm text-[var(--muted)]">
        No yearly income timeline data available.
      </div>
    {:else}
      <table class="w-full text-sm text-left">
        <thead
          class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
        >
          <tr>
            <th class="py-2.5 px-4 font-medium">Year</th>
            <th class="py-2.5 px-4 text-right font-medium">Gross Income</th>
            <th class="py-2.5 px-4 text-right font-medium">Tax</th>
            <th class="py-2.5 px-4 text-right font-medium">Net Income</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[var(--border)] tabular-nums">
          {#each yearlyIncomeCards as yc}
            {@const fyLabel = formatIncomeCardYear(yc)}
            <tr class="hover:bg-[var(--surface-elevated)]/50">
              <td class="py-2.5 px-4 font-medium">{fyLabel}</td>
              <td class="py-2.5 px-4 text-right">{formatMoney(yc.gross_income || 0)}</td>
              <td class="py-2.5 px-4 text-right text-[var(--loss)]">
                {formatMoney(yc.net_tax || 0)}
              </td>
              <td class="py-2.5 px-4 text-right font-semibold text-[var(--gain)]">
                {formatMoney(yc.net_income || 0)}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>
</div>
