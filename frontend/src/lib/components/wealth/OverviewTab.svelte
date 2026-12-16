<script lang="ts">
  import { Info } from "lucide-svelte";
  import { formatMoney } from "$lib/api";
  import LineAreaChart from "$lib/components/LineAreaChart.svelte";
  import type { FetchExplainParams } from "$lib/explain";
  import type { NetworthPoint } from "$lib/networth_chart";

  let {
    latestPoint,
    xirr,
    windowedTimeline,
    showFxImpact = $bindable(false),
    reportCurrency = "",
    openExplain
  }: {
    latestPoint?: NetworthPoint | null;
    xirr: number;
    windowedTimeline: NetworthPoint[];
    showFxImpact?: boolean;
    reportCurrency?: string;
    openExplain: (params: FetchExplainParams) => void;
  } = $props();
</script>

<div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-4">
  <button
    type="button"
    onclick={() =>
      openExplain({
        metric: "networth",
        scope: "networth",
        reportCurrency: reportCurrency || undefined
      })}
    class="text-left rounded-xl bg-[var(--surface)] border border-[var(--border)] border-l-2 border-l-[var(--accent)] p-4 hover:border-[var(--accent)] transition-colors cursor-pointer group/audit"
    title="Show Net Worth calculation"
  >
    <div
      class="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]"
    >
      <span>Net Worth</span>
      <Info class="w-3.5 h-3.5 opacity-50 group-hover/audit:opacity-100" />
    </div>
    <div class="text-2xl font-bold tracking-tight tabular-nums mt-1">
      {formatMoney(latestPoint?.balanceAmount || 0)}
    </div>
  </button>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Total Gain
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2 py-0.5 rounded-md text-lg font-semibold tabular-nums {(latestPoint?.gainAmount ||
          0) >= 0
          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {(latestPoint?.gainAmount || 0) > 0 ? "+" : ""}{formatMoney(latestPoint?.gainAmount || 0)}
      </span>
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      Inv. Return
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2 py-0.5 rounded-md text-lg font-semibold tabular-nums {(latestPoint?.investment_return ||
          0) >= 0
          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {(latestPoint?.investment_return ?? latestPoint?.gainAmount ?? 0) > 0
          ? "+"
          : ""}{formatMoney(latestPoint?.investment_return ?? latestPoint?.gainAmount ?? 0)}
      </span>
    </div>
  </div>
  <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
    <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
      FX Impact
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2 py-0.5 rounded-md text-lg font-semibold tabular-nums {(latestPoint?.fx_impact ||
          0) >= 0
          ? 'bg-[var(--warning)]/12 text-[var(--warning)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {(latestPoint?.fx_impact || 0) > 0 ? "+" : ""}{formatMoney(latestPoint?.fx_impact || 0)}
      </span>
    </div>
  </div>
  <button
    type="button"
    onclick={() => openExplain({ metric: "xirr", scope: "networth" })}
    class="text-left rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 hover:border-[var(--accent)] transition-colors cursor-pointer group/audit"
    title="Show Portfolio XIRR calculation"
  >
    <div
      class="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]"
    >
      <span>Portfolio XIRR</span>
      <Info class="w-3.5 h-3.5 opacity-50 group-hover/audit:opacity-100" />
    </div>
    <div class="mt-1.5">
      <span
        class="inline-flex items-center px-2 py-0.5 rounded-md text-lg font-semibold tabular-nums {xirr >=
        0
          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
          : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
      >
        {xirr > 0 ? "+" : ""}{xirr.toFixed(1)}%
      </span>
    </div>
  </button>
</div>

<div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
  <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]">
    <span class="font-semibold uppercase tracking-wider">Net Worth Timeline</span>
    <div class="flex flex-wrap items-center gap-4">
      <label class="inline-flex items-center gap-1.5 cursor-pointer text-[var(--text)]">
        <input type="checkbox" bind:checked={showFxImpact} />
        Show FX Impact
      </label>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-3 h-0.5 bg-[var(--accent)] inline-block"></span>
        Net Worth
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-3 h-0.5 bg-[var(--muted)] inline-block"></span>
        Net Investment
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--gain)]/40 inline-block"></span>
        Gain
      </span>
      <span class="inline-flex items-center gap-1.5">
        <span class="w-2.5 h-2.5 rounded-xs bg-[var(--loss)]/40 inline-block"></span>
        Loss
      </span>
      {#if showFxImpact}
        <span class="inline-flex items-center gap-1.5">
          <span class="w-2.5 h-2.5 rounded-xs bg-[var(--accent)]/30 inline-block"></span>
          Investment Return
        </span>
        <span class="inline-flex items-center gap-1.5">
          <span class="w-2.5 h-2.5 rounded-xs bg-[var(--warning)]/40 inline-block"></span>
          FX Impact
        </span>
      {/if}
    </div>
  </div>
  <LineAreaChart data={windowedTimeline} {showFxImpact} />
</div>
