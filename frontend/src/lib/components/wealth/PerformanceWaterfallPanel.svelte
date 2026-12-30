<script lang="ts">
  import { formatMoney } from "$lib/api";
  import {
    buildWaterfallBars,
    type PerformanceWaterfallPeriod,
    type PortfolioPeriodSummary
  } from "$lib/gain_helpers";
  import { ChevronDown, ChevronRight } from "lucide-svelte";

  let {
    waterfalls,
    customSummary = null
  }: { waterfalls: PerformanceWaterfallPeriod[]; customSummary?: PortfolioPeriodSummary | null } =
    $props();

  let collapsed = $state(false);
  let selectedPeriod = $state<string>("ALL");

  let allWaterfalls = $derived.by(() => {
    if (!customSummary) return waterfalls;
    return [customSummary.waterfall, ...waterfalls];
  });

  $effect(() => {
    if (customSummary) {
      selectedPeriod = customSummary.waterfall.period;
    } else if (selectedPeriod === "CUSTOM") {
      selectedPeriod = "ALL";
    }
  });

  let active = $derived.by(() => {
    if (allWaterfalls.length === 0) return null;
    return (
      allWaterfalls.find((w) => w.period === selectedPeriod) ??
      allWaterfalls[allWaterfalls.length - 1]
    );
  });

  let bars = $derived(active ? buildWaterfallBars(active) : []);

  let chartRange = $derived.by(() => {
    if (bars.length === 0) return { min: 0, max: 1 };
    let min = 0;
    let max = 0;
    for (const b of bars) {
      min = Math.min(min, b.from, b.to);
      max = Math.max(max, b.from, b.to);
    }
    if (max - min < 1) max = min + 1;
    return { min, max };
  });

  const svgW = 560;
  const svgH = 165;
  const padX = 24;
  const padTop = 18;
  const padBot = 26;
  const plotH = svgH - padTop - padBot;

  function yPos(val: number, min: number, max: number): number {
    return padTop + ((max - val) / (max - min)) * plotH;
  }
</script>

