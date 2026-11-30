<script module lang="ts">
  export type { BarTrendLabels, MonthlyBarPoint } from "$lib/bar_trend_chart";
</script>

<script lang="ts">
  import dayjs from "dayjs";
  import { formatMoney } from "$lib/api";
  import {
    getBarTrendSeriesVisibility,
    getBarTrendTooltipEntries,
    type BarTrendLabels,
    type MonthlyBarPoint
  } from "$lib/bar_trend_chart";

  let {
    data,
    granularity = "monthly",
    labels = {}
  }: {
    data: MonthlyBarPoint[];
    granularity?: "monthly" | "yearly";
    labels?: BarTrendLabels;
  } = $props();

  let container = $state<HTMLDivElement | null>(null);
  let width = $state(640);
  let hoveredIndex = $state<number | null>(null);
  let pointerX = $state(0);
  let pointerY = $state(0);

  function updatePointer(e: MouseEvent) {
    if (!container) return;
    const rect = container.getBoundingClientRect();
    pointerX = e.clientX - rect.left;
    pointerY = e.clientY - rect.top;
  }

  $effect(() => {
    if (!container) return;
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry) {
        width = Math.max(280, entry.contentRect.width);
      }
    });
    observer.observe(container);
    return () => observer.disconnect();
  });

  const height = 240;
  const margin = { top: 16, right: 16, bottom: 28, left: 64 };
  const plotWidth = $derived(Math.max(100, width - margin.left - margin.right));
  const plotHeight = height - margin.top - margin.bottom;

  const visibility = $derived(getBarTrendSeriesVisibility(data));
  const hasIncome = $derived(visibility.hasIncome);
  const hasExpenses = $derived(visibility.hasExpenses);
  const hasInvestment = $derived(visibility.hasInvestment);
  const hasLiabilities = $derived(visibility.hasLiabilities);

  const activeSeriesCount = $derived(
    Math.max(
      1,
      (hasIncome ? 1 : 0) +
        (hasExpenses ? 1 : 0) +
        (hasInvestment ? 1 : 0) +
        (hasLiabilities ? 1 : 0)
    )
  );

  const maxVal = $derived.by(() => {
    let m = 0;
    for (const d of data) {
      m = Math.max(
        m,
        Math.abs(d.income || 0),
        Math.abs(d.expenses || 0),
        Math.abs(d.investment || 0),
        Math.abs(d.liabilities || 0)
      );
    }
    return m > 0 ? m * 1.1 : 1000;
  });

  const ticks = $derived([0, 0.25, 0.5, 0.75, 1].map((t) => maxVal * t));

  function yPos(val: number): number {
    return plotHeight - (Math.max(0, val) / maxVal) * plotHeight;
  }

  const slotWidth = $derived(data.length > 0 ? plotWidth / data.length : plotWidth);
  const barGap = $derived(slotWidth > 12 ? 2 : slotWidth > 6 ? 1 : 0);
  const barWidth = $derived(
    Math.max(
      1.5,
      Math.min(
        16,
        (slotWidth * 0.76 - Math.max(0, activeSeriesCount - 1) * barGap) / activeSeriesCount
      )
    )
  );

  function formatAxis(val: number): string {
    if (val >= 10000000) return `${(val / 10000000).toFixed(1)}Cr`;
    if (val >= 100000) return `${(val / 100000).toFixed(1)}L`;
    if (val >= 1000) return `${(val / 1000).toFixed(0)}K`;
    return `${Math.round(val)}`;
  }
</script>

