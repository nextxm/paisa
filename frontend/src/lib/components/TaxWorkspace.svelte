<script lang="ts">
  import { page } from "$app/stores";
  import { onMount } from "svelte";
  import { apiGet, appPath, featuresStore, formatMoney, getFullConfig, runtime } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";
  import { isFeatureEnabled } from "$lib/features";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import TabLoading from "$lib/components/TabLoading.svelte";
  import TaxLotExplorer from "$lib/components/planning/TaxLotExplorer.svelte";
  import TaxSummaryPanel from "$lib/components/planning/TaxSummaryPanel.svelte";
  import ScheduleFAPanel from "$lib/components/planning/ScheduleFAPanel.svelte";
  import TaxPackExportButton from "$lib/components/planning/TaxPackExportButton.svelte";

  type TaxTab =
    | "harvest"
    | "lot_explorer"
    | "tax_planner"
    | "capital_gains"
    | "schedule_al"
    | "schedule_fa";

  const taxTabs: readonly TaxTab[] = [
    "harvest",
    "lot_explorer",
    "tax_planner",
    "capital_gains",
    "schedule_al",
    "schedule_fa"
  ];

  interface HarvestBreakdownLot {
    units: number | string;
    purchase_date?: string;
    purchase_price?: number | string;
    current_price?: number | string;
    tax?: {
      long_term_capital_gain?: number | string;
      short_term_capital_gain?: number | string;
      slab_capital_gain?: number | string;
    };
  }

  interface HarvestableItem {
    account: string;
    tax_category?: string;
    total_units?: number;
    harvestable_units: number;
    unrealized_gain?: number;
    taxable_unrealized_gain?: number;
    current_unit_price?: number;
    harvest_breakdown?: HarvestBreakdownLot[];
  }

  function estimateHarvestUnitsFIFO(h: HarvestableItem, targetGain: number): number {
    if (targetGain <= 0 || (h.harvestable_units || 0) <= 0) return 0;
    const lots = h.harvest_breakdown || [];
    if (lots.length === 0) {
      const avgTaxablePerUnit =
        (h.harvestable_units || 0) > 0 && (h.taxable_unrealized_gain || 0) > 0
          ? (h.taxable_unrealized_gain || 0) / h.harvestable_units
          : 0;
      return avgTaxablePerUnit > 0
        ? Math.min(h.harvestable_units, targetGain / avgTaxablePerUnit)
        : 0;
    }

    let remainingGain = targetGain;
    let totalUnits = 0;
    for (const lot of lots) {
      if (remainingGain <= 0) break;
      const lotUnits = Number(lot.units || 0);
      if (lotUnits <= 0) continue;
      const taxGain =
        Number(lot.tax?.long_term_capital_gain || 0) +
        Number(lot.tax?.short_term_capital_gain || 0) +
        Number(lot.tax?.slab_capital_gain || 0);
      const fallbackGain =
        Math.max(0, Number(lot.current_price || 0) - Number(lot.purchase_price || 0)) * lotUnits;
      const lotTaxableGain = taxGain > 0 ? taxGain : fallbackGain;
      if (lotTaxableGain <= 0) {
        totalUnits += lotUnits;
        continue;
      }
      if (lotTaxableGain <= remainingGain) {
        totalUnits += lotUnits;
        remainingGain -= lotTaxableGain;
      } else {
        totalUnits += lotUnits * (remainingGain / lotTaxableGain);
        remainingGain = 0;
      }
    }
    return Math.min(h.harvestable_units, totalUnits);
  }

  interface FYCapitalGainEntry {
    sell_price?: number;
    tax?: {
      gain?: number;
      taxable?: number;
      short_term?: number;
      long_term?: number;
      slab?: number;
    };
  }

  interface CapitalGainAccount {
    account?: string;
    fy?: Record<string, FYCapitalGainEntry>;
  }

  type TaxJurisdiction = "IN" | "US" | "UK" | "AU";

  const INDIA_ONLY_TABS: ReadonlySet<TaxTab> = new Set([
    "tax_planner",
    "schedule_al",
    "schedule_fa"
  ]);

  function inferJurisdictionFromCurrency(curr: string): TaxJurisdiction {
    switch (curr.toUpperCase()) {
      case "USD":
        return "US";
      case "GBP":
        return "UK";
      case "AUD":
        return "AU";
      default:
        return "IN";
    }
  }

  function defaultHarvestTargetForJurisdiction(jur: TaxJurisdiction): number {
    if (jur === "IN") return 125000;
    if (jur === "UK") return 3000;
    return 0;
  }

  let jurisdiction = $state<TaxJurisdiction>(
    inferJurisdictionFromCurrency(runtime.defaultCurrency || "INR")
  );
  let targetHarvestEdited = $state(false);

  let {
    embedded = false,
    mode = "all",
    forcedSubView,
    onJurisdictionChange,
    onSubViewChange
  }: {
    embedded?: boolean;
    mode?: "all" | "lots" | "schedules";
    forcedSubView?: TaxTab;
    onJurisdictionChange?: (jur: TaxJurisdiction) => void;
    onSubViewChange?: (tab: TaxTab) => void;
  } = $props();

  const LOTS_MODE_TABS: ReadonlySet<TaxTab> = new Set([
    "harvest",
    "lot_explorer",
    "capital_gains",
    "schedule_fa"
  ]);
  const SCHEDULES_MODE_TABS: ReadonlySet<TaxTab> = new Set(["tax_planner", "schedule_al"]);

  function isTaxTabEnabled(tab: TaxTab): boolean {
    if (!isFeatureEnabled($featuresStore, "tax", tab)) return false;
    if (jurisdiction !== "IN" && INDIA_ONLY_TABS.has(tab)) return false;
    if (mode === "lots" && !LOTS_MODE_TABS.has(tab)) return false;
    if (mode === "schedules" && !SCHEDULES_MODE_TABS.has(tab)) return false;
    return true;
  }

  let activeTab = $state<TaxTab>(readTabParam($page.url, taxTabs, "harvest"));
  $effect(() => {
    if (embedded) {
      if (forcedSubView && isTaxTabEnabled(forcedSubView)) {
        activeTab = forcedSubView;
        return;
      }
      const defaultEmbeddedTab: TaxTab = mode === "schedules" ? "tax_planner" : "lot_explorer";
      if (!isTaxTabEnabled(activeTab)) {
        activeTab = isTaxTabEnabled(defaultEmbeddedTab)
          ? defaultEmbeddedTab
          : (taxTabs.find((t) => isTaxTabEnabled(t)) ?? defaultEmbeddedTab);
      }
      return;
    }
    const requested = readTabParam($page.url, taxTabs, "harvest");
    if (isTaxTabEnabled(requested)) {
      activeTab = requested;
    } else {
      activeTab = taxTabs.find((t) => isTaxTabEnabled(t)) ?? "harvest";
    }
  });

  function selectTab(tab: TaxTab) {
    activeTab = tab;
    if (embedded) {
      onSubViewChange?.(tab);
    } else {
      setTabParam($page.url, tab, "harvest");
    }
  }

  let loading = $state(true);
  let targetHarvestGain = $state(125000);
  let harvestables = $state<HarvestableItem[]>([]);
  let capitalGains = $state<CapitalGainAccount[]>([]);
  let selectedCgYear = $state("");
  let scheduleAls = $state<
    Record<
      string,
      {
        date?: string;
        entries?: Array<{
          section: { code: string; section: string; details: string };
          amount: number;
        }>;
      }
    >
  >({});
  let selectedScheduleYear = $state("");

  const cgYears = $derived.by(() => {
    const set = new Set<string>();
    for (const c of capitalGains) {
      for (const y of Object.keys(c.fy || {})) set.add(y);
    }
    return Array.from(set).sort().reverse();
  });

  const activeCgRows = $derived.by(() => {
    if (!selectedCgYear) return [];
    return capitalGains
      .filter((c) => Boolean(c.fy?.[selectedCgYear]))
      .map((c) => ({
        account: c.account || "Account",
        fy: c.fy![selectedCgYear]
      }));
  });

  const activeCgTotals = $derived.by(() => {
    let withdrawn = 0;
    let gain = 0;
    let taxable = 0;
    let stTax = 0;
    let ltTax = 0;
    let slab = 0;
    for (const r of activeCgRows) {
      withdrawn += r.fy.sell_price || 0;
      gain += r.fy.tax?.gain || 0;
      taxable += r.fy.tax?.taxable || 0;
      stTax += r.fy.tax?.short_term || 0;
      ltTax += r.fy.tax?.long_term || 0;
      slab += r.fy.tax?.slab || 0;
    }
    return { withdrawn, gain, taxable, stTax, ltTax, slab };
  });

  async function loadTax() {
    loading = true;
    try {
      const [hRes, cgRes, salRes] = await Promise.all([
        isFeatureEnabled($featuresStore, "tax", "harvest")
          ? apiGet<{ harvestables?: Record<string, HarvestableItem> }>(
              appendAsOfParam("/api/harvest", $globalAsOfDate),
              { background: true }
            ).catch(() => ({ harvestables: {} }))
          : Promise.resolve({ harvestables: {} }),
        isFeatureEnabled($featuresStore, "tax", "capital_gains")
          ? apiGet<{ capital_gains?: Record<string, CapitalGainAccount> }>(
              appendAsOfParam(
                `/api/capital_gains?jurisdiction=${encodeURIComponent(jurisdiction)}`,
                $globalAsOfDate
              ),
              { background: true }
            ).catch(() => ({ capital_gains: {} }))
          : Promise.resolve({ capital_gains: {} }),
        isFeatureEnabled($featuresStore, "tax", "schedule_al")
          ? apiGet<{ schedule_als?: typeof scheduleAls }>(
              appendAsOfParam("/api/schedule_al", $globalAsOfDate),
              { background: true }
            ).catch(() => ({ schedule_als: {} }))
          : Promise.resolve({ schedule_als: {} })
      ]);
      harvestables = (Object.values(hRes.harvestables || {}) as HarvestableItem[]).filter(
        (h) => (h.harvestable_units || 0) > 0
      );
      capitalGains = Object.values(cgRes.capital_gains || {}) as CapitalGainAccount[];
      const cgYrs = new Set<string>();
      for (const c of capitalGains) {
        for (const y of Object.keys(c.fy || {})) cgYrs.add(y);
      }
      const sortedCg = Array.from(cgYrs).sort().reverse();
      if (sortedCg.length === 0) {
        selectedCgYear = "";
      } else if (!selectedCgYear || !sortedCg.includes(selectedCgYear)) {
        selectedCgYear = sortedCg[0];
      }
      scheduleAls = salRes.schedule_als || {};
      const yrs = Object.keys(scheduleAls).sort().reverse();
      if (yrs.length === 0) {
        selectedScheduleYear = "";
      } else if (!selectedScheduleYear || !yrs.includes(selectedScheduleYear)) {
        selectedScheduleYear = yrs[0];
      }
    } finally {
      loading = false;
    }
  }

  let lastAsOf = $state<string | null>(null);

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void (async () => {
      try {
        const cfg = await getFullConfig();
        const cfgJur = String(
          (cfg?.tax as { jurisdiction?: string } | undefined)?.jurisdiction || ""
        )
          .trim()
          .toUpperCase();
        if (cfgJur === "IN" || cfgJur === "US" || cfgJur === "UK" || cfgJur === "AU") {
          jurisdiction = cfgJur;
          onJurisdictionChange?.(cfgJur);
          if (!targetHarvestEdited) {
            targetHarvestGain = defaultHarvestTargetForJurisdiction(cfgJur);
          }
        }
      } catch {
        // fallback to currency-inferred jurisdiction
      }
      await loadTax();
    })();
  });

  function handleJurisdictionChange(nextJur: TaxJurisdiction) {
    jurisdiction = nextJur;
    onJurisdictionChange?.(nextJur);
    if (!targetHarvestEdited) {
      targetHarvestGain = defaultHarvestTargetForJurisdiction(nextJur);
    }
    void loadTax();
  }

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadTax();
    }
  });
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      {#if !embedded}
        <h1 class="text-xl font-semibold tracking-tight">Tax Center</h1>
        <p class="text-xs text-[var(--muted)] mt-0.5">
          Tax harvesting, lot explorer, advance tax &amp; deductions, capital gains, and statutory
          schedules
        </p>
      {/if}
    </div>
    <div class="flex flex-wrap items-center gap-2.5">
      <label class="inline-flex items-center gap-1.5 text-xs">
        <span class="text-[var(--muted)] font-medium">Jurisdiction:</span>
        <select
          value={jurisdiction}
          onchange={(e) =>
            handleJurisdictionChange(
              (e.currentTarget as HTMLSelectElement).value as TaxJurisdiction
            )}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface)] border border-[var(--border)] text-xs"
        >
          <option value="IN">India (IN)</option>
          <option value="US">United States (US)</option>
          <option value="UK">United Kingdom (UK)</option>
          <option value="AU">Australia (AU)</option>
        </select>
      </label>
      <a
        href={appPath("/settings?section=tax")}
        class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs text-[var(--muted)] hover:text-[var(--text)]"
      >
        Tax Settings
      </a>
      <TaxPackExportButton defaultJurisdiction={jurisdiction} />
    </div>
  </div>

  <!-- Tabs -->
  <div class="flex items-center gap-6 border-b border-[var(--border)] text-sm overflow-x-auto">
    {#if isTaxTabEnabled("harvest")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'harvest'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("harvest")}
      >
        Tax Harvesting ({harvestables.length})
      </button>
    {/if}
    {#if isTaxTabEnabled("lot_explorer")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'lot_explorer'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("lot_explorer")}
      >
        Tax-Lot Explorer
      </button>
    {/if}
    {#if isTaxTabEnabled("tax_planner")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'tax_planner'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("tax_planner")}
      >
        Advance Tax &amp; Deductions
      </button>
    {/if}
    {#if isTaxTabEnabled("capital_gains")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'capital_gains'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("capital_gains")}
      >
        Capital Gains ({cgYears.length} FY)
      </button>
    {/if}
    {#if isTaxTabEnabled("schedule_al")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'schedule_al'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("schedule_al")}
      >
        Schedule AL ({Object.keys(scheduleAls).length} FY)
      </button>
    {/if}
    {#if isTaxTabEnabled("schedule_fa")}
      <button
        type="button"
        class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'schedule_fa'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("schedule_fa")}
      >
        Schedule FA
      </button>
    {/if}
  </div>

  {#if activeTab === "lot_explorer"}
    <TaxLotExplorer
      jurisdictionOverride={jurisdiction}
      onJurisdictionChange={(next) => {
        if (next === "IN" || next === "US" || next === "UK" || next === "AU") {
          if (next !== jurisdiction) handleJurisdictionChange(next);
        }
      }}
    />
  {:else if activeTab === "tax_planner"}
    <TaxSummaryPanel />
  {:else if activeTab === "schedule_fa"}
    <ScheduleFAPanel />
  {:else if loading}
    <TabLoading />
  {:else if activeTab === "harvest"}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex flex-wrap items-center justify-between gap-3 text-xs"
    >
      <span class="text-[var(--muted)]">Target Taxable Gain for Redemption Estimator:</span>
      <input
        type="number"
        step="10000"
        bind:value={targetHarvestGain}
        oninput={() => (targetHarvestEdited = true)}
        class="w-36 px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
      />
    </div>

    {#if harvestables.length === 0}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)] space-y-1.5"
      >
        <p class="font-medium text-[var(--text)]">No tax harvesting opportunities found.</p>
        <p class="text-xs">
          Configure <code class="font-mono">harvest</code> (holding days, e.g.
          <code class="font-mono">365</code>) and
          <code class="font-mono">tax_category</code> on your commodities under
          <a
            href={appPath("/settings?tab=config")}
            class="text-[var(--accent)] hover:underline font-medium"
          >
            Settings → Configuration → Commodities
          </a>
          or in <code class="font-mono">paisa.yaml</code>.
        </p>
      </div>
    {:else}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">Account</th>
                <th class="py-2.5 px-3 font-medium">Category</th>
                <th class="py-2.5 px-3 text-right font-medium">Harvestable Units</th>
                <th class="py-2.5 px-3 text-right font-medium">Unit Price</th>
                <th class="py-2.5 px-3 text-right font-medium">Unrealized Gain</th>
                <th class="py-2.5 px-3 text-right font-medium">Taxable Gain</th>
                <th class="py-2.5 px-4 text-right font-medium">Est. Units for Target</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each harvestables as h}
                {@const estUnits = estimateHarvestUnitsFIFO(h, targetHarvestGain)}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2.5 px-4 font-medium">{h.account}</td>
                  <td class="py-2.5 px-3 text-xs text-[var(--muted)]">{h.tax_category || "—"}</td>
                  <td class="py-2.5 px-3 text-right">{(h.harvestable_units || 0).toFixed(2)}</td>
                  <td class="py-2.5 px-3 text-right">{formatMoney(h.current_unit_price || 0)}</td>
                  <td class="py-2.5 px-3 text-right text-[var(--gain)]">
                    {formatMoney(h.unrealized_gain || 0)}
                  </td>
                  <td class="py-2.5 px-3 text-right font-semibold">
                    {formatMoney(h.taxable_unrealized_gain || 0)}
                  </td>
                  <td class="py-2.5 px-4 text-right text-xs text-[var(--accent)]">
                    {estUnits > 0
                      ? `${estUnits.toFixed(2)} (${formatMoney(estUnits * (h.current_unit_price || 0))})`
                      : "—"}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  {:else if activeTab === "capital_gains"}
    {#if cgYears.length === 0}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
      >
        No realized capital gains recorded.
      </div>
    {:else}
      <div class="flex items-center justify-between">
        <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Financial Year Capital Gains
        </span>
        <select
          bind:value={selectedCgYear}
          class="px-2.5 py-1 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] outline-none"
        >
          {#each cgYears as yr}
            <option value={yr}>{yr}</option>
          {/each}
        </select>
      </div>

      <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">Withdrawn</div>
          <div class="text-base font-semibold tabular-nums mt-1">
            {formatMoney(activeCgTotals.withdrawn)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">Gain</div>
          <div class="text-base font-semibold tabular-nums mt-1 text-[var(--gain)]">
            {formatMoney(activeCgTotals.gain)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">Taxable Gain</div>
          <div class="text-base font-semibold tabular-nums mt-1">
            {formatMoney(activeCgTotals.taxable)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">STCG Tax</div>
          <div class="text-base font-semibold tabular-nums mt-1 text-[var(--loss)]">
            {formatMoney(activeCgTotals.stTax)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">LTCG Tax</div>
          <div class="text-base font-semibold tabular-nums mt-1 text-[var(--loss)]">
            {formatMoney(activeCgTotals.ltTax)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
          <div class="text-[11px] uppercase tracking-wider text-[var(--muted)]">
            Slab-Taxable Gain
          </div>
          <div class="text-base font-semibold tabular-nums mt-1 text-[var(--loss)]">
            {formatMoney(activeCgTotals.slab)}
          </div>
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">Account</th>
                <th class="py-2.5 px-3 text-right font-medium">Withdrawn</th>
                <th class="py-2.5 px-3 text-right font-medium">Gain</th>
                <th class="py-2.5 px-3 text-right font-medium">Taxable</th>
                <th class="py-2.5 px-3 text-right font-medium">STCG Tax</th>
                <th class="py-2.5 px-4 text-right font-medium">LTCG Tax</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each activeCgRows as row}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2 px-4 font-medium">{row.account}</td>
                  <td class="py-2 px-3 text-right">{formatMoney(row.fy.sell_price || 0)}</td>
                  <td class="py-2 px-3 text-right text-[var(--gain)]"
                    >{formatMoney(row.fy.tax?.gain || 0)}</td
                  >
                  <td class="py-2 px-3 text-right">{formatMoney(row.fy.tax?.taxable || 0)}</td>
                  <td class="py-2 px-3 text-right text-[var(--loss)]"
                    >{formatMoney(row.fy.tax?.short_term || 0)}</td
                  >
                  <td class="py-2 px-4 text-right text-[var(--loss)]"
                    >{formatMoney(row.fy.tax?.long_term || 0)}</td
                  >
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  {:else if Object.keys(scheduleAls).length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
    >
      No Schedule AL data available.
    </div>
  {:else}
    {@const activeSchedule = scheduleAls[selectedScheduleYear]}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div
        class="px-5 py-3 border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-3"
      >
        <div>
          <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Schedule AL (Assets &amp; Liabilities Statement)
          </h3>
          {#if activeSchedule?.date}
            <p class="text-xs text-[var(--muted)] mt-0.5">
              As on {activeSchedule.date.slice(0, 10)}
            </p>
          {/if}
        </div>
        <select
          bind:value={selectedScheduleYear}
          class="px-2.5 py-1 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
        >
          {#each Object.keys(scheduleAls).sort().reverse() as yr}
            <option value={yr}>FY {yr}</option>
          {/each}
        </select>
      </div>
      {#if activeSchedule?.entries?.length}
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2 px-4 font-medium">Code</th>
                <th class="py-2 px-4 font-medium">Section</th>
                <th class="py-2 px-4 font-medium">Details</th>
                <th class="py-2 px-4 text-right font-medium">Amount</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each activeSchedule.entries as entry}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2 px-4 font-mono text-xs text-[var(--muted)]"
                    >{entry.section?.code || "—"}</td
                  >
                  <td class="py-2 px-4 font-medium">{entry.section?.section || "—"}</td>
                  <td class="py-2 px-4 text-xs text-[var(--muted)]"
                    >{entry.section?.details || "—"}</td
                  >
                  <td class="py-2 px-4 text-right font-semibold"
                    >{formatMoney(entry.amount || 0)}</td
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
