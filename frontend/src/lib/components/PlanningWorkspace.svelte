<script lang="ts">
  import dayjs from "dayjs";
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { onMount } from "svelte";
  import {
    ChevronDown,
    ChevronUp,
    Dna,
    GripVertical,
    Info,
    RotateCcw,
    Sparkles,
    X
  } from "lucide-svelte";
  import ProjectionChart, {
    type FanBand,
    type ProjectionPoint
  } from "$lib/components/ProjectionChart.svelte";
  import PlanningSubtools from "$lib/components/PlanningSubtools.svelte";
  import BucketStrategyWorkspace from "$lib/components/BucketStrategyWorkspace.svelte";
  import MonthYearSelect from "$lib/components/MonthYearSelect.svelte";
  import TabLoading from "$lib/components/TabLoading.svelte";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import {
    apiGet,
    apiPost,
    appPath,
    featuresStore,
    formatMoney,
    getFullConfig,
    runtime,
    updateConfig,
    type AssetBreakdown
  } from "$lib/api";
  import { hasNonZeroAssetBalance } from "$lib/gain_helpers";
  import { isAccountClosed } from "$lib/closed_accounts";
  import { isFeatureEnabled } from "$lib/features";
  import {
    buildGoalOutflowsByMonth,
    buildProjectionSeries,
    buildProjectionTableRows,
    clearSavedProjectionSettings,
    computeMilestoneProjection,
    loadSavedProjectionSettings,
    matchesAccountPattern,
    saveProjectionSettings,
    type AllocatableAsset,
    type LifeGoalConfig,
    type SavedProjectionSettings
  } from "$lib/projection_helpers";

  type PlanningTab = "projection" | "goals" | "whatif" | "drawdown" | "buckets";
  type ProjectionMode = "simple" | "montecarlo";
  type ScenarioKey = "expected" | "conservative" | "optimistic";

  interface FinancialProfile {
    current_networth: number;
    monthly_contribution: number;
    savings_rate: number;
    annual_expenses: number;
    annual_income: number;
    income_growth_rate: number;
    expense_growth_rate: number;
    historical_return: number;
    return_volatility: number;
    income_years_covered: number;
    expense_years_covered: number;
    price_months_covered: number;
  }

  interface BaseProjectionResponse {
    current_networth: number;
    annual_expenses: number;
    monthly_contribution: number;
    expected_cagr: number;
    conservative_cagr: number;
    optimistic_cagr: number;
    swr: number;
  }

  interface StressTestResult {
    name: string;
    description: string;
    final_balance: number | string;
    min_balance: number | string;
    survived: boolean;
    fire_year: number;
  }

  interface SimResponse {
    simulation: {
      target_corpus: number;
      fire_year_p25: number;
      fire_year_p50: number;
      fire_year_p75: number;
      fire_probability: number;
      real_terms?: boolean;
      stress_tests?: StressTestResult[];
      bands: {
        p10: Array<{ date: string; balance_amount: number }>;
        p25: Array<{ date: string; balance_amount: number }>;
        p50: Array<{ date: string; balance_amount: number }>;
        p75: Array<{ date: string; balance_amount: number }>;
        p90: Array<{ date: string; balance_amount: number }>;
      };
    };
  }

  interface GoalSummary {
    id: string;
    name: string;
    type: string;
    current: number;
    target: number;
    targetDate: string;
  }

  const planningTabs: readonly PlanningTab[] = [
    "projection",
    "goals",
    "whatif",
    "drawdown",
    "buckets"
  ];

  let {
    embedded = false,
    forcedTab,
    onTabChange,
    hideGoalsTab = false,
    hideTabBar = false
  }: {
    embedded?: boolean;
    forcedTab?: PlanningTab;
    onTabChange?: (tab: PlanningTab) => void;
    hideGoalsTab?: boolean;
    hideTabBar?: boolean;
  } = $props();

  function isPlanningTabEnabled(tab: PlanningTab): boolean {
    return isFeatureEnabled($featuresStore, "planning", tab);
  }

  let activeTab = $state<PlanningTab>(readTabParam($page.url, planningTabs, "projection"));
  $effect(() => {
    if (embedded) {
      if (forcedTab && isPlanningTabEnabled(forcedTab)) {
        activeTab = forcedTab;
      } else {
        const candidates = hideGoalsTab
          ? planningTabs.filter((t) => t !== "goals")
          : [...planningTabs];
        activeTab = candidates.find((t) => isPlanningTabEnabled(t)) ?? "projection";
      }
      return;
    }
    if ($page.url.searchParams.get("tab") === "tax") {
      void goto(appPath("/tax"), { replaceState: true });
      return;
    }
    const requested = readTabParam($page.url, planningTabs, "projection");
    if (isPlanningTabEnabled(requested)) {
      activeTab = requested;
    } else {
      activeTab = planningTabs.find((t) => isPlanningTabEnabled(t)) ?? "projection";
    }
  });

  function selectTab(tab: PlanningTab) {
    activeTab = tab;
    if (embedded) {
      onTabChange?.(tab);
    } else {
      setTabParam($page.url, tab, "projection");
    }
  }
  let mode = $state<ProjectionMode>("simple");
  let activeScenario = $state<ScenarioKey>("expected");

  let loading = $state(true);
  let projectionLoading = $state(false);
  let goalsLoading = $state(false);
  let error = $state<string | null>(null);
  let dna = $state<FinancialProfile | null>(null);
  let base = $state<BaseProjectionResponse | null>(null);
  let goals = $state<GoalSummary[]>([]);
  let projectedGoals = $state<
    Array<{
      name?: string;
      probability?: number;
      fire_probability?: number;
      projected_date?: string;
    }>
  >([]);
  let selectedGoalDetail = $state<{ name: string; data: Record<string, unknown> } | null>(null);
  let rawConfig = $state<Record<string, unknown> | null>(null);
  let lifeGoals = $state<LifeGoalConfig[]>([]);
  let savingLifeGoals = $state(false);
  let lifeGoalStatus = $state<string | null>(null);
  let allocatableAssets = $state<AssetBreakdown[]>([]);
  let assetSearch = $state("");
  let draggedAssetAccount = $state<string | null>(null);
  let dropTargetKey = $state<string | null>(null);

  // Core levers
  let years = $state(15);
  let monthlyContribution = $state(0);
  let monthlyExpenses = $state(0);
  let expectedCagr = $state(10);
  let fireYear = $state(10);

  $effect(() => {
    if (fireYear > years) {
      fireYear = years;
    }
  });

  const annualExpenses = $derived(monthlyExpenses * 12);

  // Collapsible assumptions
  let swr = $state(4);
  let inflationRate = $state(6);
  let cagrSpread = $state(3);
  let adjustForInflation = $state(true);
  let volatility = $state(16);
  let hasSavedVolatility = false;

  let showAssumptions = $state(false);
  let showDna = $state(false);
  let projectionSettingsHydrated = $state(false);
  let savedProjectionOverrides = $state<SavedProjectionSettings | null>(null);

  $effect(() => {
    if (!projectionSettingsHydrated) return;
    saveProjectionSettings({
      mode,
      activeScenario,
      years,
      monthlyContribution,
      monthlyExpenses,
      expectedCagr,
      fireYear,
      swr,
      inflationRate,
      cagrSpread,
      adjustForInflation,
      volatility
    });
  });

  function resetProjectionSettings() {
    clearSavedProjectionSettings();
    savedProjectionOverrides = null;
    mode = "simple";
    activeScenario = "expected";
    years = 15;
    fireYear = 10;
    inflationRate = 6;
    cagrSpread = 3;
    adjustForInflation = true;
    volatility = 16;
    if (base) {
      monthlyContribution = Math.max(0, Math.round(base.monthly_contribution || 0));
      monthlyExpenses = Math.max(0, Math.round((base.annual_expenses || 0) / 12));
      expectedCagr = base.expected_cagr || 10;
      swr = base.swr || 4;
    }
  }

  // Monte Carlo
  let simData = $state<SimResponse | null>(null);
  let simLoading = $state(false);

  onMount(async () => {
    const saved = loadSavedProjectionSettings();
    savedProjectionOverrides = saved;
    if (saved) {
      if (saved.mode) mode = saved.mode;
      if (saved.activeScenario) activeScenario = saved.activeScenario;
      if (saved.years !== undefined) years = saved.years;
      if (saved.monthlyContribution !== undefined) monthlyContribution = saved.monthlyContribution;
      if (saved.monthlyExpenses !== undefined) monthlyExpenses = saved.monthlyExpenses;
      if (saved.expectedCagr !== undefined) expectedCagr = saved.expectedCagr;
      if (saved.fireYear !== undefined) fireYear = saved.fireYear;
      if (saved.swr !== undefined) swr = saved.swr;
      if (saved.inflationRate !== undefined) inflationRate = saved.inflationRate;
      if (saved.cagrSpread !== undefined) cagrSpread = saved.cagrSpread;
      if (saved.adjustForInflation !== undefined) adjustForInflation = saved.adjustForInflation;
      if (saved.volatility !== undefined) {
        volatility = saved.volatility;
        hasSavedVolatility = true;
      }
    }

    const loadProjection = async (background = false) => {
      const projRes = await apiGet<BaseProjectionResponse>("/api/networth/projection", {
        background
      });
      base = projRes;
      if (savedProjectionOverrides?.monthlyContribution === undefined) {
        monthlyContribution = Math.max(0, Math.round(projRes.monthly_contribution || 0));
      }
      if (savedProjectionOverrides?.monthlyExpenses === undefined) {
        monthlyExpenses = Math.max(0, Math.round((projRes.annual_expenses || 0) / 12));
      }
      if (savedProjectionOverrides?.expectedCagr === undefined) {
        expectedCagr = projRes.expected_cagr || 10;
      }
      if (savedProjectionOverrides?.swr === undefined) {
        swr = projRes.swr || 4;
      }
      projectionSettingsHydrated = true;
    };

    const loadDna = async (background = false) => {
      const dnaRes = await apiGet<{ profile: FinancialProfile }>("/api/projection/dna", {
        background
      }).catch(() => ({ profile: null }));
      dna = dnaRes.profile;
      if (dna?.return_volatility && !hasSavedVolatility) {
        volatility = Math.min(40, Math.max(5, Math.round(dna.return_volatility * 10) / 10));
      }
    };

    const loadGoals = async (background = false) => {
      const [goalsRes, projGoalsRes, cfg, assetsRes] = await Promise.all([
        apiGet<{ goals?: GoalSummary[] }>("/api/goals", { background }).catch(() => ({
          goals: []
        })),
        apiGet<{ goals?: typeof projectedGoals }>("/api/projection/goals", { background }).catch(
          () => ({
            goals: []
          })
        ),
        getFullConfig({ background }).catch(() => null),
        apiGet<{ asset_breakdowns?: Record<string, AssetBreakdown> }>(
          "/api/assets/balance?flat=true",
          {
            background
          }
        ).catch(() => ({ asset_breakdowns: {} }))
      ]);
      goals = (goalsRes.goals || []).filter((g) => g.type === "retirement" || g.type === "savings");
      projectedGoals = projGoalsRes.goals || [];
      const breakdowns: Record<string, AssetBreakdown> = assetsRes.asset_breakdowns || {};
      allocatableAssets = Object.values(breakdowns)
        .filter(
          (a) =>
            !a.inactive &&
            !isAccountClosed(a.group, runtime.closedAccounts) &&
            hasNonZeroAssetBalance(a)
        )
        .sort((a, b) => Number(b.marketAmount || 0) - Number(a.marketAmount || 0));
      if (cfg) {
        rawConfig = cfg;
        const g = (cfg.goals as Record<string, unknown> | undefined) || {};
        lifeGoals = Array.isArray(g.life)
          ? (g.life as LifeGoalConfig[]).map((lg) => ({
              ...lg,
              type: lg.type === "recurring" ? "recurring" : "milestone",
              icon: lg.icon || "mdi:flag",
              target_date: lg.target_date ? lg.target_date.slice(0, 7) : "",
              start_date: lg.start_date ? lg.start_date.slice(0, 7) : "",
              end_date: lg.end_date ? lg.end_date.slice(0, 7) : "",
              frequency: lg.frequency || "yearly"
            }))
          : [];
      }
    };

    const runProjection = async (background: boolean) => {
      projectionLoading = true;
      try {
        await loadProjection(background);
      } finally {
        projectionLoading = false;
      }
    };
    const runGoals = async (background: boolean) => {
      goalsLoading = true;
      try {
        await loadGoals(background);
      } finally {
        goalsLoading = false;
      }
    };

    const initialTab = activeTab;
    if (initialTab === "goals") {
      projectionLoading = true;
    } else if (initialTab === "buckets") {
      projectionLoading = true;
      goalsLoading = true;
    } else {
      goalsLoading = true;
    }

    try {
      if (initialTab === "goals") {
        await runGoals(false);
      } else if (initialTab !== "buckets") {
        await runProjection(false);
      }
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to load planning data";
    } finally {
      loading = false;
    }

    // Prefetch remaining planning data in the background after initial render.
    const backgroundLoads: Array<Promise<void>> = [loadDna(true)];
    if (initialTab === "goals") {
      backgroundLoads.push(runProjection(true));
    } else if (initialTab === "buckets") {
      if (isPlanningTabEnabled("projection")) backgroundLoads.push(runProjection(true));
      if (isPlanningTabEnabled("goals")) backgroundLoads.push(runGoals(true));
    } else {
      backgroundLoads.push(runGoals(true));
    }
    void Promise.allSettled(backgroundLoads);
  });

  function calibrateFromDna() {
    if (!dna) return;
    monthlyContribution = Math.max(0, Math.round(dna.monthly_contribution || 0));
    monthlyExpenses = Math.max(0, Math.round((dna.annual_expenses || 0) / 12));
    if (dna.price_months_covered >= 3 && dna.historical_return > 0) {
      expectedCagr = Math.min(35, Math.max(0, Math.round(dna.historical_return * 10) / 10));
      cagrSpread = dna.return_volatility > 0 ? Math.round(dna.return_volatility * 10) / 10 : 3;
    }
    if (dna.expense_years_covered >= 2 && dna.expense_growth_rate > 0) {
      inflationRate = Math.min(15, Math.max(0, Math.round(dna.expense_growth_rate * 10) / 10));
    }
  }

  function toReal(nominalPct: number): number {
    return ((1 + nominalPct / 100) / (1 + inflationRate / 100) - 1) * 100;
  }

  function exportProjectionCsv() {
    const headers = [
      "Year",
      "Starting",
      "Contribution",
      "Return",
      "Yearly Expenses",
      "Living Withdrawn",
      "Goal Expenses",
      "Ending",
      "FIRE"
    ];
    const lines = [
      headers.join(","),
      ...tableRows.map((r) =>
        [
          r.year,
          r.start.toFixed(2),
          r.contribution.toFixed(2),
          r.returnAmount.toFixed(2),
          r.expenses.toFixed(2),
          r.livingWithdrawn.toFixed(2),
          r.goalExpenses.toFixed(2),
          r.end.toFixed(2),
          r.isFire ? "YES" : "NO"
        ].join(",")
      )
    ];
    const blob = new Blob([lines.join("\n")], { type: "text/csv" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `paisa-projection-${activeScenario}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  function addLifeGoal(goalType: "milestone" | "recurring" = "milestone") {
    lifeGoals = [
      ...lifeGoals,
      goalType === "recurring"
        ? {
            name: "New Recurring Goal",
            icon: "mdi:repeat",
            type: "recurring",
            target_date: "",
            target_amount: 0,
            start_date: dayjs().add(1, "year").format("YYYY-MM"),
            end_date: dayjs().add(5, "year").format("YYYY-MM"),
            frequency: "yearly",
            monthly_allocation: 100000,
            funded_by: []
          }
        : {
            name: "New Milestone",
            icon: "mdi:flag",
            type: "milestone",
            target_date: dayjs().add(3, "year").format("YYYY-MM"),
            target_amount: 500000,
            monthly_allocation: 0,
            funded_by: []
          }
    ];
  }

  function removeLifeGoal(idx: number) {
    lifeGoals = lifeGoals.filter((_, i) => i !== idx);
  }

  const assetsByAccount = $derived.by(() => {
    const map = new Map<string, AllocatableAsset>();
    for (const a of allocatableAssets) {
      map.set(a.group, {
        group: a.group,
        marketAmount: Number(a.marketAmount || 0),
        balanceUnits: Number(a.balanceUnits || 0)
      });
    }
    return map;
  });

  const allocatedAccountPatterns = $derived.by(() => {
    const patterns: string[] = [];
    for (const lg of lifeGoals) {
      for (const acc of lg.funded_by || []) {
        if (acc) patterns.push(acc);
      }
    }
    const g = (rawConfig?.goals as Record<string, unknown> | undefined) || {};
    for (const r of (g.retirement as Array<{ savings?: string[] }>) || []) {
      for (const acc of r.savings || []) {
        if (acc) patterns.push(acc);
      }
    }
    for (const s of (g.savings as Array<{ accounts?: string[] }>) || []) {
      for (const acc of s.accounts || []) {
        if (acc) patterns.push(acc);
      }
    }
    return patterns;
  });

  const filteredAllocatableAssets = $derived.by(() => {
    const q = assetSearch.trim().toLowerCase();
    return allocatableAssets.filter((a) => {
      if (allocatedAccountPatterns.some((pat) => matchesAccountPattern(a.group, pat))) {
        return false;
      }
      if (q && !a.group.toLowerCase().includes(q)) return false;
      return true;
    });
  });

  function getConfiguredGoalAccounts(goalType: string, goalName: string): string[] {
    const g = (rawConfig?.goals as Record<string, unknown> | undefined) || {};
    if (goalType === "retirement") {
      const match = ((g.retirement as Array<{ name?: string; savings?: string[] }>) || []).find(
        (r) => r.name === goalName
      );
      return match?.savings || [];
    }
    if (goalType === "savings") {
      const match = ((g.savings as Array<{ name?: string; accounts?: string[] }>) || []).find(
        (s) => s.name === goalName
      );
      return match?.accounts || [];
    }
    return [];
  }

  async function allocateAssetToLifeGoal(idx: number, account: string) {
    if (!account || runtime.readonly) return;
    const target = lifeGoals[idx];
    if (!target) return;
    const existing = target.funded_by || [];
    if (existing.includes(account)) return;
    lifeGoals[idx] = { ...target, funded_by: [...existing, account] };
    await saveLifeGoals();
  }

  async function unlinkAssetFromLifeGoal(idx: number, account: string) {
    if (runtime.readonly) return;
    const target = lifeGoals[idx];
    if (!target) return;
    lifeGoals[idx] = {
      ...target,
      funded_by: (target.funded_by || []).filter((a) => a !== account)
    };
    await saveLifeGoals();
  }

  async function updateConfiguredGoalAccounts(
    goalType: string,
    goalName: string,
    updater: (prev: string[]) => string[]
  ) {
    if (!rawConfig || runtime.readonly) return;
    const nextConfig: Record<string, unknown> = structuredClone($state.snapshot(rawConfig));
    const g = (nextConfig.goals as Record<string, unknown> | undefined) || {};
    if (goalType === "retirement" && Array.isArray(g.retirement)) {
      g.retirement = (g.retirement as Array<Record<string, unknown>>).map((r) => {
        if (r.name !== goalName) return r;
        const prev = Array.isArray(r.savings) ? (r.savings as string[]) : [];
        return { ...r, savings: updater(prev) };
      });
    } else if (goalType === "savings" && Array.isArray(g.savings)) {
      g.savings = (g.savings as Array<Record<string, unknown>>).map((s) => {
        if (s.name !== goalName) return s;
        const prev = Array.isArray(s.accounts) ? (s.accounts as string[]) : [];
        return { ...s, accounts: updater(prev) };
      });
    } else {
      return;
    }
    nextConfig.goals = g;
    const res = await updateConfig(nextConfig);
    if (res.success) {
      rawConfig = nextConfig;
      try {
        const goalsRes = await apiGet<{ goals?: GoalSummary[] }>("/api/goals");
        goals = (goalsRes.goals || []).filter(
          (g) => g.type === "retirement" || g.type === "savings"
        );
      } catch {}
    }
  }

  async function saveLifeGoals() {
    if (!rawConfig) return;
    savingLifeGoals = true;
    lifeGoalStatus = null;
    try {
      const nextConfig: Record<string, unknown> = structuredClone($state.snapshot(rawConfig));
      const prevGoals = (nextConfig.goals as Record<string, unknown> | undefined) || {};
      const snapshotGoals = $state.snapshot(lifeGoals);
      nextConfig.goals = {
        retirement: prevGoals.retirement || [],
        savings: prevGoals.savings || [],
        life: snapshotGoals.map((g, i) => {
          const goalType = g.type === "recurring" ? "recurring" : "milestone";
          const entry: Record<string, unknown> = {
            name: g.name,
            icon: g.icon || "mdi:flag",
            type: goalType,
            priority: snapshotGoals.length - i,
            funded_by: g.funded_by || [],
            inflation_rate:
              g.inflation_rate != null && String(g.inflation_rate) !== ""
                ? Number(g.inflation_rate)
                : null
          };
          if (goalType === "recurring") {
            entry.start_date = g.start_date ? g.start_date.slice(0, 7) : "";
            entry.end_date = g.end_date ? g.end_date.slice(0, 7) : "";
            entry.frequency = g.frequency || "monthly";
            entry.monthly_allocation = Number(g.monthly_allocation || 0);
          } else {
            entry.target_date = g.target_date ? g.target_date.slice(0, 7) : "";
            entry.target_amount = Number(g.target_amount || 0);
            if (g.monthly_allocation && Number(g.monthly_allocation) > 0) {
              entry.monthly_allocation = Number(g.monthly_allocation);
            }
          }
          return entry;
        })
      };
      const res = await updateConfig(nextConfig);
      if (res.success) {
        rawConfig = nextConfig;
        lifeGoalStatus = "Saved life milestones.";
        try {
          const goalsRes = await apiGet<{ goals?: GoalSummary[] }>("/api/goals");
          goals = (goalsRes.goals || []).filter(
            (g) => g.type === "retirement" || g.type === "savings"
          );
        } catch {}
      } else {
        lifeGoalStatus = res.error || "Failed to save life milestones.";
      }
    } catch (e) {
      lifeGoalStatus = e instanceof Error ? e.message : "Failed to save life milestones.";
    } finally {
      savingLifeGoals = false;
    }
  }

  const goalOutflowsByMonth = $derived(
    buildGoalOutflowsByMonth(lifeGoals, years, inflationRate, adjustForInflation)
  );

  function buildSeries(cagrPct: number): ProjectionPoint[] {
    if (!base) return [];
    return buildProjectionSeries({
      currentNetworth: base.current_networth,
      annualExpenses,
      monthlyContribution,
      cagrPct,
      years,
      swr,
      inflationRate,
      adjustForInflation,
      fireYear,
      outflowsByMonth: goalOutflowsByMonth
    });
  }

  const effectiveExpected = $derived(adjustForInflation ? toReal(expectedCagr) : expectedCagr);
  const effectiveConservative = $derived(
    adjustForInflation ? toReal(expectedCagr - cagrSpread) : expectedCagr - cagrSpread
  );
  const effectiveOptimistic = $derived(
    adjustForInflation ? toReal(expectedCagr + cagrSpread) : expectedCagr + cagrSpread
  );

  const expectedPoints = $derived(buildSeries(effectiveExpected));
  const conservativePoints = $derived(buildSeries(effectiveConservative));
  const optimisticPoints = $derived(buildSeries(effectiveOptimistic));

  const targetCorpus = $derived(base && swr > 0 ? annualExpenses / (swr / 100) : 0);

  const yearsToFire = $derived.by(() => {
    if (targetCorpus <= 0) return null;
    for (let i = 0; i < expectedPoints.length; i++) {
      const yrs = (i + 1) / 12;
      const threshold = adjustForInflation
        ? targetCorpus
        : targetCorpus * Math.pow(1 + inflationRate / 100, yrs);
      if (expectedPoints[i].balance >= threshold) {
        return Math.round(yrs * 10) / 10;
      }
    }
    return null;
  });

  const fireProgress = $derived(
    base && targetCorpus > 0 ? Math.min(100, (base.current_networth / targetCorpus) * 100) : 0
  );

  const tableRows = $derived.by(() => {
    if (!base) return [];
    const cagrPct =
      activeScenario === "expected"
        ? effectiveExpected
        : activeScenario === "conservative"
          ? effectiveConservative
          : effectiveOptimistic;
    return buildProjectionTableRows({
      currentNetworth: base.current_networth,
      annualExpenses,
      monthlyContribution,
      cagrPct,
      years,
      swr,
      inflationRate,
      adjustForInflation,
      fireYear,
      outflowsByMonth: goalOutflowsByMonth
    });
  });

  let useInvestableNW = $state(true);
  let withdrawalTaxDrag = $state(0);
  let postFireMonthlyIncome = $state(0);

  let simRequestSeq = 0;

  async function runMonteCarlo() {
    const reqSeq = ++simRequestSeq;
    simLoading = true;
    try {
      const res = await apiPost<SimResponse>(
        "/api/projection/simulate",
        {
          iterations: 1000,
          months_to_project: years * 12,
          monthly_contribution: monthlyContribution,
          annual_expenses: annualExpenses,
          contribution_growth_rate: 5,
          expected_return: expectedCagr,
          return_volatility: volatility,
          inflation_rate: inflationRate,
          swr,
          use_investable_networth: useInvestableNW,
          real_terms: adjustForInflation,
          withdrawal_tax_drag_pct: withdrawalTaxDrag,
          post_fire_monthly_income: postFireMonthlyIncome
        },
        { background: true }
      );
      if (reqSeq !== simRequestSeq) return;
      simData = res;
    } catch {
      // keep previous simulation state on error
    } finally {
      if (reqSeq === simRequestSeq) {
        simLoading = false;
      }
    }
  }

  $effect(() => {
    if (mode === "montecarlo" && base) {
      const _y = years;
      const _mc = monthlyContribution;
      const _ae = annualExpenses;
      const _ec = expectedCagr;
      const _v = volatility;
      const _s = swr;
      const _i = inflationRate;
      const _r = adjustForInflation;
      const _inv = useInvestableNW;
      const _td = withdrawalTaxDrag;
      const _pf = postFireMonthlyIncome;
      const timer = setTimeout(() => {
        void runMonteCarlo();
      }, 150);
      return () => clearTimeout(timer);
    }
  });

  const fanBand = $derived.by((): FanBand | null => {
    if (!simData?.simulation?.bands) return null;
    const mapBand = (arr: Array<{ date: string; balance_amount: number }>) =>
      (arr || []).map((p) => ({ date: p.date, balance: p.balance_amount }));
    return {
      p10: mapBand(simData.simulation.bands.p10),
      p25: mapBand(simData.simulation.bands.p25),
      p50: mapBand(simData.simulation.bands.p50),
      p75: mapBand(simData.simulation.bands.p75),
      p90: mapBand(simData.simulation.bands.p90)
    };
  });
</script>

<div class="space-y-5">
  <!-- Header -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      {#if !embedded}
        <h1 class="text-xl font-semibold tracking-tight">Planning &amp; FIRE Studio</h1>
      {/if}
      {#if base}
        <div class="mt-2 flex flex-wrap items-center gap-2 text-xs tabular-nums">
          <div
            class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-[var(--surface)] border border-[var(--border)]"
            title="Current Assets minus Liabilities valued at latest market prices"
          >
            <span class="text-[var(--muted)]">Net Worth</span>
            <strong class="text-[var(--text)]">{formatMoney(base.current_networth)}</strong>
          </div>
          <div
            class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-[var(--surface)] border border-[var(--border)]"
            title="Annualized from trailing 12 months of Expenses:* postings (excluding Expenses:Tax)"
          >
            <span class="text-[var(--muted)]">Baseline Expenses</span>
            <strong class="text-[var(--text)]">{formatMoney(base.annual_expenses)}/yr</strong>
            <span class="text-[var(--muted)]">({formatMoney(base.annual_expenses / 12)}/mo)</span>
          </div>
          <div
            class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-[var(--surface)] border border-[var(--border)]"
            title="Trailing 12-month average net investments into Assets:* (excluding checking and liability-linked transfers)"
          >
            <span class="text-[var(--muted)]">Baseline Savings</span>
            <strong class="text-[var(--text)]">{formatMoney(base.monthly_contribution)}/mo</strong>
          </div>
          <span
            class="inline-flex items-center gap-1 text-[11px] text-[var(--muted)]"
            title="Net Worth = Assets − Liabilities at latest prices. Baseline Expenses = trailing 12m Expenses:* (excl. Tax). Baseline Savings = trailing 12m net Assets:* investments."
          >
            <Info class="w-3.5 h-3.5 shrink-0" />
            <span>From trailing 12m ledger (excl. Tax)</span>
          </span>
        </div>
      {/if}
    </div>

    {#if activeTab === "projection"}
      <div class="flex flex-wrap items-center gap-2">
        <div
          class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
        >
          <button
            type="button"
            class="px-3 py-1 rounded-md cursor-pointer {mode === 'simple'
              ? 'bg-[var(--surface-elevated)] font-semibold'
              : 'text-[var(--muted)]'}"
            onclick={() => (mode = "simple")}
          >
            Simple
          </button>
          <button
            type="button"
            class="px-3 py-1 rounded-md cursor-pointer {mode === 'montecarlo'
              ? 'bg-[var(--surface-elevated)] font-semibold'
              : 'text-[var(--muted)]'}"
            onclick={() => (mode = "montecarlo")}
          >
            Monte Carlo
          </button>
        </div>

        {#if dna}
          <button
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
            onclick={calibrateFromDna}
          >
            <Sparkles class="w-3.5 h-3.5 text-[var(--accent)]" />
            <span>Calibrate</span>
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
            onclick={() => (showDna = !showDna)}
          >
            <Dna class="w-3.5 h-3.5" />
            <span>Financial DNA</span>
          </button>
        {/if}
        <button
          type="button"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
          onclick={resetProjectionSettings}
          title="Reset projection settings to baseline defaults"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          <span>Reset</span>
        </button>
      </div>
    {/if}
  </div>

  <!-- Tabs -->
  {#if !hideTabBar}
    <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
      {#if isFeatureEnabled($featuresStore, "planning", "projection")}
        <button
          type="button"
          class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'projection'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)]'}"
          onclick={() => selectTab("projection")}
        >
          Projection
        </button>
      {/if}
      {#if !hideGoalsTab && isFeatureEnabled($featuresStore, "planning", "goals")}
        <button
          type="button"
          class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'goals'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)]'}"
          onclick={() => selectTab("goals")}
        >
          Goals ({goals.length})
        </button>
      {/if}
      {#if isFeatureEnabled($featuresStore, "planning", "whatif")}
        <button
          type="button"
          class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'whatif'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)]'}"
          onclick={() => selectTab("whatif")}
        >
          What-If
        </button>
      {/if}
      {#if isFeatureEnabled($featuresStore, "planning", "drawdown")}
        <button
          type="button"
          class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'drawdown'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)]'}"
          onclick={() => selectTab("drawdown")}
        >
          Drawdown
        </button>
      {/if}
      {#if isFeatureEnabled($featuresStore, "planning", "buckets")}
        <button
          type="button"
          class="pb-2.5 border-b-2 cursor-pointer whitespace-nowrap {activeTab === 'buckets'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)]'}"
          onclick={() => selectTab("buckets")}
        >
          3-Bucket Strategy
        </button>
      {/if}
    </div>
  {/if}

  {#if activeTab === "buckets"}
    <BucketStrategyWorkspace />
  {:else if loading || (activeTab === "goals" ? goalsLoading : activeTab === "projection" && projectionLoading)}
    <TabLoading />
  {:else if error}
    <div class="rounded-xl border border-[var(--loss)]/30 bg-[var(--loss)]/10 p-4 text-sm">
      <p class="font-medium text-[var(--loss)]">Failed to load planning data</p>
      <p class="text-xs text-[var(--muted)] mt-1">{error}</p>
    </div>
  {:else if activeTab === "projection"}
    {#if showDna && dna}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 grid grid-cols-2 sm:grid-cols-4 gap-4 text-xs"
      >
        <div>
          <div class="text-[var(--muted)] uppercase font-semibold">Annual Income</div>
          <div class="text-base font-semibold tabular-nums mt-0.5">
            {formatMoney(dna.annual_income)}
          </div>
        </div>
        <div>
          <div class="text-[var(--muted)] uppercase font-semibold">Annual Expenses</div>
          <div class="text-base font-semibold tabular-nums mt-0.5">
            {formatMoney(dna.annual_expenses)}
          </div>
        </div>
        <div>
          <div class="text-[var(--muted)] uppercase font-semibold">Savings Rate</div>
          <div class="text-base font-semibold tabular-nums mt-0.5">
            {dna.savings_rate.toFixed(1)}%
          </div>
        </div>
        <div>
          <div class="text-[var(--muted)] uppercase font-semibold">Historical Return</div>
          <div class="text-base font-semibold tabular-nums text-[var(--gain)] mt-0.5">
            {dna.historical_return.toFixed(1)}%
          </div>
        </div>
      </div>
    {/if}

    <!-- Outcome KPIs -->
    <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] border-l-2 border-l-[var(--accent)] p-4"
      >
        <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
          {mode === "montecarlo" ? "Median Years to FIRE (P50)" : "Years to FIRE"}
        </div>
        <div class="text-2xl font-bold tracking-tight tabular-nums mt-1.5">
          {#if mode === "montecarlo"}
            {simData?.simulation.fire_year_p50
              ? `${simData.simulation.fire_year_p50} years`
              : `Not in ${years}y`}
          {:else}
            {yearsToFire !== null ? `${yearsToFire} years` : `Not in ${years}y`}
          {/if}
        </div>
      </div>
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
        <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
          {mode === "montecarlo" ? "FIRE Probability" : "FIRE Progress"}
        </div>
        <div class="mt-1.5">
          <span
            class="inline-flex items-center px-2 py-0.5 rounded-md text-xl font-bold tracking-tight tabular-nums {(mode ===
            'montecarlo'
              ? (simData?.simulation.fire_probability || 0) * 100
              : fireProgress) >= 75
              ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
              : (mode === 'montecarlo'
                    ? (simData?.simulation.fire_probability || 0) * 100
                    : fireProgress) >= 40
                ? 'bg-[var(--warning)]/12 text-[var(--warning)]'
                : 'bg-[var(--loss)]/12 text-[var(--loss)]'}"
          >
            {(mode === "montecarlo"
              ? (simData?.simulation.fire_probability || 0) * 100
              : fireProgress
            ).toFixed(1)}%
          </span>
        </div>
        <div class="h-1.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden mt-2">
          <div
            class="h-full rounded-full bg-[var(--accent)]"
            style="width: {mode === 'montecarlo'
              ? (simData?.simulation.fire_probability || 0) * 100
              : fireProgress}%"
          ></div>
        </div>
      </div>
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
        <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
          Target Corpus ({adjustForInflation && mode === "simple" ? "Today's money" : "Nominal"})
        </div>
        <div class="text-2xl font-bold tracking-tight tabular-nums mt-1.5">
          {formatMoney(
            mode === "montecarlo" ? simData?.simulation.target_corpus || targetCorpus : targetCorpus
          )}
        </div>
      </div>
    </div>

    <!-- Historical Crash Stress Tests (Monte Carlo) -->
    {#if mode === "montecarlo" && simData?.simulation?.stress_tests && simData.simulation.stress_tests.length > 0}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2.5 text-xs"
      >
        <div class="flex items-center justify-between gap-2">
          <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Historical Crash Stress Tests (Sequence-of-Returns)
          </h3>
          <span class="text-[11px] text-[var(--muted)]">
            {simData.simulation.real_terms ? "Shown in today's purchasing power" : "Nominal values"}
          </span>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3 tabular-nums">
          {#each simData.simulation.stress_tests as st}
            <div
              class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 p-3 space-y-1"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-semibold">{st.name}</span>
                <span
                  class="px-2 py-0.5 rounded-full text-[10px] font-semibold {st.survived
                    ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                    : 'bg-rose-500/15 text-rose-600 dark:text-rose-400'}"
                >
                  {st.survived ? "Survived" : "Depleted"}
                </span>
              </div>
              <p class="text-[11px] text-[var(--muted)]">{st.description}</p>
              <div class="pt-1 flex justify-between text-[11px]">
                <span class="text-[var(--muted)]">Ending Balance:</span>
                <strong class="font-semibold">{formatMoney(Number(st.final_balance))}</strong>
              </div>
              {#if st.fire_year > 0}
                <div class="flex justify-between text-[11px]">
                  <span class="text-[var(--muted)]">FIRE Reached:</span>
                  <span>Year {st.fire_year}</span>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Levers + Chart -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <div
        class="lg:col-span-4 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4"
      >
        <h2 class="text-sm font-semibold">Core Levers</h2>
        <div class="space-y-3.5 text-xs">
          <div>
            <div class="flex justify-between mb-1">
              <span class="font-medium">Projection Horizon</span>
              <span class="tabular-nums font-semibold">{years} years</span>
            </div>
            <input
              type="range"
              min="1"
              max="40"
              bind:value={years}
              class="w-full accent-[var(--accent)]"
            />
          </div>
          <div>
            <div class="flex justify-between mb-1">
              <span class="font-medium">Monthly Contribution</span>
              <span class="tabular-nums font-semibold">{formatMoney(monthlyContribution)}</span>
            </div>
            <input
              type="range"
              min="0"
              max={Math.max(500000, monthlyContribution * 2)}
              step="1000"
              bind:value={monthlyContribution}
              class="w-full accent-[var(--accent)]"
            />
          </div>
          {#if mode === "montecarlo"}
            <div class="pt-2 border-t border-[var(--border)] space-y-2.5">
              <label class="flex items-center justify-between gap-2 cursor-pointer">
                <span class="font-medium">Use Investable Net Worth</span>
                <input
                  type="checkbox"
                  bind:checked={useInvestableNW}
                  class="accent-[var(--accent)]"
                />
              </label>
              <div>
                <div class="flex justify-between mb-1">
                  <span class="font-medium">Withdrawal Tax Drag %</span>
                  <span class="tabular-nums font-semibold">{withdrawalTaxDrag}%</span>
                </div>
                <input
                  type="range"
                  min="0"
                  max="30"
                  step="1"
                  bind:value={withdrawalTaxDrag}
                  class="w-full accent-[var(--accent)]"
                />
              </div>
              <div>
                <div class="flex justify-between mb-1">
                  <span class="font-medium">Post-FIRE Income / mo</span>
                  <span class="tabular-nums font-semibold"
                    >{formatMoney(postFireMonthlyIncome)}</span
                  >
                </div>
                <input
                  type="number"
                  min="0"
                  step="5000"
                  bind:value={postFireMonthlyIncome}
                  class="w-full px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
                />
              </div>
            </div>
          {/if}
          <div>
            <div class="flex justify-between mb-1">
              <span class="font-medium">Monthly Expenses</span>
              <span class="tabular-nums font-semibold">
                {formatMoney(monthlyExpenses)}
                <span class="text-[10px] font-normal text-[var(--muted)]">
                  ({formatMoney(annualExpenses)}/yr)
                </span>
              </span>
            </div>
            <input
              type="range"
              min="0"
              max={Math.max(500000, monthlyExpenses * 2)}
              step="1000"
              bind:value={monthlyExpenses}
              class="w-full accent-[var(--accent)]"
            />
          </div>
          <div>
            <div class="flex justify-between mb-1">
              <span class="font-medium">Expected Return</span>
              <span class="tabular-nums font-semibold">{expectedCagr.toFixed(1)}%</span>
            </div>
            <input
              type="range"
              min="0"
              max="25"
              step="0.5"
              bind:value={expectedCagr}
              class="w-full accent-[var(--accent)]"
            />
          </div>
          {#if mode === "simple"}
            <div>
              <div class="flex justify-between mb-1">
                <span class="font-medium">FIRE Year</span>
                <span class="tabular-nums font-semibold">
                  Year {fireYear}
                  <span class="text-[10px] font-normal text-[var(--muted)]">
                    {fireYear < years ? `(withdraws Year ${fireYear + 1}+)` : "(no withdrawals)"}
                  </span>
                </span>
              </div>
              <input
                type="range"
                min="1"
                max={years}
                bind:value={fireYear}
                class="w-full accent-[var(--accent)]"
              />
            </div>
            <div>
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium">Return Mode</span>
                <div
                  class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-[11px]"
                >
                  <button
                    type="button"
                    class="px-2.5 py-1 rounded-md cursor-pointer {adjustForInflation
                      ? 'bg-[var(--surface)] font-semibold'
                      : 'text-[var(--muted)]'}"
                    onclick={() => (adjustForInflation = true)}
                  >
                    Real CAGR
                  </button>
                  <button
                    type="button"
                    class="px-2.5 py-1 rounded-md cursor-pointer {!adjustForInflation
                      ? 'bg-[var(--surface)] font-semibold'
                      : 'text-[var(--muted)]'}"
                    onclick={() => (adjustForInflation = false)}
                  >
                    Actual Return
                  </button>
                </div>
              </div>
              <p class="text-[11px] text-[var(--muted)] mt-1">
                {adjustForInflation
                  ? "Today's money: expenses and goals are not inflated."
                  : `Nominal: expenses and goals grow at ${inflationRate}%/yr inflation.`}
              </p>
            </div>
          {/if}
        </div>

        <div class="pt-3 border-t border-[var(--border)]">
          <button
            type="button"
            class="w-full flex items-center justify-between text-xs font-medium text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
            onclick={() => (showAssumptions = !showAssumptions)}
          >
            <span>Assumptions ({swr}% SWR · {inflationRate}% inf)</span>
            {#if showAssumptions}
              <ChevronUp class="w-4 h-4" />
            {:else}
              <ChevronDown class="w-4 h-4" />
            {/if}
          </button>

          {#if showAssumptions}
            <div class="mt-3 space-y-3 text-xs">
              <div>
                <div class="flex justify-between mb-1">
                  <span>Safe Withdrawal Rate</span>
                  <span class="tabular-nums">{swr}%</span>
                </div>
                <input
                  type="range"
                  min="2"
                  max="7"
                  step="0.1"
                  bind:value={swr}
                  class="w-full accent-[var(--accent)]"
                />
              </div>
              <div>
                <div class="flex justify-between mb-1">
                  <span>Inflation Rate</span>
                  <span class="tabular-nums">{inflationRate}%</span>
                </div>
                <input
                  type="range"
                  min="0"
                  max="15"
                  step="0.5"
                  bind:value={inflationRate}
                  class="w-full accent-[var(--accent)]"
                />
              </div>
              {#if mode === "montecarlo"}
                <div>
                  <div class="flex justify-between mb-1">
                    <span>Volatility</span>
                    <span class="tabular-nums">{volatility}%</span>
                  </div>
                  <input
                    type="range"
                    min="2"
                    max="40"
                    step="0.5"
                    bind:value={volatility}
                    class="w-full accent-[var(--accent)]"
                  />
                </div>
              {:else}
                <div>
                  <div class="flex justify-between mb-1">
                    <span>Scenario Spread</span>
                    <span class="tabular-nums">±{cagrSpread}%</span>
                  </div>
                  <input
                    type="range"
                    min="1"
                    max="10"
                    step="0.5"
                    bind:value={cagrSpread}
                    class="w-full accent-[var(--accent)]"
                  />
                </div>
              {/if}
            </div>
          {/if}
        </div>
      </div>

      <div class="lg:col-span-8 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5">
        {#if mode === "montecarlo" && simLoading}
          <div class="h-64 flex items-center justify-center text-sm text-[var(--muted)]">
            Running 1,000 Monte Carlo simulations…
          </div>
        {:else}
          {#if mode === "simple"}
            <div class="grid grid-cols-3 gap-3 mb-4 text-xs">
              {#each [{ key: "conservative", label: "Conservative", cagr: effectiveConservative, pts: conservativePoints, tone: "text-[var(--warning)]" }, { key: "expected", label: "Expected", cagr: effectiveExpected, pts: expectedPoints, tone: "text-[var(--accent)]" }, { key: "optimistic", label: "Optimistic", cagr: effectiveOptimistic, pts: optimisticPoints, tone: "text-[var(--gain)]" }] as sc}
                {@const finalVal = sc.pts[sc.pts.length - 1]?.balance ?? 0}
                <div
                  class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/40 px-3 py-2"
                >
                  <div class="flex items-center justify-between gap-1">
                    <span class="font-semibold {sc.tone}">{sc.label}</span>
                    <span class="font-mono text-[11px] text-[var(--muted)]">
                      {sc.cagr.toFixed(1)}% {adjustForInflation ? "Real " : ""}CAGR
                    </span>
                  </div>
                  <div class="text-sm font-semibold tabular-nums mt-0.5">
                    {formatMoney(finalVal)}
                  </div>
                </div>
              {/each}
            </div>
          {/if}
          <ProjectionChart
            {mode}
            conservative={conservativePoints}
            expected={expectedPoints}
            optimistic={optimisticPoints}
            fan={fanBand}
            {targetCorpus}
          />
        {/if}
      </div>
    </div>

    <!-- Year-by-Year Table (Simple mode) -->
    {#if mode === "simple"}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        <div
          class="px-4 py-3 border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-3"
        >
          <div>
            <h3 class="text-sm font-semibold">Year-by-Year Projection</h3>
            <p class="text-[11px] text-[var(--muted)] mt-0.5">
              {#if lifeGoals.length > 0}
                Includes {lifeGoals.length} life goal{lifeGoals.length === 1 ? "" : "s"} ·
              {/if}
              {fireYear < years
                ? `Withdraws expenses after Year ${fireYear}`
                : `No living withdrawals in ${years}y`}
              · Ending = Starting + Contribution + Return − Goal Expenses{fireYear < years
                ? " − Living Withdrawals"
                : ""}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <div
              class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-xs"
            >
              {#each [{ key: "expected", label: "Expected", cagr: effectiveExpected }, { key: "conservative", label: "Conservative", cagr: effectiveConservative }, { key: "optimistic", label: "Optimistic", cagr: effectiveOptimistic }] as s}
                <button
                  type="button"
                  class="px-2.5 py-1 rounded-md cursor-pointer {activeScenario === s.key
                    ? 'bg-[var(--surface)] font-semibold'
                    : 'text-[var(--muted)]'}"
                  onclick={() => (activeScenario = s.key as ScenarioKey)}
                >
                  {s.label} ({s.cagr.toFixed(1)}%)
                </button>
              {/each}
            </div>
            <span
              class="px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs font-mono text-[var(--muted)]"
            >
              {(activeScenario === "expected"
                ? effectiveExpected
                : activeScenario === "conservative"
                  ? effectiveConservative
                  : effectiveOptimistic
              ).toFixed(1)}% {adjustForInflation ? "Real " : ""}CAGR
            </span>
            <button
              type="button"
              onclick={exportProjectionCsv}
              class="px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] text-xs font-medium hover:border-[var(--accent)] cursor-pointer"
            >
              Export CSV
            </button>
          </div>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">Year</th>
                <th class="py-2.5 px-4 text-right font-medium">Starting</th>
                <th class="py-2.5 px-4 text-right font-medium">Contribution</th>
                <th class="py-2.5 px-4 text-right font-medium">Return</th>
                <th class="py-2.5 px-4 text-right font-medium">Yearly Expenses</th>
                <th class="py-2.5 px-4 text-right font-medium">Goal Expenses</th>
                <th class="py-2.5 px-4 text-right font-medium">Ending</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each tableRows as r}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2 px-4 font-medium">
                    Year {r.year}
                    {#if r.year >= fireYear}
                      <span
                        class="ml-1.5 px-1.5 py-0.5 text-[10px] rounded bg-[var(--accent)]/15 text-[var(--accent)] font-semibold"
                      >
                        FIRE
                      </span>
                    {/if}
                  </td>
                  <td class="py-2 px-4 text-right">{formatMoney(r.start)}</td>
                  <td class="py-2 px-4 text-right">{formatMoney(r.contribution)}</td>
                  <td
                    class="py-2 px-4 text-right {r.returnAmount >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {formatMoney(r.returnAmount)}
                  </td>
                  <td class="py-2 px-4 text-right">
                    {#if r.livingWithdrawn > 0}
                      <span class="text-[var(--loss)]">-{formatMoney(r.livingWithdrawn)}</span>
                    {:else}
                      <span class="text-[var(--muted)]">{formatMoney(r.expenses)}</span>
                    {/if}
                  </td>
                  <td
                    class="py-2 px-4 text-right {r.goalExpenses > 0
                      ? 'text-[var(--loss)]'
                      : 'text-[var(--muted)]'}"
                    title={r.goalNames.length > 0 ? r.goalNames.join(", ") : undefined}
                  >
                    {#if r.goalExpenses > 0}
                      -{formatMoney(r.goalExpenses)}
                      {#if r.goalNames.length > 0}
                        <span
                          class="block text-[10px] text-[var(--muted)] truncate max-w-[140px] ml-auto"
                        >
                          {r.goalNames.join(", ")}
                        </span>
                      {/if}
                    {:else}
                      {formatMoney(0)}
                    {/if}
                  </td>
                  <td
                    class="py-2 px-4 text-right font-semibold {r.end < 0
                      ? 'text-[var(--loss)]'
                      : ''}"
                  >
                    {formatMoney(r.end)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  {:else if activeTab === "goals"}
    <!-- Goals Tab -->
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]"
    >
      <div class="flex items-center gap-2">
        <Info class="w-3.5 h-3.5 shrink-0 text-[var(--accent)]" />
        <span>
          Drag assets onto any goal or milestone to allocate them, or edit accounts under
          <a
            href={appPath("/settings?tab=config")}
            class="text-[var(--accent)] hover:underline font-medium"
          >
            Settings → Configuration → Goals
          </a>.
        </span>
      </div>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      {#if !runtime.readonly && allocatableAssets.length > 0}
        <aside
          class="lg:col-span-4 lg:sticky lg:top-4 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3"
        >
          <div class="flex items-center justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold">Allocatable Assets</h3>
              <p class="text-[11px] text-[var(--muted)]">Drag an asset onto a goal or milestone</p>
            </div>
            <span class="text-xs text-[var(--muted)] tabular-nums">
              {filteredAllocatableAssets.length}
            </span>
          </div>
          <input
            type="search"
            bind:value={assetSearch}
            placeholder="Filter assets…"
            class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-xs outline-none focus:border-[var(--accent)]"
          />
          <div class="space-y-1.5 max-h-[520px] overflow-y-auto pr-1">
            {#if filteredAllocatableAssets.length === 0}
              <p class="text-xs text-[var(--muted)] py-3 text-center">
                {assetSearch.trim()
                  ? "No matching unallocated assets."
                  : "All active assets are allocated."}
              </p>
            {:else}
              {#each filteredAllocatableAssets as asset (asset.group)}
                <div
                  role="listitem"
                  draggable="true"
                  ondragstart={(e) => {
                    draggedAssetAccount = asset.group;
                    e.dataTransfer?.setData("text/plain", asset.group);
                    if (e.dataTransfer) e.dataTransfer.effectAllowed = "copy";
                  }}
                  ondragend={() => {
                    draggedAssetAccount = null;
                    dropTargetKey = null;
                  }}
                  class="flex items-center justify-between gap-2 p-2 rounded-lg bg-[var(--surface-elevated)]/70 border border-[var(--border)] hover:border-[var(--accent)] cursor-grab active:cursor-grabbing text-xs"
                >
                  <div class="flex items-center gap-1.5 min-w-0">
                    <GripVertical class="w-3.5 h-3.5 text-[var(--muted)] shrink-0" />
                    <div class="font-medium truncate" title={asset.group}>{asset.group}</div>
                  </div>
                  <div class="text-right font-semibold tabular-nums shrink-0">
                    {formatMoney(Number(asset.marketAmount || 0))}
                  </div>
                </div>
              {/each}
            {/if}
          </div>
        </aside>
      {/if}

      <div
        class={!runtime.readonly && allocatableAssets.length > 0
          ? "lg:col-span-8 space-y-5"
          : "lg:col-span-12 space-y-5"}
      >
        {#if goals.length === 0}
          <div
            class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
          >
            No retirement or savings goals configured yet.
          </div>
        {:else}
          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            {#each goals as g (g.id)}
              {@const pct = g.target > 0 ? Math.min(100, (g.current / g.target) * 100) : 0}
              {@const pg = projectedGoals.find((p) => p.name === g.name)}
              {@const goalKey = `goal:${g.type}:${g.name}`}
              {@const linkedAccs = getConfiguredGoalAccounts(g.type, g.name)}
              <div
                role="region"
                aria-label={g.name}
                ondragover={(e) => {
                  if (!runtime.readonly && (g.type === "retirement" || g.type === "savings")) {
                    e.preventDefault();
                    dropTargetKey = goalKey;
                  }
                }}
                ondragleave={() => {
                  if (dropTargetKey === goalKey) dropTargetKey = null;
                }}
                ondrop={(e) => {
                  e.preventDefault();
                  const acc = e.dataTransfer?.getData("text/plain") || draggedAssetAccount;
                  dropTargetKey = null;
                  if (acc) {
                    void updateConfiguredGoalAccounts(g.type, g.name, (prev) =>
                      prev.includes(acc) ? prev : [...prev, acc]
                    );
                  }
                }}
                class="rounded-xl bg-[var(--surface)] border p-5 space-y-3 transition-colors {dropTargetKey ===
                goalKey
                  ? 'border-[var(--accent)] ring-2 ring-[var(--accent)]/30 bg-[var(--accent)]/5'
                  : 'border-[var(--border)] hover:border-[var(--accent)]'}"
              >
                <button
                  type="button"
                  onclick={async () => {
                    if (g.type !== "retirement" && g.type !== "savings") return;
                    const data = await apiGet<Record<string, unknown>>(
                      `/api/goals/${g.type}/${encodeURIComponent(g.name)}`
                    ).catch(() => null);
                    if (data) selectedGoalDetail = { name: g.name, data };
                  }}
                  class="w-full text-left space-y-3 cursor-pointer"
                >
                  <div class="flex items-center justify-between gap-2">
                    <h3 class="text-base font-semibold">{g.name}</h3>
                    <div class="flex items-center gap-1.5">
                      {#if (pg?.probability ?? pg?.fire_probability) !== undefined}
                        <span
                          class="text-[11px] px-2 py-0.5 rounded-full bg-[var(--accent)]/15 text-[var(--accent)] font-medium tabular-nums"
                        >
                          {((pg?.probability ?? pg?.fire_probability ?? 0) * 100).toFixed(0)}% prob
                        </span>
                      {/if}
                      <span
                        class="text-xs px-2 py-0.5 rounded-full bg-[var(--surface-elevated)] border border-[var(--border)] capitalize"
                      >
                        {g.type}
                      </span>
                    </div>
                  </div>
                  <div class="h-2 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
                    <div class="h-full rounded-full bg-[var(--accent)]" style="width: {pct}%"></div>
                  </div>
                  <div class="flex justify-between text-xs tabular-nums">
                    <span
                      ><strong>{formatMoney(g.current)}</strong> of {formatMoney(g.target)} ({pct.toFixed(
                        1
                      )}%)</span
                    >
                    <span class="text-[var(--muted)]">{g.targetDate}</span>
                  </div>
                </button>
                {#if linkedAccs.length > 0}
                  <div class="flex flex-wrap gap-1.5 pt-1 border-t border-[var(--border)]">
                    {#each linkedAccs as acc}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-[11px]"
                      >
                        <span class="truncate max-w-[180px]" title={acc}>{acc}</span>
                        {#if !runtime.readonly}
                          <button
                            type="button"
                            title="Unlink asset"
                            onclick={() =>
                              void updateConfiguredGoalAccounts(g.type, g.name, (prev) =>
                                prev.filter((a) => a !== acc)
                              )}
                            class="text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
                          >
                            <X class="w-3 h-3" />
                          </button>
                        {/if}
                      </span>
                    {/each}
                  </div>
                {/if}
              </div>
            {/each}
          </div>
          {#if selectedGoalDetail}
            <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-2">
              <div class="flex items-center justify-between">
                <h4 class="text-sm font-semibold">Goal Detail: {selectedGoalDetail.name}</h4>
                <button
                  type="button"
                  onclick={() => (selectedGoalDetail = null)}
                  class="text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
                >
                  Close
                </button>
              </div>
              <pre
                class="text-xs font-mono bg-[var(--surface-elevated)] p-3 rounded-lg overflow-x-auto max-h-60">{JSON.stringify(
                  selectedGoalDetail.data,
                  null,
                  2
                )}</pre>
            </div>
          {/if}
        {/if}

        <!-- Life Milestones Editor -->
        {#if !runtime.readonly && rawConfig}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 class="text-sm font-semibold">Life Milestones</h3>
                <p class="text-xs text-[var(--muted)]">
                  Add or edit life goals persisted to <code class="font-mono text-[11px]"
                    >goals.life</code
                  >
                  in your Paisa configuration (linked
                  <code class="font-mono text-[11px]">funded_by</code>
                  accounts can be edited in
                  <a
                    href={appPath("/settings?tab=config")}
                    class="text-[var(--accent)] hover:underline">Settings → Goals</a
                  >).
                </p>
              </div>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  onclick={() => addLifeGoal("milestone")}
                  class="px-3 py-1.5 rounded-lg border border-[var(--border)] text-xs font-medium hover:border-[var(--accent)] cursor-pointer"
                >
                  + Add Milestone
                </button>
                <button
                  type="button"
                  onclick={() => addLifeGoal("recurring")}
                  class="px-3 py-1.5 rounded-lg border border-[var(--border)] text-xs font-medium hover:border-[var(--accent)] cursor-pointer"
                >
                  + Add Recurring
                </button>
                <button
                  type="button"
                  disabled={savingLifeGoals}
                  onclick={saveLifeGoals}
                  class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] text-xs font-medium cursor-pointer disabled:opacity-60"
                >
                  {savingLifeGoals ? "Saving…" : "Save Milestones"}
                </button>
              </div>
            </div>

            {#if lifeGoalStatus}
              <p class="text-xs text-[var(--muted)]">{lifeGoalStatus}</p>
            {/if}

            {#if lifeGoals.length === 0}
              <p class="text-xs text-[var(--muted)]">No life milestones configured.</p>
            {:else}
              <div class="space-y-3">
                {#each lifeGoals as lg, idx}
                  {@const milestoneKey = `life:${idx}`}
                  {@const milestoneProj = computeMilestoneProjection(
                    lg,
                    assetsByAccount,
                    expectedCagr,
                    inflationRate
                  )}
                  <div
                    role="region"
                    aria-label={lg.name || `Milestone ${idx + 1}`}
                    ondragover={(e) => {
                      e.preventDefault();
                      dropTargetKey = milestoneKey;
                    }}
                    ondragleave={() => {
                      if (dropTargetKey === milestoneKey) dropTargetKey = null;
                    }}
                    ondrop={(e) => {
                      e.preventDefault();
                      const acc = e.dataTransfer?.getData("text/plain") || draggedAssetAccount;
                      dropTargetKey = null;
                      if (acc) void allocateAssetToLifeGoal(idx, acc);
                    }}
                    class="p-3 rounded-lg bg-[var(--surface-elevated)]/60 border space-y-2.5 text-xs transition-colors {dropTargetKey ===
                    milestoneKey
                      ? 'border-[var(--accent)] ring-2 ring-[var(--accent)]/30 bg-[var(--accent)]/5'
                      : 'border-[var(--border)]'}"
                  >
                    <div class="grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end">
                      <div class="sm:col-span-2">
                        <label class="block text-[var(--muted)] mb-1" for={`lg-name-${idx}`}
                          >Name</label
                        >
                        <input
                          id={`lg-name-${idx}`}
                          type="text"
                          bind:value={lg.name}
                          class="w-full px-2.5 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none"
                        />
                      </div>
                      <div class="sm:col-span-2">
                        <label class="block text-[var(--muted)] mb-1" for={`lg-type-${idx}`}
                          >Type</label
                        >
                        <select
                          id={`lg-type-${idx}`}
                          value={lg.type === "recurring" ? "recurring" : "milestone"}
                          onchange={(e) => {
                            const nextType = (e.currentTarget as HTMLSelectElement).value;
                            lg.type = nextType;
                            if (nextType === "recurring") {
                              lg.start_date ||= dayjs().add(1, "year").format("YYYY-MM");
                              lg.end_date ||= dayjs().add(5, "year").format("YYYY-MM");
                              lg.frequency ||= "yearly";
                            } else {
                              lg.target_date ||= dayjs().add(3, "year").format("YYYY-MM");
                            }
                          }}
                          class="w-full px-2.5 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none"
                        >
                          <option value="milestone">Milestone</option>
                          <option value="recurring">Recurring</option>
                        </select>
                      </div>
                      {#if lg.type === "recurring"}
                        <div class="sm:col-span-2">
                          <label class="block text-[var(--muted)] mb-1" for={`lg-start-${idx}`}
                            >Start Month/Year</label
                          >
                          <MonthYearSelect id={`lg-start-${idx}`} bind:value={lg.start_date} />
                        </div>
                        <div class="sm:col-span-2">
                          <label class="block text-[var(--muted)] mb-1" for={`lg-end-${idx}`}
                            >End Month/Year</label
                          >
                          <MonthYearSelect id={`lg-end-${idx}`} bind:value={lg.end_date} />
                        </div>
                        <div class="sm:col-span-1">
                          <label class="block text-[var(--muted)] mb-1" for={`lg-freq-${idx}`}
                            >Freq</label
                          >
                          <select
                            id={`lg-freq-${idx}`}
                            bind:value={lg.frequency}
                            class="w-full px-2 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none"
                          >
                            <option value="monthly">Monthly</option>
                            <option value="quarterly">Quarterly</option>
                            <option value="yearly">Yearly</option>
                          </select>
                        </div>
                        <div class="sm:col-span-1">
                          <label
                            class="block text-[var(--muted)] mb-1"
                            for={`lg-sip-${idx}`}
                            title="Amount per occurrence in today's money">Amount</label
                          >
                          <input
                            id={`lg-sip-${idx}`}
                            type="number"
                            bind:value={lg.monthly_allocation}
                            class="w-full px-2 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none tabular-nums"
                          />
                        </div>
                      {:else}
                        <div class="sm:col-span-2">
                          <label class="block text-[var(--muted)] mb-1" for={`lg-date-${idx}`}
                            >Target Month/Year</label
                          >
                          <MonthYearSelect id={`lg-date-${idx}`} bind:value={lg.target_date} />
                        </div>
                        <div class="sm:col-span-2">
                          <label
                            class="block text-[var(--muted)] mb-1"
                            for={`lg-amt-${idx}`}
                            title="Amount in today's money; inflated in Actual Return / Monte Carlo modes"
                            >Target Amount <span class="text-[10px]">(today's)</span></label
                          >
                          <input
                            id={`lg-amt-${idx}`}
                            type="number"
                            bind:value={lg.target_amount}
                            class="w-full px-2.5 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none tabular-nums"
                          />
                        </div>
                        <div class="sm:col-span-2">
                          <label class="block text-[var(--muted)] mb-1" for={`lg-sip-${idx}`}
                            >Monthly Alloc</label
                          >
                          <input
                            id={`lg-sip-${idx}`}
                            type="number"
                            bind:value={lg.monthly_allocation}
                            class="w-full px-2.5 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none tabular-nums"
                          />
                        </div>
                      {/if}
                      <div class="sm:col-span-1">
                        <label
                          class="block text-[var(--muted)] mb-1"
                          for={`lg-inf-${idx}`}
                          title="Optional custom inflation % (defaults to global inflation rate)"
                          >Inf %</label
                        >
                        <input
                          id={`lg-inf-${idx}`}
                          type="number"
                          step="0.5"
                          min="0"
                          max="30"
                          placeholder={`${inflationRate}`}
                          bind:value={lg.inflation_rate}
                          class="w-full px-2 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)] outline-none tabular-nums"
                        />
                      </div>
                      <div class="sm:col-span-1 flex justify-end">
                        <button
                          type="button"
                          onclick={() => removeLifeGoal(idx)}
                          class="px-2 py-1.5 rounded-md border border-[var(--border)] text-[var(--loss)] hover:bg-[var(--loss)]/10 cursor-pointer"
                        >
                          Remove
                        </button>
                      </div>
                    </div>

                    <!-- Allocated Assets & Achievement Projection -->
                    <div class="pt-2 border-t border-[var(--border)]/70 space-y-2">
                      <div class="flex flex-wrap items-center gap-1.5">
                        <span class="text-[11px] text-[var(--muted)]">Funded by:</span>
                        {#if (lg.funded_by || []).length === 0}
                          <span class="text-[11px] text-[var(--muted)] italic">
                            Drop an asset from the left to allocate
                          </span>
                        {:else}
                          {#each lg.funded_by || [] as acc}
                            <span
                              class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[var(--surface)] border border-[var(--border)] text-[11px]"
                            >
                              <span class="truncate max-w-[180px]" title={acc}>{acc}</span>
                              <span class="text-[var(--muted)] tabular-nums">
                                {formatMoney(assetsByAccount.get(acc)?.marketAmount || 0)}
                              </span>
                              <button
                                type="button"
                                title="Remove asset allocation"
                                onclick={() => void unlinkAssetFromLifeGoal(idx, acc)}
                                class="text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
                              >
                                <X class="w-3 h-3" />
                              </button>
                            </span>
                          {/each}
                        {/if}
                      </div>

                      {#if milestoneProj.targetAtDueDate > 0 && ((lg.funded_by || []).length > 0 || Number(lg.monthly_allocation || 0) > 0)}
                        {@const projBarPct = Math.min(100, milestoneProj.projectedPct)}
                        <div class="space-y-1">
                          <div
                            class="flex flex-wrap items-center justify-between gap-2 text-[11px] tabular-nums"
                          >
                            <span>
                              Current: <strong>{formatMoney(milestoneProj.currentValue)}</strong>
                              ({milestoneProj.currentPct.toFixed(0)}%)
                            </span>
                            <span
                              class={milestoneProj.projectedPct >= 100
                                ? "text-[var(--gain)] font-medium"
                                : "text-[var(--warning)] font-medium"}
                            >
                              Projected by {lg.type === "recurring" ? lg.end_date : lg.target_date} ({expectedCagr.toFixed(
                                1
                              )}% CAGR): {formatMoney(milestoneProj.projectedValue)} / {formatMoney(
                                milestoneProj.targetAtDueDate
                              )} ({milestoneProj.projectedPct.toFixed(0)}%)
                            </span>
                          </div>
                          <div
                            class="relative h-2 rounded-full bg-[var(--surface)] overflow-hidden"
                          >
                            <div
                              class="absolute inset-y-0 left-0 rounded-full bg-[var(--accent)]/35"
                              style="width: {projBarPct}%"
                            ></div>
                            <div
                              class="relative h-full rounded-full bg-[var(--accent)]"
                              style="width: {milestoneProj.currentPct}%"
                            ></div>
                          </div>
                        </div>
                      {/if}
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <PlanningSubtools tool={activeTab} />
  {/if}
</div>
