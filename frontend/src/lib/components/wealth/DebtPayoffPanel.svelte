<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface DebtAccountInfo {
    account: string;
    balance: number | string;
    interest_rate: number | string;
    min_payment: number | string;
    estimated_terms: boolean;
  }

  interface PayoffStrategySummary {
    strategy: string;
    months_to_payoff: number;
    payoff_date: string;
    total_interest: number | string;
    interest_saved_vs_baseline: number | string;
    months_saved_vs_baseline: number;
    payoff_order: string[];
  }

  interface DebtPayoffResponse {
    as_of_date: string;
    extra_monthly_payment: number | string;
    total_debt: number | string;
    total_min_monthly: number | string;
    debts: DebtAccountInfo[];
    baseline: PayoffStrategySummary;
    avalanche: PayoffStrategySummary;
    snowball: PayoffStrategySummary;
    prepay_vs_invest?: {
      highest_loan_apr: number | string;
      expected_invest_return: number | string;
      post_tax_invest_return: number | string;
      recommendation: "prepay" | "invest" | "balanced";
      rationale: string;
    };
    credit_card_utilization: Array<{
      account: string;
      balance: number | string;
      credit_limit: number | string;
      utilization_pct: number | string;
      high_utilization: boolean;
    }>;
  }

  let extraMonthly = $state(10000);
  let expectedReturn = $state(12);
  let loading = $state(false);
  let data = $state<DebtPayoffResponse | null>(null);

  async function loadPayoff() {
    loading = true;
    try {
      const url = appendAsOfParam(
        `/api/liabilities/payoff?extra_monthly=${extraMonthly}&expected_invest_return=${expectedReturn}`,
        $globalAsOfDate
      );
      data = await apiGet<DebtPayoffResponse>(url, { background: true });
    } catch {
      // handled by apiGet
    } finally {
      loading = false;
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadPayoff();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadPayoff();
    }
  });
</script>

{#if data && (data.debts.length > 0 || data.credit_card_utilization.length > 0)}
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-4 text-xs">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h3 class="text-sm font-semibold">Debt Payoff Planner (Avalanche vs. Snowball)</h3>
        <p class="text-[11px] text-[var(--muted)]">
          Simulate extra monthly prepayments & compare against expected post-tax investment returns
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2 tabular-nums">
        <label class="inline-flex items-center gap-1.5">
          <span class="text-[var(--muted)]">Extra/mo:</span>
          <input
            type="number"
            min="0"
            step="1000"
            bind:value={extraMonthly}
            class="w-24 px-2 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>
        <label class="inline-flex items-center gap-1.5">
          <span class="text-[var(--muted)]">Exp. Return %:</span>
          <input
            type="number"
            min="1"
            max="30"
            step="0.5"
            bind:value={expectedReturn}
            class="w-16 px-2 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>
        <button
          type="button"
          onclick={() => void loadPayoff()}
          disabled={loading}
          class="px-3 py-1 rounded-lg bg-[var(--accent)] text-white font-medium hover:opacity-90 cursor-pointer disabled:opacity-50"
        >
          {loading ? "Simulating…" : "Simulate"}
        </button>
      </div>
    </div>

    {#if data.credit_card_utilization.some((c) => c.high_utilization)}
      <div class="rounded-lg border border-rose-500/30 bg-rose-500/5 p-3 space-y-1">
        <div class="font-semibold text-rose-600 dark:text-rose-400">
          High Credit Card Utilization (&gt; 30%)
        </div>
        <div class="flex flex-wrap gap-3 tabular-nums">
          {#each data.credit_card_utilization.filter((c) => c.high_utilization) as cc}
            <span>
              <strong>{cc.account}</strong>: {Number(cc.utilization_pct).toFixed(1)}% ({formatMoney(
                Number(cc.balance)
              )} / {formatMoney(Number(cc.credit_limit))})
            </span>
          {/each}
        </div>
      </div>
    {/if}

    {#if data.debts.length > 0}
      <!-- Strategy Comparison -->
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3 tabular-nums">
        {#each [{ title: "Baseline (Min Only)", s: data.baseline, highlight: false }, { title: "Avalanche (Highest APR)", s: data.avalanche, highlight: true }, { title: "Snowball (Smallest First)", s: data.snowball, highlight: false }] as card}
          <div
            class="rounded-lg border p-3 space-y-1 {card.highlight
              ? 'border-emerald-500/40 bg-emerald-500/5'
              : 'border-[var(--border)] bg-[var(--surface-elevated)]/40'}"
          >
            <div class="font-semibold">{card.title}</div>
            <div class="text-base font-bold">
              {card.s.months_to_payoff} mo
              <span class="text-[11px] font-normal text-[var(--muted)]"
                >({formatShortDate(card.s.payoff_date)})</span
              >
            </div>
            <div class="text-[11px] text-[var(--muted)]">
              Total Interest: <strong class="text-[var(--text)]"
                >{formatMoney(Number(card.s.total_interest))}</strong
              >
            </div>
            {#if Number(card.s.interest_saved_vs_baseline) > 0}
              <div class="text-[11px] text-emerald-600 dark:text-emerald-400 font-medium">
                Saves {formatMoney(Number(card.s.interest_saved_vs_baseline))} ({card.s
                  .months_saved_vs_baseline} mo faster)
              </div>
            {/if}
          </div>
        {/each}
      </div>

      {#if data.prepay_vs_invest}
        <div
          class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3 flex flex-wrap items-center justify-between gap-2"
        >
          <div>
            <span class="font-semibold uppercase tracking-wider text-[10px] text-[var(--muted)]">
              Prepay vs. Invest:
            </span>
            <span class="ml-1.5">{data.prepay_vs_invest.rationale}</span>
          </div>
          <span
            class="px-2.5 py-0.5 rounded-full text-[10px] font-semibold uppercase {data
              .prepay_vs_invest.recommendation === 'prepay'
              ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
              : data.prepay_vs_invest.recommendation === 'invest'
                ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                : 'bg-sky-500/15 text-sky-600 dark:text-sky-400'}"
          >
            {data.prepay_vs_invest.recommendation}
          </span>
        </div>
      {/if}
      {#if data.debts.some((d) => d.estimated_terms)}
        <div class="flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]">
          <span>Some accounts are using estimated EMI/interest terms.</span>
          <a
            href={appPath("/settings?section=accounts")}
            class="text-[var(--accent)] hover:underline whitespace-nowrap"
          >
            Configure min_payment &amp; rates →
          </a>
        </div>
      {/if}
    {/if}
  </div>
{/if}
