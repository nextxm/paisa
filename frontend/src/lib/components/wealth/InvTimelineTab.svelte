<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, formatMoney, type Posting } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";
  import StackedBarChart, { type StackedBarColumn } from "$lib/components/StackedBarChart.svelte";
  import TabLoading from "$lib/components/TabLoading.svelte";

  export interface InvestmentYearlyItem {
    year?: string;
    start_date?: string;
    end_date?: string;
    invested?: number;
    gross_salary_income?: number;
    gross_other_income?: number;
    net_tax?: number;
    net_income?: number;
    net_expense?: number;
    net_investment?: number;
    savings_rate?: number;
  }

  const invPalette = [
    "#3b82f6",
    "#10b981",
    "#f59e0b",
    "#8b5cf6",
    "#ec4899",
    "#06b6d4",
    "#84cc16",
    "#ef4444"
  ];

  let {
    monthlyInvestmentColumns = [],
    investmentYearly = [],
    selfLoad = false
  }: {
    monthlyInvestmentColumns?: StackedBarColumn[];
    investmentYearly?: InvestmentYearlyItem[];
    selfLoad?: boolean;
  } = $props();

  let loadingSelf = $state(false);
  let selfPostings = $state<Posting[]>([]);
  let selfYearly = $state<InvestmentYearlyItem[]>([]);
  let lastAsOf = $state<string | null>(null);

  async function loadSelf(asOf = $globalAsOfDate) {
    if (!selfLoad) return;
    loadingSelf = true;
    try {
      const res = await apiGet<{ assets?: Posting[]; yearly_cards?: InvestmentYearlyItem[] }>(
        appendAsOfParam("/api/investment", asOf),
        { background: true }
      );
      selfPostings = res.assets || [];
      selfYearly = res.yearly_cards || [];
    } catch {
      selfPostings = [];
      selfYearly = [];
    } finally {
      loadingSelf = false;
    }
  }

  onMount(() => {
    if (!selfLoad) return;
    lastAsOf = $globalAsOfDate;
    void loadSelf($globalAsOfDate);
  });

  $effect(() => {
    if (!selfLoad) return;
    const asOf = $globalAsOfDate;
    if (lastAsOf !== null && asOf !== lastAsOf) {
      lastAsOf = asOf;
      void loadSelf(asOf);
    }
  });

  const selfMonthlyColumns = $derived.by((): StackedBarColumn[] => {
    if (!selfLoad || selfPostings.length === 0) return [];
    const byMonth = new Map<string, Map<string, number>>();
    const catTotals = new Map<string, number>();
    for (const p of selfPostings) {
      const m = (p.date || "").slice(0, 7);
      if (!m) continue;
      const cat = (p.account || "").split(":")[1] || p.account || "Investment";
      const amt = Math.abs(p.amount || 0);
      if (amt <= 0) continue;
      if (!byMonth.has(m)) byMonth.set(m, new Map());
      byMonth.get(m)!.set(cat, (byMonth.get(m)!.get(cat) || 0) + amt);
      catTotals.set(cat, (catTotals.get(cat) || 0) + amt);
    }
    const cats = Array.from(catTotals.keys()).sort();
    const months = Array.from(byMonth.keys()).sort().slice(-24);
    return months.map((m) => {
      const bucket = byMonth.get(m)!;
      const segments = cats
        .map((c, idx) => ({
          name: c,
          amount: bucket.get(c) || 0,
          color: invPalette[idx % invPalette.length]
        }))
        .filter((s) => s.amount > 0);
      const total = segments.reduce((s, x) => s + x.amount, 0);
      return { label: m, total, segments };
    });
  });

  const activeColumns = $derived(selfLoad ? selfMonthlyColumns : monthlyInvestmentColumns);
  const activeYearly = $derived(selfLoad ? selfYearly : investmentYearly);
</script>

{#if loadingSelf && activeColumns.length === 0 && activeYearly.length === 0}
  <TabLoading />
{:else if activeColumns.length === 0 && activeYearly.length === 0}
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
  >
    No investment timeline data found.
  </div>
{/if}

{#if activeColumns.length > 0}
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
    <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
      Monthly Investment Timeline (Last 24 Months)
    </div>
    <StackedBarChart columns={activeColumns} />
  </div>
{/if}

{#if activeYearly.length > 0}
  {@const maxFyInv = Math.max(
    1,
    ...activeYearly.map((y) => Math.abs(y.net_investment ?? y.invested ?? 0))
  )}
  <div class="mt-5 grid grid-cols-1 lg:grid-cols-12 gap-5">
    <!-- Chart 2: Financial Year Investment Timeline -->
    <div
      class="lg:col-span-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3"
    >
      <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        Financial Year Investment Timeline
      </div>
      <div class="h-44 flex items-end gap-2 pt-4">
        {#each activeYearly as y}
          {@const val = y.net_investment ?? y.invested ?? 0}
          {@const h = Math.max(2, (Math.abs(val) / maxFyInv) * 130)}
          {@const fyLabel =
            y.start_date && y.end_date
              ? `${y.start_date.slice(0, 4)}-${y.end_date.slice(2, 4)}`
              : y.year || "—"}
          <div
            class="flex-1 flex flex-col items-center gap-1 min-w-0"
            title="{fyLabel}: {formatMoney(val)}"
          >
            <div class="w-full flex items-end justify-center h-[130px]">
              <div
                class="w-6 rounded-t {val >= 0 ? 'bg-[var(--accent)]/85' : 'bg-[var(--loss)]/85'}"
                style="height: {h}px"
              ></div>
            </div>
            <span class="text-[10px] text-[var(--muted)] truncate">{fyLabel}</span>
          </div>
        {/each}
      </div>
    </div>

    <!-- Yearly Summary Cards / Tables -->
    <div class="lg:col-span-7 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
      {#each [...activeYearly].reverse() as y}
        {@const fyLabel =
          y.start_date && y.end_date
            ? `${y.start_date.slice(0, 4)} - ${y.end_date.slice(2, 4)}`
            : y.year || "—"}
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden text-xs"
        >
          <div
            class="px-4 py-2.5 border-b border-[var(--border)] bg-[var(--surface-elevated)]/40 font-semibold text-sm"
          >
            {fyLabel}
          </div>
          <table class="w-full text-left">
            <tbody class="divide-y divide-[var(--border)]/60 tabular-nums">
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Gross Salary Income</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{formatMoney(y.gross_salary_income || 0)}</td
                >
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Gross Other Income</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{formatMoney(y.gross_other_income || 0)}</td
                >
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Tax</td>
                <td class="py-1.5 px-4 text-right font-semibold">{formatMoney(y.net_tax || 0)}</td>
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Net Income</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{formatMoney(y.net_income || 0)}</td
                >
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Net Expense</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{formatMoney(y.net_expense || 0)}</td
                >
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Investment</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{formatMoney(y.net_investment || 0)}</td
                >
              </tr>
              <tr class="hover:bg-[var(--surface-elevated)]/30">
                <td class="py-1.5 px-4 text-[var(--muted)]">Savings Rate</td>
                <td class="py-1.5 px-4 text-right font-semibold"
                  >{(y.savings_rate || 0).toFixed(2)}%</td
                >
              </tr>
            </tbody>
          </table>
        </div>
      {/each}
    </div>
  </div>
{/if}
