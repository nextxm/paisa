<script lang="ts">
  import { onMount } from "svelte";
  import { apiPost, formatMoney } from "$lib/api";

  let {
    tool
  }: {
    tool: "whatif" | "drawdown";
  } = $props();

  // ---- What-If state ----
  interface WhatIfScenario {
    name: string;
    overrides: {
      monthly_contribution?: number;
      contribution_growth_rate?: number;
      expected_return?: number;
      inflation_rate?: number;
      swr?: number;
    };
  }

  let whatifLoading = $state(false);
  let whatifBaseline = $state({
    projectionYears: 30,
    monthlyContribution: 0,
    contributionGrowthRate: 5,
    expectedReturn: 12,
    returnVolatility: 18,
    inflationRate: 6,
    swr: 4,
    iterations: 500
  });
  let whatifScenarios = $state<WhatIfScenario[]>([
    { name: "Increase SIP (+10k)", overrides: { monthly_contribution: 10000 } },
    {
      name: "Job Loss / Pause",
      overrides: { monthly_contribution: 0, contribution_growth_rate: 0, expected_return: 8 }
    }
  ]);
  interface WhatIfSimResult {
    fire_year_p50?: number;
    fire_probability?: number;
    bands?: { p50?: Array<{ date: string; balance_amount: number }> };
  }
  let whatifLoaded = $state(false);
  let whatifData = $state<{
    profile?: {
      monthly_contribution?: number;
      income_growth_rate?: number;
      historical_return?: number;
      return_volatility?: number;
    };
    baseline?: {
      simulation?: WhatIfSimResult;
    };
    scenarios?: Array<{
      name: string;
      simulation?: WhatIfSimResult;
    }>;
  } | null>(null);

  function lastP50(sim?: WhatIfSimResult): number {
    const pts = sim?.bands?.p50;
    if (!pts || pts.length === 0) return 0;
    return Number(pts[pts.length - 1]?.balance_amount ?? 0);
  }

  const whatifPalette = ["#3b82f6", "#10b981", "#f59e0b", "#8b5cf6", "#ef4444", "#14b8a6"];

  async function runWhatIf() {
    whatifLoading = true;
    whatifLoaded = true;
    try {
      const years = Math.max(1, Number(whatifBaseline.projectionYears) || 1);
      const data = await apiPost<NonNullable<typeof whatifData>>(
        "/api/projection/whatif",
        {
          baseline: {
            iterations: whatifBaseline.iterations,
            months_to_project: years * 12,
            monthly_contribution: whatifBaseline.monthlyContribution,
            contribution_growth_rate: whatifBaseline.contributionGrowthRate,
            expected_return: whatifBaseline.expectedReturn,
            return_volatility: whatifBaseline.returnVolatility,
            inflation_rate: whatifBaseline.inflationRate,
            swr: whatifBaseline.swr
          },
          scenarios: whatifScenarios.slice(0, 5)
        },
        { background: true }
      );
      whatifData = data;
      if (
        data.profile &&
        whatifBaseline.monthlyContribution === 0 &&
        (data.profile.monthly_contribution || 0) > 0
      ) {
        whatifBaseline.monthlyContribution = Math.round(data.profile.monthly_contribution || 0);
      }
    } catch (e) {
      console.warn("What-if simulation failed:", e);
    } finally {
      whatifLoading = false;
    }
  }

  function addWhatIfTemplate(name: string, overrides: WhatIfScenario["overrides"]) {
    if (whatifScenarios.length >= 5) return;
    whatifScenarios = [...whatifScenarios, { name, overrides }];
  }

  // ---- Drawdown state ----
  interface DrawdownBucket {
    name: string;
    accounts: string[];
    account_glob: string;
    tax_category: string;
    override_tax_category: string;
    holding_period_months: number;
  }

  let drawdownAmount = $state(500000);
  let drawdownImpact = $state(false);
  let drawdownBuckets = $state<DrawdownBucket[]>([
    {
      name: "Equity First",
      accounts: [],
      account_glob: "Assets:Equity:*",
      tax_category: "",
      override_tax_category: "equity",
      holding_period_months: 12
    },
    {
      name: "Fallback",
      accounts: [],
      account_glob: "Assets:*",
      tax_category: "",
      override_tax_category: "",
      holding_period_months: 0
    }
  ]);
  let drawdownLoading = $state(false);
  let drawdownLoaded = $state(false);
  let drawdownData = $state<{
    drawdown?: {
      requested_amount?: number | string;
      recommended_amount?: number | string;
      remaining_amount?: number | string;
      total_estimated_tax?: {
        short_term?: number | string;
        long_term?: number | string;
        slab?: number | string;
      };
      recommendations?: Array<{
        account: string;
        commodity?: string;
        bucket?: string;
        amount: number | string;
        tax_category?: string;
        estimated_tax?: {
          gain?: number | string;
          short_term?: number | string;
          long_term?: number | string;
          slab?: number | string;
        };
        tax?: {
          gain?: number | string;
          short_term?: number | string;
          long_term?: number | string;
          slab?: number | string;
        };
      }>;
    };
    impact?: {
      fire_probability_delta?: number | string;
      fire_year_p50_delta?: number;
    };
  } | null>(null);

  function sumDrawdownTax(t?: {
    short_term?: number | string;
    long_term?: number | string;
    slab?: number | string;
  }): number {
    if (!t) return 0;
    return Number(t.short_term ?? 0) + Number(t.long_term ?? 0) + Number(t.slab ?? 0) * 0.3;
  }

  function addBucket() {
    drawdownBuckets = [
      ...drawdownBuckets,
      {
        name: `Bucket ${drawdownBuckets.length + 1}`,
        accounts: [],
        account_glob: "Assets:*",
        tax_category: "",
        override_tax_category: "",
        holding_period_months: 0
      }
    ];
  }

  function moveBucket(index: number, dir: -1 | 1) {
    const next = index + dir;
    if (next < 0 || next >= drawdownBuckets.length) return;
    const copy = [...drawdownBuckets];
    const tmp = copy[index];
    copy[index] = copy[next];
    copy[next] = tmp;
    drawdownBuckets = copy;
  }

  async function runDrawdown() {
    drawdownLoading = true;
    drawdownLoaded = true;
    try {
      drawdownData = await apiPost<NonNullable<typeof drawdownData>>(
        "/api/projection/drawdown",
        {
          amount: drawdownAmount,
          buckets: drawdownBuckets,
          include_projection_impact: drawdownImpact
        },
        { background: true }
      );
    } catch (e) {
      console.warn("Drawdown simulation failed:", e);
    } finally {
      drawdownLoading = false;
    }
  }

  onMount(() => {
    if (tool === "whatif") void runWhatIf();
    if (tool === "drawdown") void runDrawdown();
  });

  $effect(() => {
    if (tool === "whatif" && !whatifLoaded && !whatifLoading) void runWhatIf();
    if (tool === "drawdown" && !drawdownLoaded && !drawdownLoading) void runDrawdown();
  });
