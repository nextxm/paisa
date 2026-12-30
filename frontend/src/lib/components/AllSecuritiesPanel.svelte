<script lang="ts">
  import { formatMoney } from "$lib/api";
  import { ChevronDown, ChevronRight } from "lucide-svelte";

  export interface SecurityOverviewItem {
    commodity: string;
    name: string;
    type?: string;
    quote_commodity?: string;
    source?: string;
    latest_price: number;
    latest_date?: string;
    change_1d_pct?: number | null;
    high_52w?: number | null;
    low_52w?: number | null;
    ath?: number | null;
    drawdown_ath_pct?: number | null;
    held_units: number;
    market_value: number;
    sparkline?: number[];
  }

  let {
    items,
    searchQuery = ""
  }: {
    items: SecurityOverviewItem[];
    searchQuery?: string;
  } = $props();

  let collapsed = $state(false);
  let heldOnly = $state(false);

  let filtered = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return items.filter((it) => {
      if (heldOnly && it.held_units <= 0) return false;
      if (!q) return true;
      return (
        it.commodity.toLowerCase().includes(q) ||
        it.name.toLowerCase().includes(q) ||
        (it.type ?? "").toLowerCase().includes(q) ||
        (it.source ?? "").toLowerCase().includes(q)
      );
    });
  });

  function buildSparkPath(vals: number[] | undefined): string {
    if (!vals || vals.length < 2) return "";
    const min = Math.min(...vals);
    const max = Math.max(...vals);
    const span = max - min || 1;
    const w = 72;
    const h = 22;
    return vals
      .map((v, i) => {
        const x = (i / (vals.length - 1)) * w;
        const y = h - 2 - ((v - min) / span) * (h - 4);
        return `${i === 0 ? "M" : "L"} ${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");
  }

  function rangePosPct(curr: number, low?: number | null, high?: number | null): number {
    if (low == null || high == null || high <= low) return 50;
    return Math.max(0, Math.min(100, ((curr - low) / (high - low)) * 100));
  }
</script>

{#if items.length > 0}
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
    <div class="px-4 py-2.5 flex flex-wrap items-center justify-between gap-2">
      <button
        type="button"
        onclick={() => (collapsed = !collapsed)}
        class="flex items-center gap-2 text-left cursor-pointer"
      >
        {#if collapsed}
          <ChevronRight class="w-4 h-4 text-[var(--muted)]" />
        {:else}
          <ChevronDown class="w-4 h-4 text-[var(--muted)]" />
        {/if}
        <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          All Securities
        </span>
        <span class="text-[11px] text-[var(--muted)]">({filtered.length} of {items.length})</span>
      </button>

      <label class="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer">
        <input type="checkbox" bind:checked={heldOnly} class="accent-[var(--accent)]" />
        Held only
      </label>
    </div>

    {#if !collapsed}
      <div class="border-t border-[var(--border)] overflow-x-auto max-h-[380px] overflow-y-auto">
        <table class="w-full text-xs tabular-nums border-collapse">
          <thead class="sticky top-0 bg-[var(--surface)] border-b border-[var(--border)]">
            <tr class="text-[var(--muted)] text-left">
              <th class="px-3 py-2 font-medium">Security</th>
              <th class="px-3 py-2 text-right font-medium">Latest</th>
              <th class="px-3 py-2 text-right font-medium">1D</th>
              <th class="px-3 py-2 text-center font-medium">Trend</th>
              <th class="px-3 py-2 font-medium">52W Range</th>
              <th class="px-3 py-2 text-right font-medium">ATH / Drawdown</th>
              <th class="px-3 py-2 text-right font-medium">Held</th>
              <th class="px-3 py-2 text-right font-medium">Market Value</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)]/60">
            {#each filtered as it (it.commodity)}
              {@const sparkPath = buildSparkPath(it.sparkline)}
              {@const pos = rangePosPct(it.latest_price, it.low_52w, it.high_52w)}
              {@const sparkUp =
                it.sparkline && it.sparkline.length >= 2
                  ? it.sparkline[it.sparkline.length - 1] >= it.sparkline[0]
                  : true}
              <tr class="hover:bg-[var(--bg)]/30">
                <td class="px-3 py-2">
                  <div class="font-medium text-[var(--text)]">{it.commodity}</div>
                  <div class="text-[10px] text-[var(--muted)]">
                    {it.type || "security"}{it.source ? ` · ${it.source}` : ""}
                  </div>
                </td>
                <td class="px-3 py-2 text-right">
                  <div class="font-medium">
                    {it.latest_price > 0 ? it.latest_price.toFixed(2) : "—"}
                  </div>
                  {#if it.latest_date}
                    <div class="text-[10px] text-[var(--muted)]">{it.latest_date}</div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right">
                  {#if it.change_1d_pct != null}
                    <span
                      class={it.change_1d_pct >= 0
                        ? "text-[var(--gain)] font-medium"
                        : "text-[var(--loss)] font-medium"}
                    >
                      {it.change_1d_pct >= 0 ? "+" : ""}{it.change_1d_pct.toFixed(2)}%
                    </span>
                  {:else}
                    <span class="text-[var(--muted)]">—</span>
                  {/if}
                </td>
                <td class="px-3 py-2 text-center">
                  {#if sparkPath}
                    <svg viewBox="0 0 72 22" class="w-[72px] h-[22px] inline-block">
                      <path
                        d={sparkPath}
                        fill="none"
                        stroke={sparkUp ? "#10b981" : "#ef4444"}
                        stroke-width="1.5"
                      />
                    </svg>
                  {:else}
                    <span class="text-[var(--muted)]">—</span>
                  {/if}
                </td>
                <td class="px-3 py-2 min-w-[130px]">
                  {#if it.low_52w != null && it.high_52w != null}
                    <div class="flex justify-between text-[10px] text-[var(--muted)] mb-0.5">
                      <span>{it.low_52w.toFixed(1)}</span>
                      <span>{it.high_52w.toFixed(1)}</span>
                    </div>
                    <div class="h-1.5 rounded-full bg-[var(--border)] relative">
                      <div
                        class="w-2 h-2 rounded-full bg-[var(--accent)] absolute -top-[1px] -translate-x-1/2"
                        style="left: {pos}%"
                      ></div>
                    </div>
                  {:else}
                    <span class="text-[var(--muted)]">—</span>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right">
                  {#if it.ath != null && it.drawdown_ath_pct != null}
                    <div>{it.ath.toFixed(2)}</div>
                    <div
                      class="text-[10px] font-medium {it.drawdown_ath_pct >= -0.01
                        ? 'text-[var(--gain)]'
                        : 'text-[var(--loss)]'}"
                    >
                      {it.drawdown_ath_pct.toFixed(1)}%
                    </div>
                  {:else}
                    <span class="text-[var(--muted)]">—</span>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right">
                  {it.held_units > 0 ? it.held_units.toFixed(2) : "—"}
                </td>
                <td class="px-3 py-2 text-right font-medium">
                  {it.market_value > 0 ? formatMoney(it.market_value) : "—"}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{/if}
