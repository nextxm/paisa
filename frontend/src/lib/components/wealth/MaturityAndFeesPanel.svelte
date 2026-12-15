<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface MaturityItem {
    name: string;
    kind: "maturity" | "lock_in";
    date: string;
    days_remaining: number;
    status: "matured" | "maturing_soon" | "active";
    balance: number | string;
    interest_rate: number | string;
  }

  interface FeeDragItem {
    commodity: string;
    market_value: number | string;
    expense_ratio: number | string;
    annual_fee: number | string;
  }

  interface MaturityAndFeesResponse {
    maturity_ladder: MaturityItem[];
    fee_drag_items: FeeDragItem[];
    total_annual_fee: number | string;
    weighted_avg_ter: number | string;
    idle_cash_balance: number | string;
    est_idle_cash_drag_yr: number | string;
    ttm_passive_income: number | string;
    invested_cost_basis: number | string;
    passive_yield_on_cost: number | string;
    passive_current_yield: number | string;
  }

  let data = $state<MaturityAndFeesResponse | null>(null);

  async function loadData() {
    try {
      const url = appendAsOfParam("/api/wealth/maturity_and_fees", $globalAsOfDate);
      data = await apiGet<MaturityAndFeesResponse>(url, { background: true });
    } catch {
      // handled by apiGet
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadData();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadData();
    }
  });
</script>

{#if data}
  <div class="space-y-4">
    <!-- Yield-on-Cost, TER Fee Drag & Idle Cash Drag Strip -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 text-xs tabular-nums">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Passive Yield on Cost
        </div>
        <div class="text-base font-semibold mt-1 text-[var(--gain)]">
          {Number(data.passive_yield_on_cost).toFixed(2)}%
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          Current yield: {Number(data.passive_current_yield).toFixed(2)}%
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Annual TER Fee Drag
        </div>
        <div class="text-base font-semibold mt-1 text-[var(--loss)]">
          {formatMoney(Number(data.total_annual_fee))}/yr
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          Weighted avg TER: {Number(data.weighted_avg_ter).toFixed(2)}%
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Idle Cash Balance
        </div>
        <div class="text-base font-semibold mt-1">
          {formatMoney(Number(data.idle_cash_balance))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          Est. opportunity cost: {formatMoney(Number(data.est_idle_cash_drag_yr))}/yr
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Maturity / Lock-In Events
        </div>
        <div class="text-base font-semibold mt-1">{data.maturity_ladder.length}</div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          {data.maturity_ladder.filter((m) => m.status === "maturing_soon").length} maturing ≤60d
        </div>
      </div>
    </div>

    <!-- Maturity & Lock-in Ladder + TER Fee Breakdown -->
    {#if data.maturity_ladder.length > 0 || data.fee_drag_items.length > 0}
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-4 text-xs tabular-nums">
        {#if data.maturity_ladder.length > 0}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              Fixed-Income Maturity & Lock-In Ladder
            </h4>
            <div class="divide-y divide-[var(--border)]">
              {#each data.maturity_ladder as m}
                <div class="py-2 flex items-center justify-between gap-2">
                  <div>
                    <div class="font-medium">{m.name}</div>
                    <div class="text-[11px] text-[var(--muted)]">
                      {m.kind === "lock_in" ? "Lock-in ends" : "Matures"}
                      {formatShortDate(m.date)}
                      {#if Number(m.interest_rate) > 0}
                        · {Number(m.interest_rate).toFixed(2)}%
                      {/if}
                    </div>
                  </div>
                  <div class="text-right">
                    <div class="font-semibold">{formatMoney(Number(m.balance))}</div>
                    <span
                      class="inline-block px-2 py-0.5 rounded-full text-[10px] font-medium {m.status ===
                      'matured'
                        ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                        : m.status === 'maturing_soon'
                          ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
                          : 'bg-[var(--surface-elevated)] text-[var(--muted)]'}"
                    >
                      {m.status === "matured" ? "Matured" : `${m.days_remaining}d left`}
                    </span>
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/if}

        {#if data.fee_drag_items.length > 0}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5">
            <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              Fund Expense Ratio (TER) Drag
            </h4>
            <div class="divide-y divide-[var(--border)]">
              {#each data.fee_drag_items as f}
                <div class="py-2 flex items-center justify-between gap-2">
                  <div>
                    <div class="font-medium">{f.commodity}</div>
                    <div class="text-[11px] text-[var(--muted)]">
                      MV {formatMoney(Number(f.market_value))} · TER {Number(
                        f.expense_ratio
                      ).toFixed(2)}%
                    </div>
                  </div>
                  <div class="font-semibold text-[var(--loss)]">
                    {formatMoney(Number(f.annual_fee))}/yr
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>
    {:else}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]"
      >
        <span>
          Add <code>maturity_date</code> / <code>lock_in_until</code> on accounts or
          <code>expense_ratio</code> on commodities to track maturity ladders and TER fee drag.
        </span>
        <div class="flex items-center gap-3 whitespace-nowrap">
          <a
            href={appPath("/settings?section=accounts")}
            class="text-[var(--accent)] hover:underline"
          >
            Accounts →
          </a>
          <a
            href={appPath("/settings?section=commodities")}
            class="text-[var(--accent)] hover:underline"
          >
            Commodities →
          </a>
        </div>
      </div>
    {/if}
  </div>
{/if}