{#if waterfalls.length > 0 && active}
  {@const contrib = Number(active.contributions) || 0}
  {@const withdraw = Number(active.withdrawals) || 0}
  {@const netFlows = Number(active.net_flows) || 0}
  {@const priceGain = Number(active.price_gain) || 0}
  {@const fxGain = Number(active.fx_gain) || 0}
  {@const income = Number(active.income) || 0}
  {@const totalReturn = Number(active.total_return) || 0}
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
          Performance Waterfall
        </span>
        <span class="text-[11px] text-[var(--muted)]">
          ({active.start_date} → {active.end_date})
        </span>
      </button>

      <div class="flex flex-wrap items-center gap-1" role="group" aria-label="Waterfall period">
        {#each allWaterfalls as wf (wf.period)}
          <button
            type="button"
            onclick={() => {
              selectedPeriod = wf.period;
              collapsed = false;
            }}
            class="px-2 py-0.5 rounded-md text-[11px] font-medium cursor-pointer transition-colors {active.period ===
            wf.period
              ? 'bg-[var(--accent)] text-white'
              : 'bg-[var(--bg)] text-[var(--muted)] hover:text-[var(--text)] border border-[var(--border)]'}"
          >
            {wf.period}
          </button>
        {/each}
      </div>
    </div>

    {#if !collapsed}
      <div
        class="border-t border-[var(--border)] p-4 grid grid-cols-1 lg:grid-cols-12 gap-4 items-center"
      >
        <!-- SVG Waterfall -->
        <div class="lg:col-span-7 overflow-x-auto">
          <svg viewBox="0 0 {svgW} {svgH}" class="w-full min-w-[360px] h-44">
            {#each bars as bar, idx (bar.id)}
              {@const colW = (svgW - padX * 2) / bars.length}
              {@const barW = Math.min(54, colW * 0.56)}
              {@const x = padX + idx * colW + (colW - barW) / 2}
              {@const y1 = yPos(Math.max(bar.from, bar.to), chartRange.min, chartRange.max)}
              {@const y2 = yPos(Math.min(bar.from, bar.to), chartRange.min, chartRange.max)}
              {@const h = Math.max(2, y2 - y1)}
              {@const fill =
                bar.kind === "total"
                  ? "var(--accent)"
                  : bar.kind === "positive"
                    ? "#10b981"
                    : "#ef4444"}
              {#if idx > 0}
                {@const prevBar = bars[idx - 1]}
                {@const prevX = padX + (idx - 1) * colW + (colW - barW) / 2 + barW}
                {@const connY = yPos(prevBar.to, chartRange.min, chartRange.max)}
                <line
                  x1={prevX}
                  y1={connY}
                  x2={x}
                  y2={connY}
                  stroke="var(--border)"
                  stroke-dasharray="3 2"
                />
              {/if}
              <rect {x} y={y1} width={barW} height={h} rx="4" {fill} fill-opacity="0.85" />
              <text
                x={x + barW / 2}
                y={Math.max(11, y1 - 4)}
                text-anchor="middle"
                fill="currentColor"
                font-size="10"
                font-weight="600"
              >
                {bar.kind !== "total" && bar.amount >= 0 ? "+" : ""}{formatMoney(bar.amount)}
              </text>
              <text
                x={x + barW / 2}
                y={svgH - 8}
                text-anchor="middle"
                fill="var(--muted)"
                font-size="10"
              >
                {bar.label}
              </text>
            {/each}
          </svg>
        </div>

        <!-- Reconciliation Bridge Table -->
        <div class="lg:col-span-5 text-xs tabular-nums space-y-1.5">
          <div class="flex justify-between py-1 border-b border-[var(--border)]/60">
            <span class="text-[var(--muted)]">Starting Value</span>
            <span class="font-medium">{formatMoney(Number(active.starting_value) || 0)}</span>
          </div>
          <div class="flex justify-between py-1">
            <span class="text-[var(--muted)]">+ Contributions</span>
            <span>+{formatMoney(contrib)}</span>
          </div>
          {#if withdraw > 0}
            <div class="flex justify-between py-1">
              <span class="text-[var(--muted)]">− Withdrawals</span>
              <span>−{formatMoney(withdraw)}</span>
            </div>
          {/if}
          <div class="flex justify-between py-1 border-b border-[var(--border)]/60">
            <span class="text-[var(--muted)]">Net Flows</span>
            <span class="font-medium">{netFlows >= 0 ? "+" : ""}{formatMoney(netFlows)}</span>
          </div>
          <div class="flex justify-between py-1">
            <span class="text-[var(--muted)]">+ Capital / Price Gains</span>
            <span
              class={priceGain >= 0
                ? "text-[var(--gain)] font-medium"
                : "text-[var(--loss)] font-medium"}
            >
              {priceGain >= 0 ? "+" : ""}{formatMoney(priceGain)}
            </span>
          </div>
          {#if Math.abs(fxGain) > 0.01}
            <div class="flex justify-between pl-3 text-[11px] text-[var(--muted)]">
              <span>↳ FX Impact</span>
              <span>{fxGain >= 0 ? "+" : ""}{formatMoney(fxGain)}</span>
            </div>
          {/if}
          <div
            class="flex justify-between py-1.5 border-t border-b border-[var(--border)] font-semibold text-[var(--text)]"
          >
            <span>= Ending Value</span>
            <span>{formatMoney(Number(active.ending_value) || 0)}</span>
          </div>
          {#if Math.abs(income) > 0.01}
            <div class="flex justify-between pt-1 text-[11px]">
              <span class="text-[var(--muted)]">+ Cash Income (Dividends / Int.)</span>
              <span class="text-[var(--gain)]">+{formatMoney(income)}</span>
            </div>
            <div class="flex justify-between text-[11px] font-semibold">
              <span class="text-[var(--muted)]">Total Period Return</span>
              <span class={totalReturn >= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
                {totalReturn >= 0 ? "+" : ""}{formatMoney(totalReturn)}
              </span>
            </div>
          {/if}
        </div>
      </div>
    {/if}
  </div>
{/if}
