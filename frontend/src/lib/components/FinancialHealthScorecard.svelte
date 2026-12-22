<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, formatMoney } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface HealthSignal {
    metric: string;
    value: string;
    status: "strong" | "watch" | "action";
    note: string;
  }

  interface FinancialHealthScorecard {
    as_of_date: string;
    health_score: number;
    total_networth: number | string;
    investable_networth: number | string;
    liquid_assets: number | string;
    investable_assets: number | string;
    illiquid_assets: number | string;
    total_liabilities: number | string;
    annual_income: number | string;
    annual_essential_expenses: number | string;
    annual_discretionary_expenses: number | string;
    monthly_essential_expenses: number | string;
    emergency_fund_months: number | string;
    needs_pct: number | string;
    wants_pct: number | string;
    savings_pct: number | string;
    debt_to_income_pct: number | string;
    debt_to_asset_pct: number | string;
    liquidity_ratio_pct: number | string;
    lifestyle_creep_pct: number | string;
    ttm_passive_income: number | string;
    passive_income_coverage_pct: number | string;
    investable_fire_target: number | string;
    investable_fire_progress_pct: number | string;
    signals: HealthSignal[];
  }

  let data = $state<FinancialHealthScorecard | null>(null);

  async function loadScorecard() {
    try {
      const url = appendAsOfParam("/api/health/scorecard", $globalAsOfDate);
      data = await apiGet<FinancialHealthScorecard>(url, { background: true });
    } catch {
      // handled by apiGet
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadScorecard();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadScorecard();
    }
  });

  function badgeClass(status: HealthSignal["status"]): string {
    if (status === "strong") return "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400";
    if (status === "watch") return "bg-amber-500/15 text-amber-600 dark:text-amber-400";
    return "bg-rose-500/15 text-rose-600 dark:text-rose-400";
  }
</script>

{#if data}
  <section class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h2 class="text-sm font-semibold">Financial Health Scorecard</h2>
        <p class="text-xs text-[var(--muted)]">
          Investable Net Worth, Emergency Runway, 50/30/20 split & FI resilience ratios
        </p>
      </div>
      <span
        class="px-3 py-1 rounded-full text-xs font-semibold tabular-nums {data.health_score >= 75
          ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
          : data.health_score >= 50
            ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
            : 'bg-rose-500/15 text-rose-600 dark:text-rose-400'}"
      >
        Score: {data.health_score} / 100
      </span>
    </div>

    <!-- Total vs Investable NW & Core Ratios -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs tabular-nums">
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Investable Net Worth
        </div>
        <div class="text-base font-semibold mt-1">
          {formatMoney(Number(data.investable_networth))}
        </div>
        <div class="text-[10px] text-[var(--muted)] mt-0.5">
          Total NW: {formatMoney(Number(data.total_networth))}
          {#if Number(data.illiquid_assets) > 0}
            · Illiquid: {formatMoney(Number(data.illiquid_assets))}
          {/if}
        </div>
      </div>

      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">Emergency Runway</div>
        <div class="text-base font-semibold mt-1">
          {Number(data.emergency_fund_months).toFixed(1)} mo
        </div>
        <div class="text-[10px] text-[var(--muted)] mt-0.5">
          Liquid {formatMoney(Number(data.liquid_assets))} ÷ {formatMoney(
            Number(data.monthly_essential_expenses)
          )}/mo
        </div>
        <a
          href={appPath("/cash-flow?tab=cashflow")}
          class="inline-block text-[10px] text-[var(--accent)] hover:underline mt-1"
        >
          90d Liquidity Forecast →
        </a>
      </div>

      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Passive Income Coverage
        </div>
        <div class="text-base font-semibold mt-1 text-[var(--gain)]">
          {Number(data.passive_income_coverage_pct).toFixed(1)}%
        </div>
        <div class="text-[10px] text-[var(--muted)] mt-0.5">
          TTM {formatMoney(Number(data.ttm_passive_income))} vs. essentials
        </div>
      </div>

      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Investable FIRE Progress
        </div>
        <div class="text-base font-semibold mt-1">
          {Number(data.investable_fire_progress_pct).toFixed(1)}%
        </div>
        <div class="text-[10px] text-[var(--muted)] mt-0.5">
          Target (25×): {formatMoney(Number(data.investable_fire_target))}
        </div>
        <div class="flex flex-wrap items-center gap-2 mt-1 text-[10px]">
          <a href={appPath("/planning")} class="text-[var(--accent)] hover:underline">
            FIRE Planner →
          </a>
          {#if Number(data.total_liabilities) > 0}
            <a
              href={appPath("/wealth?tab=liabilities")}
              class="text-[var(--accent)] hover:underline"
            >
              Debt Payoff →
            </a>
          {/if}
        </div>
      </div>
    </div>

    <!-- 50/30/20 Needs / Wants / Savings Bar -->
    <div class="space-y-1.5 text-xs tabular-nums">
      <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
        <span class="font-medium">Needs / Wants / Savings Split (Trailing 12M)</span>
        <span class="text-[var(--muted)]">
          Needs <strong>{(Number(data.needs_pct) || 0).toFixed(1)}%</strong> · Wants
          <strong>{(Number(data.wants_pct) || 0).toFixed(1)}%</strong> · Savings
          <strong>{(Number(data.savings_pct) || 0).toFixed(1)}%</strong> · DTI
          <strong>{(Number(data.debt_to_income_pct) || 0).toFixed(1)}%</strong>
        </span>
      </div>
      <div class="h-2.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden flex">
        <div
          class="bg-sky-500 h-full"
          style="width: {Math.max(0, Math.min(100, Number(data.needs_pct) || 0))}%"
          title="Essential Needs"
        ></div>
        <div
          class="bg-amber-500 h-full"
          style="width: {Math.max(0, Math.min(100, Number(data.wants_pct) || 0))}%"
          title="Discretionary Wants"
        ></div>
        <div
          class="bg-emerald-500 h-full"
          style="width: {Math.max(0, Math.min(100, Number(data.savings_pct) || 0))}%"
          title="Net Savings"
        ></div>
      </div>
    </div>

    <!-- Signal Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5 text-xs">
      {#each data.signals as sig}
        <div class="rounded-lg border border-[var(--border)] p-3 space-y-1">
          <div class="flex items-center justify-between gap-2">
            <span class="font-semibold">{sig.metric}</span>
            <span
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold {badgeClass(sig.status)}"
            >
              {sig.value}
            </span>
          </div>
          <p class="text-[11px] text-[var(--muted)]">{sig.note}</p>
        </div>
      {/each}
    </div>
  </section>
{/if}
