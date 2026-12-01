<script lang="ts">
  import dayjs from "dayjs";
  import { formatMoney } from "$lib/api";
  import { evaluateBudgetPace, getMonthProgress } from "$lib/budget_helpers";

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

  const monthProgress = $derived(getMonthProgress(selectedMonth));

  const evaluatedAccounts = $derived(
    currentBudgetAccounts.map((b) => ({
      ...b,
      pace: evaluateBudgetPace(b, monthProgress)
    }))
  );

  const summary = $derived.by(() => {
    let totalForecast = 0;
    let totalActual = 0;
    let overCount = 0;
    let watchCount = 0;
    for (const item of evaluatedAccounts) {
      totalForecast += item.forecast || 0;
      totalActual += item.actual || 0;
      if (item.pace.status === "over") overCount += 1;
      else if (item.pace.status === "watch") watchCount += 1;
    }
    return { totalForecast, totalActual, overCount, watchCount };
  });
</script>

<div class="space-y-4">
  <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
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

    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex items-center justify-between"
    >
      <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
        Spent vs. Budget
      </span>
      <span class="text-sm font-semibold tabular-nums">
        {formatMoney(summary.totalActual)} / {formatMoney(summary.totalForecast)}
      </span>
    </div>

    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex items-center justify-between gap-2 text-xs"
    >
      {#if monthProgress.isCurrentMonth}
        <span class="text-[var(--muted)] tabular-nums">
          Day {monthProgress.daysElapsed}/{monthProgress.totalDays} ({monthProgress.elapsedPct.toFixed(
            0
          )}% elapsed)
        </span>
      {:else}
        <span class="text-[var(--muted)]">
          {dayjs(`${selectedMonth}-01`).format("MMM YYYY")}
        </span>
      {/if}
      <div class="flex items-center gap-1.5">
        {#if summary.overCount > 0}
          <span class="px-2 py-0.5 rounded-full bg-[var(--loss)]/15 text-[var(--loss)] font-medium">
            {summary.overCount} over
          </span>
        {/if}
        {#if summary.watchCount > 0}
          <span
            class="px-2 py-0.5 rounded-full bg-[var(--warning)]/15 text-[var(--warning)] font-medium"
          >
            {summary.watchCount} ahead
          </span>
        {/if}
        {#if summary.overCount === 0 && summary.watchCount === 0 && currentBudgetAccounts.length > 0}
          <span class="px-2 py-0.5 rounded-full bg-[var(--gain)]/15 text-[var(--gain)] font-medium">
            All on track
          </span>
        {/if}
      </div>
    </div>
  </div>

  {#if currentBudgetAccounts.length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      No budget entries configured for {dayjs(`${selectedMonth}-01`).format("MMM YYYY")}.
    </div>
  {:else}
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      {#each evaluatedAccounts as b}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              <span class="text-sm font-medium truncate">
                {b.account.replace(/^Expenses:/, "")}
              </span>
              <span
                class="px-1.5 py-0.5 rounded text-[10px] font-medium shrink-0 {b.pace.status ===
                'over'
                  ? 'bg-[var(--loss)]/15 text-[var(--loss)]'
                  : b.pace.status === 'watch'
                    ? 'bg-[var(--warning)]/15 text-[var(--warning)]'
                    : 'bg-[var(--gain)]/15 text-[var(--gain)]'}"
              >
                {b.pace.label}
              </span>
            </div>
            <span
              class="text-xs font-semibold tabular-nums shrink-0 {b.available >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}"
            >
              {b.available >= 0 ? "Left" : "Over"}: {formatMoney(Math.abs(b.available))}
            </span>
          </div>
          <div class="relative h-1.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
            <div
              class="h-full rounded-full {b.pace.status === 'over'
                ? 'bg-[var(--loss)]'
                : b.pace.status === 'watch'
                  ? 'bg-[var(--warning)]'
                  : 'bg-[var(--gain)]'}"
              style="width: {b.pace.barPct}%"
            ></div>
            {#if monthProgress.isCurrentMonth && b.forecast > 0}
              <div
                class="absolute top-0 bottom-0 w-0.5 bg-[var(--text)]/50"
                style="left: {Math.min(99, monthProgress.elapsedPct)}%"
                title="Month pace: {monthProgress.elapsedPct.toFixed(0)}% elapsed"
              ></div>
            {/if}
          </div>
          <div class="flex justify-between text-xs text-[var(--muted)] tabular-nums">
            <span>
              Spent: {formatMoney(b.actual)} ({b.pace.spentPct.toFixed(0)}%)
              {#if monthProgress.isCurrentMonth && b.actual > 0}
                · Proj: {formatMoney(b.pace.projectedSpend)}
              {/if}
            </span>
            <span>Budget: {formatMoney(b.forecast)}</span>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
