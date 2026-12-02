<script lang="ts">
  import dayjs from "dayjs";
  import { apiPost, formatMoney, runtime } from "$lib/api";
  import { evaluateBudgetPace, getMonthProgress } from "$lib/budget_helpers";

  export interface BudgetAccount {
    account: string;
    forecast: number;
    actual: number;
    rollover: number;
    available: number;
  }

  export interface BudgetTarget {
    account: string;
    amount: number;
  }

  let {
    availableForBudgeting,
    currentBudgetAccounts,
    selectedMonth,
    configuredTargets = [],
    onSaved
  }: {
    availableForBudgeting: number;
    currentBudgetAccounts: BudgetAccount[];
    selectedMonth: string;
    configuredTargets?: BudgetTarget[];
    onSaved?: () => void | Promise<void>;
  } = $props();

  let editing = $state(false);
  let draftTargets = $state<BudgetTarget[]>([]);
  let newAccount = $state("Expenses:");
  let newAmount = $state<number>(0);
  let saving = $state(false);
  let saveError = $state<string | null>(null);

  function openEditor() {
    const byAcc = new Map<string, number>();
    for (const b of currentBudgetAccounts) {
      byAcc.set(b.account, Number(b.forecast) || 0);
    }
    for (const t of configuredTargets) {
      byAcc.set(t.account, Number(t.amount) || 0);
    }
    draftTargets = Array.from(byAcc.entries())
      .map(([account, amount]) => ({ account, amount }))
      .sort((a, b) => a.account.localeCompare(b.account));
    saveError = null;
    editing = true;
  }

  function addDraftTarget() {
    const acc = newAccount.trim();
    if (!acc) return;
    const amt = Math.max(0, Number(newAmount) || 0);
    const existing = draftTargets.find((t) => t.account === acc);
    if (existing) {
      draftTargets = draftTargets.map((t) => (t.account === acc ? { ...t, amount: amt } : t));
    } else {
      draftTargets = [...draftTargets, { account: acc, amount: amt }];
    }
    newAccount = "Expenses:";
    newAmount = 0;
  }

  function removeDraftTarget(account: string) {
    draftTargets = draftTargets.filter((t) => t.account !== account);
  }

  async function saveTargets() {
    saving = true;
    saveError = null;
    try {
      await apiPost("/api/budget/targets", draftTargets);
      editing = false;
      await onSaved?.();
    } catch (e) {
      saveError = e instanceof Error ? e.message : "Failed to save budget targets.";
    } finally {
      saving = false;
    }
  }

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

  {#if !runtime.readonly}
    <div class="flex items-center justify-end">
      <button
        type="button"
        onclick={() => (editing ? (editing = false) : openEditor())}
        class="px-3 py-1.5 rounded-lg border text-xs font-medium cursor-pointer {editing
          ? 'border-[var(--accent)] bg-[var(--accent)]/12 text-[var(--accent)]'
          : 'border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)]'}"
      >
        {editing ? "Close Editor" : "Edit Budgets"}
      </button>
    </div>
  {/if}

  {#if editing && !runtime.readonly}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      <div class="flex items-center justify-between">
        <div>
          <h3 class="text-sm font-semibold">Monthly Category Budgets</h3>
          <p class="text-[var(--muted)]">
            Set monthly budget targets for <code>Expenses:*</code> accounts.
          </p>
        </div>
        <button
          type="button"
          disabled={saving}
          onclick={saveTargets}
          class="px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
        >
          {saving ? "Saving…" : "Save Budgets"}
        </button>
      </div>

      {#if draftTargets.length > 0}
        <div class="divide-y divide-[var(--border)]">
          {#each draftTargets as item, idx}
            <div class="py-2 flex items-center justify-between gap-3">
              <span class="font-medium truncate">{item.account}</span>
              <div class="flex items-center gap-2 shrink-0">
                <input
                  type="number"
                  min="0"
                  step="100"
                  value={item.amount}
                  oninput={(e) => {
                    const val = Math.max(0, Number(e.currentTarget.value) || 0);
                    draftTargets = draftTargets.map((t, i) =>
                      i === idx ? { ...t, amount: val } : t
                    );
                  }}
                  class="w-32 px-2.5 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums text-right"
                />
                <button
                  type="button"
                  onclick={() => removeDraftTarget(item.account)}
                  class="text-[var(--loss)] hover:underline cursor-pointer"
                >
                  Remove
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}

      <div class="pt-2 border-t border-[var(--border)] flex flex-wrap items-center gap-2">
        <input
          type="text"
          bind:value={newAccount}
          placeholder="Expenses:Category"
          class="flex-1 min-w-48 px-2.5 py-1.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)]"
        />
        <input
          type="number"
          min="0"
          step="100"
          bind:value={newAmount}
          placeholder="Monthly amount"
          class="w-32 px-2.5 py-1.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums text-right"
        />
        <button
          type="button"
          onclick={addDraftTarget}
          class="px-3 py-1.5 rounded-md border border-[var(--border)] bg-[var(--surface-elevated)] hover:border-[var(--accent)] font-medium cursor-pointer"
        >
          Add Category
        </button>
      </div>

      {#if saveError}
        <p class="text-[var(--loss)]">{saveError}</p>
      {/if}
    </div>
  {/if}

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