</script>

{#if tool === "whatif"}
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
    <!-- Left: Baseline + Scenarios Builder -->
    <div class="lg:col-span-4 space-y-4">
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
      >
        <div class="flex items-center justify-between">
          <h3 class="font-semibold uppercase tracking-wider text-[var(--muted)]">
            Baseline Assumptions
          </h3>
          <button
            type="button"
            disabled={whatifLoading}
            onclick={runWhatIf}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
          >
            {whatifLoading ? "Running…" : "Run Comparison"}
          </button>
        </div>
        <div class="grid grid-cols-2 gap-2.5">
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-yrs">Years</label>
            <input
              id="wi-yrs"
              type="number"
              min="5"
              max="50"
              bind:value={whatifBaseline.projectionYears}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-mc">Monthly SIP</label>
            <input
              id="wi-mc"
              type="number"
              step="1000"
              bind:value={whatifBaseline.monthlyContribution}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-ret">Expected Return %</label>
            <input
              id="wi-ret"
              type="number"
              step="0.5"
              bind:value={whatifBaseline.expectedReturn}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-inf">Inflation %</label>
            <input
              id="wi-inf"
              type="number"
              step="0.5"
              bind:value={whatifBaseline.inflationRate}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-swr">SWR %</label>
            <input
              id="wi-swr"
              type="number"
              step="0.25"
              bind:value={whatifBaseline.swr}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="wi-vol">Volatility %</label>
            <input
              id="wi-vol"
              type="number"
              step="1"
              bind:value={whatifBaseline.returnVolatility}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
            />
          </div>
        </div>
      </div>

      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
      >
        <div class="flex items-center justify-between">
          <h3 class="font-semibold uppercase tracking-wider text-[var(--muted)]">
            Scenarios ({whatifScenarios.length}/5)
          </h3>
          <button
            type="button"
            disabled={whatifScenarios.length >= 5}
            onclick={() => addWhatIfTemplate(`Scenario ${whatifScenarios.length + 1}`, {})}
            class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-40"
          >
            + Add
          </button>
        </div>
        <div class="flex flex-wrap gap-1.5">
          <button
            type="button"
            onclick={() =>
              addWhatIfTemplate("+10k SIP", {
                monthly_contribution: (whatifBaseline.monthlyContribution || 0) + 10000
              })}
            class="px-2 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] cursor-pointer"
            >+10k SIP</button
          >
          <button
            type="button"
            onclick={() =>
              addWhatIfTemplate("Job Loss (8%)", { monthly_contribution: 0, expected_return: 8 })}
            class="px-2 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] cursor-pointer"
            >Job Loss</button
          >
          <button
            type="button"
            onclick={() =>
              addWhatIfTemplate("Early Retire (3.5%)", {
                monthly_contribution: 0,
                swr: 3.5,
                inflation_rate: 7
              })}
            class="px-2 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] cursor-pointer"
            >Early Retire</button
          >
        </div>

        <div class="space-y-2.5">
          {#each whatifScenarios as sc, idx}
            <div
              class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] space-y-2"
            >
              <div class="flex items-center justify-between gap-2">
                <input
                  type="text"
                  bind:value={sc.name}
                  class="flex-1 px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] font-medium"
                />
                <button
                  type="button"
                  onclick={() => (whatifScenarios = whatifScenarios.filter((_, i) => i !== idx))}
                  class="text-[var(--loss)] hover:underline cursor-pointer">Remove</button
                >
              </div>
              <div class="grid grid-cols-3 gap-2">
                <div>
                  <span class="text-[10px] text-[var(--muted)]">SIP</span>
                  <input
                    type="number"
                    placeholder="—"
                    bind:value={sc.overrides.monthly_contribution}
                    class="w-full px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] tabular-nums"
                  />
                </div>
                <div>
                  <span class="text-[10px] text-[var(--muted)]">Return %</span>
                  <input
                    type="number"
                    step="0.5"
                    placeholder="—"
                    bind:value={sc.overrides.expected_return}
                    class="w-full px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] tabular-nums"
                  />
                </div>
                <div>
                  <span class="text-[10px] text-[var(--muted)]">SWR %</span>
                  <input
                    type="number"
                    step="0.25"
                    placeholder="—"
                    bind:value={sc.overrides.swr}
                    class="w-full px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] tabular-nums"
                  />
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
    </div>

    <!-- Right: Trajectory Comparison Chart + Table -->
    <div class="lg:col-span-8 space-y-4">
      {#if whatifData}
        {@const baselineFinal = lastP50(whatifData.baseline?.simulation)}
        {@const allSeries = [
          {
            name: "Baseline",
            color: whatifPalette[0],
            pts: whatifData.baseline?.simulation?.bands?.p50 || []
          },
          ...(whatifData.scenarios || []).map((s, i) => ({
            name: s.name,
            color: whatifPalette[(i + 1) % whatifPalette.length],
            pts: s.simulation?.bands?.p50 || []
          }))
        ].filter((s) => s.pts.length > 0)}

        {#if allSeries.length > 0}
          {@const maxBal = Math.max(
            1,
            ...allSeries.flatMap((s) => s.pts.map((p) => p.balance_amount || 0))
          )}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
              <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
                Median Trajectory Comparison (P50)
              </span>
              <div class="flex flex-wrap items-center gap-3">
                {#each allSeries as s}
                  <span class="inline-flex items-center gap-1.5">
                    <span class="w-3 h-0.5 inline-block" style="background: {s.color}"></span>
                    {s.name}
                  </span>
                {/each}
              </div>
            </div>
            <svg viewBox="0 0 700 220" class="w-full h-56 overflow-visible">
              {#each allSeries as s}
                {@const ptsStr = s.pts
                  .map(
                    (p, idx) =>
                      `${20 + (idx / Math.max(1, s.pts.length - 1)) * 660},${200 - ((p.balance_amount || 0) / maxBal) * 180}`
                  )
                  .join(" ")}
                <polyline fill="none" stroke={s.color} stroke-width="2" points={ptsStr} />
              {/each}
            </svg>
          </div>
        {/if}

        {#if drawdownData?.impact}
          {@const impact = drawdownData.impact}
          {@const probDeltaPct = Number(impact.fire_probability_delta ?? 0) * 100}
          {@const yearDelta = impact.fire_year_p50_delta ?? 0}
          <div
            class="rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs"
          >
            <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
              Projection Impact
            </span>
            <div class="flex flex-wrap items-center gap-4 tabular-nums">
              <span>
                FIRE Prob Delta:
                <strong class={probDeltaPct >= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
                  {probDeltaPct >= 0 ? "+" : ""}{probDeltaPct.toFixed(2)}%
                </strong>
              </span>
              <span>
                Median FIRE Year Delta:
                <strong class={yearDelta <= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
                  {yearDelta > 0 ? `+${yearDelta}` : yearDelta} yr
                </strong>
              </span>
            </div>
          </div>
        {/if}

        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">Scenario</th>
                <th class="py-2.5 px-4 text-right font-medium">FIRE Probability</th>
                <th class="py-2.5 px-4 text-right font-medium">FIRE Year (P50)</th>
                <th class="py-2.5 px-4 text-right font-medium">Median Final (P50)</th>
                <th class="py-2.5 px-4 text-right font-medium">vs Baseline</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#if whatifData.baseline?.simulation}
                {@const bSim = whatifData.baseline.simulation}
                <tr class="bg-[var(--surface-elevated)]/30 font-semibold">
                  <td class="py-2.5 px-4">Baseline</td>
                  <td class="py-2.5 px-4 text-right"
                    >{(Number(bSim.fire_probability || 0) * 100).toFixed(1)}%</td
                  >
                  <td class="py-2.5 px-4 text-right">{bSim.fire_year_p50 || "—"}</td>
                  <td class="py-2.5 px-4 text-right">{formatMoney(baselineFinal)}</td>
                  <td class="py-2.5 px-4 text-right text-[var(--muted)]">—</td>
                </tr>
              {/if}
              {#each whatifData.scenarios || [] as sc}
                {@const sSim = sc.simulation}
                {@const scFinal = lastP50(sSim)}
                {@const delta = scFinal - baselineFinal}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2.5 px-4 font-medium">{sc.name}</td>
                  <td class="py-2.5 px-4 text-right"
                    >{(Number(sSim?.fire_probability || 0) * 100).toFixed(1)}%</td
                  >
                  <td class="py-2.5 px-4 text-right">{sSim?.fire_year_p50 || "—"}</td>
                  <td class="py-2.5 px-4 text-right font-semibold">{formatMoney(scFinal)}</td>
                  <td
                    class="py-2.5 px-4 text-right {delta >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {delta >= 0 ? "+" : ""}{formatMoney(delta)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  </div>
{:else if tool === "drawdown"}
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
    <!-- Left: Withdrawal + Strategy Buckets -->
    <div class="lg:col-span-4 space-y-4">
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
      >
        <div class="flex items-center justify-between">
          <h3 class="font-semibold uppercase tracking-wider text-[var(--muted)]">
            Drawdown Config
          </h3>
          <button
            type="button"
            disabled={drawdownLoading}
            onclick={runDrawdown}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
          >
            {drawdownLoading ? "Analyzing…" : "Analyze"}
          </button>
        </div>
        <div>
          <label class="block text-[var(--muted)] mb-1" for="dd-amt">Withdrawal Amount</label>
          <input
            id="dd-amt"
            type="number"
            step="10000"
            bind:value={drawdownAmount}
            class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
          />
        </div>
        <label class="inline-flex items-center gap-1.5 cursor-pointer text-[var(--muted)]">
          <input type="checkbox" bind:checked={drawdownImpact} />
          Include projection impact
        </label>
      </div>

      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs"
      >
        <div class="flex items-center justify-between">
          <h3 class="font-semibold uppercase tracking-wider text-[var(--muted)]">
            Strategy Buckets ({drawdownBuckets.length})
          </h3>
          <button
            type="button"
            onclick={addBucket}
            class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
          >
            + Add Bucket
          </button>
        </div>
        <div class="space-y-2.5">
          {#each drawdownBuckets as b, idx}
            <div
              class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] space-y-2"
            >
              <div class="flex items-center justify-between gap-2">
                <input
                  type="text"
                  bind:value={b.name}
                  class="flex-1 px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] font-medium"
                />
                <div class="flex items-center gap-1">
                  <button
                    type="button"
                    onclick={() => moveBucket(idx, -1)}
                    class="px-1.5 py-0.5 rounded border border-[var(--border)] cursor-pointer"
                    >↑</button
                  >
                  <button
                    type="button"
                    onclick={() => moveBucket(idx, 1)}
                    class="px-1.5 py-0.5 rounded border border-[var(--border)] cursor-pointer"
                    >↓</button
                  >
                  <button
                    type="button"
                    onclick={() => (drawdownBuckets = drawdownBuckets.filter((_, i) => i !== idx))}
                    class="text-[var(--loss)] px-1 cursor-pointer">×</button
                  >
                </div>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <span class="text-[10px] text-[var(--muted)]">Account Glob</span>
                  <input
                    type="text"
                    bind:value={b.account_glob}
                    class="w-full px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] font-mono"
                  />
                </div>
                <div>
                  <span class="text-[10px] text-[var(--muted)]">Min Holding (mo)</span>
                  <input
                    type="number"
                    min="0"
                    bind:value={b.holding_period_months}
                    class="w-full px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] tabular-nums"
                  />
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
    </div>

    <!-- Right: Summary KPIs + Allocations Table -->
    <div class="lg:col-span-8 space-y-4">
      {#if drawdownData?.drawdown}
        {@const dd = drawdownData.drawdown}
        {@const recs = dd.recommendations || []}
        {@const grossRecommended = Number(dd.recommended_amount ?? 0)}
        {@const estTotalTax = sumDrawdownTax(dd.total_estimated_tax)}
        {@const effRate = grossRecommended > 0 ? (estTotalTax / grossRecommended) * 100 : 0}
        {@const netProceeds = Math.max(0, grossRecommended - estTotalTax)}
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
            <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              Estimated Tax
            </div>
            <div class="text-2xl font-semibold tabular-nums text-[var(--loss)] mt-1">
              {formatMoney(estTotalTax)}
            </div>
          </div>
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
            <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              Effective Tax Rate
            </div>
            <div class="text-2xl font-semibold tabular-nums mt-1">
              {effRate.toFixed(2)}%
            </div>
          </div>
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
            <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              Net Proceeds
            </div>
            <div class="text-2xl font-semibold tabular-nums text-[var(--gain)] mt-1">
              {formatMoney(netProceeds)}
            </div>
          </div>
        </div>

        {#if drawdownData?.impact}
          {@const impact = drawdownData.impact}
          {@const probDeltaPct = Number(impact.fire_probability_delta ?? 0) * 100}
          {@const yearDelta = impact.fire_year_p50_delta ?? 0}
          <div
            class="rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs"
          >
            <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
              Projection Impact
            </span>
            <div class="flex flex-wrap items-center gap-4 tabular-nums">
              <span>
                FIRE Prob Delta:
                <strong class={probDeltaPct >= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
                  {probDeltaPct >= 0 ? "+" : ""}{probDeltaPct.toFixed(2)}%
                </strong>
              </span>
              <span>
                Median FIRE Year Delta:
                <strong class={yearDelta <= 0 ? "text-[var(--gain)]" : "text-[var(--loss)]"}>
                  {yearDelta > 0 ? `+${yearDelta}` : yearDelta} yr
                </strong>
              </span>
            </div>
          </div>
        {/if}

        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
          <div
            class="px-4 py-3 border-b border-[var(--border)] text-xs font-semibold uppercase tracking-wider text-[var(--muted)]"
          >
            Recommended Liquidation Plan ({recs.length} lots)
          </div>
          {#if recs.length === 0}
            <div class="p-6 text-center text-sm text-[var(--muted)]">
              No eligible lots matched your buckets.
            </div>
          {:else}
            <div class="overflow-x-auto">
              <table class="w-full text-sm text-left">
                <thead
                  class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
                >
                  <tr>
                    <th class="py-2.5 px-4 font-medium">Account</th>
                    <th class="py-2.5 px-4 font-medium">Bucket / Category</th>
                    <th class="py-2.5 px-4 text-right font-medium">Withdraw</th>
                    <th class="py-2.5 px-4 text-right font-medium">Est. Tax</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-[var(--border)] tabular-nums">
                  {#each recs as lot}
                    <tr class="hover:bg-[var(--surface-elevated)]/50">
                      <td class="py-2 px-4 font-medium">{lot.account}</td>
                      <td class="py-2 px-4 text-xs text-[var(--muted)]"
                        >{lot.bucket || lot.tax_category || "—"}</td
                      >
                      <td class="py-2 px-4 text-right font-semibold"
                        >{formatMoney(Number(lot.amount || 0))}</td
                      >
                      <td class="py-2 px-4 text-right text-[var(--loss)]"
                        >{formatMoney(sumDrawdownTax(lot.estimated_tax ?? lot.tax))}</td
                      >
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </div>
{/if}
