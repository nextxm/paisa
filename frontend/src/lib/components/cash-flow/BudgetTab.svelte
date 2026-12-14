<script lang="ts">
  import dayjs from "dayjs";
  import { ChevronDown, ChevronRight, Info } from "lucide-svelte";
  import ExplainDrawer from "$lib/components/ExplainDrawer.svelte";
  import { buildBudgetPaceExplain, type ExplainData } from "$lib/explain";
  import { apiPost, formatMoney, runtime } from "$lib/api";
  import { globalAsOfDate } from "$lib/as_of_date";
  import {
    buildBudgetTree,
    evaluateBudgetPace,
    getMonthProgress,
    proratedMonthlyAmount,
    type BudgetCadence
  } from "$lib/budget_helpers";

  export interface BudgetAccount {
    account: string;
    forecast: number;
    actual: number;
    rollover: number;
    available: number;
    cadence?: BudgetCadence;
    sinking_fund?: boolean;
  }

  export interface BudgetTarget {
    account: string;
    amount: number;
    cadence?: BudgetCadence;
    sinking_fund?: boolean;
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
  let newCadence = $state<BudgetCadence>("monthly");
  let newSinkingFund = $state<boolean>(false);
  let expandedParents = $state<Record<string, boolean>>({});
  let saving = $state(false);
  let saveError = $state<string | null>(null);

  let explainOpen = $state(false);
  let explainData = $state<ExplainData | null>(null);

  function openBudgetPaceExplain(opts: {
    account: string;
    forecast: number;
    actual: number;
    available: number;
    rollover?: number;
    cadence?: string;
    sinking_fund?: boolean;
  }) {
    explainData = buildBudgetPaceExplain({
      account: opts.account,
      forecast: opts.forecast,
      actual: opts.actual,
      available: opts.available,
      rollover: opts.rollover,
      cadence: opts.cadence,
      sinkingFund: opts.sinking_fund,
      selectedMonth,
      currency: runtime.defaultCurrency || "INR"
    });
    explainOpen = true;
  }

  function openEditor() {
    const byAcc = new Map<string, BudgetTarget>();
    for (const b of currentBudgetAccounts) {
      byAcc.set(b.account, {
        account: b.account,
        amount: Number(b.forecast) || 0,
        cadence: b.cadence || "monthly",
        sinking_fund: Boolean(b.sinking_fund)
      });
    }
    for (const t of configuredTargets) {
      byAcc.set(t.account, {
        account: t.account,
        amount: Number(t.amount) || 0,
        cadence: t.cadence || "monthly",
        sinking_fund: Boolean(t.sinking_fund)
      });
    }
    draftTargets = Array.from(byAcc.values()).sort((a, b) => a.account.localeCompare(b.account));
    saveError = null;
    editing = true;
  }

  function addDraftTarget() {
    const acc = newAccount.trim();
    if (!acc) return;
    const amt = Math.max(0, Number(newAmount) || 0);
    const next: BudgetTarget = {
      account: acc,
      amount: amt,
      cadence: newCadence,
      sinking_fund: newSinkingFund
    };
    const existing = draftTargets.find((t) => t.account === acc);
    if (existing) {
      draftTargets = draftTargets.map((t) => (t.account === acc ? next : t));
    } else {
      draftTargets = [...draftTargets, next];
    }
    newAccount = "Expenses:";
    newAmount = 0;
    newCadence = "monthly";
    newSinkingFund = false;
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

  const monthProgress = $derived(
    getMonthProgress(
      selectedMonth,
      $globalAsOfDate ? new Date($globalAsOfDate + "T12:00:00") : new Date()
    )
  );

  const evaluatedAccounts = $derived(
    currentBudgetAccounts.map((b) => ({
      ...b,
      pace: evaluateBudgetPace(b, monthProgress)
    }))
  );

  const budgetTree = $derived(buildBudgetTree(evaluatedAccounts));

  function toggleParent(account: string) {
    expandedParents = {
      ...expandedParents,
      [account]: expandedParents[account] === false ? true : false
    };
  }

  function isExpanded(account: string): boolean {
    return expandedParents[account] !== false;
  }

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
            <div class="py-2 flex flex-wrap items-center justify-between gap-2">
              <span class="font-medium truncate min-w-40">{item.account}</span>
              <div class="flex flex-wrap items-center gap-2 shrink-0">
                <select
                  value={item.cadence || "monthly"}
                  onchange={(e) => {
                    const cad = (e.currentTarget as HTMLSelectElement).value as BudgetCadence;
                    draftTargets = draftTargets.map((t, i) =>
                      i === idx
                        ? {
                            ...t,
                            cadence: cad,
                            sinking_fund: cad !== "monthly" ? true : t.sinking_fund
                          }
                        : t
                    );
                  }}
                  class="px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
                  aria-label="Budget cadence"
                >
                  <option value="monthly">Monthly</option>
                  <option value="quarterly">Quarterly</option>
                  <option value="annual">Annual</option>
                </select>
                <label
                  class="inline-flex items-center gap-1 text-[11px] text-[var(--muted)] cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={Boolean(item.sinking_fund)}
                    onchange={(e) => {
                      const checked = (e.currentTarget as HTMLInputElement).checked;
                      draftTargets = draftTargets.map((t, i) =>
                        i === idx ? { ...t, sinking_fund: checked } : t
                      );
                    }}
                  />
                  <span>Sinking</span>
                </label>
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
                  class="w-28 px-2.5 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums text-right"
                />
                {#if item.cadence === "quarterly" || item.cadence === "annual"}
                  <span class="text-[11px] text-[var(--muted)] tabular-nums w-20 text-right">
                    {formatMoney(proratedMonthlyAmount(item.amount, item.cadence))}/mo
                  </span>
                {/if}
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
          class="flex-1 min-w-44 px-2.5 py-1.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)]"
        />
        <select
          bind:value={newCadence}
          onchange={() => {
            if (newCadence !== "monthly") newSinkingFund = true;
          }}
          class="px-2 py-1.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
          aria-label="New budget cadence"
        >
          <option value="monthly">Monthly</option>
          <option value="quarterly">Quarterly</option>
          <option value="annual">Annual</option>
        </select>
        <label
          class="inline-flex items-center gap-1 text-[11px] text-[var(--muted)] cursor-pointer"
        >
          <input type="checkbox" bind:checked={newSinkingFund} />
          <span>Sinking</span>
        </label>
        <input
          type="number"
          min="0"
          step="100"
          bind:value={newAmount}
          placeholder="Amount"
          class="w-28 px-2.5 py-1.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums text-right"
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
      {#each budgetTree as node}
        {@const hasChildren = node.children.length > 0}
        {@const displayPace = evaluateBudgetPace(
          {
            forecast: node.rolledUpForecast,
            actual: node.rolledUpActual,
            available: node.rolledUpAvailable,
            rollover: node.rolledUpRollover,
            cadence: node.item?.cadence,
            sinking_fund: node.item?.sinking_fund
          },
          monthProgress
        )}
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5 {hasChildren
            ? 'md:col-span-2'
            : ''}"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              {#if hasChildren}
                <button
                  type="button"
                  onclick={() => toggleParent(node.account)}
                  class="p-0.5 rounded hover:bg-[var(--surface-elevated)] text-[var(--muted)] cursor-pointer"
                  aria-label="Toggle child categories"
                >
                  {#if isExpanded(node.account)}
                    <ChevronDown class="w-4 h-4" />
                  {:else}
                    <ChevronRight class="w-4 h-4" />
                  {/if}
                </button>
              {/if}
              <span class="text-sm font-medium truncate">
                {node.account.replace(/^Expenses:/, "")}
              </span>
              {#if node.item?.cadence && node.item.cadence !== "monthly"}
                <span
                  class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-[var(--surface-elevated)] text-[var(--muted)] capitalize shrink-0"
                >
                  {node.item.cadence}
                </span>
              {/if}
              {#if node.item?.sinking_fund}
                <span
                  class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-[var(--accent)]/12 text-[var(--accent)] shrink-0"
                >
                  Sinking
                </span>
              {/if}
              <button
                type="button"
                onclick={() =>
                  openBudgetPaceExplain({
                    account: node.account,
                    forecast: node.rolledUpForecast,
                    actual: node.rolledUpActual,
                    available: node.rolledUpAvailable,
                    rollover: node.rolledUpRollover,
                    cadence: node.item?.cadence,
                    sinking_fund: node.item?.sinking_fund
                  })}
                class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-medium shrink-0 cursor-pointer hover:opacity-80 {displayPace.status ===
                'over'
                  ? 'bg-[var(--loss)]/15 text-[var(--loss)]'
                  : displayPace.status === 'watch'
                    ? 'bg-[var(--warning)]/15 text-[var(--warning)]'
                    : 'bg-[var(--gain)]/15 text-[var(--gain)]'}"
                title="Show Budget Pace calculation"
              >
                <span>{displayPace.label}</span>
                <Info class="w-2.5 h-2.5" />
              </button>
            </div>
            <span
              class="text-xs font-semibold tabular-nums shrink-0 {node.rolledUpAvailable >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}"
            >
              {node.rolledUpAvailable >= 0 ? "Left" : "Over"}: {formatMoney(
                Math.abs(node.rolledUpAvailable)
              )}
            </span>
          </div>
          <div class="relative h-1.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
            <div
              class="h-full rounded-full {displayPace.status === 'over'
                ? 'bg-[var(--loss)]'
                : displayPace.status === 'watch'
                  ? 'bg-[var(--warning)]'
                  : 'bg-[var(--gain)]'}"
              style="width: {displayPace.barPct}%"
            ></div>
            {#if monthProgress.isCurrentMonth && node.rolledUpForecast > 0 && !node.item?.sinking_fund && node.item?.cadence !== "quarterly" && node.item?.cadence !== "annual"}
              <div
                class="absolute top-0 bottom-0 w-0.5 bg-[var(--text)]/50"
                style="left: {Math.min(99, monthProgress.elapsedPct)}%"
                title="Month pace: {monthProgress.elapsedPct.toFixed(0)}% elapsed"
              ></div>
            {/if}
          </div>
          <div class="flex justify-between text-xs text-[var(--muted)] tabular-nums">
            <span>
              Spent: {formatMoney(node.rolledUpActual)} ({displayPace.spentPct.toFixed(0)}%)
              {#if monthProgress.isCurrentMonth && node.rolledUpActual > 0 && !node.item?.sinking_fund && node.item?.cadence !== "quarterly" && node.item?.cadence !== "annual"}
                · Proj: {formatMoney(displayPace.projectedSpend)}
              {/if}
              {#if node.rolledUpRollover > 0}
                · Reserve: {formatMoney(node.rolledUpRollover)}
              {/if}
            </span>
            <span>Budget: {formatMoney(node.rolledUpForecast)}</span>
          </div>

          {#if hasChildren && isExpanded(node.account)}
            {#snippet renderBudgetChildren(children: typeof node.children, depth: number)}
              {#each children as child}
                {@const childItem = child.item}
                {@const childPace = evaluateBudgetPace(
                  {
                    forecast: child.rolledUpForecast,
                    actual: child.rolledUpActual,
                    available: child.rolledUpAvailable,
                    rollover: child.rolledUpRollover,
                    cadence: childItem?.cadence,
                    sinking_fund: childItem?.sinking_fund
                  },
                  monthProgress
                )}
                <div
                  class="rounded-lg bg-[var(--surface-elevated)]/60 p-2.5 space-y-1.5"
                  style="margin-left: {depth * 14}px"
                >
                  <div class="flex items-center justify-between gap-2 text-xs">
                    <div class="flex items-center gap-1.5 min-w-0">
                      <span class="font-medium truncate">
                        {child.account.replace(/^Expenses:/, "")}
                      </span>
                      {#if childItem?.cadence && childItem.cadence !== "monthly"}
                        <span
                          class="px-1.5 py-0.5 rounded bg-[var(--surface)] text-[10px] capitalize"
                        >
                          {childItem.cadence}
                        </span>
                      {/if}
                      {#if childItem?.sinking_fund}
                        <span
                          class="px-1.5 py-0.5 rounded bg-[var(--accent)]/12 text-[var(--accent)] text-[10px]"
                        >
                          Sinking
                        </span>
                      {/if}
                      <button
                        type="button"
                        onclick={() =>
                          openBudgetPaceExplain({
                            account: child.account,
                            forecast: child.rolledUpForecast,
                            actual: child.rolledUpActual,
                            available: child.rolledUpAvailable,
                            rollover: child.rolledUpRollover,
                            cadence: childItem?.cadence,
                            sinking_fund: childItem?.sinking_fund
                          })}
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-medium cursor-pointer hover:opacity-80 {childPace.status ===
                        'over'
                          ? 'bg-[var(--loss)]/15 text-[var(--loss)]'
                          : childPace.status === 'watch'
                            ? 'bg-[var(--warning)]/15 text-[var(--warning)]'
                            : 'bg-[var(--gain)]/15 text-[var(--gain)]'}"
                        title="Show Budget Pace calculation"
                      >
                        <span>{childPace.label}</span>
                        <Info class="w-2.5 h-2.5" />
                      </button>
                    </div>
                    <span class="tabular-nums text-[var(--muted)]">
                      {formatMoney(child.rolledUpActual)} / {formatMoney(child.rolledUpForecast)}
                    </span>
                  </div>
                </div>
                {#if child.children.length > 0}
                  {@render renderBudgetChildren(child.children, depth + 1)}
                {/if}
              {/each}
            {/snippet}
            <div class="pt-2 mt-2 border-t border-[var(--border)] space-y-2 pl-4">
              {#if node.item && (node.item.forecast > 0 || node.item.actual > 0)}
                <div
                  class="flex items-center justify-between text-xs text-[var(--muted)] tabular-nums"
                >
                  <span>{node.account.replace(/^Expenses:/, "")} (direct / other)</span>
                  <span>
                    {formatMoney(node.item.actual)} / {formatMoney(node.item.forecast)}
                  </span>
                </div>
              {/if}
              {@render renderBudgetChildren(node.children, 0)}
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>

<ExplainDrawer bind:open={explainOpen} data={explainData} />
