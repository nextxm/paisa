<script lang="ts">
  import { formatMoney } from "$lib/api";
  import {
    collectLeafCategories,
    getPerformanceTileStyle,
    toNum,
    type TaxonomyEvaluation
  } from "$lib/taxonomy_helpers";

  let { evaluation }: { evaluation: TaxonomyEvaluation } = $props();
  let treemapColorMode = $state<"category" | "performance">("category");

  let totalPortfolio = $derived(toNum(evaluation.total_portfolio));
  let unclassifiedAmount = $derived(toNum(evaluation.unclassified_amount));

  interface DonutSlice {
    id: string;
    name: string;
    color: string;
    value: number;
    pct: number;
  }

  let donutSlices = $derived.by(() => {
    const slices: DonutSlice[] = evaluation.categories
      .map((c) => ({
        id: c.id,
        name: c.name,
        color: c.color || "#64748b",
        value: toNum(c.total_amount),
        pct: c.actual_pct_total
      }))
      .filter((s) => s.value > 0);

    if (unclassifiedAmount > 0 && totalPortfolio > 0) {
      slices.push({
        id: "__unclassified__",
        name: "Without Classification",
        color: "#94a3b8",
        value: unclassifiedAmount,
        pct: (unclassifiedAmount / totalPortfolio) * 100
      });
    }
    return slices;
  });

  let leafNodes = $derived.by(() => {
    return collectLeafCategories(evaluation.categories)
      .filter((c) => toNum(c.total_amount) > 0)
      .sort((a, b) => toNum(b.total_amount) - toNum(a.total_amount));
  });

  let hasTimelineUnclassified = $derived(
    (evaluation.timeline ?? []).some((pt) => toNum(pt.unclassified) > 0)
  );

  // Stacked area geometry for historical timeline (percentage share 0..100%)
  let stackedSeries = $derived.by(() => {
    const pts = evaluation.timeline ?? [];
    if (pts.length < 2) return [];
    const w = 720;
    const h = 175;
    const padL = 44;
    const padR = 12;
    const padT = 10;
    const plotW = w - padL - padR;

    const layers = [
      ...evaluation.categories.map((c) => ({
        id: c.id,
        name: c.name,
        color: c.color || "#64748b"
      })),
      { id: "__unclassified__", name: "Without Classification", color: "#94a3b8" }
    ];

    const pointTotals = pts.map((pt) => {
      let sum = toNum(pt.unclassified);
      for (const c of evaluation.categories) {
        sum += toNum(pt.categories?.[c.id]);
      }
      return sum;
    });

    let prevTop = pts.map(() => 0);
    const paths: Array<{ id: string; name: string; color: string; d: string }> = [];

    for (const layer of layers) {
      const currTop = pts.map((pt, idx) => {
        const tot = pointTotals[idx];
        if (tot <= 0) return prevTop[idx];
        const val =
          layer.id === "__unclassified__"
            ? toNum(pt.unclassified)
            : toNum(pt.categories?.[layer.id]);
        return Math.min(100, prevTop[idx] + (val / tot) * 100);
      });

      const topCoords = currTop.map((v, i) => {
        const x = padL + (i / (pts.length - 1)) * plotW;
        const y = padT + ((100 - v) / 100) * h;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      });
      const botCoords = prevTop
        .map((v, i) => {
          const x = padL + (i / (pts.length - 1)) * plotW;
          const y = padT + ((100 - v) / 100) * h;
          return `${x.toFixed(1)},${y.toFixed(1)}`;
        })
        .reverse();

      paths.push({
        id: layer.id,
        name: layer.name,
        color: layer.color,
        d: `M ${topCoords.join(" L ")} L ${botCoords.join(" L ")} Z`
      });
      prevTop = currTop;
    }

    return paths;
  });

  const radius = 64;
  const cx = 90;
  const cy = 90;
  const circumference = 2 * Math.PI * radius;

  let donutSegments = $derived.by(() => {
    let offset = 0;
    return donutSlices.map((s) => {
      const len = (s.pct / 100) * circumference;
      const seg = { ...s, len, offset };
      offset += len;
      return seg;
    });
  });
</script>

