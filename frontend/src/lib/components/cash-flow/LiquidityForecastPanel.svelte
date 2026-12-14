<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface LiquidityEvent {
    date: string;
    label: string;
    source: string;
    amount: number | string;
    projected_after: number | string;
  }

  interface LiquidityForecastResponse {
    as_of_date: string;
    horizon_days: number;
    starting_liquid: number | string;
    balance_30d: number | string;
    balance_60d: number | string;
    balance_90d: number | string;
    lowest_balance: number | string;
    lowest_balance_date: string;
    overdraft_risk: boolean;
    events: LiquidityEvent[];
  }

  let data = $state<LiquidityForecastResponse | null>(null);

  async function loadForecast() {
    try {
      const url = appendAsOfParam("/api/cash_flow/liquidity_forecast?days=90", $globalAsOfDate);
      data = await apiGet<LiquidityForecastResponse>(url, { background: true });
    } catch {
      // handled by apiGet
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadForecast();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadForecast();
    }
  });
</script>

{#if data}
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 class="text-sm font-semibold">30 / 60 / 90-Day Liquidity Forecast</h3>
        <p class="text-[11px] text-[var(--muted)]">
          Projected checking & liquid cash balance from recurring entries and upcoming credit card
          due dates
        </p>
      </div>
      {#if data.overdraft_risk}
        <span
          class="px-2.5 py-1 rounded-full text-[11px] font-semibold bg-rose-500/15 text-rose-600 dark:text-rose-400"
        >
          Low Balance Alert: {formatMoney(Number(data.lowest_balance))} on {formatShortDate(
            data.lowest_balance_date
          )}
        </span>
      {/if}
    </div>

    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 tabular-nums">
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">Today (Liquid)</div>
        <div class="text-base font-semibold mt-1">{formatMoney(Number(data.starting_liquid))}</div>
      </div>
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">30-Day Proj.</div>
        <div
          class="text-base font-semibold mt-1 {Number(data.balance_30d) < 0
            ? 'text-[var(--loss)]'
            : ''}"
        >
          {formatMoney(Number(data.balance_30d))}
        </div>
      </div>
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">60-Day Proj.</div>
        <div
          class="text-base font-semibold mt-1 {Number(data.balance_60d) < 0
            ? 'text-[var(--loss)]'
            : ''}"
        >
          {formatMoney(Number(data.balance_60d))}
        </div>
      </div>
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">90-Day Proj.</div>
        <div
          class="text-base font-semibold mt-1 {Number(data.balance_90d) < 0
            ? 'text-[var(--loss)]'
            : ''}"
        >
          {formatMoney(Number(data.balance_90d))}
        </div>
      </div>
    </div>

    {#if data.events.length > 0}
      <div
        class="overflow-x-auto max-h-56 overflow-y-auto rounded-lg border border-[var(--border)]"
      >
        <table class="w-full text-xs tabular-nums">
          <thead>
            <tr
              class="border-b border-[var(--border)] text-[var(--muted)] text-left bg-[var(--surface-elevated)]/40"
            >
              <th class="py-2 px-3 font-medium">Date</th>
              <th class="py-2 px-3 font-medium">Item</th>
              <th class="py-2 px-3 font-medium">Source</th>
              <th class="py-2 px-3 text-right font-medium">Cashflow</th>
              <th class="py-2 px-3 text-right font-medium">Projected Balance</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)]">
            {#each data.events.slice(0, 15) as ev}
              <tr>
                <td class="py-1.5 px-3">{formatShortDate(ev.date)}</td>
                <td class="py-1.5 px-3 font-medium">{ev.label}</td>
                <td class="py-1.5 px-3 text-[var(--muted)]">
                  {ev.source === "credit_card" ? "Credit Card" : "Recurring"}
                </td>
                <td
                  class="py-1.5 px-3 text-right font-medium {Number(ev.amount) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {Number(ev.amount) >= 0 ? "+" : ""}{formatMoney(Number(ev.amount))}
                </td>
                <td
                  class="py-1.5 px-3 text-right font-semibold {Number(ev.projected_after) < 0
                    ? 'text-[var(--loss)]'
                    : ''}"
                >
                  {formatMoney(Number(ev.projected_after))}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{/if}
