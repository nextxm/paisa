<script lang="ts">
  import { formatMoney } from "$lib/api";
  import {
    filterUnclassifiedItems,
    toNum,
    type TaxonomyUnclassifiedItem
  } from "$lib/taxonomy_helpers";

  let {
    items,
    unclassifiedAmount,
    onAssign
  }: {
    items: TaxonomyUnclassifiedItem[];
    unclassifiedAmount: number;
    onAssign: (account: string, commodity: string, marketAmount: number) => void;
  } = $props();

  let searchQuery = $state("");
  let filtered = $derived(filterUnclassifiedItems(items, searchQuery));
</script>

<div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] flex flex-col min-w-0">
  <div class="px-4 py-3 border-b border-[var(--border)] space-y-2">
    <div class="flex items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-[var(--text)]">Without Classification</h3>
      <span class="text-xs font-semibold tabular-nums text-amber-600 dark:text-amber-400">
        {formatMoney(unclassifiedAmount)}
      </span>
    </div>
    <p class="text-xs text-[var(--muted)]">
      Unassigned or partially split (&lt;100%) active holdings
    </p>
    <input
      type="text"
      bind:value={searchQuery}
      placeholder="Filter account or commodity..."
      class="w-full text-xs px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)] focus:outline-none focus:ring-1 focus:ring-[var(--accent)]"
    />
  </div>

  <div class="p-3 space-y-2 overflow-y-auto max-h-[480px]">
    {#if filtered.length === 0}
      <div class="text-xs text-[var(--muted)] text-center py-6">
        {items.length === 0
          ? "All active holdings are 100% classified."
          : "No matching unclassified holdings."}
      </div>
    {:else}
      {#each filtered as item (`${item.account}:${item.commodity}`)}
        <div
          class="p-2.5 rounded-lg border border-[var(--border)] bg-[var(--bg)] space-y-1.5 text-xs"
        >
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="font-semibold text-[var(--text)] truncate">{item.commodity}</div>
              <div class="text-[var(--muted)] truncate">{item.account}</div>
            </div>
            <span class="font-semibold tabular-nums shrink-0 text-[var(--text)]">
              {formatMoney(toNum(item.unassigned_amount))}
            </span>
          </div>
          <div class="flex items-center justify-between gap-2 pt-1">
            <span
              class="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-600 dark:text-amber-400 font-medium tabular-nums"
            >
              {item.unassigned_pct.toFixed(0)}% unassigned
            </span>
            <button
              type="button"
              class="px-2.5 py-1 rounded bg-[var(--accent)] text-white font-medium hover:opacity-90 cursor-pointer"
              onclick={() => onAssign(item.account, item.commodity, toNum(item.market_amount))}
            >
              Assign / Split
            </button>
          </div>
        </div>
      {/each}
    {/if}
  </div>
</div>
