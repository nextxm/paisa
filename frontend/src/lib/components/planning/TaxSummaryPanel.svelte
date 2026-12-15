<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface AdvanceTaxInstallment {
    label: string;
    due_date: string;
    cumulative_pct: number;
    cumulative_target: number | string;
    paid_by_due_date: number | string;
    shortfall: number | string;
    status: "paid" | "due_soon" | "overdue" | "upcoming";
  }

  interface TaxBucketProgress {
    name: string;
    code: string;
    annual_limit: number | string;
    contributed: number | string;
    remaining: number | string;
    utilization_pct: number | string;
    auto_detected: boolean;
  }

  interface TaxPlanningSummary {
    fy: string;
    available_fys: string[];
    fy_start_date: string;
    fy_end_date: string;
    other_ordinary_income: number | string;
    dividend_and_interest_income: number | string;
    realized_net_stcg: number | string;
    realized_net_taxable_ltcg: number | string;
    estimated_capital_gains_tax: number | string;
    estimated_ordinary_tax: number | string;
    total_estimated_tax: number | string;
    tax_already_paid: number | string;
    estimated_balance_due: number | string;
    regime_comparison: {
      ordinary_income: number | string;
      old_regime_deductions: number | string;
      new_regime_tax: number | string;
      old_regime_tax: number | string;
      recommended_regime: "new" | "old";
      tax_savings: number | string;
      breakeven_deductions: number | string;
    };
    advance_tax_schedule: AdvanceTaxInstallment[];
    buckets: TaxBucketProgress[];
  }

  let selectedFY = $state("");
  let loading = $state(true);
  let data = $state<TaxPlanningSummary | null>(null);

  async function loadSummary() {
    loading = true;
    try {
      const q = selectedFY ? `?fy=${encodeURIComponent(selectedFY)}` : "";
      const url = appendAsOfParam(`/api/tax/summary${q}`, $globalAsOfDate);
      const res = await apiGet<TaxPlanningSummary>(url, { background: true });
      data = res;
      if (!selectedFY && res.fy) {
        selectedFY = res.fy;
      }
    } catch {
      // Handled by apiGet toast
    } finally {
      loading = false;
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadSummary();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadSummary();
    }
  });

  function statusBadgeClass(status: AdvanceTaxInstallment["status"]): string {
    switch (status) {
      case "paid":
        return "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400";
      case "due_soon":
        return "bg-amber-500/15 text-amber-600 dark:text-amber-400";
      case "overdue":
        return "bg-rose-500/15 text-rose-600 dark:text-rose-400";
      default:
        return "bg-[var(--surface-elevated)] text-[var(--muted)]";
    }
  }

  function statusLabel(status: AdvanceTaxInstallment["status"]): string {
    switch (status) {
      case "paid":
        return "Covered";
      case "due_soon":
        return "Due Soon";
      case "overdue":
        return "Shortfall";
      default:
        return "Upcoming";
    }
  }
</script>

