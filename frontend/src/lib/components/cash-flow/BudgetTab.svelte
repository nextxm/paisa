<script lang="ts">
  import dayjs from "dayjs";
  import { formatMoney } from "$lib/api";

  export interface BudgetAccount {
    account: string;
    forecast: number;
    actual: number;
    rollover: number;
    available: number;
  }

  let {
    availableForBudgeting,
    currentBudgetAccounts,
    selectedMonth
  }: {
    availableForBudgeting: number;
    currentBudgetAccounts: BudgetAccount[];
    selectedMonth: string;
  } = $props();
</script>

<div class="space-y-4">
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex items-center justify-between"
  >
    <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
      Available for Budgeting
    </span>
    <span class="text-lg font-semibold tabular-nums">
      {formatMoney(availableForBudgeting)}
    </span>
  </div>

  {#if currentBudgetAccounts.length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      No budget entries configured for {dayjs(`${selectedMonth}-01`).format("MMM YYYY")}.
    </div>
  {:else}
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      {#each currentBudgetAccounts as b}
        {@const pct = b.forecast > 0 ? Math.min(100, (b.actual / b.forecast) * 100) : 0}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5">
          <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-medium truncate">
              {b.account.replace(/^Expenses:/, "")}
            </span>
            <span
              class="text-xs font-semibold tabular-nums {b.available >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}"
            >
              {b.available >= 0 ? "Left" : "Over"}: {formatMoney(Math.abs(b.available))}
            </span>
          </div>
          <div class="h-1.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
            <div
              class="h-full rounded-full {b.available >= 0
                ? 'bg-[var(--gain)]'
                : 'bg-[var(--loss)]'}"
              style="width: {pct}%"
            ></div>
          </div>
          <div class="flex justify-between text-xs text-[var(--muted)] tabular-nums">
            <span>Spent: {formatMoney(b.actual)}</span>
            <span>Budget: {formatMoney(b.forecast)}</span>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
