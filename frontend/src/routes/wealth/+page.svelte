<script lang="ts">
  import dayjs from "dayjs";
  import { page } from "$app/stores";
  import { onMount } from "svelte";
  import { Info } from "lucide-svelte";
  import ExplainDrawer from "$lib/components/ExplainDrawer.svelte";
  import type { ExplainData, FetchExplainParams } from "$lib/explain";
  import { fetchExplain } from "$lib/explain_api";
  import LineAreaChart from "$lib/components/LineAreaChart.svelte";
  import type { NetworthPoint } from "$lib/networth_chart";
  import StackedBarChart, { type StackedBarColumn } from "$lib/components/StackedBarChart.svelte";
  import TabLoading from "$lib/components/TabLoading.svelte";
  import IncludeClosedToggle from "$lib/components/IncludeClosedToggle.svelte";
  import { filterClosedItems, includeClosedAccounts, isAccountClosed } from "$lib/closed_accounts";
  import CorporateActionModal from "$lib/components/wealth/CorporateActionModal.svelte";
  import DebtPayoffPanel from "$lib/components/wealth/DebtPayoffPanel.svelte";
  import MaturityAndFeesPanel from "$lib/components/wealth/MaturityAndFeesPanel.svelte";
  import PortfolioTab, {
    type AssetLocationSummary,
    type ConcentrationWarning
  } from "$lib/components/wealth/PortfolioTab.svelte";
  import {
    formatRebalanceMode,
    normalizeRebalancePlan,
    type RawRebalancePlan
  } from "$lib/rebalance_helpers";
  import {
    normalizeHoldingLots,
    simulateFifoSell,
    type RawHoldingLot
  } from "$lib/holding_lots_helpers";
  import {
    buildBenchmarkChartPaths,
    filterNormalizedGains,
    normalizeGainRow,
    resolveGainDisplay,
    sortNormalizedGains,
    type BenchmarkPoint,
    type BenchmarkSummary,
    type GainCurrencyMode,
    type GainSortField,
    type RawAssetCurrencyValues,
    type RawGainRow,
    type RiskMetrics
  } from "$lib/gain_helpers";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import {
    appendAsOfParam,
    globalAsOfDate,
    setGlobalAsOfDate,
    todayISODate
  } from "$lib/as_of_date";
  import {
    apiGet,
    apiPost,
    appPath,
    featuresStore,
    formatMoney,
    formatShortDate,
    getFullConfig,
    runtime,
    type AssetBreakdown,
    type Posting
  } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";

  type WealthTab =
    | "overview"
    | "assets"
    | "investments"
    | "inv_timeline"
    | "allocation"
    | "portfolio"
    | "income"
    | "liabilities";

  interface GainRow {
    account: string;
    investmentAmount?: number;
    marketAmount?: number;
    gainAmount?: number;
    xirr?: number;
    asset_xirr?: number;
    asset_currency?: string;
    price_appreciation?: number;
    income_received?: number;
    total_return?: number;
    ttm_yield?: number;
  }

  interface LiabilityRow {
    group: string;
    drawn_amount?: number;
    repaid_amount?: number;
    interest_amount?: number;
    balance_amount?: number;
    originalBalances?: Array<{ currency: string; amount: number }>;
  }

  interface PortfolioAggregate {
    id: string;
    group: string;
    sub_group: string;
    amount: number;
    percentage: number;
    breakdowns?: Array<{
      commodity_name?: string;
      commodity?: string;
      amount?: number;
      percentage?: number;
    }>;
  }

  interface InterestAccount {
    account: string;
    apr: number;
    overview_timeline?: Array<{
      date: string;
      drawn_amount: number;
      repaid_amount: number;
      interest_amount: number;
    }>;
  }

  interface RepaymentRow {
    date: string;
    account?: string;
    commodity?: string;
    original_amount?: number;
    amount?: number;
    repaid_amount?: number;
  }

  interface AllocationAggregate {
    name?: string;
    account?: string;
    market_amount: number;
  }

  interface CurrencyExposureItem {
    currency: string;
    amount: number;
    percent?: number;
    percentage?: number;
  }

  interface InvestmentIncomeHolding {
    holding?: string;
    name?: string;
    account?: string;
    type?: string;
    total_income?: number;
    ttm_income?: number;
    current_balance?: number;
    ttm_yield?: number;
    yield?: number;
    yearly_income?: Record<string, number>;
  }

  interface InvestmentIncomeTimelinePoint {
    date: string;
    dividend?: number;
    interest?: number;
    distribution?: number;
    total?: number;
    amount?: number;
  }

  interface AllocationTargetSummary {
    name: string;
    target: number;
    current: number;
    market_amount?: number;
    target_amount?: number;
    drift?: number;
    status?: string;
  }

  interface UnallocatedAccount {
    account: string;
    market_amount: number;
    current: number;
  }

  interface UnallocatedAllocation {
    market_amount: number;
    current: number;
    accounts: UnallocatedAccount[];
  }

  interface CreditCardSummary {
    name?: string;
    account: string;
    currency?: string;
    balance?: number;
    creditLimit?: number;
    limit?: number;
    unbilled?: number;
    due_date?: string;
    originalBalances?: Array<{ currency: string; amount: number }>;
  }

  const wealthTabs: readonly WealthTab[] = [
    "overview",
    "assets",
    "investments",
    "inv_timeline",
    "allocation",
    "portfolio",
    "income",
    "liabilities"
  ];

  let activeTab = $state<WealthTab>(readTabParam($page.url, wealthTabs, "overview"));
  $effect(() => {
    const requested = readTabParam($page.url, wealthTabs, "overview");
    activeTab = isFeatureEnabled($featuresStore, "wealth", requested) ? requested : "overview";
  });

  function selectTab(tab: WealthTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "overview");
  }
  let yearsWindow = $state<number>(0);
  let showFxImpact = $state(true);
  let search = $state("");
  let asOfDate = $state(todayISODate());
  let reportCurrency = $state("");
  let availableCurrencies = $state<string[]>([]);
  let assetsRefreshing = $state(false);
  let hideZeroAssets = $state(true);
  let filterInactive = $state(true);
  let flatAssets = $state(true);
  type AssetSortField =
    | "group"
    | "investmentAmount"
    | "withdrawalAmount"
    | "balanceUnits"
    | "marketAmount"
    | "gainAmount"
    | "xirr"
    | "absoluteReturn";
  let assetSortField = $state<AssetSortField>("marketAmount");
  let assetSortAsc = $state(false);
  let targetsEditing = $state(false);
  let targetDraft = $state<Record<string, number>>({});
  let existingTargetMeta = $state<
    Record<string, { drift?: number; accounts?: string[]; commodities?: string[] }>
  >({});
  let targetsSaving = $state(false);
  let targetsMessage = $state<string | null>(null);

  let rebalanceCash = $state(50000);
  let rebalanceResult = $state<RawRebalancePlan | null>(null);
  let rebalancePlan = $derived(normalizeRebalancePlan(rebalanceResult));
  let rebalanceLoading = $state(false);

  let selectedHolding = $state<string | null>(null);
  let holdingDetail = $state<{
    lots?: RawHoldingLot[];
    gain_timeline_breakdown?: {
      xirr?: number | string;
      asset_xirr?: number | string;
      asset_currency?: string;
      asset_values?: RawAssetCurrencyValues | null;
      twr?: number | string;
      asset_return?: number | string;
      fx_return?: number | string;
      ttm_yield?: number | string;
      benchmark?: {
        benchmark?: string;
        benchmark_xirr?: number | string;
        alpha?: number | string;
        benchmark_value?: number | string;
        timeline?: BenchmarkPoint[];
      } | null;
    };
    [key: string]: unknown;
  } | null>(null);
  let benchmark = $state("");
  let benchmarkOptions = $state<string[]>([]);
  let portfolioBenchmark = $state<BenchmarkSummary | null>(null);
  let portfolioRisk = $state<RiskMetrics | null>(null);
  let portfolioConcentrationWarnings = $state<ConcentrationWarning[]>([]);
  let portfolioAssetLocation = $state<AssetLocationSummary[]>([]);
  let holdingBenchChart = $derived(
    buildBenchmarkChartPaths(holdingDetail?.gain_timeline_breakdown?.benchmark?.timeline || [])
  );
  let sellSimAmount = $state<number>(0);
  let corpActionOpen = $state(false);
  let corpActionAccount = $state("");
  let corpActionCommodity = $state("");
  let gainCurrencyMode = $state<GainCurrencyMode>("default");
  let holdingLots = $derived(normalizeHoldingLots(holdingDetail?.lots, gainCurrencyMode));
  let holdingLotSummary = $derived.by(() => {
    let costBasis = 0;
    let marketValue = 0;
    let unrealizedGain = 0;
    let taxableGain = 0;
    let ltcg = 0;
    let stcg = 0;
    for (const lot of holdingLots) {
      costBasis += lot.costBasis;
      marketValue += lot.marketValue;
      unrealizedGain += lot.unrealizedGain;
      taxableGain += lot.taxableGain;
      ltcg += lot.longTermGain;
      stcg += lot.shortTermGain;
    }
    return { costBasis, marketValue, unrealizedGain, taxableGain, ltcg, stcg };
  });
  let fifoSellSim = $derived(simulateFifoSell(holdingLots, sellSimAmount));
  let selectedCard = $state<string | null>(null);
  let cardDetail = $state<Record<string, unknown> | null>(null);
  let investmentPostings = $state<Posting[]>([]);
  let investmentYearly = $state<
    Array<{
      year?: string;
      start_date?: string;
      end_date?: string;
      gross_salary_income?: number;
      gross_other_income?: number;
      net_tax?: number;
      net_investment?: number;
      net_income?: number;
      net_expense?: number;
      savings_rate?: number;
      invested?: number;
      market_value?: number;
      gain?: number;
      postings?: Posting[];
    }>
  >([]);

  let loading = $state(true);
  let tabLoading = $state<Record<WealthTab, boolean>>({
    overview: false,
    assets: false,
    investments: false,
    inv_timeline: false,
    allocation: false,
    portfolio: false,
    income: false,
    liabilities: false
  });
  let error = $state<string | null>(null);

  let timeline = $state<NetworthPoint[]>([]);
  let xirr = $state(0);

  let explainOpen = $state(false);
  let explainLoading = $state(false);
  let explainError = $state<string | null>(null);
  let explainData = $state<ExplainData | null>(null);

  async function openExplain(params: FetchExplainParams) {
    explainOpen = true;
    explainLoading = true;
    explainError = null;
    explainData = null;
    try {
      explainData = await fetchExplain({
        ...params,
        asOfDate: $globalAsOfDate || undefined
      });
    } catch (e) {
      explainError = e instanceof Error ? e.message : "Failed to load audit breakdown.";
    } finally {
      explainLoading = false;
    }
  }
  let assetBreakdowns = $state<AssetBreakdown[]>([]);
  let gains = $state<GainRow[]>([]);
  let normalizedGains = $derived(gains.map((g) => normalizeGainRow(g as unknown as RawGainRow)));
  let holdingSearch = $state("");
  let hideZeroHoldings = $state(false);
  let gainSortField = $state<GainSortField>("marketAmount");
  let gainSortAsc = $state(false);
  function toggleGainSort(field: GainSortField) {
    if (gainSortField === field) {
      gainSortAsc = !gainSortAsc;
    } else {
      gainSortField = field;
      gainSortAsc = field === "account";
    }
  }
  let filteredGains = $derived(
    sortNormalizedGains(
      filterNormalizedGains(normalizedGains, holdingSearch, hideZeroHoldings),
      gainSortField,
      gainSortAsc,
      gainCurrencyMode
    )
  );
  let liabilities = $state<LiabilityRow[]>([]);
  let allocationItems = $state<AllocationAggregate[]>([]);
  let allocationTargets = $state<AllocationTargetSummary[]>([]);
  let unallocatedAllocation = $state<UnallocatedAllocation | null>(null);
  let allocationTimeline = $state<
    Array<{ date?: string; aggregates?: Record<string, AllocationAggregate> }>
  >([]);
  let currencyExposure = $state<CurrencyExposureItem[]>([]);
  let investmentIncomeTotal = $state(0);
  let dividendTTM = $state(0);
  let interestTTM = $state(0);
  let distributionTTM = $state(0);
  let investmentIncomeHoldings = $state<InvestmentIncomeHolding[]>([]);
  let investmentIncomeTimeline = $state<InvestmentIncomeTimelinePoint[]>([]);
  let creditCards = $state<CreditCardSummary[]>([]);
  let portfolioCommodities = $state<string[]>([]);
  let selectedPortfolioCommodities = $state<string[]>([]);
  let portfolioNameAndType = $state<PortfolioAggregate[]>([]);
  let portfolioSecurityType = $state<PortfolioAggregate[]>([]);
  let portfolioRating = $state<PortfolioAggregate[]>([]);
  let portfolioIndustry = $state<PortfolioAggregate[]>([]);
  let interestAccounts = $state<InterestAccount[]>([]);
  let repayments = $state<RepaymentRow[]>([]);

  async function refreshAssets(syncGlobal = true) {
    if (syncGlobal) {
      const today = todayISODate();
      const nextGlobal = asOfDate && asOfDate !== today ? asOfDate : "";
      if (nextGlobal !== $globalAsOfDate) {
        setGlobalAsOfDate(nextGlobal);
      }
    }
    assetsRefreshing = true;
    try {
      const params = new URLSearchParams();
      if (asOfDate) params.set("as_of_date", asOfDate);
      if (reportCurrency) params.set("report_currency", reportCurrency);
      const q = params.toString();
      const balRes = await apiGet<{ asset_breakdowns?: Record<string, AssetBreakdown> }>(
        q ? `/api/assets/balance?${q}` : "/api/assets/balance"
      );
      assetBreakdowns = Object.values(balRes.asset_breakdowns || {}).sort(
        (a, b) => (b.marketAmount || 0) - (a.marketAmount || 0)
      );
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to refresh assets";
    } finally {
      assetsRefreshing = false;
    }
  }

  function buildGainUrl(base: string, asOf = $globalAsOfDate, bench = benchmark): string {
    const withAsOf = appendAsOfParam(base, asOf);
    if (!bench) return withAsOf;
    const sep = withAsOf.includes("?") ? "&" : "?";
    return `${withAsOf}${sep}benchmark=${encodeURIComponent(bench)}`;
  }

  async function loadHoldingDetail(account: string, asOf = $globalAsOfDate, bench = benchmark) {
    holdingDetail = await apiGet<typeof holdingDetail>(
      buildGainUrl(`/api/gain/${encodeURIComponent(account)}`, asOf, bench),
      { background: true }
    ).catch(() => null);
  }

  async function reloadGainsForBenchmark() {
    const gainRes = await apiGet<{
      gain_breakdown?: GainRow[];
      portfolio_benchmark?: BenchmarkSummary | null;
      portfolio_risk?: RiskMetrics | null;
    }>(buildGainUrl("/api/gain"), { background: true }).catch(() => ({
      gain_breakdown: [] as GainRow[],
      portfolio_benchmark: null,
      portfolio_risk: null
    }));
    gains = (gainRes.gain_breakdown || []).sort(
      (a, b) =>
        (Number(
          b.marketAmount ??
            (b as unknown as RawGainRow).networth?.balanceAmount ??
            (b as unknown as RawGainRow).networth?.marketAmount
        ) || 0) -
        (Number(
          a.marketAmount ??
            (a as unknown as RawGainRow).networth?.balanceAmount ??
            (a as unknown as RawGainRow).networth?.marketAmount
        ) || 0)
    );
    portfolioBenchmark = gainRes.portfolio_benchmark || null;
    portfolioRisk = gainRes.portfolio_risk || null;
    if (selectedHolding) {
      await loadHoldingDetail(selectedHolding);
    }
  }

  let lastWealthAsOf = $state<string | null>(null);
  let reloadWealthIncomeFn: ((asOf: string) => Promise<void>) | null = null;
  let reloadWealthExtrasFn: ((asOf: string) => Promise<void>) | null = null;
  $effect(() => {
    const g = $globalAsOfDate;
    if (lastWealthAsOf !== null && g !== lastWealthAsOf) {
      lastWealthAsOf = g;
      asOfDate = g || todayISODate();
      void Promise.all([
        apiGet<{ xirr?: number; networthTimeline?: NetworthPoint[] }>(
          appendAsOfParam("/api/networth", g),
          { background: true }
        ).then((nwRes) => {
          timeline = nwRes.networthTimeline || [];
          xirr = nwRes.xirr || 0;
        }),
        reloadWealthIncomeFn?.(g) ?? Promise.resolve(),
        reloadWealthExtrasFn?.(g) ?? Promise.resolve(),
        selectedHolding ? loadHoldingDetail(selectedHolding, g, benchmark) : Promise.resolve(),
        refreshAssets(false)
      ]);
    }
  });

  onMount(async () => {
    lastWealthAsOf = $globalAsOfDate;
    if ($globalAsOfDate) {
      asOfDate = $globalAsOfDate;
    }
    const loadOverview = async (background = false) => {
      const [nwRes, currRes] = await Promise.all([
        apiGet<{ xirr?: number; networthTimeline?: NetworthPoint[] }>(
          appendAsOfParam("/api/networth", $globalAsOfDate),
          {
            background
          }
        ),
        apiGet<{ currencies?: string[] }>("/api/price/currencies", { background }).catch(() => ({
          currencies: [] as string[]
        }))
      ]);
      timeline = nwRes.networthTimeline || [];
      xirr = nwRes.xirr || 0;
      availableCurrencies = currRes.currencies || [];
    };

    const loadAssets = async (background = false) => {
      const [balRes, ccRes] = await Promise.all([
        apiGet<{ asset_breakdowns?: Record<string, AssetBreakdown> }>(
          appendAsOfParam("/api/assets/balance", $globalAsOfDate),
          {
            background
          }
        ).catch(() => ({ asset_breakdowns: {} as Record<string, AssetBreakdown> })),
        apiGet<{ creditCards?: CreditCardSummary[] }>("/api/credit_cards", { background }).catch(
          () => ({ creditCards: [] as CreditCardSummary[] })
        )
      ]);
      assetBreakdowns = Object.values(balRes.asset_breakdowns || {}).sort(
        (a, b) => (b.marketAmount || 0) - (a.marketAmount || 0)
      );
      creditCards = ccRes.creditCards || [];
    };

    const loadInvestments = async (background = false, asOf = $globalAsOfDate) => {
      const [gainRes, filtersRes] = await Promise.all([
        apiGet<{
          gain_breakdown?: GainRow[];
          portfolio_benchmark?: BenchmarkSummary | null;
          portfolio_risk?: RiskMetrics | null;
        }>(buildGainUrl("/api/gain", asOf, benchmark), {
          background
        }).catch(() => ({
          gain_breakdown: [] as GainRow[],
          portfolio_benchmark: null,
          portfolio_risk: null
        })),
        benchmarkOptions.length === 0
          ? apiGet<{ bases?: string[] }>("/api/price/filters", { background: true }).catch(() => ({
              bases: [] as string[]
            }))
          : Promise.resolve({ bases: benchmarkOptions })
      ]);
      gains = (gainRes.gain_breakdown || []).sort(
        (a, b) =>
          (Number(
            b.marketAmount ??
              (b as unknown as RawGainRow).networth?.balanceAmount ??
              (b as unknown as RawGainRow).networth?.marketAmount
          ) || 0) -
          (Number(
            a.marketAmount ??
              (a as unknown as RawGainRow).networth?.balanceAmount ??
              (a as unknown as RawGainRow).networth?.marketAmount
          ) || 0)
      );
      portfolioBenchmark = gainRes.portfolio_benchmark || null;
      portfolioRisk = gainRes.portfolio_risk || null;
      if (Array.isArray(filtersRes.bases) && filtersRes.bases.length > 0) {
        benchmarkOptions = filtersRes.bases;
      }
    };

    const loadInvTimeline = async (background = false, asOf = $globalAsOfDate) => {
      const invRes = await apiGet<{ assets?: Posting[]; yearly_cards?: typeof investmentYearly }>(
        appendAsOfParam("/api/investment", asOf),
        {
          background
        }
      ).catch(() => ({
        assets: [] as Posting[],
        yearly_cards: [] as typeof investmentYearly
      }));
      investmentPostings = invRes.assets || [];
      investmentYearly = invRes.yearly_cards || [];
    };

    const loadAllocation = async (background = false, asOf = $globalAsOfDate) => {
      const [allocRes, fxExpRes] = await Promise.all([
        apiGet<{
          aggregates?: Record<string, AllocationAggregate>;
          aggregates_timeline?: Array<{
            date?: string;
            aggregates?: Record<string, AllocationAggregate>;
          }>;
          allocation_targets?: AllocationTargetSummary[];
          unallocated?: UnallocatedAllocation;
        }>(appendAsOfParam("/api/allocation", asOf), { background }).catch(() => ({
          aggregates: {} as Record<string, AllocationAggregate>,
          aggregates_timeline: [] as Array<{
            date?: string;
            aggregates?: Record<string, AllocationAggregate>;
          }>,
          allocation_targets: [] as AllocationTargetSummary[],
          unallocated: undefined
        })),
        apiGet<{ currency_exposure?: CurrencyExposureItem[] }>(
          appendAsOfParam("/api/currency-exposure", asOf),
          {
            background
          }
        ).catch(() => ({ currency_exposure: [] as CurrencyExposureItem[] }))
      ]);
      allocationItems = Object.values(allocRes.aggregates || {})
        .filter((a) => (a.market_amount || 0) > 0)
        .sort((a, b) => (b.market_amount || 0) - (a.market_amount || 0));
      const rawTimeline = allocRes.aggregates_timeline as unknown;
      allocationTimeline = Array.isArray(rawTimeline)
        ? rawTimeline
        : rawTimeline && typeof rawTimeline === "object"
          ? Object.entries(rawTimeline as Record<string, Record<string, AllocationAggregate>>).map(
              ([date, aggregates]) => ({ date, aggregates })
            )
          : [];
      allocationTargets = Array.isArray(allocRes.allocation_targets)
        ? allocRes.allocation_targets
        : [];
      unallocatedAllocation = allocRes.unallocated || null;
      currencyExposure = Array.isArray(fxExpRes.currency_exposure)
        ? fxExpRes.currency_exposure
        : [];
    };

    const loadPortfolio = async (background = false, asOf = $globalAsOfDate) => {
      const portRes = await apiGet<{
        commodities?: string[];
        name_and_security_type?: PortfolioAggregate[];
        security_type?: PortfolioAggregate[];
        rating?: PortfolioAggregate[];
        industry?: PortfolioAggregate[];
        concentration_warnings?: ConcentrationWarning[];
        asset_location?: AssetLocationSummary[];
      }>(appendAsOfParam("/api/portfolio_allocation", asOf), { background }).catch(() => ({
        commodities: [] as string[],
        name_and_security_type: [] as PortfolioAggregate[],
        security_type: [] as PortfolioAggregate[],
        rating: [] as PortfolioAggregate[],
        industry: [] as PortfolioAggregate[],
        concentration_warnings: [] as ConcentrationWarning[],
        asset_location: [] as AssetLocationSummary[]
      }));
      portfolioCommodities = portRes.commodities || [];
      selectedPortfolioCommodities = [...portfolioCommodities];
      portfolioNameAndType = portRes.name_and_security_type || [];
      portfolioSecurityType = portRes.security_type || [];
      portfolioRating = portRes.rating || [];
      portfolioIndustry = portRes.industry || [];
      portfolioConcentrationWarnings = portRes.concentration_warnings || [];
      portfolioAssetLocation = portRes.asset_location || [];
    };

    const loadIncome = async (background = false, asOf = $globalAsOfDate) => {
      const incRes = await apiGet<{
        ttm_total?: number;
        holdings?: InvestmentIncomeHolding[];
        timeline?: InvestmentIncomeTimelinePoint[];
        income_by_type?: Record<string, InvestmentIncomeHolding[]>;
      }>(appendAsOfParam("/api/income/investment", asOf), { background }).catch(() => ({
        ttm_total: 0,
        holdings: [] as InvestmentIncomeHolding[],
        timeline: [] as InvestmentIncomeTimelinePoint[],
        income_by_type: {} as Record<string, InvestmentIncomeHolding[]>
      }));
      investmentIncomeTotal = incRes.ttm_total || 0;
      investmentIncomeHoldings = incRes.holdings || [];
      investmentIncomeTimeline = incRes.timeline || [];
      const byType = incRes.income_by_type || {};
      dividendTTM = (byType.Dividend || []).reduce((s, h) => s + (h.ttm_income || 0), 0);
      interestTTM = (byType.Interest || []).reduce((s, h) => s + (h.ttm_income || 0), 0);
      distributionTTM = (byType.Distribution || []).reduce((s, h) => s + (h.ttm_income || 0), 0);
    };
    reloadWealthIncomeFn = (asOf: string) => loadIncome(true, asOf);

    const loadLiabilities = async (background = false, asOf = $globalAsOfDate) => {
      const [liabRes, intRes, repRes] = await Promise.all([
        apiGet<{ liability_breakdowns?: LiabilityRow[] | Record<string, LiabilityRow> }>(
          appendAsOfParam("/api/liabilities/balance", asOf),
          { background }
        ).catch(() => ({ liability_breakdowns: [] as LiabilityRow[] })),
        apiGet<{
          interest_timeline_breakdown?: Record<string, InterestAccount> | InterestAccount[];
        }>(appendAsOfParam("/api/liabilities/interest", asOf), { background }).catch(() => ({
          interest_timeline_breakdown: [] as InterestAccount[]
        })),
        apiGet<{ repayments?: RepaymentRow[] }>(
          appendAsOfParam("/api/liabilities/repayment", asOf),
          {
            background
          }
        ).catch(() => ({ repayments: [] as RepaymentRow[] }))
      ]);
      liabilities = Array.isArray(liabRes.liability_breakdowns)
        ? liabRes.liability_breakdowns
        : Object.values(liabRes.liability_breakdowns || {});
      interestAccounts = Array.isArray(intRes.interest_timeline_breakdown)
        ? intRes.interest_timeline_breakdown
        : Object.values(intRes.interest_timeline_breakdown || {});
      repayments = repRes.repayments || [];
    };
    reloadWealthExtrasFn = async (asOf: string) => {
      await Promise.all([
        loadAllocation(true, asOf),
        loadPortfolio(true, asOf),
        loadLiabilities(true, asOf),
        loadInvestments(true, asOf),
        loadInvTimeline(true, asOf)
      ]);
    };

    const loaders: Record<WealthTab, (background?: boolean) => Promise<void>> = {
      overview: loadOverview,
      assets: loadAssets,
      investments: loadInvestments,
      inv_timeline: loadInvTimeline,
      allocation: loadAllocation,
      portfolio: loadPortfolio,
      income: loadIncome,
      liabilities: loadLiabilities
    };

    const runTabLoader = async (tab: WealthTab, background: boolean) => {
      tabLoading[tab] = true;
      try {
        await loaders[tab](background);
      } finally {
        tabLoading[tab] = false;
      }
    };

    const initialTab = activeTab;
    for (const t of wealthTabs) {
      if (t !== initialTab) {
        tabLoading[t] = true;
      }
    }

    try {
      await runTabLoader(initialTab, false);
    } catch (e) {
      error = e instanceof Error ? e.message : "Failed to load wealth data";
    } finally {
      loading = false;
    }

    // Prefetch remaining tabs in the background after initial render.
    void Promise.allSettled(
      wealthTabs.filter((t) => t !== initialTab).map((t) => runTabLoader(t, true))
    );
  });

  const latestPoint = $derived(timeline.length > 0 ? timeline[timeline.length - 1] : null);
  const windowedTimeline = $derived.by(() => {
    if (yearsWindow <= 0 || !latestPoint?.date) return timeline;
    const cutoff = dayjs(latestPoint.date).subtract(yearsWindow, "year");
    return timeline.filter((pt) => !dayjs(pt.date).isBefore(cutoff, "day"));
  });
  const totalAllocation = $derived(
    allocationItems.reduce((sum, a) => sum + (a.market_amount || 0), 0)
  );

  const invPalette = ["#3b82f6", "#10b981", "#f59e0b", "#8b5cf6", "#ec4899", "#14b8a6", "#6366f1"];

  let invIncomeGranularity = $state<"monthly" | "yearly">("monthly");

  const aggregatedInvestmentIncome = $derived.by(() => {
    if (investmentIncomeTimeline.length === 0) return [];
    const byKey = new Map<
      string,
      {
        key: string;
        label: string;
        dividend: number;
        interest: number;
        distribution: number;
        total: number;
      }
    >();
    for (const pt of investmentIncomeTimeline) {
      const d = dayjs(pt.date);
      const isMonthly = invIncomeGranularity === "monthly";
      const key = d.isValid()
        ? isMonthly
          ? d.format("YYYY-MM")
          : d.format("YYYY")
        : String(pt.date || "").slice(0, isMonthly ? 7 : 4);
      if (!key) continue;
      const label = d.isValid() ? (isMonthly ? d.format("MMM 'YY") : d.format("YYYY")) : key;
      const div = pt.dividend || 0;
      const intr = pt.interest || 0;
      const dist = pt.distribution || 0;
      const tot = div + intr + dist > 0 ? div + intr + dist : (pt.total ?? pt.amount ?? 0);

      const cur = byKey.get(key) || {
        key,
        label,
        dividend: 0,
        interest: 0,
        distribution: 0,
        total: 0
      };
      cur.dividend += div;
      cur.interest += intr;
      cur.distribution += dist;
      cur.total += tot;
      byKey.set(key, cur);
    }
    return Array.from(byKey.values()).sort((a, b) => a.key.localeCompare(b.key));
  });

  const investmentIncomeColumns = $derived.by((): StackedBarColumn[] => {
    const slice =
      invIncomeGranularity === "monthly"
        ? aggregatedInvestmentIncome.slice(-24)
        : aggregatedInvestmentIncome;
    return slice.map((pt) => {
      const segments =
        pt.dividend + pt.interest + pt.distribution > 0
          ? [
              { name: "Dividend", amount: pt.dividend, color: "#3b82f6" },
              { name: "Interest", amount: pt.interest, color: "#10b981" },
              { name: "Distribution", amount: pt.distribution, color: "#f59e0b" }
            ].filter((s) => s.amount > 0)
          : pt.total > 0
            ? [{ name: "Income", amount: pt.total, color: "#10b981" }]
            : [];
      return {
        label: pt.label,
        total: pt.total,
        segments
      };
    });
  });

  function holdingSparklinePoints(yearlyIncome?: Record<string, number>): string {
    const entries = Object.entries(yearlyIncome || {}).sort(([a], [b]) => a.localeCompare(b));
    if (entries.length < 2) return "";
    const vals = entries.map(([, v]) => v || 0);
    const maxV = Math.max(1, ...vals);
    const minV = Math.min(0, ...vals);
    const span = Math.max(1, maxV - minV);
    return vals
      .map((v, i) => {
        const x = (i / (vals.length - 1)) * 96 + 2;
        const y = 22 - ((v - minV) / span) * 18;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");
  }

  const monthlyInvestmentColumns = $derived.by((): StackedBarColumn[] => {
    if (investmentPostings.length === 0) return [];
    const byMonth = new Map<string, Map<string, number>>();
    const catTotals = new Map<string, number>();
    for (const p of investmentPostings) {
      const m = (p.date || "").slice(0, 7);
      if (!m) continue;
      const cat = (p.account || "").split(":")[1] || p.account || "Investment";
      const amt = Math.abs(p.amount || 0);
      if (amt <= 0) continue;
      if (!byMonth.has(m)) byMonth.set(m, new Map());
      byMonth.get(m)!.set(cat, (byMonth.get(m)!.get(cat) || 0) + amt);
      catTotals.set(cat, (catTotals.get(cat) || 0) + amt);
    }
    const cats = Array.from(catTotals.keys()).sort();
    const months = Array.from(byMonth.keys()).sort().slice(-24);
    return months.map((m) => {
      const bucket = byMonth.get(m)!;
      const segments = cats
        .map((c, idx) => ({
          name: c,
          amount: bucket.get(c) || 0,
          color: invPalette[idx % invPalette.length]
        }))
        .filter((s) => s.amount > 0);
      const total = segments.reduce((s, x) => s + x.amount, 0);
      return { label: m, total, segments };
    });
  });

  const allocationTimelineColumns = $derived.by((): StackedBarColumn[] => {
    if (!Array.isArray(allocationTimeline) || allocationTimeline.length === 0) return [];
    const topNames = allocationItems.slice(0, 8).map((a) => a.name || a.account || "Asset");
    const topSet = new Set(topNames);
    const byMonth = new Map<string, StackedBarColumn>();
    for (const pt of allocationTimeline) {
      const source = pt.aggregates || (pt as unknown as Record<string, AllocationAggregate>);
      const vals = Object.values(source || {});
      const firstDated = vals.find((v) => Boolean((v as { date?: string })?.date)) as
        | { date?: string }
        | undefined;
      const rawDate = pt.date || firstDated?.date || "";
      const monthKey = rawDate.slice(0, 7);
      if (!monthKey) continue;
      const byName = new Map<string, number>();
      let other = 0;
      let total = 0;
      for (const a of vals) {
        const amt = Math.max(0, a.market_amount || 0);
        if (amt <= 0) continue;
        total += amt;
        const n = a.name || a.account || "Asset";
        if (topSet.has(n)) byName.set(n, (byName.get(n) || 0) + amt);
        else other += amt;
      }
      const segments = topNames
        .map((n, idx) => ({
          name: n,
          amount: byName.get(n) || 0,
          color: invPalette[idx % invPalette.length]
        }))
        .filter((s) => s.amount > 0);
      if (other > 0) segments.push({ name: "Other", amount: other, color: "#94a3b8" });
      byMonth.set(monthKey, { label: monthKey, total, segments });
    }
    return Array.from(byMonth.entries())
      .sort(([a], [b]) => a.localeCompare(b))
      .slice(-24)
      .map(([, col]) => col);
  });

  function toggleAssetSort(field: AssetSortField) {
    if (assetSortField === field) {
      assetSortAsc = !assetSortAsc;
    } else {
      assetSortField = field;
      assetSortAsc = field === "group";
    }
  }

  const visibleLiabilities = $derived(
    filterClosedItems(liabilities, (l) => l.group, runtime.closedAccounts, $includeClosedAccounts)
  );

  const filteredAssets = $derived.by(() => {
    const q = search.trim().toLowerCase();
    const list = assetBreakdowns.filter(
      (a) =>
        ($includeClosedAccounts ||
          (!a.inactive && !isAccountClosed(a.group, runtime.closedAccounts))) &&
        (!filterInactive || !a.inactive) &&
        (!hideZeroAssets || Math.abs(a.marketAmount || 0) > 0.01) &&
        (!q || a.group.toLowerCase().includes(q))
    );
    if (!flatAssets) {
      return [...list].sort((a, b) => a.group.localeCompare(b.group));
    }
    return [...list].sort((a, b) => {
      const av = assetSortField === "group" ? a.group : Number(a[assetSortField] || 0);
      const bv = assetSortField === "group" ? b.group : Number(b[assetSortField] || 0);
      const cmp =
        typeof av === "string" && typeof bv === "string"
          ? av.localeCompare(bv)
          : (av as number) - (bv as number);
      return assetSortAsc ? cmp : -cmp;
    });
  });

  function formatOriginalText(a: AssetBreakdown): string {
    if (a.originalBalances && a.originalBalances.length > 0) {
      return a.originalBalances.map((ob) => formatMoney(ob.amount, ob.currency)).join(" · ");
    }
    return "";
  }

  function exportAssetsCsv() {
    const headers = [
      "Account",
      "Investment Amount",
      "Withdrawal Amount",
      "Balance Units",
      "Original Value",
      "Market Value",
      "Change",
      "XIRR",
      "Absolute Return"
    ];
    const lines = [
      headers.join(","),
      ...filteredAssets.map((a) =>
        [
          `"${a.group.replace(/"/g, '""')}"`,
          (a.investmentAmount || 0).toFixed(2),
          (a.withdrawalAmount || 0).toFixed(2),
          (a.balanceUnits || 0).toFixed(4),
          `"${formatOriginalText(a).replace(/"/g, '""')}"`,
          (a.marketAmount || 0).toFixed(2),
          (a.gainAmount || 0).toFixed(2),
          (a.xirr || 0).toFixed(2),
          ((a.absoluteReturn || 0) * 100).toFixed(2)
        ].join(",")
      )
    ];
    const blob = new Blob([lines.join("\n")], { type: "text/csv" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `paisa-assets-${asOfDate}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  function exportAssetsExcel() {
    const rowsHtml = filteredAssets
      .map(
        (a) =>
          `<tr><td>${a.group}</td><td>${(a.investmentAmount || 0).toFixed(2)}</td><td>${(a.withdrawalAmount || 0).toFixed(2)}</td><td>${(a.balanceUnits || 0).toFixed(4)}</td><td>${formatOriginalText(a)}</td><td>${(a.marketAmount || 0).toFixed(2)}</td><td>${(a.gainAmount || 0).toFixed(2)}</td><td>${(a.xirr || 0).toFixed(2)}</td><td>${((a.absoluteReturn || 0) * 100).toFixed(2)}%</td></tr>`
      )
      .join("");
    const html = `<table><thead><tr><th>Account</th><th>Investment Amount</th><th>Withdrawal Amount</th><th>Balance Units</th><th>Original Value</th><th>Market Value</th><th>Change</th><th>XIRR</th><th>Absolute Return</th></tr></thead><tbody>${rowsHtml}</tbody></table>`;
    const blob = new Blob([html], { type: "application/vnd.ms-excel" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `paisa-assets-${asOfDate}.xls`;
    a.click();
    URL.revokeObjectURL(url);
  }

  async function runRebalance() {
    rebalanceLoading = true;
    try {
      rebalanceResult = await apiPost<typeof rebalanceResult>(
        "/api/allocation/rebalance",
        { cash: Number(rebalanceCash) || 0 },
        { background: true }
      );
    } catch {
      // keep previous rebalance state on error
    } finally {
      rebalanceLoading = false;
    }
  }
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-xl font-semibold tracking-tight">Wealth</h1>
      <p class="text-xs text-[var(--muted)] mt-0.5">
        Net worth, asset balances, investments, allocation, income, and debt
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <IncludeClosedToggle />
      {#if activeTab === "overview"}
        <div
          class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
        >
          {#each [1, 3, 5, 10, 0] as y}
            <button
              type="button"
              class="px-2.5 py-1 rounded-md cursor-pointer {yearsWindow === y
                ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
                : 'text-[var(--muted)] hover:text-[var(--text)]'}"
              onclick={() => (yearsWindow = y)}
            >
              {y === 0 ? "All" : `${y}Y`}
            </button>
          {/each}
        </div>
      {:else if activeTab === "assets"}
        <div class="flex flex-wrap items-center gap-2">
          <input
            type="date"
            bind:value={asOfDate}
            onchange={() => void refreshAssets(true)}
            class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] outline-none focus:border-[var(--accent)] tabular-nums"
          />
          {#if availableCurrencies.length > 1}
            <select
              bind:value={reportCurrency}
              onchange={() => void refreshAssets(false)}
              class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] outline-none focus:border-[var(--accent)]"
            >
              <option value="">Default Currency</option>
              {#each availableCurrencies as cur}
                <option value={cur}>{cur}</option>
              {/each}
            </select>
          {/if}
          <input
            type="search"
            bind:value={search}
            placeholder="Filter asset accounts…"
            class="px-3 py-1.5 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] outline-none focus:border-[var(--accent)]"
          />
          <label
            class="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer"
          >
            <input type="checkbox" bind:checked={flatAssets} />
            Flat Accounts
          </label>
          <label
            class="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer"
          >
            <input type="checkbox" bind:checked={filterInactive} />
            Filter Inactive
          </label>
          <label
            class="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer"
          >
            <input type="checkbox" bind:checked={hideZeroAssets} />
            Filter 0
          </label>
          <button
            type="button"
            onclick={exportAssetsCsv}
            class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
          >
            CSV
          </button>
          <button
            type="button"
            onclick={exportAssetsExcel}
            class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer"
          >
            Excel
          </button>
        </div>
      {/if}
    </div>
  </div>

  <!-- Underline Tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
    {#each [{ id: "overview", label: "Overview" }, { id: "assets", label: "Assets" }, { id: "investments", label: "Investments" }, { id: "inv_timeline", label: "Inv. Timeline" }, { id: "allocation", label: "Allocation" }, { id: "portfolio", label: "Portfolio" }, { id: "income", label: "Inv. Income" }, { id: "liabilities", label: "Debt & Cards" }].filter( (t) => isFeatureEnabled($featuresStore, "wealth", t.id) ) as tab}
      <button
        type="button"
        class="pb-2.5 border-b-2 transition-colors whitespace-nowrap cursor-pointer {activeTab ===
        tab.id
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab(tab.id as WealthTab)}
      >
        {tab.label}
      </button>
    {/each}
  </div>

  {#if loading || tabLoading[activeTab]}
    <TabLoading />
  {:else if error}
    <div class="rounded-xl border border-[var(--loss)]/30 bg-[var(--loss)]/10 p-4 text-sm">
      <p class="font-medium text-[var(--loss)]">Failed to load wealth data</p>
      <p class="text-xs text-[var(--muted)] mt-1">{error}</p>
    </div>
  {:else if activeTab === "overview"}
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
            {(latestPoint?.gainAmount || 0) > 0 ? "+" : ""}{formatMoney(
              latestPoint?.gainAmount || 0
            )}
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
  {:else if activeTab === "assets"}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              <th class="py-2.5 px-4 font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("group")}
                >
                  Account {assetSortField === "group" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("investmentAmount")}
                >
                  Investment {assetSortField === "investmentAmount"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("withdrawalAmount")}
                >
                  Withdrawal {assetSortField === "withdrawalAmount"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("balanceUnits")}
                >
                  Balance Units {assetSortField === "balanceUnits"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">Original Value</th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("marketAmount")}
                >
                  Market Value {assetSortField === "marketAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("gainAmount")}
                >
                  Change {assetSortField === "gainAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("xirr")}
                >
                  XIRR {assetSortField === "xirr" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-4 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("absoluteReturn")}
                >
                  Abs. Return {assetSortField === "absoluteReturn"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each filteredAssets as asset}
              {@const depth = Math.max(0, asset.group.split(":").length - 2)}
              <tr class="hover:bg-[var(--surface-elevated)]/50">
                <td class="py-2.5 px-4 font-medium whitespace-nowrap">
                  <a
                    href={appPath(`/accounts/${encodeURIComponent(asset.group)}`)}
                    class="hover:text-[var(--accent)] hover:underline"
                    style={!flatAssets ? `padding-left: ${depth * 16}px` : ""}
                  >
                    {!flatAssets ? asset.group.split(":").pop() : asset.group}
                  </a>
                </td>
                <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                  {asset.investmentAmount
                    ? formatMoney(asset.investmentAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                  {asset.withdrawalAmount
                    ? formatMoney(asset.withdrawalAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs">
                  {asset.balanceUnits
                    ? asset.balanceUnits.toLocaleString(undefined, { maximumFractionDigits: 4 })
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs font-medium whitespace-nowrap">
                  {#if asset.originalBalances && asset.originalBalances.length > 0}
                    {#each asset.originalBalances as ob}
                      <div>{formatMoney(ob.amount, ob.currency)}</div>
                    {/each}
                  {/if}
                </td>
                <td class="py-2.5 px-3 text-right font-semibold">
                  {asset.marketAmount
                    ? formatMoney(asset.marketAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td
                  class="py-2.5 px-3 text-right text-xs {(asset.gainAmount || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.gainAmount
                    ? formatMoney(asset.gainAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td
                  class="py-2.5 px-3 text-right text-xs {(asset.xirr || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.xirr ? `${asset.xirr.toFixed(2)}%` : ""}
                </td>
                <td
                  class="py-2.5 px-4 text-right text-xs {(asset.absoluteReturn || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.absoluteReturn ? `${(asset.absoluteReturn * 100).toFixed(2)}%` : ""}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {:else if activeTab === "investments"}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 flex flex-wrap items-center justify-between gap-3 text-xs"
    >
      <div class="flex flex-wrap items-center gap-3">
        <input
          type="search"
          bind:value={holdingSearch}
          placeholder="Filter holdings…"
          aria-label="Filter holdings"
          class="px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none focus:border-[var(--accent)] min-w-[12rem]"
        />
        <label class="inline-flex items-center gap-1.5 text-[var(--muted)] cursor-pointer">
          <input type="checkbox" bind:checked={hideZeroHoldings} />
          Hide 0
        </label>
        <div
          class="inline-flex rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] p-0.5"
          role="group"
          aria-label="Currency display mode"
        >
          <button
            type="button"
            onclick={() => (gainCurrencyMode = "default")}
            class="px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer {gainCurrencyMode ===
            'default'
              ? 'bg-[var(--accent)] text-white'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            {runtime.defaultCurrency || "Default"}
          </button>
          <button
            type="button"
            onclick={() => (gainCurrencyMode = "asset")}
            class="px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer {gainCurrencyMode ===
            'asset'
              ? 'bg-[var(--accent)] text-white'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            Asset Currency
          </button>
        </div>
        <div class="flex items-center gap-2">
          <label class="text-[var(--muted)] font-medium" for="wealth-benchmark-select">
            Benchmark (PME):
          </label>
          <select
            id="wealth-benchmark-select"
            bind:value={benchmark}
            onchange={() => void reloadGainsForBenchmark()}
            class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none focus:border-[var(--accent)]"
          >
            <option value="">None</option>
            {#each benchmarkOptions as opt}
              <option value={opt}>{opt}</option>
            {/each}
          </select>
        </div>
        <span class="text-[var(--muted)] tabular-nums">
          {filteredGains.length === normalizedGains.length
            ? `${normalizedGains.length} holdings`
            : `${filteredGains.length} of ${normalizedGains.length} holdings`}
        </span>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <button
          type="button"
          onclick={() => {
            corpActionAccount = selectedHolding ?? "";
            corpActionCommodity = holdingLots[0]?.commodity ?? "";
            corpActionOpen = true;
          }}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] text-xs font-medium cursor-pointer"
        >
          Corporate Action
        </button>
        {#if portfolioBenchmark}
          <div class="flex flex-wrap items-center gap-4 tabular-nums">
            <span>
              <span class="text-[var(--muted)]">{portfolioBenchmark.benchmark} XIRR:</span>
              <strong class="ml-1">{Number(portfolioBenchmark.benchmark_xirr).toFixed(2)}%</strong>
            </span>
            <button
              type="button"
              onclick={() =>
                openExplain({
                  metric: "alpha",
                  scope: "portfolio",
                  benchmark: portfolioBenchmark?.benchmark
                })}
              class="inline-flex items-center gap-1 hover:underline cursor-pointer"
              title="Show Alpha calculation"
            >
              <span class="text-[var(--muted)]">Portfolio Alpha:</span>
              <strong
                class="ml-0.5 {Number(portfolioBenchmark.alpha) >= 0
                  ? 'text-[var(--gain)]'
                  : 'text-[var(--loss)]'}"
              >
                {Number(portfolioBenchmark.alpha) >= 0 ? "+" : ""}{Number(
                  portfolioBenchmark.alpha
                ).toFixed(2)}%
              </strong>
              <Info class="w-3 h-3 text-[var(--muted)]" />
            </button>
            <span>
              <span class="text-[var(--muted)]">Simulated Value:</span>
              <strong class="ml-1">{formatMoney(Number(portfolioBenchmark.benchmark_value))}</strong
              >
            </span>
          </div>
        {/if}
      </div>
    </div>

    {#if portfolioRisk}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-2.5 flex flex-wrap items-center gap-x-6 gap-y-2 text-xs tabular-nums"
      >
        <span class="text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]">
          Portfolio Risk
        </span>
        <span>
          <span class="text-[var(--muted)]">Max DD:</span>
          <strong class="ml-1 text-[var(--loss)]"
            >{Number(portfolioRisk.max_drawdown_pct).toFixed(2)}%</strong
          >
          {#if portfolioRisk.recovery_days > 0}
            <span class="text-[10px] text-[var(--muted)] ml-1"
              >({portfolioRisk.recovery_days}d rec.)</span
            >
          {/if}
        </span>
        <span>
          <span class="text-[var(--muted)]">Volatility:</span>
          <strong class="ml-1">{Number(portfolioRisk.volatility_pct).toFixed(2)}%</strong>
        </span>
        <span>
          <span class="text-[var(--muted)]">Sharpe:</span>
          <strong class="ml-1">{Number(portfolioRisk.sharpe_ratio).toFixed(2)}</strong>
        </span>
        <span>
          <span class="text-[var(--muted)]">Sortino:</span>
          <strong class="ml-1">{Number(portfolioRisk.sortino_ratio).toFixed(2)}</strong>
        </span>
        {#if portfolioRisk.rolling_1y_pct != null}
          <span>
            <span class="text-[var(--muted)]">1Y:</span>
            <strong
              class="ml-1 {Number(portfolioRisk.rolling_1y_pct) >= 0
                ? 'text-[var(--gain)]'
                : 'text-[var(--loss)]'}">{Number(portfolioRisk.rolling_1y_pct).toFixed(1)}%</strong
            >
          </span>
        {/if}
        {#if portfolioRisk.rolling_3y_pct != null}
          <span>
            <span class="text-[var(--muted)]">3Y CAGR:</span>
            <strong class="ml-1">{Number(portfolioRisk.rolling_3y_pct).toFixed(1)}%</strong>
          </span>
        {/if}
        {#if portfolioRisk.rolling_5y_pct != null}
          <span>
            <span class="text-[var(--muted)]">5Y CAGR:</span>
            <strong class="ml-1">{Number(portfolioRisk.rolling_5y_pct).toFixed(1)}%</strong>
          </span>
        {/if}
      </div>
    {/if}

    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      {#if normalizedGains.length === 0}
        <div class="p-8 text-center text-sm text-[var(--muted)]">No investment holdings found.</div>
      {:else if filteredGains.length === 0}
        <div class="p-8 text-center text-sm text-[var(--muted)] space-y-2">
          <p>No holdings matching current filters.</p>
          <button
            type="button"
            onclick={() => {
              holdingSearch = "";
              hideZeroHoldings = false;
            }}
            class="px-3 py-1 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] text-[var(--text)] cursor-pointer"
          >
            Clear filters
          </button>
        </div>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("account")}
                  >
                    Holding {gainSortField === "account" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("balanceUnits")}
                  >
                    Quantity {gainSortField === "balanceUnits" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("investmentAmount")}
                  >
                    Invested {gainSortField === "investmentAmount" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("marketAmount")}
                  >
                    Market Value {gainSortField === "marketAmount" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("assetReturn")}
                  >
                    Asset Return {gainSortField === "assetReturn" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("fxReturn")}
                  >
                    FX Return {gainSortField === "fxReturn" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("incomeReceived")}
                  >
                    Income {gainSortField === "incomeReceived" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("totalReturn")}
                  >
                    Total Return {gainSortField === "totalReturn" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("ttmYield")}
                  >
                    TTM Yield {gainSortField === "ttmYield" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-3 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("twr")}
                  >
                    TWR {gainSortField === "twr" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-4 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("xirr")}
                  >
                    XIRR {gainSortField === "xirr" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                <th class="py-2.5 px-4 text-right font-medium">
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleGainSort("assetXirr")}
                    title={gainCurrencyMode === "asset"
                      ? `XIRR in ${runtime.defaultCurrency || "default"} currency`
                      : "XIRR in the holding's native asset currency"}
                  >
                    {gainCurrencyMode === "asset"
                      ? `${runtime.defaultCurrency || "Default"} XIRR`
                      : "Asset XIRR"}
                    {gainSortField === "assetXirr" ? (gainSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                {#if benchmark}
                  <th class="py-2.5 px-4 text-right font-medium">
                    <button
                      type="button"
                      class="cursor-pointer hover:text-[var(--text)]"
                      onclick={() => toggleGainSort("alpha")}
                    >
                      Bench / Alpha {gainSortField === "alpha" ? (gainSortAsc ? "▲" : "▼") : ""}
                    </button>
                  </th>
                {/if}
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each filteredGains as g}
                {@const d = resolveGainDisplay(g, gainCurrencyMode)}
                <tr
                  class="hover:bg-[var(--surface-elevated)]/50 cursor-pointer"
                  onclick={async () => {
                    selectedHolding = g.account;
                    sellSimAmount = 0;
                    await loadHoldingDetail(g.account);
                  }}
                >
                  <td class="py-2.5 px-4 font-medium">
                    <span>{g.account}</span>
                    {#if gainCurrencyMode === "asset" && g.assetCurrency && g.assetCurrency !== runtime.defaultCurrency}
                      <span
                        class="ml-1.5 inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium bg-[var(--surface-elevated)] text-[var(--muted)]"
                      >
                        {g.assetCurrency}
                      </span>
                    {/if}
                  </td>
                  <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                    {g.balanceUnits
                      ? g.balanceUnits.toLocaleString(undefined, {
                          maximumFractionDigits: Math.abs(g.balanceUnits) < 0.001 ? 8 : 4
                        })
                      : "—"}
                  </td>
                  <td class="py-2.5 px-3 text-right">
                    {formatMoney(d.investmentAmount, d.currency)}
                  </td>
                  <td class="py-2.5 px-3 text-right font-semibold">
                    {formatMoney(d.marketAmount, d.currency)}
                  </td>
                  <td
                    class="py-2.5 px-3 text-right {d.assetReturn >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {formatMoney(d.assetReturn, d.currency)}
                  </td>
                  <td
                    class="py-2.5 px-3 text-right {d.fxReturn === 0
                      ? 'text-[var(--muted)]'
                      : d.fxReturn > 0
                        ? 'text-[var(--gain)]'
                        : 'text-[var(--loss)]'}"
                  >
                    {d.fxReturn === 0 ? "—" : formatMoney(d.fxReturn, d.currency)}
                  </td>
                  <td
                    class="py-2.5 px-3 text-right {d.incomeReceived === 0
                      ? 'text-[var(--muted)]'
                      : 'text-[var(--gain)]'}"
                  >
                    {d.incomeReceived === 0 ? "—" : formatMoney(d.incomeReceived, d.currency)}
                  </td>
                  <td
                    class="py-2.5 px-3 text-right font-medium {d.totalReturn >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {formatMoney(d.totalReturn, d.currency)}
                  </td>
                  <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                    {d.ttmYield ? `${d.ttmYield.toFixed(2)}%` : "—"}
                  </td>
                  <td class="py-2.5 px-3 text-right">
                    <button
                      type="button"
                      onclick={(e) => {
                        e.stopPropagation();
                        openExplain({ metric: "twr", scope: "account", account: g.account });
                      }}
                      class="hover:underline decoration-dotted cursor-pointer"
                      title="Show TWR calculation"
                    >
                      {d.twr.toFixed(1)}%
                    </button>
                  </td>
                  <td class="py-2.5 px-4 text-right">
                    <button
                      type="button"
                      onclick={(e) => {
                        e.stopPropagation();
                        openExplain({ metric: "xirr", scope: "account", account: g.account });
                      }}
                      class="hover:underline decoration-dotted cursor-pointer"
                      title="Show XIRR calculation"
                    >
                      {d.xirr.toFixed(1)}%
                    </button>
                  </td>
                  <td class="py-2.5 px-4 text-right">
                    {#if g.assetCurrency && g.assetCurrency !== runtime.defaultCurrency}
                      <span>{d.secondaryXirr.toFixed(1)}%</span>
                      <span class="ml-1 text-[10px] text-[var(--muted)]">
                        {gainCurrencyMode === "asset" ? runtime.defaultCurrency : g.assetCurrency}
                      </span>
                    {:else}
                      <span class="text-[var(--muted)]">—</span>
                    {/if}
                  </td>
                  {#if benchmark}
                    <td class="py-2.5 px-4 text-right text-xs">
                      {#if g.benchmark}
                        <button
                          type="button"
                          onclick={(e) => {
                            e.stopPropagation();
                            openExplain({
                              metric: "alpha",
                              scope: "account",
                              account: g.account,
                              benchmark
                            });
                          }}
                          class="hover:underline decoration-dotted cursor-pointer"
                          title="Show Alpha calculation"
                        >
                          <span>{g.benchmark.benchmark_xirr.toFixed(1)}%</span>
                          <span
                            class="ml-1 {g.benchmark.alpha >= 0
                              ? 'text-[var(--gain)]'
                              : 'text-[var(--loss)]'}"
                          >
                            ({g.benchmark.alpha >= 0 ? "+" : ""}{g.benchmark.alpha.toFixed(1)}%)
                          </span>
                        </button>
                      {:else}
                        <span class="text-[var(--muted)]">—</span>
                      {/if}
                    </td>
                  {/if}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>

    {#if selectedHolding && holdingDetail}
      {@const gd = holdingDetail.gain_timeline_breakdown}
      {@const detailCurrency =
        gainCurrencyMode === "asset" ? gd?.asset_currency || undefined : undefined}
      {@const gdAssetValues = gainCurrencyMode === "asset" ? gd?.asset_values : null}
      <div class="mt-4 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h4 class="text-sm font-semibold">Lot-Level Cost Basis &amp; Tax: {selectedHolding}</h4>
            <p class="text-xs text-[var(--muted)]">
              Open FIFO lots, holding periods, performance attribution, and simulated sell tax
              impact
            </p>
          </div>
          <button
            type="button"
            onclick={() => (selectedHolding = null)}
            class="text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
          >
            Close
          </button>
        </div>

        {#if gd}
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs tabular-nums">
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">XIRR / TWR</div>
              <div class="font-semibold text-sm mt-0.5 flex items-center gap-1.5">
                <button
                  type="button"
                  onclick={() =>
                    openExplain({ metric: "xirr", scope: "account", account: selectedHolding! })}
                  class="hover:underline decoration-dotted cursor-pointer"
                  title="Show XIRR calculation"
                >
                  {Number(
                    (gainCurrencyMode === "asset" ? gd.asset_xirr : gd.xirr) ?? gd.xirr ?? 0
                  ).toFixed(1)}%
                </button>
                <span class="text-[var(--muted)]">/</span>
                <button
                  type="button"
                  onclick={() =>
                    openExplain({ metric: "twr", scope: "account", account: selectedHolding! })}
                  class="hover:underline decoration-dotted cursor-pointer"
                  title="Show TWR calculation"
                >
                  {Number(gdAssetValues?.twr ?? gd.twr ?? 0).toFixed(1)}%
                </button>
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
                Asset Return
              </div>
              <div class="font-semibold text-sm mt-0.5">
                {formatMoney(
                  Number(gdAssetValues?.asset_return ?? gd.asset_return ?? 0),
                  detailCurrency
                )}
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">FX Return</div>
              <div class="font-semibold text-sm mt-0.5">
                {gdAssetValues ? "—" : formatMoney(Number(gd.fx_return || 0))}
              </div>
            </div>
            {#if gd.benchmark?.benchmark}
              <button
                type="button"
                onclick={() =>
                  openExplain({
                    metric: "alpha",
                    scope: "account",
                    account: selectedHolding!,
                    benchmark: gd.benchmark!.benchmark
                  })}
                class="text-left rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3 hover:border-[var(--accent)] transition-colors cursor-pointer"
                title="Show Alpha calculation"
              >
                <div
                  class="flex items-center justify-between text-[var(--muted)] uppercase tracking-wider text-[10px]"
                >
                  <span>vs {gd.benchmark.benchmark}</span>
                  <Info class="w-3 h-3" />
                </div>
                <div class="font-semibold text-sm mt-0.5">
                  {Number(gd.benchmark.benchmark_xirr || 0).toFixed(1)}% (Alpha {Number(
                    gd.benchmark.alpha || 0
                  ) >= 0
                    ? "+"
                    : ""}{Number(gd.benchmark.alpha || 0).toFixed(1)}%)
                </div>
              </button>
            {/if}
          </div>
        {/if}

        {#if (gd?.benchmark?.timeline || []).length > 1}
          <div
            class="rounded-lg bg-[var(--surface-elevated)]/40 border border-[var(--border)] p-3 space-y-2"
          >
            <div class="flex items-center justify-between text-xs">
              <span class="font-medium">
                Holding vs. {gd?.benchmark?.benchmark} (Simulated PME Value)
              </span>
              <div class="flex items-center gap-3 text-[11px]">
                <span class="inline-flex items-center gap-1">
                  <span class="w-2.5 h-0.5 bg-[var(--accent)] inline-block"></span>
                  Holding
                </span>
                <span class="inline-flex items-center gap-1 text-[var(--muted)]">
                  <span class="w-2.5 h-0.5 bg-[var(--warning)] inline-block"></span>
                  {gd?.benchmark?.benchmark}
                </span>
              </div>
            </div>
            <svg viewBox="0 0 560 180" class="w-full h-40 overflow-visible">
              <path
                d={holdingBenchChart.benchmarkPath}
                fill="none"
                stroke="var(--warning)"
                stroke-width="2"
                stroke-dasharray="4 3"
              />
              <path
                d={holdingBenchChart.portfolioPath}
                fill="none"
                stroke="var(--accent)"
                stroke-width="2.2"
              />
            </svg>
            <div class="flex justify-between text-[11px] text-[var(--muted)] tabular-nums">
              <span>Min: {formatMoney(holdingBenchChart.minVal)}</span>
              <span>Max: {formatMoney(holdingBenchChart.maxVal)}</span>
            </div>
          </div>
        {/if}

        {#if holdingLots.length > 0}
          <div class="grid grid-cols-2 sm:grid-cols-5 gap-3 text-xs tabular-nums">
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">Cost Basis</div>
              <div class="font-semibold text-sm mt-0.5">
                {formatMoney(holdingLotSummary.costBasis, detailCurrency)}
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
                Market Value
              </div>
              <div class="font-semibold text-sm mt-0.5">
                {formatMoney(holdingLotSummary.marketValue, detailCurrency)}
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
                Unrealized Gain
              </div>
              <div
                class="font-semibold text-sm mt-0.5 {holdingLotSummary.unrealizedGain >= 0
                  ? 'text-[var(--gain)]'
                  : 'text-[var(--loss)]'}"
              >
                {formatMoney(holdingLotSummary.unrealizedGain, detailCurrency)}
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
                LTCG / STCG Tax
              </div>
              <div class="font-semibold text-sm mt-0.5">
                {formatMoney(holdingLotSummary.ltcg)} / {formatMoney(holdingLotSummary.stcg)}
              </div>
            </div>
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3"
            >
              <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
                Taxable Gain
              </div>
              <div class="font-semibold text-sm mt-0.5">
                {formatMoney(holdingLotSummary.taxableGain)}
              </div>
            </div>
          </div>

          <div class="overflow-x-auto rounded-lg border border-[var(--border)]">
            <table class="w-full text-xs text-left">
              <thead
                class="uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
              >
                <tr>
                  <th class="py-2 px-3 font-medium">Purchase Date</th>
                  <th class="py-2 px-3 text-right font-medium">Age</th>
                  <th class="py-2 px-3 text-center font-medium">Term</th>
                  <th class="py-2 px-3 text-right font-medium">Units</th>
                  <th class="py-2 px-3 text-right font-medium">Buy Price</th>
                  <th class="py-2 px-3 text-right font-medium">Cost Basis</th>
                  <th class="py-2 px-3 text-right font-medium">Current Value</th>
                  <th class="py-2 px-3 text-right font-medium">Unrealized</th>
                  <th class="py-2 px-3 text-right font-medium">Taxable</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each holdingLots as lot}
                  <tr class="hover:bg-[var(--surface-elevated)]/50">
                    <td class="py-2 px-3 whitespace-nowrap font-medium">
                      {formatShortDate(lot.purchaseDate)}
                    </td>
                    <td class="py-2 px-3 text-right text-[var(--muted)]">{lot.holdingDays}d</td>
                    <td class="py-2 px-3 text-center">
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-semibold {lot.term ===
                          'LTCG' || lot.term === 'LONG'
                          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
                          : lot.term === 'STCG' || lot.term === 'SHORT'
                            ? 'bg-[var(--warning)]/15 text-[var(--warning)]'
                            : 'bg-[var(--surface-elevated)] text-[var(--muted)]'}"
                      >
                        {lot.term}
                      </span>
                    </td>
                    <td class="py-2 px-3 text-right">{lot.units.toFixed(3)}</td>
                    <td class="py-2 px-3 text-right text-[var(--muted)]">
                      {formatMoney(lot.purchaseUnitPrice, detailCurrency)}
                    </td>
                    <td class="py-2 px-3 text-right"
                      >{formatMoney(lot.costBasis, detailCurrency)}</td
                    >
                    <td class="py-2 px-3 text-right font-medium">
                      {formatMoney(lot.marketValue, detailCurrency)}
                    </td>
                    <td
                      class="py-2 px-3 text-right font-semibold {lot.unrealizedGain >= 0
                        ? 'text-[var(--gain)]'
                        : 'text-[var(--loss)]'}"
                    >
                      {formatMoney(lot.unrealizedGain, detailCurrency)}
                    </td>
                    <td class="py-2 px-3 text-right text-[var(--muted)]">
                      {formatMoney(lot.taxableGain)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>

          <div
            class="rounded-lg bg-[var(--surface-elevated)]/40 border border-[var(--border)] p-3.5 space-y-2.5 text-xs"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-semibold uppercase tracking-wider text-[11px] text-[var(--muted)]">
                FIFO Sell Tax-Impact Simulator
              </span>
              <div class="flex items-center gap-2">
                <span class="text-[var(--muted)]">Sell Amount:</span>
                <input
                  type="number"
                  min="0"
                  step="1000"
                  bind:value={sellSimAmount}
                  class="w-32 px-2 py-1 rounded-md bg-[var(--surface)] border border-[var(--border)] tabular-nums"
                />
              </div>
            </div>
            {#if sellSimAmount > 0}
              <div class="flex flex-wrap items-center gap-4 tabular-nums">
                <span class="text-[var(--muted)]"
                  >Units Sold: <strong class="text-[var(--text)]"
                    >{fifoSellSim.soldUnits.toFixed(3)}</strong
                  ></span
                >
                <span class="text-[var(--muted)]"
                  >Cost Basis: <strong class="text-[var(--text)]"
                    >{formatMoney(fifoSellSim.costBasis)}</strong
                  ></span
                >
                <span class="text-[var(--muted)]"
                  >Realized Gain: <strong
                    class={fifoSellSim.realizedGain >= 0
                      ? "text-[var(--gain)]"
                      : "text-[var(--loss)]"}>{formatMoney(fifoSellSim.realizedGain)}</strong
                  ></span
                >
                <span class="text-[var(--muted)]"
                  >LTCG Tax: <strong class="text-[var(--text)]"
                    >{formatMoney(fifoSellSim.longTermGain)}</strong
                  ></span
                >
                <span class="text-[var(--muted)]"
                  >STCG Tax: <strong class="text-[var(--text)]"
                    >{formatMoney(fifoSellSim.shortTermGain)}</strong
                  ></span
                >
                {#if (fifoSellSim.slabGain || 0) > 0}
                  <span class="text-[var(--muted)]"
                    >Slab Gain: <strong class="text-[var(--text)]"
                      >{formatMoney(fifoSellSim.slabGain)}</strong
                    ></span
                  >
                {/if}
                <span class="text-[var(--muted)]"
                  >Taxable: <strong class="text-[var(--text)]"
                    >{formatMoney(fifoSellSim.taxableGain)}</strong
                  ></span
                >
              </div>
            {/if}
          </div>
        {:else}
          <p class="text-xs text-[var(--muted)]">No open unit lots found for this holding.</p>
        {/if}
      </div>
    {/if}
  {:else if activeTab === "inv_timeline"}
    {#if monthlyInvestmentColumns.length === 0 && investmentYearly.length === 0}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
      >
        No investment timeline data found.
      </div>
    {/if}

    {#if monthlyInvestmentColumns.length > 0}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Monthly Investment Timeline (Last 24 Months)
        </div>
        <StackedBarChart columns={monthlyInvestmentColumns} />
      </div>
    {/if}

    {#if investmentYearly.length > 0}
      {@const maxFyInv = Math.max(
        1,
        ...investmentYearly.map((y) => Math.abs(y.net_investment ?? y.invested ?? 0))
      )}
      <div class="mt-5 grid grid-cols-1 lg:grid-cols-12 gap-5">
        <!-- Chart 2: Financial Year Investment Timeline -->
        <div
          class="lg:col-span-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3"
        >
          <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Financial Year Investment Timeline
          </div>
          <div class="h-44 flex items-end gap-2 pt-4">
            {#each investmentYearly as y}
              {@const val = y.net_investment ?? y.invested ?? 0}
              {@const h = Math.max(2, (Math.abs(val) / maxFyInv) * 130)}
              {@const fyLabel =
                y.start_date && y.end_date
                  ? `${y.start_date.slice(0, 4)}-${y.end_date.slice(2, 4)}`
                  : y.year || "—"}
              <div
                class="flex-1 flex flex-col items-center gap-1 min-w-0"
                title="{fyLabel}: {formatMoney(val)}"
              >
                <div class="w-full flex items-end justify-center h-[130px]">
                  <div
                    class="w-6 rounded-t {val >= 0
                      ? 'bg-[var(--accent)]/85'
                      : 'bg-[var(--loss)]/85'}"
                    style="height: {h}px"
                  ></div>
                </div>
                <span class="text-[10px] text-[var(--muted)] truncate">{fyLabel}</span>
              </div>
            {/each}
          </div>
        </div>

        <!-- Yearly Summary Cards / Tables -->
        <div class="lg:col-span-7 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {#each [...investmentYearly].reverse() as y}
            {@const fyLabel =
              y.start_date && y.end_date
                ? `${y.start_date.slice(0, 4)} - ${y.end_date.slice(2, 4)}`
                : y.year || "—"}
            <div
              class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden text-xs"
            >
              <div
                class="px-4 py-2.5 border-b border-[var(--border)] bg-[var(--surface-elevated)]/40 font-semibold text-sm"
              >
                {fyLabel}
              </div>
              <table class="w-full text-left">
                <tbody class="divide-y divide-[var(--border)]/60 tabular-nums">
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Gross Salary Income</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.gross_salary_income || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Gross Other Income</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.gross_other_income || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Tax</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.net_tax || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Net Income</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.net_income || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Net Expense</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.net_expense || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Investment</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{formatMoney(y.net_investment || 0)}</td
                    >
                  </tr>
                  <tr class="hover:bg-[var(--surface-elevated)]/30">
                    <td class="py-1.5 px-4 text-[var(--muted)]">Savings Rate</td>
                    <td class="py-1.5 px-4 text-right font-semibold"
                      >{(y.savings_rate || 0).toFixed(2)}%</td
                    >
                  </tr>
                </tbody>
              </table>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  {:else if activeTab === "allocation"}
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <div
        class="lg:col-span-8 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3"
      >
        <div class="flex items-center justify-between">
          <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Asset Allocation
          </h3>
          <button
            type="button"
            onclick={async () => {
              if (!targetsEditing) {
                const next: Record<string, number> = {};
                const metaMap: Record<
                  string,
                  { drift?: number; accounts?: string[]; commodities?: string[] }
                > = {};
                try {
                  const cfg = (await getFullConfig({ background: true })) as {
                    allocation_targets?: Array<{
                      name: string;
                      target?: number;
                      drift?: number;
                      accounts?: string[];
                      commodities?: string[];
                    }>;
                  };
                  for (const t of cfg.allocation_targets || []) {
                    next[t.name] = Number(t.target ?? 0);
                    metaMap[t.name] = {
                      drift: t.drift ?? 5,
                      accounts: t.accounts || [],
                      commodities: t.commodities || []
                    };
                  }
                } catch {}
                if (Object.keys(next).length === 0) {
                  for (const a of allocationItems) {
                    const key = a.name || a.account || "Asset";
                    next[key] =
                      totalAllocation > 0
                        ? Math.round((a.market_amount / totalAllocation) * 100)
                        : 0;
                  }
                }
                existingTargetMeta = metaMap;
                targetDraft = next;
              }
              targetsEditing = !targetsEditing;
              targetsMessage = null;
            }}
            class="text-xs text-[var(--accent)] hover:underline cursor-pointer"
          >
            {targetsEditing ? "Done" : "Edit Targets"}
          </button>
        </div>
        {#if targetsEditing}
          <div
            class="p-3 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] space-y-2 text-xs"
          >
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {#each Object.keys(targetDraft) as key}
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate">{key}</span>
                  <input
                    type="number"
                    min="0"
                    max="100"
                    bind:value={targetDraft[key]}
                    class="w-20 px-2 py-1 rounded bg-[var(--surface)] border border-[var(--border)] text-right tabular-nums"
                  />
                </div>
              {/each}
            </div>
            <div class="flex items-center justify-between pt-1">
              <span class="text-[var(--muted)]">{targetsMessage || ""}</span>
              <button
                type="button"
                disabled={targetsSaving}
                onclick={async () => {
                  targetsSaving = true;
                  const payload = Object.entries(targetDraft).map(([name, target]) => {
                    const meta = existingTargetMeta[name];
                    return {
                      name,
                      target: Number(target) || 0,
                      drift: meta?.drift ?? 5,
                      accounts: meta?.accounts ?? [],
                      commodities: meta?.commodities ?? []
                    };
                  });
                  try {
                    await apiPost("/api/allocation/targets", payload, { background: true });
                    targetsMessage = "Targets saved.";
                  } catch {
                    targetsMessage = "Failed to save targets.";
                  } finally {
                    targetsSaving = false;
                  }
                }}
                class="px-3 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
              >
                {targetsSaving ? "Saving…" : "Save Targets"}
              </button>
            </div>
          </div>
        {/if}
        {#if allocationItems.length === 0}
          <p class="text-sm text-[var(--muted)]">No allocation data available.</p>
        {:else}
          <!-- Allocation by Category by Value (Proportional Stacked Bar) -->
          <div class="h-5 rounded-lg overflow-hidden flex w-full bg-[var(--surface-elevated)]">
            {#each allocationItems.slice(0, 8) as item, idx}
              {@const pct = totalAllocation > 0 ? (item.market_amount / totalAllocation) * 100 : 0}
              {#if pct > 0.5}
                <div
                  style="width: {pct}%; background: {invPalette[idx % invPalette.length]}"
                  title="{item.name || item.account || 'Asset'}: {formatMoney(
                    item.market_amount
                  )} ({pct.toFixed(1)}%)"
                ></div>
              {/if}
            {/each}
          </div>
          <div class="space-y-3 pt-1">
            {#each allocationItems.slice(0, 15) as item, idx}
              {@const pct = totalAllocation > 0 ? (item.market_amount / totalAllocation) * 100 : 0}
              <div class="space-y-1 text-xs">
                <div class="flex justify-between">
                  <span class="font-medium truncate inline-flex items-center gap-1.5">
                    <span
                      class="w-2 h-2 rounded-xs shrink-0"
                      style="background: {invPalette[idx % invPalette.length]}"
                    ></span>
                    {item.name || item.account || "Asset"}
                  </span>
                  <span class="tabular-nums">
                    <strong>{formatMoney(item.market_amount)}</strong>
                    <span class="text-[var(--muted)] ml-1">({pct.toFixed(1)}%)</span>
                  </span>
                </div>
                <div class="h-1.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
                  <div
                    class="h-full rounded-full"
                    style="width: {pct}%; background: {invPalette[idx % invPalette.length]}"
                  ></div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div
        class="lg:col-span-4 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3"
      >
        <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Currency Exposure
        </h3>
        {#if currencyExposure.length === 0}
          <p class="text-sm text-[var(--muted)]">Single currency portfolio.</p>
        {:else}
          {@const fxTotal = currencyExposure.reduce((s, e) => s + (e.amount || 0), 0)}
          <div class="divide-y divide-[var(--border)] text-sm tabular-nums">
            {#each currencyExposure as c}
              {@const fxPct =
                fxTotal > 0 ? ((c.amount || 0) / fxTotal) * 100 : (c.percent ?? c.percentage ?? 0)}
              <div class="py-2 flex justify-between gap-2">
                <span class="font-medium">{c.currency}</span>
                <span>
                  <strong class="mr-1.5">{formatMoney(c.amount || 0)}</strong>
                  <span class="text-[var(--muted)]">({fxPct.toFixed(1)}%)</span>
                </span>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    {#if allocationTargets.length > 0}
      <div class="mt-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
        <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Target Allocation vs Current ({allocationTargets.length})
        </h3>
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          {#each allocationTargets as t}
            {@const currentPct = t.current || 0}
            {@const targetPct = t.target || 0}
            {@const isOver = currentPct > targetPct}
            {@const targetProgressPct =
              targetPct > 0
                ? Math.min(100, Math.max(0, (currentPct / targetPct) * 100))
                : currentPct > 0
                  ? 100
                  : 0}
            {@const baseSharePct =
              isOver && currentPct > 0 ? (targetPct / currentPct) * 100 : targetProgressPct}
            {@const overSharePct = isOver && currentPct > 0 ? 100 - baseSharePct : 0}
            <div
              class="rounded-lg bg-[var(--surface-elevated)]/60 border border-[var(--border)] p-3 space-y-1.5 text-xs"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-semibold truncate">{t.name}</span>
                {#if t.status}
                  <span
                    class="px-1.5 py-0.5 rounded bg-[var(--surface)] border border-[var(--border)] capitalize text-[10px] {t.status ===
                    'overweight'
                      ? 'text-[var(--loss)] border-[var(--loss)]/30'
                      : t.status === 'underweight'
                        ? 'text-[var(--warning)] border-[var(--warning)]/30'
                        : 'text-[var(--gain)] border-[var(--gain)]/30'}"
                  >
                    {t.status.replaceAll("_", " ")}
                  </span>
                {/if}
              </div>
              <div class="flex justify-between tabular-nums text-[var(--muted)]">
                <span
                  >Current: <strong class="text-[var(--text)]">{currentPct.toFixed(1)}%</strong
                  ></span
                >
                <span>Target: {targetPct.toFixed(1)}%</span>
              </div>
              <div class="flex justify-between tabular-nums text-[11px] text-[var(--muted)]">
                <span class="font-medium text-[var(--text)]"
                  >{formatMoney(t.market_amount || 0)}</span
                >
                <span>{formatMoney(t.target_amount || 0)}</span>
              </div>
              <div
                class="h-1.5 rounded-full bg-[var(--surface)] overflow-hidden flex"
                title={isOver
                  ? `Over target by ${(currentPct - targetPct).toFixed(1)}%`
                  : `${targetProgressPct.toFixed(0)}% of target`}
              >
                {#if isOver}
                  {#if baseSharePct > 0}
                    <div class="h-full bg-[var(--accent)]" style="width: {baseSharePct}%"></div>
                  {/if}
                  <div
                    class="h-full {t.status === 'overweight'
                      ? 'bg-[var(--loss)]'
                      : 'bg-[var(--warning)]'}"
                    style="width: {overSharePct}%"
                  ></div>
                {:else}
                  <div
                    class="h-full rounded-full bg-[var(--accent)]"
                    style="width: {targetProgressPct}%"
                  ></div>
                {/if}
              </div>
            </div>
          {/each}
        </div>
        {#if unallocatedAllocation && unallocatedAllocation.accounts.length > 0}
          <div
            class="rounded-lg bg-[var(--surface-elevated)]/40 border border-dashed border-[var(--border)] p-3 space-y-2 text-xs"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold text-[var(--muted)] uppercase tracking-wider text-[11px]">
                Unallocated ({unallocatedAllocation.accounts.length})
              </span>
              <span class="tabular-nums">
                <strong class="text-[var(--text)]"
                  >{formatMoney(unallocatedAllocation.market_amount || 0)}</strong
                >
                <span class="text-[var(--muted)] ml-1"
                  >({(unallocatedAllocation.current || 0).toFixed(1)}%)</span
                >
              </span>
            </div>
            <div class="divide-y divide-[var(--border)]/60">
              {#each unallocatedAllocation.accounts as acc}
                <div class="py-1.5 flex items-center justify-between gap-3 tabular-nums">
                  <span class="truncate text-[var(--muted)]" title={acc.account}>{acc.account}</span
                  >
                  <span class="shrink-0">
                    <span class="font-medium text-[var(--text)]"
                      >{formatMoney(acc.market_amount || 0)}</span
                    >
                    <span class="text-[var(--muted)] ml-1">({(acc.current || 0).toFixed(1)}%)</span>
                  </span>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>
    {/if}

    <div class="mt-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Cash Rebalance Calculator
        </h3>
        <div class="flex items-center gap-2 text-xs">
          <input
            type="number"
            bind:value={rebalanceCash}
            class="w-32 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
          />
          <button
            type="button"
            disabled={rebalanceLoading}
            onclick={runRebalance}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
          >
            {rebalanceLoading ? "Calculating…" : "Calculate Rebalance"}
          </button>
        </div>
      </div>
      {#if rebalancePlan}
        <div
          class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-[var(--surface-elevated)]/50 border border-[var(--border)] px-3 py-2 text-xs tabular-nums"
        >
          <span
            class="inline-flex items-center px-2 py-0.5 rounded-md font-medium bg-[var(--accent)]/12 text-[var(--accent)]"
          >
            {formatRebalanceMode(rebalancePlan.mode)}
          </span>
          <div class="flex flex-wrap items-center gap-4 text-[var(--muted)]">
            <span
              >Cash: <strong class="text-[var(--text)]"
                >{formatMoney(rebalancePlan.cashAmount)}</strong
              ></span
            >
            <span
              >Before: <strong class="text-[var(--text)]"
                >{formatMoney(rebalancePlan.totalBefore)}</strong
              ></span
            >
            <span
              >After: <strong class="text-[var(--text)]"
                >{formatMoney(rebalancePlan.totalAfter)}</strong
              ></span
            >
            {#if rebalancePlan.totalEstimatedTax > 0}
              <span
                >Est. Tax Drag: <strong class="text-[var(--loss)]"
                  >{formatMoney(rebalancePlan.totalEstimatedTax)}</strong
                ></span
              >
            {/if}
          </div>
        </div>

        {#if rebalancePlan.items.length > 0}
          <div class="overflow-x-auto rounded-lg border border-[var(--border)]">
            <table class="w-full text-sm text-left">
              <thead
                class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
              >
                <tr>
                  <th class="py-2.5 px-4 font-medium">Asset Class</th>
                  <th class="py-2.5 px-4 text-right font-medium">Current</th>
                  <th class="py-2.5 px-4 text-right font-medium">Target</th>
                  <th class="py-2.5 px-4 text-center font-medium">Action</th>
                  <th class="py-2.5 px-4 text-right font-medium">Amount</th>
                  <th class="py-2.5 px-4 text-right font-medium">Est. Tax</th>
                  <th class="py-2.5 px-4 text-right font-medium">After</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each rebalancePlan.items as item}
                  <tr class="hover:bg-[var(--surface-elevated)]/50">
                    <td class="py-2 px-4 font-medium">{item.name}</td>
                    <td class="py-2 px-4 text-right">
                      <span>{formatMoney(item.marketAmount)}</span>
                      <span class="text-xs text-[var(--muted)] ml-1"
                        >({item.current.toFixed(1)}%)</span
                      >
                    </td>
                    <td class="py-2 px-4 text-right">
                      <span>{item.target.toFixed(1)}%</span>
                      {#if item.targetAmount > 0}
                        <span class="text-xs text-[var(--muted)] ml-1"
                          >({formatMoney(item.targetAmount)})</span
                        >
                      {/if}
                    </td>
                    <td class="py-2 px-4 text-center">
                      <span
                        class="inline-flex items-center px-2 py-0.5 rounded-md text-[11px] font-semibold {item.action ===
                        'BUY'
                          ? 'bg-[var(--gain)]/12 text-[var(--gain)]'
                          : item.action === 'SELL'
                            ? 'bg-[var(--loss)]/12 text-[var(--loss)]'
                            : 'bg-[var(--surface-elevated)] text-[var(--muted)]'}"
                      >
                        {item.action}
                      </span>
                    </td>
                    <td
                      class="py-2 px-4 text-right font-semibold {item.action === 'BUY'
                        ? 'text-[var(--gain)]'
                        : item.action === 'SELL'
                          ? 'text-[var(--loss)]'
                          : 'text-[var(--muted)]'}"
                    >
                      {item.action === "HOLD" ? "—" : formatMoney(item.amount)}
                    </td>
                    <td class="py-2 px-4 text-right text-xs">
                      {#if item.action === "SELL" && item.estimatedTax > 0}
                        <span class="text-[var(--loss)] font-medium" title={item.taxNote}>
                          {formatMoney(item.estimatedTax)}
                        </span>
                        <span class="text-[10px] text-[var(--muted)] ml-1"
                          >({item.taxDragPct.toFixed(1)}%)</span
                        >
                      {:else if item.action === "SELL"}
                        <span class="text-[var(--muted)]" title={item.taxNote}>₹0</span>
                      {:else}
                        <span class="text-[var(--muted)]">—</span>
                      {/if}
                    </td>
                    <td class="py-2 px-4 text-right text-[var(--muted)]">
                      {item.newPercent.toFixed(1)}%
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="text-xs text-[var(--muted)] py-2">
            No allocation targets configured to rebalance.
          </p>
        {/if}
      {/if}
    </div>

    {#if allocationTimelineColumns.length > 0}
      <div class="mt-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Allocation Timeline
        </div>
        <StackedBarChart columns={allocationTimelineColumns} />
      </div>
    {/if}

    {#if allocationItems.length > 0}
      <div
        class="mt-5 rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden"
      >
        <div
          class="px-4 py-3 border-b border-[var(--border)] text-xs font-semibold uppercase tracking-wider text-[var(--muted)]"
        >
          Portfolio Allocation Table
        </div>
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                <th class="py-2.5 px-4 font-medium">Account</th>
                <th class="py-2.5 px-4 text-right font-medium">Market Value</th>
                <th class="py-2.5 px-4 text-right font-medium">% of Portfolio</th>
                <th class="py-2.5 px-4 font-medium w-48">Share</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each allocationItems as item, idx}
                {@const pct =
                  totalAllocation > 0 ? (item.market_amount / totalAllocation) * 100 : 0}
                <tr class="hover:bg-[var(--surface-elevated)]/50">
                  <td class="py-2 px-4 font-medium">{item.account || item.name || "Asset"}</td>
                  <td class="py-2 px-4 text-right font-semibold"
                    >{formatMoney(item.market_amount)}</td
                  >
                  <td class="py-2 px-4 text-right">{pct.toFixed(2)}%</td>
                  <td class="py-2 px-4">
                    <div class="h-2 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
                      <div
                        class="h-full rounded-full"
                        style="width: {pct}%; background: {invPalette[idx % invPalette.length]}"
                      ></div>
                    </div>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
  {:else if activeTab === "portfolio"}
    <PortfolioTab
      {portfolioSecurityType}
      {portfolioRating}
      {portfolioIndustry}
      {portfolioNameAndType}
      {portfolioCommodities}
      concentrationWarnings={portfolioConcentrationWarnings}
      assetLocation={portfolioAssetLocation}
      bind:selectedPortfolioCommodities
      palette={invPalette}
    />
  {:else if activeTab === "income"}
    <div class="space-y-5">
      <MaturityAndFeesPanel />
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
        <div
          class="rounded-xl bg-[var(--surface)] border border-[var(--border)] border-l-2 border-l-[var(--accent)] p-4"
        >
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
            TTM Investment Income
          </div>
          <div class="mt-1.5">
            <span
              class="inline-flex items-center px-2 py-0.5 rounded-md text-xl font-bold tracking-tight tabular-nums bg-[var(--gain)]/12 text-[var(--gain)]"
            >
              {formatMoney(investmentIncomeTotal)}
            </span>
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
            Dividend (TTM)
          </div>
          <div class="text-2xl font-semibold tabular-nums mt-1">
            {formatMoney(dividendTTM)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
            Interest (TTM)
          </div>
          <div class="text-2xl font-semibold tabular-nums mt-1">
            {formatMoney(interestTTM)}
          </div>
        </div>
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]">
            Distribution (TTM)
          </div>
          <div class="text-2xl font-semibold tabular-nums mt-1">
            {formatMoney(distributionTTM)}
          </div>
        </div>
      </div>

      {#if investmentIncomeColumns.length > 0}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
              {invIncomeGranularity === "monthly" ? "Monthly" : "Yearly"} Investment Income Timeline
            </span>
            <div class="flex flex-wrap items-center gap-3">
              <div class="flex items-center gap-3 text-[11px] text-[var(--muted)]">
                <span class="inline-flex items-center gap-1"
                  ><span class="w-2.5 h-2.5 rounded-sm bg-[#3b82f6]"></span>Dividend</span
                >
                <span class="inline-flex items-center gap-1"
                  ><span class="w-2.5 h-2.5 rounded-sm bg-[#10b981]"></span>Interest</span
                >
                <span class="inline-flex items-center gap-1"
                  ><span class="w-2.5 h-2.5 rounded-sm bg-[#f59e0b]"></span>Distribution</span
                >
              </div>
              <div
                class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-xs"
              >
                <button
                  type="button"
                  onclick={() => (invIncomeGranularity = "monthly")}
                  class="px-2.5 py-1 rounded-md cursor-pointer {invIncomeGranularity === 'monthly'
                    ? 'bg-[var(--surface)] font-semibold'
                    : 'text-[var(--muted)]'}"
                >
                  Monthly
                </button>
                <button
                  type="button"
                  onclick={() => (invIncomeGranularity = "yearly")}
                  class="px-2.5 py-1 rounded-md cursor-pointer {invIncomeGranularity === 'yearly'
                    ? 'bg-[var(--surface)] font-semibold'
                    : 'text-[var(--muted)]'}"
                >
                  Yearly
                </button>
              </div>
            </div>
          </div>
          <StackedBarChart columns={investmentIncomeColumns} />
        </div>
      {/if}

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        {#if investmentIncomeHoldings.length === 0}
          <div class="p-8 text-center text-sm text-[var(--muted)]">
            No investment income recorded.
          </div>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full text-sm text-left">
              <thead
                class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
              >
                <tr>
                  <th class="py-2.5 px-4 font-medium">Holding</th>
                  <th class="py-2.5 px-3 font-medium">Type</th>
                  <th class="py-2.5 px-3 text-right font-medium">Total Income</th>
                  <th class="py-2.5 px-3 text-right font-medium">TTM Income</th>
                  <th class="py-2.5 px-3 text-right font-medium">Balance</th>
                  <th class="py-2.5 px-3 text-right font-medium">TTM Yield</th>
                  <th class="py-2.5 px-4 text-right font-medium">Yearly Trend</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each investmentIncomeHoldings as h}
                  {@const spark = holdingSparklinePoints(h.yearly_income)}
                  <tr class="hover:bg-[var(--surface-elevated)]/50">
                    <td class="py-2.5 px-4 font-medium"
                      >{h.holding || h.account || h.name || "—"}</td
                    >
                    <td class="py-2.5 px-3 text-xs text-[var(--muted)]">{h.type || "—"}</td>
                    <td class="py-2.5 px-3 text-right"
                      >{formatMoney(h.total_income ?? h.ttm_income ?? 0)}</td
                    >
                    <td class="py-2.5 px-3 text-right font-semibold text-[var(--gain)]">
                      {formatMoney(h.ttm_income || 0)}
                    </td>
                    <td class="py-2.5 px-3 text-right">{formatMoney(h.current_balance || 0)}</td>
                    <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                      {(h.ttm_yield ?? h.yield)
                        ? `${Number(h.ttm_yield ?? h.yield ?? 0).toFixed(2)}%`
                        : "—"}
                    </td>
                    <td class="py-2.5 px-4 text-right">
                      {#if spark}
                        <svg viewBox="0 0 100 26" class="w-24 h-6 inline-block text-[var(--gain)]">
                          <polyline
                            fill="none"
                            stroke="currentColor"
                            stroke-width="1.75"
                            points={spark}
                          />
                        </svg>
                      {:else}
                        <span class="text-xs text-[var(--muted)]">—</span>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      {#if aggregatedInvestmentIncome.length > 0}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
          <div
            class="px-4 py-3 border-b border-[var(--border)] text-xs font-semibold uppercase tracking-wider text-[var(--muted)]"
          >
            Investment Income Timeline ({aggregatedInvestmentIncome.length}
            {invIncomeGranularity === "monthly" ? "months" : "years"})
          </div>
          <div class="overflow-x-auto max-h-80 overflow-y-auto">
            <table class="w-full text-sm text-left">
              <thead
                class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50 sticky top-0"
              >
                <tr>
                  <th class="py-2 px-4 font-medium"
                    >{invIncomeGranularity === "monthly" ? "Month" : "Year"}</th
                  >
                  <th class="py-2 px-3 text-right font-medium">Dividend</th>
                  <th class="py-2 px-3 text-right font-medium">Interest</th>
                  <th class="py-2 px-3 text-right font-medium">Distribution</th>
                  <th class="py-2 px-4 text-right font-medium">Total</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each [...aggregatedInvestmentIncome].reverse() as pt}
                  <tr class="hover:bg-[var(--surface-elevated)]/50">
                    <td class="py-2 px-4 font-medium">{pt.label}</td>
                    <td class="py-2 px-3 text-right">{formatMoney(pt.dividend)}</td>
                    <td class="py-2 px-3 text-right">{formatMoney(pt.interest)}</td>
                    <td class="py-2 px-3 text-right">{formatMoney(pt.distribution)}</td>
                    <td class="py-2 px-4 text-right font-semibold text-[var(--gain)]">
                      {formatMoney(pt.total)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {/if}
    </div>
  {:else}
    <div class="space-y-5">
      {#if creditCards.length > 0}
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          {#each creditCards as cc}
            <button
              type="button"
              onclick={async () => {
                selectedCard = cc.account;
                cardDetail = await apiGet<Record<string, unknown>>(
                  `/api/credit_cards/${encodeURIComponent(cc.account)}`
                ).catch(() => null);
              }}
              class="text-left rounded-xl bg-[var(--surface)] border border-[var(--border)] hover:border-[var(--accent)] p-4 space-y-2 cursor-pointer"
            >
              <div class="flex justify-between items-center">
                <span class="font-semibold text-sm">{cc.name || cc.account}</span>
                {#if cc.due_date}
                  <span class="text-xs text-[var(--muted)]">Due {formatShortDate(cc.due_date)}</span
                  >
                {/if}
              </div>
              <div class="flex justify-between text-xs tabular-nums">
                <span class="text-[var(--muted)]">Balance</span>
                <span class="font-semibold text-[var(--loss)]">
                  {#if cc.originalBalances && cc.originalBalances.length > 0}
                    {cc.originalBalances
                      .map((ob) => formatMoney(ob.amount, ob.currency))
                      .join(" · ")}
                  {:else}
                    {formatMoney(cc.balance || 0, cc.currency || undefined)}
                  {/if}
                </span>
              </div>
            </button>
          {/each}
        </div>
        {#if selectedCard && cardDetail}
          <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
                Card Statement Detail: {selectedCard}
              </span>
              <button
                type="button"
                onclick={() => (selectedCard = null)}
                class="text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
              >
                Close
              </button>
            </div>
            <pre
              class="text-xs font-mono bg-[var(--surface-elevated)] p-3 rounded-lg overflow-x-auto max-h-56">{JSON.stringify(
                cardDetail,
                null,
                2
              )}</pre>
          </div>
        {/if}
      {/if}

      <DebtPayoffPanel />
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        {#if visibleLiabilities.length === 0}
          <div class="p-8 text-center text-sm text-[var(--muted)]">No liabilities recorded.</div>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full text-sm text-left">
              <thead
                class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
              >
                <tr>
                  <th class="py-2.5 px-4 font-medium">Liability</th>
                  <th class="py-2.5 px-4 text-right font-medium">Drawn</th>
                  <th class="py-2.5 px-4 text-right font-medium">Repaid</th>
                  <th class="py-2.5 px-4 text-right font-medium">Interest</th>
                  <th class="py-2.5 px-4 text-right font-medium">Original Balance</th>
                  <th class="py-2.5 px-4 text-right font-medium">Balance</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each visibleLiabilities as l}
                  <tr class="hover:bg-[var(--surface-elevated)]/50">
                    <td class="py-2.5 px-4 font-medium">{l.group}</td>
                    <td class="py-2.5 px-4 text-right">{formatMoney(l.drawn_amount || 0)}</td>
                    <td class="py-2.5 px-4 text-right text-[var(--gain)]">
                      {formatMoney(l.repaid_amount || 0)}
                    </td>
                    <td class="py-2.5 px-4 text-right text-[var(--muted)]">
                      {formatMoney(l.interest_amount || 0)}
                    </td>
                    <td class="py-2.5 px-4 text-right text-xs text-[var(--muted)]">
                      {#if l.originalBalances && l.originalBalances.length > 0}
                        {#each l.originalBalances as ob}
                          <div>{formatMoney(ob.amount, ob.currency)}</div>
                        {/each}
                      {:else}
                        —
                      {/if}
                    </td>
                    <td class="py-2.5 px-4 text-right font-semibold text-[var(--loss)]">
                      {formatMoney(l.balance_amount || 0)}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      {#if interestAccounts.length > 0 || repayments.length > 0}
        <div class="grid grid-cols-1 md:grid-cols-2 gap-5">
          {#if interestAccounts.length > 0}
            <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
              <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
                Effective APR by Liability
              </h3>
              <div class="divide-y divide-[var(--border)] text-sm tabular-nums">
                {#each interestAccounts as acc}
                  <div class="py-2 flex justify-between gap-2">
                    <span class="truncate font-medium">{acc.account}</span>
                    <span class="font-semibold">{(acc.apr || 0).toFixed(2)}% APR</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          {#if repayments.length > 0}
            <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 space-y-3">
              <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
                Recent Repayments ({repayments.length})
              </h3>
              <div class="divide-y divide-[var(--border)] text-sm tabular-nums">
                {#each repayments.slice(-8).reverse() as rep}
                  <div class="py-2 flex justify-between gap-2">
                    <span class="truncate text-xs text-[var(--muted)]">
                      {formatShortDate(rep.date)}
                      {rep.account ? `· ${rep.account}` : ""}
                    </span>
                    <span class="font-medium text-[var(--gain)]">
                      {formatMoney(
                        rep.repaid_amount ?? rep.original_amount ?? rep.amount ?? 0,
                        rep.commodity || undefined
                      )}
                    </span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  <CorporateActionModal
    open={corpActionOpen}
    initialAccount={corpActionAccount}
    initialCommodity={corpActionCommodity}
    onClose={() => (corpActionOpen = false)}
    onApplied={() => void reloadGainsForBenchmark()}
  />

  <ExplainDrawer
    bind:open={explainOpen}
    loading={explainLoading}
    error={explainError}
    data={explainData}
  />
</div>