<div class="space-y-4">
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 flex flex-wrap items-center justify-between gap-3 text-xs"
  >
    <div class="flex items-center gap-2.5">
      <span class="font-semibold uppercase tracking-wider text-[10px] text-[var(--muted)]">
        India FY Tax Planner
      </span>
      <select
        bind:value={selectedFY}
        onchange={() => void loadSummary()}
        class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        {#each data?.available_fys ?? [] as fy}
          <option value={fy}>FY {fy}</option>
        {/each}
      </select>
    </div>
    <div class="flex items-center gap-3">
      {#if data}
        <span class="text-[11px] text-[var(--muted)]">
          Window: {formatShortDate(data.fy_start_date)} – {formatShortDate(data.fy_end_date)}
        </span>
      {/if}
      <a
        href={appPath("/settings?section=tax")}
        class="text-[11px] text-[var(--accent)] hover:underline whitespace-nowrap"
      >
        Tax Settings →
      </a>
    </div>
  </div>

  {#if loading && !data}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-xs text-[var(--muted)]"
    >
      Calculating Advance Tax & deduction caps…
    </div>
  {:else if data}
    <!-- KPI Strip -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 text-xs tabular-nums">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Est. Total FY Tax
        </div>
        <div class="text-base font-semibold mt-1">
          {formatMoney(Number(data.total_estimated_tax))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          Ord: {formatMoney(Number(data.estimated_ordinary_tax))} · CG: {formatMoney(
            Number(data.estimated_capital_gains_tax)
          )}
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          TDS & Advance Tax Paid
        </div>
        <div class="text-base font-semibold mt-1 text-[var(--gain)]">
          {formatMoney(Number(data.tax_already_paid))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">From configured tax-paid accounts</div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">Est. Balance Due</div>
        <div
          class="text-base font-semibold mt-1 {Number(data.estimated_balance_due) > 0
            ? 'text-[var(--loss)]'
            : 'text-[var(--gain)]'}"
        >
          {formatMoney(Number(data.estimated_balance_due))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">Incl. 4% Health & Education Cess</div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Recommended Regime
        </div>
        <div class="text-base font-semibold mt-1">
          {data.regime_comparison.recommended_regime === "new" ? "New Regime" : "Old Regime"}
        </div>
        <div class="text-[11px] text-emerald-600 dark:text-emerald-400 mt-0.5">
          Saves {formatMoney(Number(data.regime_comparison.tax_savings))} vs. {data
            .regime_comparison.recommended_regime === "new"
            ? "Old"
            : "New"}
        </div>
      </div>
    </div>

    <!-- Advance Tax Quarterly Checkpoints -->
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Quarterly Advance Tax Schedule (Sec 211 / 234C)
        </h4>
        <span class="text-[11px] text-[var(--muted)]">
          Cumulative liability targets by installment date
        </span>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 text-xs tabular-nums">
        {#each data.advance_tax_schedule as q}
          <div
            class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 p-3 space-y-1.5"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold">{q.label}</span>
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-medium {statusBadgeClass(
                  q.status
                )}"
              >
                {statusLabel(q.status)}
              </span>
            </div>
            <div class="text-[11px] text-[var(--muted)]">Due {formatShortDate(q.due_date)}</div>
            <div class="pt-1 space-y-0.5 text-[11px]">
              <div class="flex justify-between">
                <span class="text-[var(--muted)]">Target:</span>
                <span class="font-medium">{formatMoney(Number(q.cumulative_target))}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-[var(--muted)]">Paid by due:</span>
                <span>{formatMoney(Number(q.paid_by_due_date))}</span>
              </div>
              {#if Number(q.shortfall) > 0}
                <div class="flex justify-between text-[var(--loss)] font-semibold">
                  <span>Shortfall:</span>
                  <span>{formatMoney(Number(q.shortfall))}</span>
                </div>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </div>

    <!-- Regime Comparison & Deduction Caps -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-4 text-xs tabular-nums">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Old vs. New Tax Regime Comparison
        </h4>
        <div class="grid grid-cols-2 gap-3">
          <div class="rounded-lg border border-[var(--border)] p-3">
            <div class="text-[10px] uppercase text-[var(--muted)]">New Regime Tax</div>
            <div class="text-base font-semibold mt-1">
              {formatMoney(Number(data.regime_comparison.new_regime_tax))}
            </div>
            <div class="text-[11px] text-[var(--muted)] mt-0.5">₹75k std deduction</div>
          </div>
          <div class="rounded-lg border border-[var(--border)] p-3">
            <div class="text-[10px] uppercase text-[var(--muted)]">Old Regime Tax</div>
            <div class="text-base font-semibold mt-1">
              {formatMoney(Number(data.regime_comparison.old_regime_tax))}
            </div>
            <div class="text-[11px] text-[var(--muted)] mt-0.5">
              ₹50k std + {formatMoney(Number(data.regime_comparison.old_regime_deductions))} ded.
            </div>
          </div>
        </div>
        {#if Number(data.regime_comparison.breakeven_deductions) > 0}
          <p class="text-[11px] text-[var(--muted)]">
            Old Regime requires roughly
            <strong class="text-[var(--text)]"
              >{formatMoney(Number(data.regime_comparison.breakeven_deductions))}</strong
            >
            in total Chapter VI-A deductions to break even with New Regime at your current ordinary income
            ({formatMoney(Number(data.regime_comparison.ordinary_income))}).
          </p>
        {/if}
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Deduction & Contribution Caps (FY {data.fy})
          </h4>
          {#if data.buckets.some((b) => b.auto_detected)}
            <span class="text-[10px] text-[var(--muted)]"
              >Auto-detected · override via tax.buckets</span
            >
          {/if}
        </div>
        <div class="space-y-3">
          {#each data.buckets as b}
            {@const pct = Number(b.utilization_pct)}
            <div class="space-y-1">
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium">{b.name}</span>
                <span class="text-[11px]">
                  {formatMoney(Number(b.contributed))} / {formatMoney(Number(b.annual_limit))}
                </span>
              </div>
              <div class="h-2 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
                <div
                  class="h-full rounded-full {pct >= 100 ? 'bg-emerald-500' : 'bg-[var(--accent)]'}"
                  style="width: {Math.min(100, pct).toFixed(1)}%"
                ></div>
              </div>
              <div class="flex justify-between text-[10px] text-[var(--muted)]">
                <span>{pct.toFixed(0)}% utilized</span>
                <span>
                  {Number(b.remaining) > 0
                    ? `${formatMoney(Number(b.remaining))} headroom left`
                    : "Maxed out"}
                </span>
              </div>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</div>
