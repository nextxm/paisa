<script lang="ts">
  import { getHeatmapCellStyle, type MonthlyReturnYear } from "$lib/gain_helpers";
  import { ChevronDown, ChevronRight } from "lucide-svelte";

  let { returns }: { returns: MonthlyReturnYear[] } = $props();

  const MONTH_LABELS = [
    "Jan",
    "Feb",
    "Mar",
    "Apr",
    "May",
    "Jun",
    "Jul",
    "Aug",
    "Sep",
    "Oct",
    "Nov",
    "Dec"
  ];
  const MONTH_KEYS = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"];

  let collapsed = $state(false);
</script>

{#if returns.length > 0}
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
    <button
      type="button"
      onclick={() => (collapsed = !collapsed)}
      class="w-full px-4 py-2.5 flex items-center justify-between gap-2 text-left hover:bg-[var(--bg)]/40 transition-colors cursor-pointer"
    >
      <div class="flex items-center gap-2">
        {#if collapsed}
          <ChevronRight class="w-4 h-4 text-[var(--muted)]" />
        {:else}
          <ChevronDown class="w-4 h-4 text-[var(--muted)]" />
        {/if}
        <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Monthly &amp; Yearly Returns (TWR)
        </span>
        <span class="text-[11px] text-[var(--muted)]">({returns.length} yr)</span>
      </div>
      <div class="hidden sm:flex items-center gap-2.5 text-[11px] text-[var(--muted)]">
        <span class="inline-flex items-center gap-1">
          <span class="w-2.5 h-2.5 rounded-xs bg-rose-500/35 border border-rose-500/50"></span>
          Loss
        </span>
        <span class="inline-flex items-center gap-1">
          <span class="w-2.5 h-2.5 rounded-xs bg-emerald-500/35 border border-emerald-500/50"
          ></span>
          Gain
        </span>
      </div>
    </button>

    {#if !collapsed}
      <div class="border-t border-[var(--border)] overflow-x-auto">
        <table class="w-full text-[11px] tabular-nums border-collapse">
          <thead>
            <tr class="border-b border-[var(--border)] text-[var(--muted)]">
              <th class="px-3 py-1.5 text-left font-medium sticky left-0 bg-[var(--surface)]"
                >Year</th
              >
              {#each MONTH_LABELS as m}
                <th class="px-1.5 py-1.5 text-center font-medium min-w-[50px]">{m}</th>
              {/each}
              <th
                class="px-2.5 py-1.5 text-right font-semibold border-l border-[var(--border)] min-w-[60px]"
                >YTD</th
              >
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)]/60">
            {#each returns as row (row.year)}
              {@const ytdStyle = getHeatmapCellStyle(row.ytd, 25)}
              <tr>
                <td
                  class="px-3 py-1.5 font-semibold text-[var(--text)] sticky left-0 bg-[var(--surface)]"
                  >{row.year}</td
                >
                {#each MONTH_KEYS as mk}
                  {@const val = row.months?.[mk]}
                  {@const cell = getHeatmapCellStyle(val, 10)}
                  <td
                    class="px-1.5 py-1.5 text-center {cell.textClass}"
                    style="background-color: {cell.bg};"
                  >
                    {cell.label}
                  </td>
                {/each}
                <td
                  class="px-2.5 py-1.5 text-right font-semibold border-l border-[var(--border)] {ytdStyle.textClass}"
                  style="background-color: {ytdStyle.bg};"
                >
                  {ytdStyle.label}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{/if}
