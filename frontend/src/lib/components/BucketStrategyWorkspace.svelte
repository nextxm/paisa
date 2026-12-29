<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { apiDelete, apiPost, apiPut, formatMoney, getFullConfig, runtime } from "$lib/api";
  import TabLoading from "$lib/components/TabLoading.svelte";
  import {
    clearSavedBucketSettings,
    formatCompactBucketMoney,
    groupHoldingsByAccount,
    loadSavedBucketSettings,
    saveBucketSettings,
    simulateBucketsLocal,
    type BucketHolding,
    type BucketKey,
    type BucketScenario,
    type BucketSimulationResult,
    type RefillRule
  } from "$lib/bucket_helpers";

  interface BucketsApiResponse {
    holdings: BucketHolding[];
    simulation: BucketSimulationResult;
  }

  const saved = loadSavedBucketSettings();
  let annualExpenses = $state<number>(saved.annualExpenses ?? 0);
  let baseInflationRate = $state<number>(saved.inflationRate ?? 6.0);
  let b1TargetYears = $state<number>(saved.b1TargetYears);
  let b2TargetYears = $state<number>(saved.b2TargetYears);
  let refillRule = $state<RefillRule>(saved.refillRule);
  let scenario = $state<BucketScenario>(saved.scenario);
  let overrides = $state<Record<string, BucketKey>>(saved.overrides);

  let loading = $state(true);
  let error = $state("");
  let data = $state<BucketsApiResponse | null>(null);
  let drawerOpen = $state(false);
  let activeView = $state<"chart" | "table">("chart");
  let holdingSearch = $state("");
  let activeFilter = $state<"all" | "custom" | BucketKey>("all");
  let expandedAccounts = $state<Record<string, boolean>>({});
  let configHydrated = $state(false);
  let saveStatus = $state(
    runtime.readonly ? "Read-only mode (saved locally)" : "Saved to paisa.yaml"
  );
  let configSaveTimer: ReturnType<typeof setTimeout> | null = null;
  let unmounted = false;

  const pillOptions: Array<{ key: BucketKey; label: string; activeClass: string }> = [
    { key: "b1", label: "B1 Cash", activeClass: "bg-sky-500 text-white border-transparent" },
    { key: "b2", label: "B2 Income", activeClass: "bg-amber-500 text-white border-transparent" },
    { key: "b3", label: "B3 Growth", activeClass: "bg-emerald-500 text-white border-transparent" },
    {
      key: "exclude",
      label: "Exclude",
      activeClass: "bg-[var(--muted)] text-[var(--surface)] border-transparent"
    }
  ];

  const monthlyExpense = $derived(Math.round((annualExpenses || 0) / 12));
  const expenseStep = $derived(
    (runtime.defaultCurrency || "INR").trim().toUpperCase() === "INR" ? 5000 : 500
  );
  const holdings = $derived(data?.holdings ?? []);
  const sim = $derived(data?.simulation ?? null);
  const groupedAccounts = $derived(groupHoldingsByAccount(holdings, holdingSearch, activeFilter));
  const customOverrideCount = $derived(holdings.filter((h) => h.bucket !== h.auto_bucket).length);

  function formatAxisMoney(val: number): string {
    return formatCompactBucketMoney(val, runtime.defaultCurrency, runtime.locale, runtime.obscure);
  }

  function buildBucketStrategyConfig() {
    return {
      annual_expenses: annualExpenses > 0 ? annualExpenses : undefined,
      inflation_rate: baseInflationRate,
      b1_target_years: b1TargetYears,
      b2_target_years: b2TargetYears,
      refill_rule: refillRule,
      scenario,
      overrides: Object.keys(overrides).length > 0 ? overrides : undefined
    };
  }

  function cancelPendingSave() {
    if (configSaveTimer) {
      clearTimeout(configSaveTimer);
      configSaveTimer = null;
    }
  }

  async function saveToConfigYaml() {
    if (runtime.readonly || !configHydrated) return;
    if (!unmounted) saveStatus = "Saving to paisa.yaml...";
    try {
      await apiPut("/api/projection/buckets/config", buildBucketStrategyConfig(), {
        background: true
      });
      if (!unmounted) saveStatus = "Saved to paisa.yaml";
    } catch (e) {
      const msg = e instanceof Error ? e.message : "";
      if (!unmounted) {
        saveStatus = msg ? `Save failed: ${msg}` : "Save failed (kept locally)";
      }
    }
  }

  function persistSettings() {
    saveBucketSettings({
      annualExpenses: annualExpenses > 0 ? annualExpenses : undefined,
      inflationRate: baseInflationRate,
      b1TargetYears,
      b2TargetYears,
      refillRule,
      scenario,
      overrides
    });
    if (!runtime.readonly && configHydrated) {
      cancelPendingSave();
      configSaveTimer = setTimeout(() => {
        configSaveTimer = null;
        void saveToConfigYaml();
      }, 500);
    }
  }

  async function runSimulation(background = false) {
    if (!background) loading = true;
    error = "";
    try {
      const res = await apiPost<BucketsApiResponse>(
        "/api/projection/buckets",
        {
          annual_expenses: annualExpenses > 0 ? annualExpenses : 0,
          inflation_rate: baseInflationRate,
          b1_target_years: b1TargetYears,
          b2_target_years: b2TargetYears,
          refill_rule: refillRule,
          scenario,
          overrides
        },
        { background: true }
      );
      data = res;
      if (annualExpenses <= 0 && res.simulation?.annual_expenses > 0) {
        annualExpenses = Math.round(res.simulation.annual_expenses);
      }
      // Auto-expand mixed accounts on initial load
      if (Object.keys(expandedAccounts).length === 0) {
        const next: Record<string, boolean> = {};
        for (const g of groupHoldingsByAccount(res.holdings || [])) {
          if (g.uniformBucket === "mixed") next[g.account] = true;
        }
        expandedAccounts = next;
      }
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to load 3-bucket simulation";
    } finally {
      loading = false;
    }
  }

  function scheduleRefresh() {
    if (data?.holdings) {
      data = simulateBucketsLocal(data.holdings, {
        annualExpenses,
        inflationRate: baseInflationRate,
        b1TargetYears,
        b2TargetYears,
        refillRule,
        scenario,
        overrides,
        defaultCurrency: runtime.defaultCurrency
      });
    }
    persistSettings();
  }

  function setItemBucket(id: string, bucket: BucketKey, autoBucket: BucketKey) {
    const next = { ...overrides };
    if (bucket === autoBucket) {
      delete next[id];
    } else {
      next[id] = bucket;
    }
    overrides = next;
    scheduleRefresh();
  }

  function setGroupBucket(items: BucketHolding[], bucket: BucketKey) {
    const next = { ...overrides };
    for (const item of items) {
      if (bucket === item.auto_bucket) {
        delete next[item.id];
      } else {
        next[item.id] = bucket;
      }
    }
    overrides = next;
    scheduleRefresh();
  }

  function bulkAssignFiltered(bucket: BucketKey) {
    const next = { ...overrides };
    for (const g of groupedAccounts) {
      for (const item of g.items) {
        if (bucket === item.auto_bucket) {
          delete next[item.id];
        } else {
          next[item.id] = bucket;
        }
      }
    }
    overrides = next;
    scheduleRefresh();
  }

  async function resetDefaults() {
    cancelPendingSave();
    clearSavedBucketSettings();
    baseInflationRate = 6.0;
    b1TargetYears = 2.0;
    b2TargetYears = 5.0;
    refillRule = "opportunistic";
    scenario = "normal";
    overrides = {};
    annualExpenses = 0;
    if (!runtime.readonly) {
      saveStatus = "Resetting paisa.yaml...";
      try {
        await apiDelete("/api/projection/buckets/config", undefined, { background: true });
        if (!unmounted) saveStatus = "Saved to paisa.yaml";
      } catch (e) {
        const msg = e instanceof Error ? e.message : "";
        if (!unmounted) {
          saveStatus = msg ? `Reset failed: ${msg}` : "Reset failed (kept locally)";
        }
      }
    }
    await runSimulation(false);
  }

  function bucketLabel(b: BucketKey): string {
    if (b === "b1") return "B1";
    if (b === "b2") return "B2";
    if (b === "b3") return "B3";
    return "Excluded";
  }

  onDestroy(() => {
    unmounted = true;
    if (configSaveTimer) {
      clearTimeout(configSaveTimer);
      configSaveTimer = null;
      void saveToConfigYaml();
    }
  });

  onMount(async () => {
    try {
      const cfg = await getFullConfig({ background: true });
      const bs = (cfg.bucket_strategy as Record<string, unknown> | undefined) || undefined;
      if (bs) {
        annualExpenses =
          typeof bs.annual_expenses === "number" && bs.annual_expenses > 0 ? bs.annual_expenses : 0;
        baseInflationRate =
          typeof bs.inflation_rate === "number" && bs.inflation_rate > 0 ? bs.inflation_rate : 6.0;
        b1TargetYears =
          typeof bs.b1_target_years === "number" && bs.b1_target_years > 0
            ? bs.b1_target_years
            : 2.0;
        b2TargetYears =
          typeof bs.b2_target_years === "number" && bs.b2_target_years > 0
            ? bs.b2_target_years
            : 5.0;
        refillRule =
          bs.refill_rule === "opportunistic" ||
          bs.refill_rule === "annual" ||
          bs.refill_rule === "threshold"
            ? bs.refill_rule
            : "opportunistic";
        scenario =
          bs.scenario === "normal" || bs.scenario === "crash" || bs.scenario === "inflation"
            ? bs.scenario
            : "normal";
        overrides =
          bs.overrides && typeof bs.overrides === "object"
            ? { ...(bs.overrides as Record<string, BucketKey>) }
            : {};
        saveBucketSettings({
          annualExpenses: annualExpenses > 0 ? annualExpenses : undefined,
          inflationRate: baseInflationRate,
          b1TargetYears,
          b2TargetYears,
          refillRule,
          scenario,
          overrides
        });
      } else if (!runtime.readonly) {
        // paisa.yaml has no saved bucket_strategy in writable mode; clear stale localStorage state.
        clearSavedBucketSettings();
        annualExpenses = 0;
        baseInflationRate = 6.0;
        b1TargetYears = 2.0;
        b2TargetYears = 5.0;
        refillRule = "opportunistic";
        scenario = "normal";
        overrides = {};
      }
      configHydrated = true;
    } catch {
      // Fall back to localStorage settings
      configHydrated = true;
    }
    await runSimulation(false);
  });
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === "Escape" && drawerOpen) {
      drawerOpen = false;
    }
  }}
