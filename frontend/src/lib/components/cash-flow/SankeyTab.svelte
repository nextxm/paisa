<script lang="ts">
  import { formatMoney } from "$lib/api";
  import SankeyChart from "$lib/components/SankeyChart.svelte";

  export interface SankeyLink {
    source: string;
    target: string;
    value: number;
  }

  let {
    sankeyExpenseOnly = $bindable(false),
    sankeyFrom = $bindable(""),
    sankeyTo = $bindable(""),
    sankeyCustomRange = $bindable(false),
    sankeyLoading,
    sankeyLinks,
    onResetRange
  }: {
    sankeyExpenseOnly: boolean;
    sankeyFrom: string;
    sankeyTo: string;
    sankeyCustomRange: boolean;
    sankeyLoading: boolean;
    sankeyLinks: SankeyLink[];
    onResetRange: () => void;
  } = $props();
</script>

<div class="space-y-5">
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex flex-wrap items-center justify-between gap-3 text-xs"
  >
    <div class="flex items-center gap-3">
      <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">Flow Filter</span>
      <label class="inline-flex items-center gap-1.5 cursor-pointer">
        <input type="checkbox" bind:checked={sankeyExpenseOnly} />
        Expenses only
      </label>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <input
        type="date"
        bind:value={sankeyFrom}
        oninput={() => (sankeyCustomRange = true)}
        class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
      />
      <span class="text-[var(--muted)]">to</span>
      <input
        type="date"
        bind:value={sankeyTo}
        oninput={() => (sankeyCustomRange = true)}
        class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
      />
      {#if sankeyCustomRange}
        <button
          type="button"
          onclick={onResetRange}
          class="px-2.5 py-1 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
        >
          Reset
        </button>
      {/if}
    </div>
  </div>

  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5">
    {#if sankeyLoading}
      <div class="h-48 animate-pulse"></div>
    {:else}
      <SankeyChart links={sankeyLinks} />
    {/if}
  </div>

  {#if sankeyLinks.length > 0}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              <th class="py-2.5 px-4 font-medium">From</th>
              <th class="py-2.5 px-4 font-medium">To</th>
              <th class="py-2.5 px-4 text-right font-medium">Flow</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each sankeyLinks.slice(0, 40) as link}
              <tr class="hover:bg-[var(--surface-elevated)]/50">
                <td class="py-2 px-4 text-[var(--muted)]">{link.source}</td>
                <td class="py-2 px-4 font-medium">{link.target}</td>
                <td class="py-2 px-4 text-right font-semibold">{formatMoney(link.value)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