<div class="space-y-4">
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
    <!-- Donut Chart -->
    <div class="lg:col-span-5 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
      <div class="mb-3">
        <h3 class="text-sm font-semibold text-[var(--text)]">Allocation Breakdown</h3>
        <p class="text-xs text-[var(--muted)]">Top-level categories and unclassified share</p>
      </div>
      {#if donutSlices.length === 0}
        <p class="text-xs text-[var(--muted)] py-8 text-center">No valued holdings to chart.</p>
      {:else}
        <div class="flex flex-col sm:flex-row items-center gap-4">
          <svg viewBox="0 0 180 180" class="w-44 h-44 shrink-0">
            {#each donutSegments as seg (seg.id)}
              <circle
                {cx}
                {cy}
                r={radius}
                fill="transparent"
                stroke={seg.color}
                stroke-width="24"
                stroke-dasharray="{seg.len} {circumference - seg.len}"
                stroke-dashoffset={-seg.offset}
                transform="rotate(-90 {cx} {cy})"
              />
            {/each}
            <text
              x={cx}
              y={cy - 2}
              text-anchor="middle"
              fill="currentColor"
              font-size="12"
              font-weight="600"
            >
              {formatMoney(totalPortfolio)}
            </text>
            <text x={cx} y={cy + 14} text-anchor="middle" fill="var(--muted)" font-size="12">
              Total
            </text>
          </svg>

          <div class="w-full space-y-1.5 text-xs min-w-0">
            {#each donutSlices as s (s.id)}
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-2 min-w-0">
                  <span
                    class="w-2.5 h-2.5 rounded-full shrink-0"
                    style="background-color: {s.color}"
                  ></span>
                  <span class="truncate text-[var(--text)]">{s.name}</span>
                </div>
                <span class="tabular-nums font-medium shrink-0 text-[var(--text)]">
                  {s.pct.toFixed(1)}%
                </span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </div>

    <!-- Treemap -->
    <div
      class="lg:col-span-7 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 flex flex-col"
    >
      <div class="flex flex-wrap items-start justify-between gap-2 mb-3">
        <div>
          <h3 class="text-sm font-semibold text-[var(--text)]">Portfolio Treemap</h3>
          <p class="text-xs text-[var(--muted)]">
            {treemapColorMode === "performance"
              ? "Tile area by market value; color by unrealized return %"
              : "Tile area proportional to market value across leaf categories"}
          </p>
        </div>
        <div
          class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--bg)] p-0.5 text-xs"
          role="group"
          aria-label="Treemap color mode"
        >
          <button
            type="button"
            onclick={() => (treemapColorMode = "category")}
            class="px-2.5 py-1 rounded-md cursor-pointer transition-colors {treemapColorMode ===
            'category'
              ? 'bg-[var(--surface)] text-[var(--text)] font-medium shadow-xs'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            Category
          </button>
          <button
            type="button"
            onclick={() => (treemapColorMode = "performance")}
            class="px-2.5 py-1 rounded-md cursor-pointer transition-colors {treemapColorMode ===
            'performance'
              ? 'bg-[var(--surface)] text-[var(--text)] font-medium shadow-xs'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            Performance
          </button>
        </div>
      </div>
      {#if leafNodes.length === 0}
        <p class="text-xs text-[var(--muted)] py-8 text-center">No classified leaf holdings yet.</p>
      {:else}
        <div class="flex-1 min-h-[210px] flex flex-wrap gap-1.5">
          {#each leafNodes as leaf (leaf.id)}
            {@const val = toNum(leaf.total_amount)}
            {@const gain = toNum(leaf.gain_amount)}
            {@const pct = totalPortfolio > 0 ? (val / totalPortfolio) * 100 : 0}
            {@const perf = getPerformanceTileStyle(leaf.return_pct)}
            {@const tileBg =
              treemapColorMode === "performance" ? perf.bg : `${leaf.color || "#64748b"}22`}
            {@const tileBorder =
              treemapColorMode === "performance" ? perf.border : leaf.color || "#64748b"}
            <div
              style="flex: {Math.max(
                pct,
                8
              )} 1 120px; background-color: {tileBg}; border: 1px solid {tileBorder};"
              title="{leaf.name}: {formatMoney(val)} ({pct.toFixed(1)}%){leaf.return_pct != null
                ? ` • Return ${perf.label} (${formatMoney(gain)})`
                : ''}"
              class="rounded-lg p-2.5 flex flex-col justify-between min-h-[86px]"
            >
              <div class="flex items-center justify-between gap-1">
                <span class="text-xs font-semibold truncate text-[var(--text)]">{leaf.name}</span>
                {#if treemapColorMode === "performance"}
                  <span class="text-[11px] font-semibold tabular-nums shrink-0 {perf.textClass}">
                    {perf.label}
                  </span>
                {:else}
                  <span
                    class="w-2 h-2 rounded-full shrink-0"
                    style="background-color: {leaf.color || '#64748b'}"
                  ></span>
                {/if}
              </div>
              <div class="text-xs tabular-nums">
                <div class="font-bold text-[var(--text)]">{pct.toFixed(1)}%</div>
                <div class="text-[var(--muted)]">
                  {#if treemapColorMode === "performance" && leaf.return_pct != null}
                    {formatMoney(val)} · {gain >= 0 ? "+" : ""}{formatMoney(gain)}
                  {:else}
                    {formatMoney(val)}
                  {/if}
                </div>
              </div>
            </div>
          {/each}
        </div>
        {#if treemapColorMode === "performance"}
          <div class="mt-2.5 flex items-center justify-end gap-3 text-[11px] text-[var(--muted)]">
            <span class="inline-flex items-center gap-1">
              <span class="w-2.5 h-2.5 rounded-xs bg-rose-500/40 border border-rose-500"></span>
              Loss
            </span>
            <span class="inline-flex items-center gap-1">
              <span class="w-2.5 h-2.5 rounded-xs bg-slate-400/20 border border-slate-400"></span>
              Flat / N/A
            </span>
            <span class="inline-flex items-center gap-1">
              <span class="w-2.5 h-2.5 rounded-xs bg-emerald-500/40 border border-emerald-500"
              ></span>
              Gain (+30% max)
            </span>
          </div>
        {/if}
      {/if}
    </div>
  </div>

  <!-- Historical Stacked Area -->
  <div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
      <div>
        <h3 class="text-sm font-semibold text-[var(--text)]">
          Historical Allocation Over Time (12M)
        </h3>
        <p class="text-xs text-[var(--muted)]">
          Tracks category share across monthly market valuations
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-3 text-xs">
        {#each evaluation.categories as c (c.id)}
          <span class="inline-flex items-center gap-1.5 text-[var(--text)]">
            <span class="w-2.5 h-2.5 rounded-full" style="background-color: {c.color || '#64748b'}"
            ></span>
            {c.name}
          </span>
        {/each}
        {#if hasTimelineUnclassified}
          <span class="inline-flex items-center gap-1.5 text-[var(--text)]">
            <span class="w-2.5 h-2.5 rounded-full" style="background-color: #94a3b8"></span>
            Without Classification
          </span>
        {/if}
      </div>
    </div>
    {#if stackedSeries.length === 0}
      <p class="text-xs text-[var(--muted)] py-6 text-center">
        Need at least 2 monthly checkpoints to render historical allocation.
      </p>
    {:else}
      <div class="w-full overflow-x-auto">
        <svg viewBox="0 0 720 205" class="w-full min-w-[480px] h-52">
          {#each [0, 25, 50, 75, 100] as tick (tick)}
            {@const y = 10 + ((100 - tick) / 100) * 175}
            <line
              x1="44"
              y1={y}
              x2="708"
              y2={y}
              stroke="var(--border)"
              stroke-width="1"
              stroke-dasharray={tick === 0 ? undefined : "3 3"}
              opacity={tick === 0 ? "0.9" : "0.5"}
            />
            <text
              x="38"
              {y}
              text-anchor="end"
              dominant-baseline="middle"
              fill="var(--muted)"
              font-size="11"
            >
              {tick}%
            </text>
          {/each}
          <line x1="44" y1="10" x2="44" y2="185" stroke="var(--border)" stroke-width="1" />
          {#each stackedSeries as layer (layer.id)}
            <path d={layer.d} fill={layer.color} fill-opacity="0.75" />
          {/each}
          {#each evaluation.timeline as pt, i (pt.date)}
            {#if i === 0 || i === evaluation.timeline.length - 1 || i % 2 === 0}
              <text
                x={44 + (i / (evaluation.timeline.length - 1)) * (720 - 44 - 12)}
                y="200"
                text-anchor="middle"
                fill="var(--muted)"
                font-size="12"
              >
                {pt.date.slice(0, 7)}
              </text>
            {/if}
          {/each}
        </svg>
      </div>
    {/if}
  </div>
</div>
