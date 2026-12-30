<script lang="ts">
  import { apiPost, formatMoney } from "$lib/api";
  import {
    normalizeRebalancePlan,
    type NormalizedRebalancePlan,
    type RawRebalancePlan
  } from "$lib/rebalance_helpers";

  let {
    taxonomyId,
    asOfDate,
    includeClosed
  }: {
    taxonomyId: string;
    asOfDate: string;
    includeClosed: boolean;
  } = $props();

  let mode = $state<"full_rebalance" | "cash_injection">("full_rebalance");
  let cashAmount = $state<number>(100000);
  let loading = $state(false);
  let errorMsg = $state<string | null>(null);
  let plan = $state<NormalizedRebalancePlan | null>(null);

  async function computeRebalance() {
    if (!taxonomyId) return;
    loading = true;
    errorMsg = null;
    try {
      const params = new URLSearchParams();
      if (asOfDate) params.set("as_of_date", asOfDate);
      if (includeClosed) params.set("include_closed", "true");
      const raw = await apiPost<RawRebalancePlan>(
        `/api/taxonomies/${encodeURIComponent(taxonomyId)}/rebalance?${params.toString()}`,
        {
          mode,
          cash: mode === "cash_injection" ? Math.max(0, Number(cashAmount) || 0) : 0
        }
      );
      plan = normalizeRebalancePlan(raw);
    } catch (err: any) {
      errorMsg = err?.message || "Failed to compute rebalance plan";
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void taxonomyId;
    void asOfDate;
    void includeClosed;
    void mode;
    void computeRebalance();
  });

  function actionBadgeClass(action: string): string {
    if (action === "BUY") return "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400";
    if (action === "SELL") return "bg-rose-500/15 text-rose-600 dark:text-rose-400";
    return "bg-[var(--bg)] text-[var(--muted)] border border-[var(--border)]";
  }
</script>

<div class="space-y-4">
  <div
    class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3 text-xs"
  >
    <div class="flex flex-wrap items-center gap-3">
      <span class="font-medium text-[var(--muted)]">Mode:</span>
      <label class="inline-flex items-center gap-1.5 cursor-pointer">
        <input
          type="radio"
          name="tax-reb-mode"
          value="full_rebalance"
          bind:group={mode}
          class="accent-[var(--accent)]"
        />
        <span class="text-[var(--text)]">Full Rebalance (Buy &amp; Sell)</span>
      </label>
      <label class="inline-flex items-center gap-1.5 cursor-pointer">
        <input
          type="radio"
          name="tax-reb-mode"
          value="cash_injection"
          bind:group={mode}
          class="accent-[var(--accent)]"
        />
        <span class="text-[var(--text)]">Cash Injection</span>
      </label>
      {#if mode === "cash_injection"}
        <div class="inline-flex items-center gap-1.5">
          <span class="text-[var(--muted)]">New Cash:</span>
          <input
            type="number"
            min="0"
            step="1000"
            bind:value={cashAmount}
            class="w-28 px-2 py-1 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)] tabular-nums"
          />
          <button
            type="button"
            class="px-2.5 py-1 rounded bg-[var(--accent)] text-white font-medium cursor-pointer"
            onclick={computeRebalance}
          >
            Recalculate
          </button>
        </div>
      {/if}
    </div>

    {#if plan}
      <div class="flex items-center gap-4 tabular-nums">
        <span class="text-[var(--muted)]">
          Est. Tax Drag:
          <strong class="text-amber-600 dark:text-amber-400 ml-1">
            {formatMoney(plan.totalEstimatedTax)}
          </strong>
        </span>
      </div>
    {/if}
  </div>

  {#if errorMsg}
    <div
      class="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-600 dark:text-rose-400"
    >
      {errorMsg}
    </div>
  {/if}

  <div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] overflow-hidden">
    {#if loading && !plan}
      <div class="p-8 text-center text-xs text-[var(--muted)]">Calculating rebalance plan...</div>
    {:else if !plan || plan.items.length === 0}
      <div class="p-8 text-center text-xs text-[var(--muted)]">
        Set target percentages on leaf categories to generate a rebalance plan.
      </div>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse text-xs">
          <thead>
            <tr class="border-b border-[var(--border)] text-[var(--muted)] bg-[var(--bg)]">
              <th class="py-2.5 px-3 font-medium">Category</th>
              <th class="py-2.5 px-3 font-medium text-right">Current %</th>
              <th class="py-2.5 px-3 font-medium text-right">Target %</th>
              <th class="py-2.5 px-3 font-medium text-right">Current Value</th>
              <th class="py-2.5 px-3 font-medium text-right">Target Value</th>
              <th class="py-2.5 px-3 font-medium text-center">Action</th>
              <th class="py-2.5 px-3 font-medium text-right">Trade Amount</th>
              <th class="py-2.5 px-3 font-medium text-right">Est. Tax</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)]">
            {#each plan.items as item (item.name)}
              <tr>
                <td class="py-2.5 px-3 font-medium text-[var(--text)]">
                  <div>{item.name}</div>
                  {#if item.taxNote}
                    <div class="text-[11px] text-[var(--muted)]">{item.taxNote}</div>
                  {/if}
                </td>
                <td class="py-2.5 px-3 text-right tabular-nums">{item.current.toFixed(1)}%</td>
                <td class="py-2.5 px-3 text-right tabular-nums text-[var(--muted)]">
                  {item.target.toFixed(1)}%
                </td>
                <td class="py-2.5 px-3 text-right tabular-nums">
                  {formatMoney(item.marketAmount)}
                </td>
                <td class="py-2.5 px-3 text-right tabular-nums">
                  {formatMoney(item.targetAmount)}
                </td>
                <td class="py-2.5 px-3 text-center">
                  <span class="px-2 py-0.5 rounded font-semibold {actionBadgeClass(item.action)}">
                    {item.action}
                  </span>
                </td>
                <td class="py-2.5 px-3 text-right tabular-nums font-medium">
                  {item.action === "HOLD" ? "—" : formatMoney(item.amount)}
                </td>
                <td class="py-2.5 px-3 text-right tabular-nums text-amber-600 dark:text-amber-400">
                  {item.estimatedTax > 0 ? formatMoney(item.estimatedTax) : "—"}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</div>