<div bind:this={container} class="relative w-full select-none">
  {#if data.length === 0}
    <div class="h-56 flex items-center justify-center text-sm text-[var(--muted)]">
      No cash flow data in this range.
    </div>
  {:else}
    <svg
      {width}
      {height}
      role="presentation"
      class="overflow-visible"
      onmousemove={updatePointer}
      onmouseleave={() => (hoveredIndex = null)}
    >
      <g transform="translate({margin.left},{margin.top})">
        {#each ticks as tick}
          {@const y = yPos(tick)}
          <line
            x1="0"
            x2={plotWidth}
            y1={y}
            y2={y}
            stroke="var(--border)"
            stroke-dasharray={tick === 0 ? undefined : "3 3"}
          />
          <text
            x="-8"
            y={y + 4}
            text-anchor="end"
            font-size="11"
            fill="var(--muted)"
            class="tabular-nums"
          >
            {formatAxis(tick)}
          </text>
        {/each}

        {#each data as d, i}
          {@const cx = i * slotWidth + slotWidth / 2}
          {@const seriesBars = [
            ...(hasIncome ? [{ val: Math.max(0, d.income || 0), color: "var(--gain)" }] : []),
            ...(hasExpenses ? [{ val: Math.max(0, d.expenses || 0), color: "var(--loss)" }] : []),
            ...(hasInvestment
              ? [{ val: Math.max(0, d.investment || 0), color: "var(--accent)" }]
              : []),
            ...(hasLiabilities
              ? [{ val: Math.max(0, d.liabilities || 0), color: "var(--warning)" }]
              : [])
          ]}
          {@const groupW =
            seriesBars.length * barWidth + Math.max(0, seriesBars.length - 1) * barGap}
          {@const startX = cx - groupW / 2}
          <g
            role="presentation"
            onmouseenter={() => (hoveredIndex = i)}
            onmouseleave={() => (hoveredIndex = null)}
          >
            <rect
              x={i * slotWidth}
              y="0"
              width={slotWidth}
              height={plotHeight}
              fill={hoveredIndex === i ? "var(--surface-elevated)" : "transparent"}
              opacity="0.5"
              rx="4"
            />
            {#each seriesBars as bar, bi}
              <rect
                x={startX + bi * (barWidth + barGap)}
                y={yPos(bar.val)}
                width={barWidth}
                height={Math.max(0, plotHeight - yPos(bar.val))}
                fill={bar.color}
                rx={barWidth > 4 ? 2.5 : 1}
                opacity="0.88"
              />
            {/each}
            {#if data.length <= 14 || i % Math.ceil(data.length / 10) === 0}
              <text
                x={cx}
                y={plotHeight + 18}
                text-anchor="middle"
                font-size="11"
                fill="var(--muted)"
              >
                {granularity === "yearly"
                  ? dayjs(d.date).format("YYYY")
                  : dayjs(d.date).format("MMM 'YY")}
              </text>
            {/if}
          </g>
        {/each}
      </g>
    </svg>

    {#if hoveredIndex !== null && data[hoveredIndex]}
      {@const item = data[hoveredIndex]}
      {@const flipLeft = pointerX > width * 0.6}
      {@const topPx = Math.max(4, Math.min(height - 40, pointerY - 12))}
      <div
        class="pointer-events-none absolute z-20 px-3 py-2 rounded-lg bg-[var(--surface-elevated)]/95 backdrop-blur-sm border border-[var(--border)] shadow-lg flex flex-wrap items-center gap-x-4 gap-y-1 text-xs tabular-nums max-w-[calc(100%-1rem)]"
        style="top: {topPx}px; {flipLeft
          ? `right: ${Math.max(4, width - pointerX + 14)}px;`
          : `left: ${Math.max(4, pointerX + 14)}px;`}"
      >
        <span class="font-semibold">
          {granularity === "yearly"
            ? dayjs(item.date).format("YYYY")
            : dayjs(item.date).format("MMMM YYYY")}
        </span>
        <div class="flex flex-wrap items-center gap-3">
          {#each getBarTrendTooltipEntries(item, visibility, labels) as entry (entry.key)}
            <span class={entry.colorClass}>{entry.label}: {formatMoney(entry.value)}</span>
          {/each}
        </div>
      </div>
    {/if}
  {/if}
</div>
