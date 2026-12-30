<script lang="ts">
  import { formatMoney } from "$lib/api";
  import { filterPortfolioTrades, type PortfolioTradesResponse } from "$lib/gain_helpers";
  import { ChevronDown, ChevronRight, Search } from "lucide-svelte";

  let { data }: { data: PortfolioTradesResponse | null } = $props();

  let collapsed = $state(true);
  let statusFilter = $state<"all" | "closed" | "open">("all");
  let searchQuery = $state("");

  let filteredTrades = $derived(
    data ? filterPortfolioTrades(data.trades ?? [], statusFilter, searchQuery) : []
  );
</script>

{#if data && data.trades.length > 0}
  {@const s = data.summary}
  {@const realized = Number(s.realized_pnl) || 0}
  {@const unrealized = Number(s.unrealized_pnl) || 0}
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
          Round-Trip Trades (FIFO)
        </span>
        <span class="text-[11px] text-[var(--muted)]">
          ({s.closed_trades} closed · {s.open_trades} open)
        </span>
      </button>

      <div class="flex flex-wrap items-center gap-4 text-[11px] tabular-nums">
        {#if s.closed_trades > 0}
          <span>
            <span class="text-[var(--muted)]">Win Rate:</span>
            <strong class="ml-1">{s.win_rate_pct.toFixed(1)}%</strong>
          </span>
          <span>
            <span class="text-[var(--muted)]">Realized:</span>
            <strong class="ml-1 {realized >= 0 ? 'text-[var(--gain)]' : 'text-[var(--loss)]'}">
              {realized >= 0 ? "+" : ""}{formatMoney(realized)}
            </strong>
          </span>
        {/if}
        <span>
          <span class="text-[var(--muted)]">Unrealized:</span>
          <strong class="ml-1 {unrealized >= 0 ? 'text-[var(--gain)]' : 'text-[var(--loss)]'}">
            {unrealized >= 0 ? "+" : ""}{formatMoney(unrealized)}
          </strong>
        </span>
        <span>
          <span class="text-[var(--muted)]">Avg Hold:</span>
          <strong class="ml-1">{s.avg_holding_days.toFixed(0)}d</strong>
        </span>
      </div>
    </div>

    {#if !collapsed}
      <div class="border-t border-[var(--border)]">
        <div
          class="px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 bg-[var(--bg)]/30"
        >
          <div
            class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--bg)] p-0.5 text-xs"
          >
            {#each [{ id: "all", label: `All (${s.total_trades})` }, { id: "closed", label: `Closed (${s.closed_trades})` }, { id: "open", label: `Open (${s.open_trades})` }] as opt}
              <button
                type="button"
                onclick={() => (statusFilter = opt.id as "all" | "closed" | "open")}
                class="px-2.5 py-1 rounded-md cursor-pointer transition-colors {statusFilter ===
                opt.id
                  ? 'bg-[var(--surface)] text-[var(--text)] font-medium'
                  : 'text-[var(--muted)] hover:text-[var(--text)]'}"
              >
                {opt.label}
              </button>
            {/each}
          </div>

          <div class="relative">
            <Search
              class="w-3.5 h-3.5 text-[var(--muted)] absolute left-2.5 top-1/2 -translate-y-1/2"
            />
            <input
              type="text"
              bind:value={searchQuery}
              placeholder="Filter commodity or account..."
              class="pl-7 pr-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs text-[var(--text)] w-56"
            />
          </div>
        </div>

        <div class="overflow-x-auto max-h-[380px] overflow-y-auto">
          <table class="w-full text-xs tabular-nums border-collapse">
            <thead class="sticky top-0 bg-[var(--surface)] border-b border-[var(--border)]">
              <tr class="text-[var(--muted)] text-left">
                <th class="px-3 py-2 font-medium">Commodity</th>
                <th class="px-3 py-2 font-medium">Status</th>
                <th class="px-3 py-2 font-medium">Entry → Exit</th>
                <th class="px-3 py-2 text-right font-medium">Days</th>
                <th class="px-3 py-2 text-right font-medium">Units</th>
                <th class="px-3 py-2 text-right font-medium">Entry / Exit</th>
                <th class="px-3 py-2 text-right font-medium">Cost Basis</th>
                <th class="px-3 py-2 text-right font-medium">Value / Proceeds</th>
                <th class="px-3 py-2 text-right font-medium">Net P&amp;L</th>
                <th class="px-3 py-2 text-right font-medium">Return</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)]/60">
              {#each filteredTrades as tr, idx (`${tr.account}-${tr.commodity}-${tr.entry_date}-${tr.exit_date ?? "open"}-${idx}`)}
                {@const pnl = Number(tr.net_pnl) || 0}
                <tr class="hover:bg-[var(--bg)]/30">
                  <td class="px-3 py-2">
                    <div class="font-medium text-[var(--text)]">{tr.commodity}</div>
                    <div class="text-[10px] text-[var(--muted)] truncate max-w-[180px]">
                      {tr.account}
                    </div>
                  </td>
                  <td class="px-3 py-2">
                    <span
                      class="px-1.5 py-0.5 rounded text-[10px] font-medium {tr.status === 'closed'
                        ? 'bg-slate-500/15 text-[var(--muted)]'
                        : 'bg-sky-500/15 text-sky-600 dark:text-sky-400'}"
                    >
                      {tr.status === "closed" ? "Closed" : "Open"}
                    </span>
                  </td>
                  <td class="px-3 py-2 text-[var(--muted)]">
                    {tr.entry_date} → {tr.exit_date ?? "Now"}
                  </td>
                  <td class="px-3 py-2 text-right">{tr.holding_days}d</td>
                  <td class="px-3 py-2 text-right">{Number(tr.units).toFixed(2)}</td>
                  <td class="px-3 py-2 text-right text-[var(--muted)]">
                    {Number(tr.entry_price).toFixed(2)} / {Number(tr.exit_price).toFixed(2)}
                  </td>
                  <td class="px-3 py-2 text-right">{formatMoney(Number(tr.cost_basis) || 0)}</td>
                  <td class="px-3 py-2 text-right">{formatMoney(Number(tr.proceeds) || 0)}</td>
                  <td
                    class="px-3 py-2 text-right font-medium {pnl >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {pnl >= 0 ? "+" : ""}{formatMoney(pnl)}
                  </td>
                  <td
                    class="px-3 py-2 text-right font-semibold {tr.return_pct >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {tr.return_pct >= 0 ? "+" : ""}{tr.return_pct.toFixed(2)}%
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  </div>
{/if}