/>

{#if loading && !sim}
  <TabLoading label="Loading 3-bucket strategy..." />
{:else if error && !sim}
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-6 text-sm text-[var(--loss)]"
  >
    {error}
  </div>
{:else if sim}
  {@const safeExp = Math.max(1, sim.annual_expenses)}
  {@const horizonYrs = sim.schedule.length || 30}
  {@const safetyUnderfunded =
    sim.b1_current < sim.b1_target - 1 || sim.b2_current < sim.b2_target - 1}
  {@const cards = [
    {
      title: "Bucket 1 · Cash",
      sub: `0–${b1TargetYears} yrs · 4.0% p.a.`,
      current: sim.b1_current,
      target: sim.b1_target,
      barColor: "#0ea5e9",
      isGrowth: false
    },
    {
      title: "Bucket 2 · Income",
      sub: `${b1TargetYears}–${b1TargetYears + b2TargetYears} yrs · 7.0% p.a.`,
      current: sim.b2_current,
      target: sim.b2_target,
      barColor: "#f59e0b",
      isGrowth: false
    },
    {
      title: "Bucket 3 · Growth",
      sub: `${b1TargetYears + b2TargetYears}+ yrs · 11.5% p.a.`,
      current: sim.b3_current,
      target: sim.b3_target,
      barColor: "#10b981",
      isGrowth: true
    }
  ]}

  <div class="space-y-5">
    <!-- Compact Toolbar -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-base font-semibold tracking-tight">3-Bucket Retirement Strategy</h2>
        <p class="text-xs text-[var(--muted)] mt-0.5 tabular-nums">
          Included Corpus <strong class="text-[var(--text)]">{formatMoney(sim.total_corpus)}</strong
          >
          · Crash Buffer
          <strong
            class={sim.crash_buffer_years >= sim.target_buffer_years
              ? "text-[var(--gain)]"
              : "text-[var(--warning)]"}
          >
            {sim.crash_buffer_years.toFixed(1)} yrs
          </strong>
          · Inflation <strong class="text-[var(--text)]">{sim.inflation_rate.toFixed(1)}%</strong>
          · {horizonYrs}-Yr Survival
          <strong
            class={sim.survived_years >= horizonYrs ? "text-[var(--gain)]" : "text-[var(--loss)]"}
          >
            {sim.survived_years >= horizonYrs
              ? `${horizonYrs}+ yrs (${formatMoney(sim.end_corpus)})`
              : `${sim.survived_years} yrs`}
          </strong>
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 text-xs">
        <label
          class="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-[var(--surface)] border border-[var(--border)]"
        >
          <span class="text-[var(--muted)]">Expense/mo</span>
          <input
            type="number"
            min="1"
            step={expenseStep}
            value={monthlyExpense}
            oninput={(e) => {
              const raw = (e.currentTarget as HTMLInputElement).value.trim();
              if (raw === "") return;
              const v = Number(raw);
              if (!Number.isFinite(v) || v <= 0) return;
              annualExpenses = v * 12;
              scheduleRefresh();
            }}
            onblur={(e) => {
              const el = e.currentTarget as HTMLInputElement;
              const v = Number(el.value);
              if (!Number.isFinite(v) || v <= 0) {
                el.value = String(monthlyExpense);
              }
            }}
            class="w-24 bg-transparent font-semibold tabular-nums focus:outline-none text-right"
          />
        </label>

        <select
          bind:value={scenario}
          onchange={scheduleRefresh}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface)] border border-[var(--border)] text-[var(--text)]"
        >
          <option value="normal">Steady Market</option>
          <option value="crash">Early Bear Market (Yr 1–2)</option>
          <option value="inflation">High Inflation (8.5%+)</option>
        </select>

        <button
          type="button"
          onclick={() => (drawerOpen = true)}
          class="px-3 py-1.5 rounded-lg bg-[var(--surface)] border border-[var(--border)] hover:border-[var(--accent)] font-medium cursor-pointer"
        >
          Configure ({holdings.length})
        </button>
      </div>
    </div>

    <!-- Hero: 3 Bucket Cards -->
    <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
      {#each cards as c}
        {@const delta = c.current - c.target}
        {@const runway = c.current / safeExp}
        {@const pct = c.target > 0 ? Math.min(100, Math.round((c.current / c.target) * 100)) : 100}
        {@const neutralGrowthExcess = c.isGrowth && delta > 0 && safetyUnderfunded}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
          <div class="flex items-center justify-between gap-2">
            <div>
              <div class="text-sm font-semibold">{c.title}</div>
              <div class="text-xs text-[var(--muted)]">{c.sub}</div>
            </div>
            <span
              title={neutralGrowthExcess
                ? "Above residual target because safety buckets (B1/B2) are underfunded"
                : undefined}
              class="text-xs px-2 py-0.5 rounded-full font-medium tabular-nums {neutralGrowthExcess
                ? 'bg-[var(--surface-elevated)] text-[var(--muted)] border border-[var(--border)]'
                : delta >= 0
                  ? 'bg-[var(--gain)]/15 text-[var(--gain)]'
                  : 'bg-[var(--warning)]/15 text-[var(--warning)]'}"
            >
              {delta >= 0 ? `+${formatMoney(delta)}` : formatMoney(delta)}
            </span>
          </div>
          <div class="flex items-baseline justify-between">
            <span class="text-2xl font-semibold tabular-nums">{formatMoney(c.current)}</span>
            <span class="text-xs text-[var(--muted)] tabular-nums"
              >{runway.toFixed(1)} yrs runway</span
            >
          </div>
          <div class="w-full h-1.5 rounded-full bg-[var(--border)] overflow-hidden">
            <div class="h-full rounded-full" style="width: {pct}%; background: {c.barColor};"></div>
          </div>
        </div>
      {/each}
    </div>

    <!-- Subtle 1-Line Rebalance Banner -->
    <div
      class="rounded-lg bg-[var(--surface)] border border-[var(--border)] px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs"
    >
      {#if sim.setup_transfers && sim.setup_transfers.length > 0}
        <span class="text-[var(--muted)]">
          Suggested setup:
          {#each sim.setup_transfers as t, idx}
            {#if idx > 0}
              ·
            {/if}
            Move <strong class="text-[var(--text)]">{formatMoney(t.amount)}</strong>
            {bucketLabel(t.from)} → {bucketLabel(t.to)}
          {/each}
        </span>
      {:else if sim.b1_current + sim.b2_current >= sim.b1_target + sim.b2_target - 1}
        <span class="text-[var(--gain)] font-medium">
          All safety buckets funded to target runway ({sim.target_buffer_years.toFixed(1)} yrs).
        </span>
      {:else}
        <span class="text-[var(--warning)] font-medium">
          Included corpus ({formatMoney(sim.total_corpus)}) is below target safety buffer ({formatMoney(
            sim.b1_target + sim.b2_target
          )}).
        </span>
      {/if}
      <span class="text-[var(--muted)] font-medium">B3 → B2 → B1 → Expenses</span>
    </div>

    <!-- Tabbed Visualization Card -->
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 sm:p-5 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div
          class="inline-flex items-center gap-1 p-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
        >
          <button
            type="button"
            onclick={() => (activeView = "chart")}
            class="px-3 py-1 rounded-md cursor-pointer {activeView === 'chart'
              ? 'bg-[var(--accent)] text-white font-medium'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            {horizonYrs}-Yr Trajectory
          </button>
          <button
            type="button"
            onclick={() => (activeView = "table")}
            class="px-3 py-1 rounded-md cursor-pointer {activeView === 'table'
              ? 'bg-[var(--accent)] text-white font-medium'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            Refill Schedule
          </button>
        </div>

        {#if activeView === "chart"}
          <div class="flex items-center gap-4 text-xs text-[var(--muted)]">
            <span class="inline-flex items-center gap-1.5"
              ><span class="w-2.5 h-2.5 rounded-sm inline-block bg-sky-500"></span>B1 Cash</span
            >
            <span class="inline-flex items-center gap-1.5"
              ><span class="w-2.5 h-2.5 rounded-sm inline-block bg-amber-500"></span>B2 Income</span
            >
            <span class="inline-flex items-center gap-1.5"
              ><span class="w-2.5 h-2.5 rounded-sm inline-block bg-emerald-500"></span>B3 Growth</span
            >
          </div>
        {/if}
      </div>

      {#if activeView === "chart"}
        {@const maxTotal = Math.max(1, ...sim.schedule.map((r) => r.total_end))}
        {@const padL = 64}
        {@const chartW = 644}
        {@const chartH = 200}
        {@const slotW = chartW / Math.max(1, sim.schedule.length)}
        {@const barW = Math.max(4, slotW - 3)}
        <div class="w-full overflow-x-auto">
          <svg viewBox="0 0 720 240" class="w-full min-w-[480px] h-60">
            {#each [0, 1, 2, 3, 4] as step}
              {@const val = (maxTotal * step) / 4}
              {@const y = 12 + chartH - (chartH * step) / 4}
              <line
                x1={padL}
                y1={y}
                x2={padL + chartW}
                y2={y}
                stroke="var(--border)"
                stroke-dasharray="3,3"
              />
              <text x={padL - 8} y={y + 4} text-anchor="end" font-size="11" fill="var(--muted)">
                {formatAxisMoney(val)}
              </text>
            {/each}
            {#each sim.schedule as r, idx}
              {@const slotX = padL + idx * slotW}
              {@const x = slotX + 1.5}
              {@const h1 = (r.b1_end / maxTotal) * chartH}
              {@const h2 = (r.b2_end / maxTotal) * chartH}
              {@const h3 = (r.b3_end / maxTotal) * chartH}
              {@const y1 = 12 + chartH - h1}
              {@const y2 = y1 - h2}
              {@const y3 = y2 - h3}
              <g>
                <title>
                  {`Year ${r.year} · ${r.market_regime}\nExpense: ${formatMoney(r.expense)}\nB1: ${formatMoney(r.b1_end)} | B2: ${formatMoney(r.b2_end)} | B3: ${formatMoney(r.b3_end)}\nTotal: ${formatMoney(r.total_end)}\nAction: ${r.refill_action}${r.shortfall > 1 ? `\nShortfall: ${formatMoney(r.shortfall)}` : ""}`}
                </title>
                {#if r.equity_return_pct < 0}
                  <rect
                    x={slotX}
                    y={12}
                    width={slotW}
                    height={chartH}
                    fill="var(--loss)"
                    fill-opacity="0.08"
                  />
                {/if}
                <rect x={slotX} y={12} width={slotW} height={chartH} fill="transparent" />
                <rect {x} y={y1} width={barW} height={h1} fill="#0ea5e9" rx="1" />
                <rect {x} y={y2} width={barW} height={h2} fill="#f59e0b" rx="1" />
                <rect {x} y={y3} width={barW} height={h3} fill="#10b981" rx="1" />
                {#if r.shortfall > 1}
                  <rect {x} y={12 + chartH - 3} width={barW} height={3} fill="var(--loss)" rx="1" />
                {/if}
              </g>
              {#if r.year === 1 || r.year % 5 === 0}
                <text
                  x={x + barW / 2}
                  y={12 + chartH + 18}
                  text-anchor="middle"
                  font-size="11"
                  fill={r.shortfall > 1 ? "var(--loss)" : "var(--muted)"}
                >
                  Y{r.year}
                </text>
              {/if}
            {/each}
          </svg>
        </div>
      {:else}
        <div class="overflow-x-auto max-h-96 overflow-y-auto">
          <table class="w-full text-xs text-left">
            <thead
              class="uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] sticky top-0 bg-[var(--surface)]"
            >
              <tr>
                <th class="py-2 px-3 font-medium">Year</th>
                <th class="py-2 px-3 font-medium">Market</th>
                <th class="py-2 px-3 text-right font-medium">Expense</th>
                <th class="py-2 px-3 text-right font-medium">B1 Cash</th>
                <th class="py-2 px-3 text-right font-medium">B2 Income</th>
                <th class="py-2 px-3 text-right font-medium">B3 Equity</th>
                <th class="py-2 px-3 text-right font-medium">Shortfall</th>
                <th class="py-2 px-3 font-medium">Refill Action</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each sim.schedule as r}
                <tr class={r.shortfall > 1 ? "bg-[var(--loss)]/5" : ""}>
                  <td class="py-2 px-3 font-medium">Yr {r.year}</td>
                  <td
                    class="py-2 px-3 {r.equity_return_pct < 0
                      ? 'text-[var(--loss)] font-medium'
                      : 'text-[var(--muted)]'}"
                  >
                    {r.market_regime}
                  </td>
                  <td class="py-2 px-3 text-right">{formatMoney(r.expense)}</td>
                  <td class="py-2 px-3 text-right">{formatMoney(r.b1_end)}</td>
                  <td class="py-2 px-3 text-right">{formatMoney(r.b2_end)}</td>
                  <td class="py-2 px-3 text-right font-semibold">{formatMoney(r.b3_end)}</td>
                  <td
                    class="py-2 px-3 text-right {r.shortfall > 1
                      ? 'text-[var(--loss)] font-semibold'
                      : 'text-[var(--muted)]'}"
                  >
                    {r.shortfall > 1 ? formatMoney(r.shortfall) : "—"}
                  </td>
                  <td class="py-2 px-3 text-[var(--muted)]">{r.refill_action}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  </div>

  <!-- Right Slide-Over Configure Drawer -->
  {#if drawerOpen}
    <div
      role="presentation"
      onclick={() => (drawerOpen = false)}
      class="fixed inset-0 z-40 bg-black/40 backdrop-blur-[1px]"
    ></div>
    <aside
      role="dialog"
      aria-modal="true"
      aria-labelledby="bucket-drawer-title"
      class="fixed inset-y-0 right-0 z-50 w-full max-w-xl bg-[var(--surface)] border-l border-[var(--border)] shadow-2xl flex flex-col text-xs"
    >
      <div
        class="px-5 py-4 border-b border-[var(--border)] flex items-center justify-between gap-3 shrink-0"
      >
        <div>
          <h3 id="bucket-drawer-title" class="text-sm font-semibold">
            Configure 3-Bucket Strategy
          </h3>
          <p class="text-[11px] text-[var(--muted)]">
            Changes update the dashboard live behind this drawer
          </p>
        </div>
        <button
          type="button"
          onclick={() => (drawerOpen = false)}
          class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
        >
          ✕ Close
        </button>
      </div>

      <div class="flex-1 overflow-y-auto p-5 space-y-5">
        <div class="space-y-3">
          <div class="flex items-center justify-between">
            <span class="font-semibold uppercase tracking-wider text-[var(--muted)]"
              >1 · Bucket Targets &amp; Refill Rule</span
            >
            <button
              type="button"
              onclick={resetDefaults}
              class="text-[var(--accent)] hover:underline cursor-pointer"
            >
              Reset Auto Defaults
            </button>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div
              class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)]"
            >
              <div class="flex justify-between mb-1">
                <label class="text-[var(--muted)]" for="b1-yrs">Bucket 1 Target (Cash)</label>
                <span class="font-semibold tabular-nums">{b1TargetYears.toFixed(1)} yrs</span>
              </div>
              <input
                id="b1-yrs"
                type="range"
                min="1"
                max="4"
                step="0.5"
                bind:value={b1TargetYears}
                oninput={scheduleRefresh}
                class="w-full accent-sky-500"
              />
            </div>
            <div
              class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)]"
            >
              <div class="flex justify-between mb-1">
                <label class="text-[var(--muted)]" for="b2-yrs">Bucket 2 Target (Income)</label>
                <span class="font-semibold tabular-nums">{b2TargetYears.toFixed(1)} yrs</span>
              </div>
              <input
                id="b2-yrs"
                type="range"
                min="2"
                max="10"
                step="0.5"
                bind:value={b2TargetYears}
                oninput={scheduleRefresh}
                class="w-full accent-amber-500"
              />
            </div>
          </div>

          <div>
            <label class="block text-[var(--muted)] mb-1" for="refill-rule">Refill Rule</label>
            <select
              id="refill-rule"
              bind:value={refillRule}
              onchange={scheduleRefresh}
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-[var(--text)]"
            >
              <option value="opportunistic">Opportunistic (B3 → B2 when B3 ≥ +8%)</option>
              <option value="annual">Annual Mechanical Rebalance (B3 → B2 every year)</option>
              <option value="threshold">Threshold (Refill B1 when &lt; 1 yr)</option>
            </select>
          </div>

          <div class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)]">
            <div class="flex justify-between mb-1">
              <label class="text-[var(--muted)]" for="inf-rate">Annual Inflation</label>
              <span class="font-semibold tabular-nums">{baseInflationRate.toFixed(1)}%</span>
            </div>
            <input
              id="inf-rate"
              type="range"
              min="2"
              max="12"
              step="0.5"
              bind:value={baseInflationRate}
              oninput={scheduleRefresh}
              class="w-full accent-[var(--accent)]"
            />
            {#if scenario === "inflation" && baseInflationRate < 8.5}
              <p class="text-[11px] text-[var(--warning)] mt-1">
                High Inflation scenario floors effective inflation at 8.5%.
              </p>
            {/if}
          </div>
        </div>

        <div class="space-y-3 pt-4 border-t border-[var(--border)]">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
                2 · Account &amp; Asset Mapping ({holdings.length} Holdings)
              </span>
              <p class="text-[var(--muted)] mt-0.5">
                Assign an account in 1 click, or expand mixed accounts.
              </p>
            </div>
            <input
              type="text"
              bind:value={holdingSearch}
              placeholder="Search account or ticker..."
              class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-[var(--text)] w-48"
            />
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-1.5">
              {#each [{ key: "all", label: `All (${holdings.length})` }, { key: "custom", label: `Overrides (${customOverrideCount})` }, { key: "b1", label: "B1" }, { key: "b2", label: "B2" }, { key: "b3", label: "B3" }, { key: "exclude", label: "Excluded" }] as chip}
                <button
                  type="button"
                  onclick={() => (activeFilter = chip.key as typeof activeFilter)}
                  class="px-2.5 py-1 rounded-full border text-[11px] font-medium cursor-pointer {activeFilter ===
                  chip.key
                    ? 'bg-[var(--accent)] text-white border-transparent'
                    : 'bg-[var(--surface-elevated)] text-[var(--muted)] border-[var(--border)] hover:text-[var(--text)]'}"
                >
                  {chip.label}
                </button>
              {/each}
            </div>

            {#if holdingSearch.trim() !== ""}
              <div class="flex items-center gap-1 text-[11px]">
                <span class="text-[var(--muted)]">Bulk:</span>
                {#each pillOptions as opt}
                  <button
                    type="button"
                    onclick={() => bulkAssignFiltered(opt.key)}
                    class="px-2 py-0.5 rounded border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
                  >
                    → {opt.label.split(" ")[0]}
                  </button>
                {/each}
              </div>
            {/if}
          </div>

          <div
            class="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/30 overflow-hidden"
          >
            {#if groupedAccounts.length === 0}
              <div class="p-4 text-center text-[var(--muted)]">No matching holdings.</div>
            {:else}
              {#each groupedAccounts as grp}
                {@const isExpanded = Boolean(expandedAccounts[grp.account])}
                <div>
                  <div
                    class="px-3 py-2.5 flex flex-wrap items-center justify-between gap-2 hover:bg-[var(--surface-elevated)]/50"
                  >
                    <button
                      type="button"
                      onclick={() =>
                        (expandedAccounts = { ...expandedAccounts, [grp.account]: !isExpanded })}
                      class="flex items-center gap-2 text-left min-w-0 flex-1 cursor-pointer"
                    >
                      <span class="text-[var(--muted)] w-3">{isExpanded ? "▾" : "▸"}</span>
                      <div class="min-w-0">
                        <div class="flex flex-wrap items-center gap-2">
                          <span class="font-medium truncate">{grp.account}</span>
                          <span class="text-[11px] text-[var(--muted)]">({grp.items.length})</span>
                          {#if grp.uniformBucket === "mixed"}
                            <span
                              class="px-1.5 py-0.5 rounded bg-[var(--accent)]/15 text-[var(--accent)] text-[10px] font-medium"
                            >
                              Mixed
                            </span>
                          {/if}
                        </div>
                        <div class="text-[11px] text-[var(--muted)] tabular-nums">
                          {formatMoney(grp.totalValue)}
                        </div>
                      </div>
                    </button>
                    <div class="flex items-center gap-1 shrink-0">
                      {#each pillOptions as opt}
                        <button
                          type="button"
                          onclick={() => setGroupBucket(grp.items, opt.key)}
                          class="px-2 py-1 rounded-md border text-[11px] font-medium cursor-pointer {grp.uniformBucket ===
                          opt.key
                            ? opt.activeClass
                            : 'bg-[var(--surface)] text-[var(--muted)] border-[var(--border)] hover:text-[var(--text)]'}"
                        >
                          {opt.label}
                        </button>
                      {/each}
                    </div>
                  </div>

                  {#if isExpanded}
                    <div
                      class="max-h-64 overflow-y-auto divide-y divide-[var(--border)]/60 border-t border-[var(--border)]/60"
                    >
                      {#each grp.items as it}
                        <div
                          class="pl-8 pr-3 py-2 bg-[var(--surface)]/50 flex flex-wrap items-center justify-between gap-2"
                        >
                          <div class="min-w-0">
                            <div class="flex items-center gap-2">
                              <span class="font-medium">{it.commodity}</span>
                              {#if it.bucket !== it.auto_bucket}
                                <span
                                  class="px-1.5 py-0.5 rounded bg-[var(--accent)]/15 text-[var(--accent)] text-[10px]"
                                >
                                  Custom
                                </span>
                              {:else}
                                <span
                                  class="px-1.5 py-0.5 rounded bg-[var(--border)]/70 text-[var(--muted)] text-[10px]"
                                >
                                  Auto
                                </span>
                              {/if}
                            </div>
                            <div class="text-[11px] text-[var(--muted)]">
                              {it.hint} ·
                              <span class="tabular-nums font-medium text-[var(--text)]"
                                >{formatMoney(it.value)}</span
                              >
                            </div>
                          </div>
                          <div class="flex items-center gap-1 shrink-0">
                            {#each pillOptions as opt}
                              <button
                                type="button"
                                onclick={() => setItemBucket(it.id, opt.key, it.auto_bucket)}
                                class="px-2 py-0.5 rounded border text-[11px] cursor-pointer {it.bucket ===
                                opt.key
                                  ? opt.activeClass
                                  : 'bg-[var(--surface)] text-[var(--muted)] border-[var(--border)] hover:text-[var(--text)]'}"
                              >
                                {opt.label}
                              </button>
                            {/each}
                          </div>
                        </div>
                      {/each}
                    </div>
                  {/if}
                </div>
              {/each}
            {/if}
          </div>
        </div>
      </div>

      <div
        class="px-5 py-3 border-t border-[var(--border)] flex items-center justify-between shrink-0 bg-[var(--surface)]"
      >
        <span class="text-[11px] text-[var(--muted)]">{saveStatus}</span>
        <button
          type="button"
          onclick={() => (drawerOpen = false)}
          class="px-4 py-1.5 rounded-lg bg-[var(--accent)] text-white font-medium cursor-pointer"
        >
          Done
        </button>
      </div>
    </aside>
  {/if}
{/if}
