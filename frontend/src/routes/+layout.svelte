<script lang="ts">
  import "../app.css";
  import { page } from "$app/stores";
  import { goto, invalidateAll } from "$app/navigation";
  import {
    Activity,
    ArrowLeftRight,
    BarChart2,
    BarChart3,
    Bell,
    BookOpen,
    Briefcase,
    Calculator,
    Calendar,
    ChevronDown,
    ChevronLeft,
    ChevronRight,
    Coins,
    Compass,
    CreditCard,
    Download,
    Eye,
    EyeOff,
    FileCheck,
    FileCode,
    FileSpreadsheet,
    FileText,
    GitBranch,
    Globe,
    HeartPulse,
    Home,
    Landmark,
    Layers,
    LayoutGrid,
    LineChart,
    LogOut,
    Moon,
    MoreHorizontal,
    PanelLeft,
    PanelTop,
    PieChart,
    Plus,
    Receipt,
    RefreshCw,
    Repeat,
    Scale,
    Search,
    Settings,
    ShieldCheck,
    SlidersHorizontal,
    Sun,
    Target,
    TrendingDown,
    TrendingUp,
    Upload,
    Wallet,
    X
  } from "lucide-svelte";
  import Logo from "$lib/components/Logo.svelte";
  import QuickAddModal from "$lib/components/QuickAddModal.svelte";
  import { base } from "$app/paths";
  import {
    apiGet,
    apiPost,
    appPath,
    authHeaders,
    featuresStore,
    getTheme,
    isDataLoading,
    loadRuntimeConfig,
    logout,
    runtime,
    toggleObscure,
    toggleTheme,
    triggerSync,
    type JournalWatcherStatus
  } from "$lib/api";
  import {
    FEATURE_MODULES,
    isFeatureEnabled,
    isModuleEnabled,
    type FeatureModuleId
  } from "$lib/features";
  import { buildCommandPaletteTargets, nextCommandIndex } from "$lib/command_palette";
  import {
    appendAsOfParam,
    globalAsOfDate,
    setGlobalAsOfDate,
    todayISODate
  } from "$lib/as_of_date";
  import { activeCollection, setActiveCollection, type CollectionConfig } from "$lib/collection";
  import {
    isPillarNavActive,
    navPosition,
    resolveLayoutHref,
    setNavPosition,
    sidebarCollapsed,
    toggleSidebarCollapsed,
    type PillarId
  } from "$lib/ui_layout";
  import { onMount, tick, type Snippet } from "svelte";

  let { children }: { children: Snippet } = $props();

  let cmdOpen = $state(false);
  let cmdQuery = $state("");
  let cmdSelectedIndex = $state(0);
  let cmdInput = $state<HTMLInputElement | null>(null);
  let cmdListEl = $state<HTMLDivElement | null>(null);
  let quickAddOpen = $state(false);
  let mobileMoreOpen = $state(false);
  let mobileMoreWrap = $state<HTMLDivElement | null>(null);

  interface BeforeInstallPromptEvent extends Event {
    prompt: () => Promise<void>;
    userChoice: Promise<{ outcome: "accepted" | "dismissed"; platform: string }>;
  }

  const PWA_INSTALL_DISMISSED_KEY = "paisa-pwa-install-dismissed";
  let deferredInstallPrompt = $state<BeforeInstallPromptEvent | null>(null);
  let pwaInstallDismissed = $state(false);

  async function triggerPwaInstall() {
    mobileMoreOpen = false;
    const promptEvent = deferredInstallPrompt;
    if (!promptEvent) return;
    await promptEvent.prompt();
    const choice = await promptEvent.userChoice.catch(() => ({ outcome: "dismissed" as const }));
    if (choice.outcome === "accepted") {
      deferredInstallPrompt = null;
    }
  }

  function dismissPwaInstall() {
    pwaInstallDismissed = true;
    try {
      localStorage.setItem(PWA_INSTALL_DISMISSED_KEY, "1");
    } catch {}
  }
  let theme = $state<"light" | "dark">("light");
  let obscure = $state(false);
  let syncing = $state(false);
  let syncMenuOpen = $state(false);
  let jobsMenuOpen = $state(false);
  let syncMenuWrap = $state<HTMLDivElement | null>(null);
  let jobsMenuWrap = $state<HTMLDivElement | null>(null);
  let alertsMenuOpen = $state(false);
  let alertsMenuWrap = $state<HTMLDivElement | null>(null);
  let collectionMenuOpen = $state(false);
  let collectionMenuWrap = $state<HTMLDivElement | null>(null);
  let collectionsList = $state<CollectionConfig[]>([]);
  let lastJournalSync = $state("");
  let lastPriceUpdate = $state("");
  let isJournalDirty = $state(false);
  let journalWatcher = $state<JournalWatcherStatus>({ enabled: true, active: false });
  let syncNowMs = $state(Date.now());

  function syncRuntimeIndicators(state: typeof runtime) {
    lastJournalSync = state.lastJournalSync;
    lastPriceUpdate = state.lastPriceUpdate;
    isJournalDirty = state.isJournalDirty;
    journalWatcher = state.journalWatcher;
    syncNowMs = Date.now();
  }

  function formatRelativeSyncTime(iso: string, nowMs: number): string {
    if (!iso) return "Never";
    const ts = Date.parse(iso);
    if (Number.isNaN(ts)) return "—";
    const diffSec = Math.max(0, Math.floor((nowMs - ts) / 1000));
    if (diffSec < 60) return "just now";
    const diffMin = Math.floor(diffSec / 60);
    if (diffMin < 60) return `${diffMin}m ago`;
    const diffHr = Math.floor(diffMin / 60);
    if (diffHr < 24) return `${diffHr}h ago`;
    const diffDay = Math.floor(diffHr / 24);
    return `${diffDay}d ago`;
  }

  const activeCollectionObj = $derived(
    collectionsList.find((c) => c.id === $activeCollection) ?? null
  );

  function selectCollection(id: string) {
    collectionMenuOpen = false;
    setActiveCollection(id);
    renderKey += 1;
    void loadHeaderAlerts($globalAsOfDate);
  }

  interface HeaderAlertItem {
    id: string;
    severity: "critical" | "warning" | "info";
    category: string;
    title: string;
    detail: string;
    href: string;
  }

  interface AlertStateEntry {
    dismissed?: boolean;
    snoozed_until?: string;
  }

  let alerts = $state<HeaderAlertItem[]>([]);
  let alertStates = $state<Record<string, AlertStateEntry>>({});

  const DISMISSED_ALERTS_KEY = "paisa-dismissed-alerts";

  function readAlertStatesFromStorage(): Record<string, AlertStateEntry> {
    try {
      const raw = localStorage.getItem(DISMISSED_ALERTS_KEY);
      const parsed = raw ? JSON.parse(raw) : null;
      if (Array.isArray(parsed)) {
        const migrated: Record<string, AlertStateEntry> = {};
        for (const id of parsed) {
          if (typeof id === "string" && id) migrated[id] = { dismissed: true };
        }
        return migrated;
      }
      if (parsed && typeof parsed === "object") {
        return parsed as Record<string, AlertStateEntry>;
      }
      return {};
    } catch {
      return {};
    }
  }

  function saveAlertStatesLocal(next: Record<string, AlertStateEntry>) {
    alertStates = next;
    try {
      localStorage.setItem(DISMISSED_ALERTS_KEY, JSON.stringify(next));
    } catch {}
  }

  function isAlertHidden(id: string, states: Record<string, AlertStateEntry>): boolean {
    const st = states[id];
    if (!st) return false;
    if (st.dismissed) return true;
    if (st.snoozed_until) {
      const ts = Date.parse(st.snoozed_until);
      return !Number.isNaN(ts) && ts > Date.now();
    }
    return false;
  }

  async function mutateAlertState(payload: {
    action: "dismiss" | "snooze" | "restore" | "dismiss_all" | "clear_all";
    id?: string;
    ids?: string[];
    days?: number;
  }) {
    const next: Record<string, AlertStateEntry> = { ...alertStates };
    if (payload.action === "dismiss" && payload.id) {
      next[payload.id] = { dismissed: true };
    } else if (payload.action === "snooze" && payload.id) {
      const d = new Date();
      d.setDate(d.getDate() + (payload.days ?? 7));
      next[payload.id] = { snoozed_until: d.toISOString() };
    } else if (payload.action === "restore" && payload.id) {
      delete next[payload.id];
    } else if (payload.action === "dismiss_all") {
      for (const id of payload.ids || []) next[id] = { dismissed: true };
    } else if (payload.action === "clear_all") {
      for (const k of Object.keys(next)) delete next[k];
    }
    saveAlertStatesLocal(next);
    if (!runtime.readonly) {
      try {
        const res = await apiPost<{ states?: Record<string, AlertStateEntry> }>(
          "/api/alerts/state",
          payload,
          { background: true }
        );
        if (res?.states && typeof res.states === "object") {
          saveAlertStatesLocal(res.states);
        }
      } catch {
        // Keep optimistic local state if offline or request fails.
      }
    }
  }

  function dismissAlert(id: string) {
    void mutateAlertState({ action: "dismiss", id });
  }

  function snoozeAlert(id: string, days = 7) {
    void mutateAlertState({ action: "snooze", id, days });
  }

  function dismissAllAlerts() {
    const ids = visibleAlerts.map((a) => a.id);
    if (ids.length === 0) return;
    void mutateAlertState({ action: "dismiss_all", ids });
  }

  function resetDismissedAlerts() {
    void mutateAlertState({ action: "clear_all" });
  }

  const visibleAlerts = $derived(alerts.filter((a) => !isAlertHidden(a.id, alertStates)));
  const actionAlerts = $derived(
    visibleAlerts.filter((a) => a.severity === "critical" || a.severity === "warning")
  );
  const reminderAlerts = $derived(visibleAlerts.filter((a) => a.severity === "info"));
  const hiddenAlertCount = $derived(alerts.filter((a) => isAlertHidden(a.id, alertStates)).length);
  const hasCriticalAlert = $derived(visibleAlerts.some((a) => a.severity === "critical"));
  const hasWarningAlert = $derived(visibleAlerts.some((a) => a.severity === "warning"));

  async function loadHeaderAlerts(asOf = $globalAsOfDate) {
    if (typeof window === "undefined" || $page.url.pathname.endsWith("/login")) return;
    try {
      const [res, stateRes] = await Promise.all([
        apiGet<{ alerts?: HeaderAlertItem[] }>(appendAsOfParam("/api/alerts", asOf), {
          background: true
        }),
        apiGet<{ states?: Record<string, AlertStateEntry> }>("/api/alerts/state", {
          background: true
        }).catch(() => null)
      ]);
      alerts = Array.isArray(res?.alerts) ? res.alerts : [];
      if (stateRes?.states && typeof stateRes.states === "object") {
        saveAlertStatesLocal(stateRes.states);
      }
    } catch {
      // ignore background notification fetch failures
    }
  }
  interface BackgroundJob {
    id: string;
    name?: string;
    status?: string;
    message?: string;
    error?: string;
    items_completed?: number;
    total_items?: number;
    created_at?: string;
    metadata?: {
      journal?: boolean;
      prices?: boolean;
      force_prices?: boolean;
      portfolios?: boolean;
      watched?: boolean;
    };
  }

  let jobs = $state<BackgroundJob[]>([]);
  let hasToken = $state(false);
  let renderKey = $state(0);
  let showLoadingSpinner = $state(false);

  $effect(() => {
    if ($isDataLoading) {
      const timer = setTimeout(() => {
        showLoadingSpinner = true;
      }, 120);
      return () => clearTimeout(timer);
    }
    showLoadingSpinner = false;
  });

  interface PaletteCommand {
    label: string;
    href: string;
    icon: typeof Home;
    parent?: string;
    keywords?: string;
    feature?: [FeatureModuleId, string];
  }

  interface NavItem {
    label: string;
    href: string;
    icon: typeof Home;
    featureModule?: FeatureModuleId;
  }

  function hasAnyEnabledTab(moduleId: FeatureModuleId): boolean {
    const meta = FEATURE_MODULES.find((m) => m.id === moduleId);
    if (!meta) return true;
    if (!isModuleEnabled($featuresStore, moduleId)) return false;
    return meta.tabs.some((t) => isFeatureEnabled($featuresStore, moduleId, t.id));
  }

  interface PillarNavItem {
    id: PillarId;
    label: string;
    mobileLabel: string;
    href: string;
    icon: typeof Home;
    featureModule?: FeatureModuleId;
  }

  const pillarNavItems: PillarNavItem[] = [
    { id: "today", label: "Dashboard", mobileLabel: "Dashboard", href: "/", icon: Home },
    {
      id: "spend",
      label: "Spend & Budget",
      mobileLabel: "Spend",
      href: "/spend",
      icon: TrendingUp
    },
    {
      id: "wealth",
      label: "Wealth",
      mobileLabel: "Wealth",
      href: "/wealth",
      icon: Landmark,
      featureModule: "wealth"
    },
    { id: "plan", label: "Plan & Tax", mobileLabel: "Plan", href: "/plan", icon: Compass },
    { id: "data", label: "Data & Ledger", mobileLabel: "Data", href: "/data", icon: BookOpen }
  ];

  const visiblePillarItems = $derived(
    pillarNavItems.filter((item) => !item.featureModule || hasAnyEnabledTab(item.featureModule))
  );

  const tabItems: PaletteCommand[] = [
    {
      label: "Cash Flow",
      parent: "Cash Flow",
      href: "/cash-flow?tab=cashflow",
      icon: TrendingUp,
      feature: ["cash_flow", "cashflow"]
    },
    {
      label: "Income Statement",
      parent: "Cash Flow",
      href: "/cash-flow?tab=statement",
      icon: TrendingUp,
      feature: ["cash_flow", "statement"]
    },
    {
      label: "Money Flow",
      parent: "Cash Flow",
      href: "/cash-flow?tab=sankey",
      icon: TrendingUp,
      keywords: "sankey",
      feature: ["cash_flow", "sankey"]
    },
    {
      label: "Income Timeline",
      parent: "Cash Flow",
      href: "/cash-flow?tab=income",
      icon: TrendingUp,
      feature: ["cash_flow", "income"]
    },
    {
      label: "Expenses",
      parent: "Cash Flow",
      href: "/cash-flow?tab=expenses",
      icon: TrendingUp,
      keywords: "spending heatmap trends",
      feature: ["cash_flow", "expenses"]
    },
    {
      label: "Budget",
      parent: "Cash Flow",
      href: "/cash-flow?tab=budget",
      icon: TrendingUp,
      feature: ["cash_flow", "budget"]
    },
    {
      label: "Recurring",
      parent: "Cash Flow",
      href: "/cash-flow?tab=recurring",
      icon: TrendingUp,
      feature: ["cash_flow", "recurring"]
    },
    {
      label: "Overview",
      parent: "Wealth",
      href: "/wealth?tab=overview",
      icon: Landmark,
      keywords: "net worth timeline",
      feature: ["wealth", "overview"]
    },
    {
      label: "Assets",
      parent: "Wealth",
      href: "/wealth?tab=assets",
      icon: Landmark,
      feature: ["wealth", "assets"]
    },
    {
      label: "Investments",
      parent: "Wealth",
      href: "/wealth?tab=investments",
      icon: Landmark,
      keywords: "xirr holdings",
      feature: ["wealth", "investments"]
    },
    {
      label: "Inv. Timeline",
      parent: "Wealth",
      href: "/wealth?tab=inv_timeline",
      icon: Landmark,
      keywords: "investment timeline monthly yearly",
      feature: ["wealth", "inv_timeline"]
    },
    {
      label: "Allocation",
      parent: "Wealth",
      href: "/wealth?tab=allocation",
      icon: Landmark,
      keywords: "rebalance target",
      feature: ["wealth", "allocation"]
    },
    {
      label: "Taxonomies",
      parent: "Wealth",
      href: "/wealth?tab=taxonomy",
      icon: Layers,
      keywords: "taxonomy classification split asset class",
      feature: ["wealth", "taxonomy"]
    },
    {
      label: "Portfolio",
      parent: "Wealth",
      href: "/wealth?tab=portfolio",
      icon: Landmark,
      keywords: "securities fund industry",
      feature: ["wealth", "portfolio"]
    },
    {
      label: "Inv. Income",
      parent: "Wealth",
      href: "/wealth?tab=income",
      icon: Landmark,
      keywords: "investment income dividends interest",
      feature: ["wealth", "income"]
    },
    {
      label: "Debt & Cards",
      parent: "Wealth",
      href: "/wealth?tab=liabilities",
      icon: Landmark,
      keywords: "liabilities credit cards loans",
      feature: ["wealth", "liabilities"]
    },
    {
      label: "Projection",
      parent: "Planning",
      href: "/planning?tab=projection",
      icon: Compass,
      keywords: "fire monte carlo",
      feature: ["planning", "projection"]
    },
    {
      label: "Goals",
      parent: "Planning",
      href: "/planning?tab=goals",
      icon: Compass,
      feature: ["planning", "goals"]
    },
    {
      label: "What-If",
      parent: "Planning",
      href: "/planning?tab=whatif",
      icon: Compass,
      keywords: "scenarios",
      feature: ["planning", "whatif"]
    },
    {
      label: "Drawdown",
      parent: "Planning",
      href: "/planning?tab=drawdown",
      icon: Compass,
      keywords: "retirement withdrawal",
      feature: ["planning", "drawdown"]
    },
    {
      label: "3-Bucket Strategy",
      parent: "Planning",
      href: "/planning?tab=buckets",
      icon: Compass,
      keywords: "retirement cash income growth bucket",
      feature: ["planning", "buckets"]
    },
    {
      label: "Quick Capture",
      parent: "Transactions",
      href: "/capture",
      icon: Plus,
      keywords: "add expense mobile pwa",
      feature: ["global_ui", "quick_add"]
    },
    {
      label: "Tax Harvesting",
      parent: "Tax",
      href: "/tax?tab=harvest",
      icon: Receipt,
      keywords: "loss gain harvesting",
      feature: ["tax", "harvest"]
    },
    {
      label: "Tax-Lot Explorer",
      parent: "Tax",
      href: "/tax?tab=lot_explorer",
      icon: Receipt,
      keywords: "fifo specid lots wash sale",
      feature: ["tax", "lot_explorer"]
    },
    {
      label: "Advance Tax & Deductions",
      parent: "Tax",
      href: "/tax?tab=tax_planner",
      icon: Receipt,
      keywords: "80c 401k tds advance tax",
      feature: ["tax", "tax_planner"]
    },
    {
      label: "Capital Gains",
      parent: "Tax",
      href: "/tax?tab=capital_gains",
      icon: Receipt,
      keywords: "stcg ltcg realized gains",
      feature: ["tax", "capital_gains"]
    },
    {
      label: "Schedule AL",
      parent: "Tax",
      href: "/tax?tab=schedule_al",
      icon: Receipt,
      keywords: "itr india assets liabilities",
      feature: ["tax", "schedule_al"]
    },
    {
      label: "Foreign Assets",
      parent: "Tax",
      href: "/tax?tab=schedule_fa",
      icon: Receipt,
      keywords: "foreign assets non default currency",
      feature: ["tax", "schedule_fa"]
    },
    {
      label: "Import",
      parent: "Ledger",
      href: "/ledger?tab=import",
      icon: BookOpen,
      keywords: "csv",
      feature: ["ledger", "import"]
    },
    {
      label: "Journal Editor",
      parent: "Ledger",
      href: "/ledger?tab=editor",
      icon: BookOpen,
      keywords: "edit",
      feature: ["ledger", "editor"]
    },
    {
      label: "Sheets",
      parent: "Ledger",
      href: "/ledger?tab=sheets",
      icon: BookOpen,
      keywords: "google",
      feature: ["ledger", "sheets"]
    },
    {
      label: "Data Health",
      parent: "Ledger",
      href: "/ledger?tab=health",
      icon: BookOpen,
      keywords: "doctor findings duplicates",
      feature: ["ledger", "health"]
    },
    {
      label: "Commodity Prices",
      parent: "Market Data",
      href: "/market-data?tab=prices",
      icon: Coins,
      keywords: "nav stock",
      feature: ["market_data", "prices"]
    },
    {
      label: "FX Rates",
      parent: "Market Data",
      href: "/market-data?tab=fx",
      icon: Coins,
      keywords: "currency exchange",
      feature: ["market_data", "fx"]
    },
    {
      label: "Configuration",
      parent: "Settings",
      href: "/settings?tab=config",
      icon: Settings,
      keywords: "config preferences"
    },
    {
      label: "Logs",
      parent: "Settings",
      href: "/settings?tab=logs",
      icon: Settings,
      feature: ["global_ui", "logs"]
    },
    {
      label: "About",
      parent: "Settings",
      href: "/settings?tab=about",
      icon: Settings,
      keywords: "version build"
    }
  ];

  const pathname = $derived($page.url.pathname);
  const buildInfo = __BUILD_INFO__;
  const hasRunningJob = $derived(
    jobs.some((j) => j.status === "running" || j.status === "pending")
  );
  const isSyncActive = $derived(syncing || hasRunningJob);
  const syncPillLabel = $derived.by(() => {
    if (isSyncActive) return "Syncing…";
    if (isJournalDirty) return "Out of sync";
    if (!lastJournalSync) return "Sync";
    const rel = formatRelativeSyncTime(lastJournalSync, syncNowMs);
    return rel === "just now" ? "Synced" : `Synced ${rel.replace(" ago", "")}`;
  });
  const syncDotClass = $derived(
    isSyncActive
      ? "bg-[var(--warning)] animate-pulse"
      : isJournalDirty
        ? "bg-[var(--warning)]"
        : lastJournalSync
          ? "bg-[var(--gain)]"
          : "bg-[var(--muted)]"
  );
  const currentRouteDisabled = $derived.by(() => {
    const clean = base && pathname.startsWith(base) ? pathname.slice(base.length) || "/" : pathname;
    if (clean.startsWith("/wealth")) return !hasAnyEnabledTab("wealth");
    if (clean.startsWith("/spend")) return !hasAnyEnabledTab("cash_flow");
    if (clean.startsWith("/plan")) return false;
    if (clean.startsWith("/data"))
      return !hasAnyEnabledTab("ledger") && !hasAnyEnabledTab("market_data");
    return false;
  });

  const filteredCommands = $derived.by(() => {
    const q = cmdQuery.trim().toLowerCase();
    const baseItems = [
      ...visiblePillarItems.map((p) => ({ label: p.label, href: p.href, icon: p.icon })),
      { label: "Settings", href: "/settings", icon: Settings }
    ];
    return baseItems.filter((item) => item.label.toLowerCase().includes(q));
  });
  const visibleTabItems = $derived(
    tabItems
      .filter(
        (item) =>
          !item.feature || isFeatureEnabled($featuresStore, item.feature[0], item.feature[1])
      )
      .map((item) => ({
        ...item,
        href: resolveLayoutHref(item.href)
      }))
  );
  const filteredTabs = $derived.by(() => {
    const q = cmdQuery.trim().toLowerCase();
    if (!q) return visibleTabItems;
    return visibleTabItems.filter((item) =>
      `${item.parent ?? ""} ${item.label} ${item.keywords ?? ""}`.toLowerCase().includes(q)
    );
  });
  const filteredAccounts = $derived(
    cmdQuery.trim().length > 1
      ? runtime.accounts
          .filter((a) => a.toLowerCase().includes(cmdQuery.trim().toLowerCase()))
          .slice(0, 8)
      : []
  );
  const cmdTargets = $derived(
    buildCommandPaletteTargets(filteredCommands, filteredTabs, filteredAccounts)
  );

  $effect(() => {
    cmdQuery;
    cmdSelectedIndex = 0;
  });

  function scrollSelectedCommandIntoView() {
    void tick().then(() => {
      const el = cmdListEl?.querySelector<HTMLElement>(`[data-cmd-index="${cmdSelectedIndex}"]`);
      el?.scrollIntoView({ block: "nearest" });
    });
  }

  onMount(() => {
    try {
      pwaInstallDismissed = localStorage.getItem(PWA_INSTALL_DISMISSED_KEY) === "1";
    } catch {}
    const isStandalone =
      typeof window !== "undefined" &&
      (window.matchMedia("(display-mode: standalone)").matches ||
        Boolean((navigator as { standalone?: boolean }).standalone));
    const onBeforeInstallPrompt = (e: Event) => {
      if (isStandalone) return;
      e.preventDefault();
      deferredInstallPrompt = e as BeforeInstallPromptEvent;
    };
    const onAppInstalled = () => {
      deferredInstallPrompt = null;
      pwaInstallDismissed = true;
    };
    window.addEventListener("beforeinstallprompt", onBeforeInstallPrompt);
    window.addEventListener("appinstalled", onAppInstalled);
    return () => {
      window.removeEventListener("beforeinstallprompt", onBeforeInstallPrompt);
      window.removeEventListener("appinstalled", onAppInstalled);
    };
  });

  onMount(() => {
    theme = getTheme();
    alertStates = readAlertStatesFromStorage();
    try {
      hasToken = Boolean(
        localStorage.getItem("paisa_authenticated") || localStorage.getItem("token")
      );
    } catch {}
    if ($page.url.pathname.endsWith("/login")) {
      return;
    }
    void loadRuntimeConfig().then((state) => {
      obscure = state.obscure;
      collectionsList = state.collections;
      syncRuntimeIndicators(state);
      renderKey += 1;
      void loadHeaderAlerts($globalAsOfDate);
    });

    const syncTickTimer = setInterval(() => {
      syncNowMs = Date.now();
    }, 30000);

    let es: EventSource | null = null;
    const handleJobMessage = (ev: MessageEvent) => {
      try {
        const parsed = JSON.parse(ev.data) as { jobs?: BackgroundJob[] } | BackgroundJob;
        if (Array.isArray((parsed as { jobs?: BackgroundJob[] }).jobs)) {
          jobs = (parsed as { jobs: BackgroundJob[] }).jobs;
        } else if ((parsed as BackgroundJob).id) {
          const job = parsed as BackgroundJob;
          const idx = jobs.findIndex((j) => j.id === job.id);
          const next = idx >= 0 ? jobs.map((j, i) => (i === idx ? job : j)) : [job, ...jobs];
          next.sort((a, b) => (b.created_at || "").localeCompare(a.created_at || ""));
          jobs = next.slice(0, 20);
          if (job.status === "completed" || job.status === "failed") {
            void loadHeaderAlerts($globalAsOfDate);
            if (job.name === "sync" && job.status === "completed") {
              void loadRuntimeConfig().then((state) => {
                collectionsList = state.collections;
                syncRuntimeIndicators(state);
                if (job.metadata?.journal) {
                  void invalidateAll();
                  renderKey += 1;
                }
              });
            }
          }
        }
      } catch {}
    };
    try {
      es = new EventSource(appPath("/api/jobs/stream"));
      es.addEventListener("job", handleJobMessage);
      es.onmessage = handleJobMessage;
    } catch {}
    return () => {
      clearInterval(syncTickTimer);
      es?.close();
    };
  });

  function openCommandPalette() {
    cmdOpen = true;
    cmdQuery = "";
    cmdSelectedIndex = 0;
    void tick().then(() => cmdInput?.focus());
  }

  function handleKeydown(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      if (!isFeatureEnabled($featuresStore, "global_ui", "command_palette")) return;
      e.preventDefault();
      if (cmdOpen) {
        cmdOpen = false;
      } else {
        openCommandPalette();
      }
    } else if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === "a") {
      if (!isFeatureEnabled($featuresStore, "global_ui", "quick_add")) return;
      e.preventDefault();
      quickAddOpen = true;
    } else if (e.key === "Escape") {
      if (cmdOpen) cmdOpen = false;
      if (syncMenuOpen) syncMenuOpen = false;
      if (jobsMenuOpen) jobsMenuOpen = false;
      if (alertsMenuOpen) alertsMenuOpen = false;
      if (collectionMenuOpen) collectionMenuOpen = false;
      if (mobileMoreOpen) mobileMoreOpen = false;
    }
  }

  function handleWindowClick(e: MouseEvent) {
    const target = e.target as Node | null;
    if (syncMenuOpen && syncMenuWrap && (!target || !syncMenuWrap.contains(target))) {
      syncMenuOpen = false;
    }
    if (jobsMenuOpen && jobsMenuWrap && (!target || !jobsMenuWrap.contains(target))) {
      jobsMenuOpen = false;
    }
    if (alertsMenuOpen && alertsMenuWrap && (!target || !alertsMenuWrap.contains(target))) {
      alertsMenuOpen = false;
    }
    if (
      collectionMenuOpen &&
      collectionMenuWrap &&
      (!target || !collectionMenuWrap.contains(target))
    ) {
      collectionMenuOpen = false;
    }
    if (mobileMoreOpen && mobileMoreWrap && (!target || !mobileMoreWrap.contains(target))) {
      mobileMoreOpen = false;
    }
  }

  async function handleSync(opts: { journal?: boolean; prices?: boolean; portfolios?: boolean }) {
    syncMenuOpen = false;
    syncing = true;
    try {
      await triggerSync(opts);
      const state = await loadRuntimeConfig();
      collectionsList = state.collections;
      syncRuntimeIndicators(state);
      await invalidateAll();
      renderKey += 1;
    } finally {
      syncing = false;
    }
  }

  function handleObscure() {
    obscure = toggleObscure();
    renderKey += 1;
  }

  function jobLabel(job: BackgroundJob): string {
    if (job.name) return job.name;
    const parts: string[] = [];
    if (job.metadata?.journal) parts.push("Journal");
    if (job.metadata?.prices) parts.push("Prices");
    if (job.metadata?.portfolios) parts.push("Portfolios");
    if (parts.length > 0) return `Sync: ${parts.join(", ")}`;
    return `Job ${job.id.slice(0, 8)}`;
  }

  const isLoginRoute = $derived(pathname.endsWith("/login"));
  const useLeftSidebar = $derived($navPosition === "left" && !isLoginRoute);

  interface SidebarSubItem {
    label: string;
    href: string;
    icon: typeof Home;
    feature?: [FeatureModuleId, string];
    anyFeature?: Array<[FeatureModuleId, string]>;
  }

  const pillarSubItems: Partial<Record<PillarId, SidebarSubItem[]>> = {
    spend: [
      {
        label: "Cash Flow",
        href: "/spend?tab=cashflow",
        icon: BarChart2,
        feature: ["cash_flow", "cashflow"]
      },
      {
        label: "Income",
        href: "/spend?tab=income",
        icon: Coins,
        feature: ["cash_flow", "income"]
      },
      {
        label: "Expenses",
        href: "/spend?tab=expenses",
        icon: Receipt,
        feature: ["cash_flow", "expenses"]
      },
      { label: "Activity", href: "/spend?tab=activity", icon: ArrowLeftRight },
      {
        label: "Budgets",
        href: "/spend?tab=budget",
        icon: Wallet,
        feature: ["cash_flow", "budget"]
      },
      {
        label: "Recurring",
        href: "/spend?tab=recurring",
        icon: Repeat,
        feature: ["cash_flow", "recurring"]
      }
    ],
    wealth: [
      { label: "Overview", href: "/wealth?tab=overview", icon: LayoutGrid },
      {
        label: "Asset Register",
        href: "/wealth?tab=assets",
        icon: Layers,
        feature: ["wealth", "assets"]
      },
      {
        label: "Investments",
        href: "/wealth?tab=investments",
        icon: BarChart3,
        feature: ["wealth", "investments"]
      },
      {
        label: "Inv. Timeline",
        href: "/wealth?tab=inv_timeline",
        icon: Calendar,
        feature: ["wealth", "inv_timeline"]
      },
      {
        label: "Allocation & Risk",
        href: "/wealth?tab=allocation",
        icon: PieChart,
        feature: ["wealth", "allocation"]
      },
      {
        label: "Taxonomies",
        href: "/wealth?tab=taxonomy",
        icon: Layers,
        feature: ["wealth", "taxonomy"]
      },
      {
        label: "Investment Income",
        href: "/wealth?tab=income",
        icon: Briefcase,
        feature: ["wealth", "income"]
      },
      { label: "Debt & Credit", href: "/wealth?tab=liabilities", icon: CreditCard }
    ],
    plan: [
      { label: "Health & Review", href: "/plan?tab=review", icon: HeartPulse },
      {
        label: "Projection",
        href: "/plan?tab=projection",
        icon: LineChart,
        anyFeature: [
          ["planning", "projection"],
          ["planning", "whatif"],
          ["planning", "drawdown"],
          ["planning", "buckets"]
        ]
      },
      {
        label: "Goals",
        href: "/plan?tab=goals",
        icon: Target,
        feature: ["planning", "goals"]
      },
      {
        label: "Tax & Lots",
        href: "/plan?tab=tax_lots",
        icon: Scale,
        feature: ["tax", "lot_explorer"]
      }
    ],
    data: [
      {
        label: "Import",
        href: "/data?tab=import",
        icon: Upload,
        feature: ["ledger", "import"]
      },
      {
        label: "Sheets",
        href: "/data?tab=sheets",
        icon: FileSpreadsheet,
        feature: ["ledger", "sheets"]
      },
      {
        label: "Journal Editor",
        href: "/data?tab=editor",
        icon: FileCode,
        feature: ["ledger", "editor"]
      },
      {
        label: "Data Health",
        href: "/data?tab=health",
        icon: ShieldCheck,
        feature: ["ledger", "health"]
      },
      {
        label: "Market Prices",
        href: "/data?tab=prices",
        icon: Globe,
        feature: ["market_data", "prices"]
      }
    ]
  };

  function visibleSubItems(items: SidebarSubItem[] | undefined): SidebarSubItem[] {
    if (!items) return [];
    return items.filter((sub) => {
      if (sub.anyFeature) {
        return sub.anyFeature.some(([mod, tab]) => isFeatureEnabled($featuresStore, mod, tab));
      }
      return !sub.feature || isFeatureEnabled($featuresStore, sub.feature[0], sub.feature[1]);
    });
  }

  const defaultSubTabs: Record<string, string> = {
    "/wealth": "overview",
    "/spend": "activity",
    "/plan": "review",
    "/data": "import"
  };

  function isSubNavActive(href: string, currentPath: string, currentTab: string | null): boolean {
    const [pathPart, queryPart = ""] = href.split("?");
    const cleanPath =
      base && currentPath.startsWith(base) ? currentPath.slice(base.length) || "/" : currentPath;
    if (cleanPath !== pathPart) return false;
    const expectedTab = new URLSearchParams(queryPart).get("tab");
    if (!expectedTab) return true;
    if (!currentTab) return expectedTab === defaultSubTabs[pathPart];
    return currentTab === expectedTab;
  }

  let openTopDropdown = $state<{
    key: string;
    left: number;
    top: number;
    items: SidebarSubItem[];
  } | null>(null);
  let closeTopDropdownTimer: ReturnType<typeof setTimeout> | null = null;

  function cancelCloseTopDropdown() {
    if (closeTopDropdownTimer) {
      clearTimeout(closeTopDropdownTimer);
      closeTopDropdownTimer = null;
    }
  }

  function showTopDropdown(key: string, el: HTMLElement, items: SidebarSubItem[]) {
    cancelCloseTopDropdown();
    if (items.length === 0) {
      openTopDropdown = null;
      return;
    }
    const rect = el.getBoundingClientRect();
    openTopDropdown = { key, left: rect.left, top: rect.bottom, items };
  }

  function scheduleCloseTopDropdown() {
    cancelCloseTopDropdown();
    closeTopDropdownTimer = setTimeout(() => {
      openTopDropdown = null;
    }, 120);
  }

  function isActive(href: string, current: string): boolean {
    const clean = base && current.startsWith(base) ? current.slice(base.length) || "/" : current;
    if (href === "/") return clean === "/";
    return clean.startsWith(href);
  }
</script>

<svelte:window onkeydown={handleKeydown} onclick={handleWindowClick} />

{#snippet headerControls()}
  <div class="flex items-center gap-0.5 sm:gap-1.5 shrink-0">
    <!-- Collections Scope Selector -->
    {#if !isLoginRoute}
      <div class="relative hidden sm:block" bind:this={collectionMenuWrap}>
        <button
          type="button"
          onclick={() => {
            collectionMenuOpen = !collectionMenuOpen;
            if (collectionMenuOpen) {
              syncMenuOpen = false;
              jobsMenuOpen = false;
              alertsMenuOpen = false;
            }
          }}
          class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border text-xs cursor-pointer transition-colors {activeCollectionObj
            ? 'border-[var(--accent)]/60 bg-[var(--accent)]/10 text-[var(--text)] font-medium'
            : 'border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--muted)] hover:text-[var(--text)]'}"
          aria-label="Filter by collection"
          aria-expanded={collectionMenuOpen}
          title={activeCollectionObj
            ? `Viewing collection: ${activeCollectionObj.name}`
            : "Viewing all accounts"}
        >
          <Layers class="w-3.5 h-3.5 shrink-0" />
          <span class="max-w-[110px] truncate">
            {activeCollectionObj ? activeCollectionObj.name : "All accounts"}
          </span>
        </button>
        {#if collectionMenuOpen}
          <div
            class="absolute right-0 mt-1 w-56 rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg p-1.5 z-40 text-xs space-y-0.5"
          >
            <div
              class="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]"
            >
              Viewing Scope
            </div>
            <button
              type="button"
              onclick={() => selectCollection("")}
              class="w-full text-left px-2.5 py-1.5 rounded-lg flex items-center justify-between cursor-pointer {!activeCollectionObj
                ? 'bg-[var(--accent)]/12 text-[var(--accent)] font-semibold'
                : 'hover:bg-[var(--surface-elevated)]'}"
            >
              <span>All accounts</span>
            </button>
            {#each collectionsList as col}
              <button
                type="button"
                onclick={() => selectCollection(col.id)}
                class="w-full text-left px-2.5 py-1.5 rounded-lg flex items-center justify-between cursor-pointer {$activeCollection ===
                col.id
                  ? 'bg-[var(--accent)]/12 text-[var(--accent)] font-semibold'
                  : 'hover:bg-[var(--surface-elevated)]'}"
              >
                <span class="truncate">{col.name}</span>
              </button>
            {/each}
            <div class="border-t border-[var(--border)] mt-1 pt-1">
              <a
                href={appPath("/settings?section=collections")}
                onclick={() => (collectionMenuOpen = false)}
                class="block px-2.5 py-1.5 rounded-lg text-[var(--accent)] hover:bg-[var(--surface-elevated)]"
              >
                {collectionsList.length === 0 ? "Create a collection…" : "Manage collections"}
              </a>
            </div>
          </div>
        {/if}
      </div>
    {/if}

    {#if isFeatureEnabled($featuresStore, "global_ui", "as_of_date")}
      <div
        class="hidden md:flex items-center gap-1 px-2 py-1 rounded-lg border text-xs {$globalAsOfDate
          ? 'border-[var(--warning)]/60 bg-[var(--warning)]/10 text-[var(--text)]'
          : 'border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--muted)]'}"
        title={$globalAsOfDate
          ? `Time-travel active: viewing data as of ${$globalAsOfDate}`
          : "Global As-Of Date (leave empty for Today)"}
      >
        <Calendar class="w-3.5 h-3.5 shrink-0" />
        <input
          type="date"
          aria-label="Global As-Of Date"
          value={$globalAsOfDate || todayISODate()}
          max={todayISODate()}
          onchange={(e) => setGlobalAsOfDate((e.currentTarget as HTMLInputElement).value)}
          class="bg-transparent text-xs outline-none w-[7.25rem] tabular-nums"
        />
        {#if $globalAsOfDate}
          <button
            type="button"
            onclick={() => setGlobalAsOfDate("")}
            class="p-0.5 rounded hover:bg-[var(--surface)] text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
            title="Reset As-Of Date to Today"
            aria-label="Reset As-Of Date"
          >
            <X class="w-3 h-3" />
          </button>
        {/if}
      </div>
    {/if}
    {#if isFeatureEnabled($featuresStore, "global_ui", "command_palette") && !useLeftSidebar}
      <button
        type="button"
        class="flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs text-[var(--muted)] bg-[var(--surface-elevated)] border border-[var(--border)] hover:text-[var(--text)] cursor-pointer"
        onclick={openCommandPalette}
        title="Search or jump to… (Ctrl+K)"
      >
        <Search class="w-3.5 h-3.5" />
        <span class="hidden xl:inline">Search…</span>
        <kbd
          class="hidden xl:inline px-1.5 py-0.5 text-[10px] rounded bg-[var(--surface)] border border-[var(--border)]"
        >
          Ctrl K
        </kbd>
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "global_ui", "quick_add")}
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium bg-[var(--accent)] text-[var(--accent-fg)] hover:opacity-90 cursor-pointer"
        onclick={() => (quickAddOpen = true)}
        title="Quick Add Transaction (Ctrl+Shift+A)"
      >
        <Plus class="w-3.5 h-3.5" />
        <span class="hidden sm:inline">Quick Add</span>
      </button>
    {/if}

    <div class="relative" bind:this={syncMenuWrap}>
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-[var(--border)] text-xs text-[var(--text)] hover:bg-[var(--surface-elevated)] cursor-pointer transition-colors"
        onclick={() => {
          syncMenuOpen = !syncMenuOpen;
          if (syncMenuOpen) {
            jobsMenuOpen = false;
            alertsMenuOpen = false;
            collectionMenuOpen = false;
          }
        }}
        aria-label="Sync options"
        aria-expanded={syncMenuOpen}
        title={syncPillLabel}
      >
        <span class="w-2 h-2 rounded-full shrink-0 {syncDotClass}"></span>
        <span class="hidden sm:inline whitespace-nowrap">{syncPillLabel}</span>
        <RefreshCw class="w-3.5 h-3.5 text-[var(--muted)] {isSyncActive ? 'animate-spin' : ''}" />
      </button>
      {#if syncMenuOpen}
        <div
          class="absolute right-0 mt-1 w-64 rounded-lg bg-[var(--surface)] border border-[var(--border)] shadow-lg p-2 text-xs z-30 space-y-2"
        >
          <div class="space-y-1 px-2 pt-1 pb-2 border-b border-[var(--border)]">
            <div class="flex items-center justify-between gap-2">
              <span class="text-[var(--muted)]">Auto-sync watch</span>
              {#if journalWatcher.active}
                <span class="text-[var(--gain)] font-medium">● Active</span>
              {:else if !journalWatcher.enabled}
                <span class="text-[var(--muted)]">Off</span>
              {:else}
                <span class="text-[var(--warning)]" title={journalWatcher.last_error || ""}>
                  Unavailable
                </span>
              {/if}
            </div>
            <div class="flex items-center justify-between gap-2">
              <span class="text-[var(--muted)]">Last journal sync</span>
              <span class="font-medium">{formatRelativeSyncTime(lastJournalSync, syncNowMs)}</span>
            </div>
            <div class="flex items-center justify-between gap-2">
              <span class="text-[var(--muted)]">Last price sync</span>
              <span class="font-medium">{formatRelativeSyncTime(lastPriceUpdate, syncNowMs)}</span>
            </div>
          </div>
          <div class="space-y-0.5">
            <button
              type="button"
              class="w-full text-left px-2.5 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
              onclick={() => handleSync({ journal: true })}
            >
              Sync Journal Now
            </button>
            {#if isFeatureEnabled($featuresStore, "market_data", "prices")}
              <button
                type="button"
                class="w-full text-left px-2.5 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
                onclick={() => handleSync({ prices: true })}
              >
                Refresh Prices
              </button>
            {/if}
            {#if isFeatureEnabled($featuresStore, "wealth", "portfolio")}
              <button
                type="button"
                class="w-full text-left px-2.5 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
                onclick={() => handleSync({ portfolios: true })}
              >
                Refresh Portfolios
              </button>
            {/if}
            <a
              href={appPath("/settings?section=core-setup")}
              class="block w-full text-left px-2.5 py-1.5 rounded-md text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)]"
              onclick={() => {
                syncMenuOpen = false;
              }}
            >
              Sync Settings…
            </a>
          </div>
        </div>
      {/if}
    </div>

    {#if isFeatureEnabled($featuresStore, "global_ui", "obscure_mode")}
      <button
        type="button"
        class="hidden sm:inline-flex p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
        onclick={handleObscure}
        aria-label="Toggle privacy mode"
        title={obscure ? "Show numbers" : "Hide numbers"}
      >
        {#if obscure}
          <EyeOff class="w-4 h-4" />
        {:else}
          <Eye class="w-4 h-4" />
        {/if}
      </button>
    {/if}

    <button
      type="button"
      class="hidden sm:inline-flex p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
      onclick={() => (theme = toggleTheme())}
      aria-label="Toggle theme"
    >
      {#if theme === "dark"}
        <Sun class="w-4 h-4" />
      {:else}
        <Moon class="w-4 h-4" />
      {/if}
    </button>

    <!-- Notifications Bell -->
    {#if !isLoginRoute}
      <div class="relative" bind:this={alertsMenuWrap}>
        <button
          type="button"
          class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer relative"
          onclick={() => {
            alertsMenuOpen = !alertsMenuOpen;
            if (alertsMenuOpen) {
              syncMenuOpen = false;
              jobsMenuOpen = false;
              void loadHeaderAlerts($globalAsOfDate);
            }
          }}
          aria-label="Notifications"
          aria-expanded={alertsMenuOpen}
          title="Notifications ({visibleAlerts.length})"
        >
          <Bell class="w-4 h-4" />
          {#if visibleAlerts.length > 0}
            <span
              class="min-w-[16px] h-4 px-1 rounded-full text-[10px] font-semibold leading-4 text-white text-center absolute -top-0.5 -right-0.5 {hasCriticalAlert
                ? 'bg-[var(--loss)]'
                : hasWarningAlert
                  ? 'bg-[var(--warning)]'
                  : 'bg-[var(--accent)]'}"
            >
              {visibleAlerts.length > 9 ? "9+" : visibleAlerts.length}
            </span>
          {/if}
        </button>
        {#if alertsMenuOpen}
          <div
            class="absolute right-0 mt-1 w-80 sm:w-96 rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg p-3 z-40 text-xs space-y-2"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
                Notifications ({visibleAlerts.length})
              </span>
              <div class="flex items-center gap-2">
                {#if visibleAlerts.length > 0}
                  <button
                    type="button"
                    class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
                    onclick={dismissAllAlerts}
                  >
                    Dismiss all
                  </button>
                {:else if hiddenAlertCount > 0}
                  <button
                    type="button"
                    class="text-[var(--accent)] hover:underline cursor-pointer"
                    onclick={resetDismissedAlerts}
                  >
                    Restore ({hiddenAlertCount})
                  </button>
                {/if}
                <a
                  href={appPath("/settings?section=notifications")}
                  onclick={() => (alertsMenuOpen = false)}
                  class="text-[var(--accent)] hover:underline"
                >
                  Configure
                </a>
              </div>
            </div>
            {#if visibleAlerts.length === 0}
              <p class="text-[var(--muted)] py-3 text-center">You're all caught up.</p>
            {:else}
              <div class="max-h-80 overflow-y-auto space-y-2.5">
                {#each [{ label: "Action Needed", items: actionAlerts }, { label: "Reminders", items: reminderAlerts }].filter((g) => g.items.length > 0) as group}
                  <div class="space-y-1">
                    <div
                      class="text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)] px-0.5"
                    >
                      {group.label} ({group.items.length})
                    </div>
                    <div
                      class="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]/70 bg-[var(--surface-elevated)]/25 px-2.5"
                    >
                      {#each group.items as alert}
                        <div class="py-2 flex items-start gap-2">
                          <span
                            class="w-2 h-2 rounded-full mt-1.5 shrink-0 {alert.severity ===
                            'critical'
                              ? 'bg-[var(--loss)]'
                              : alert.severity === 'warning'
                                ? 'bg-[var(--warning)]'
                                : 'bg-[var(--accent)]'}"
                          ></span>
                          <div class="flex-1 min-w-0 space-y-1">
                            <a
                              href={appPath(resolveLayoutHref(alert.href))}
                              onclick={() => (alertsMenuOpen = false)}
                              class="block hover:text-[var(--accent)] transition-colors"
                            >
                              <div class="font-medium truncate">{alert.title}</div>
                              <p class="text-[11px] text-[var(--muted)] line-clamp-2">
                                {alert.detail}
                              </p>
                            </a>
                            {#if !runtime.readonly}
                              <div class="flex items-center gap-2 text-[11px] text-[var(--muted)]">
                                <button
                                  type="button"
                                  onclick={() => snoozeAlert(alert.id, 7)}
                                  class="hover:text-[var(--text)] cursor-pointer"
                                >
                                  Snooze 7d
                                </button>
                              </div>
                            {/if}
                          </div>
                          {#if !runtime.readonly}
                            <button
                              type="button"
                              onclick={() => dismissAlert(alert.id)}
                              class="p-1 rounded text-[var(--muted)] hover:text-[var(--text)] hover:bg-[var(--surface-elevated)] cursor-pointer shrink-0"
                              aria-label="Dismiss notification"
                              title="Dismiss"
                            >
                              <X class="w-3 h-3" />
                            </button>
                          {/if}
                        </div>
                      {/each}
                    </div>
                  </div>
                {/each}
              </div>
              {#if hiddenAlertCount > 0}
                <div class="pt-1.5 border-t border-[var(--border)] flex justify-end">
                  <button
                    type="button"
                    class="text-[11px] text-[var(--accent)] hover:underline cursor-pointer"
                    onclick={resetDismissedAlerts}
                  >
                    Restore {hiddenAlertCount} hidden
                  </button>
                </div>
              {/if}
            {/if}
          </div>
        {/if}
      </div>
    {/if}

    <!-- Jobs Monitor -->
    <div class="relative hidden sm:block" bind:this={jobsMenuWrap}>
      <button
        type="button"
        class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer relative"
        onclick={() => {
          jobsMenuOpen = !jobsMenuOpen;
          if (jobsMenuOpen) syncMenuOpen = false;
        }}
        aria-label="Background jobs"
        aria-expanded={jobsMenuOpen}
        title="Background jobs"
      >
        <Activity class="w-4 h-4" />
        {#if jobs.some((j) => j.status === "running" || j.status === "pending")}
          <span
            class="w-2 h-2 rounded-full bg-[var(--accent)] absolute top-1.5 right-1.5 animate-pulse"
          ></span>
        {/if}
      </button>
      {#if jobsMenuOpen}
        <div
          class="absolute right-0 mt-1 w-72 rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg p-3 z-40 text-xs space-y-2"
        >
          <div class="flex items-center justify-between">
            <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">
              Background Jobs ({jobs.length})
            </span>
            {#if jobs.length > 0}
              <button
                type="button"
                class="text-[var(--accent)] hover:underline cursor-pointer"
                onclick={async () => {
                  await apiPost("/api/jobs/clear", undefined, { background: true }).catch(() => {});
                  jobs = jobs.filter((j) => j.status === "pending" || j.status === "running");
                }}
              >
                Clear
              </button>
            {/if}
          </div>
          {#if jobs.length === 0}
            <p class="text-[var(--muted)]">No active or recent jobs.</p>
          {:else}
            <div class="max-h-48 overflow-y-auto divide-y divide-[var(--border)]">
              {#each jobs.slice(0, 8) as j}
                <div class="py-1.5 space-y-0.5">
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate font-medium">{jobLabel(j)}</span>
                    <span
                      class="capitalize shrink-0 {j.status === 'failed'
                        ? 'text-[var(--loss)]'
                        : j.status === 'completed'
                          ? 'text-[var(--gain)]'
                          : j.status === 'running'
                            ? 'text-[var(--warning)]'
                            : 'text-[var(--muted)]'}"
                    >
                      {j.status || "done"}
                      {#if j.status === "running" && j.total_items && j.total_items > 0}
                        ({j.items_completed ?? 0}/{j.total_items})
                      {/if}
                    </span>
                  </div>
                  {#if j.error}
                    <p class="text-[11px] text-[var(--loss)] truncate" title={j.error}>
                      {j.error}
                    </p>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <!-- Nav Position Switcher (Top vs Left) -->
    {#if !isLoginRoute}
      <div
        class="hidden md:inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-[11px]"
        title="Switch navigation position between Top bar and Left collapsible sidebar"
      >
        <button
          type="button"
          onclick={() => setNavPosition("top")}
          class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md cursor-pointer transition-colors {$navPosition ===
          'top'
            ? 'bg-[var(--surface)] text-[var(--text)] font-semibold shadow-2xs'
            : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          aria-label="Top navigation"
          title="Top navigation"
        >
          <PanelTop class="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          onclick={() => setNavPosition("left")}
          class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md cursor-pointer transition-colors {$navPosition ===
          'left'
            ? 'bg-[var(--surface)] text-[var(--text)] font-semibold shadow-2xs'
            : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          aria-label="Left sidebar navigation"
          title="Left sidebar navigation"
        >
          <PanelLeft class="w-3.5 h-3.5" />
        </button>
      </div>
    {/if}

    <a
      href={appPath("/settings")}
      class="p-2 rounded-lg transition-colors {useLeftSidebar ? 'md:hidden' : ''} {isActive(
        '/settings',
        pathname
      )
        ? 'bg-[var(--surface-elevated)] text-[var(--text)]'
        : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)]'}"
      aria-label="Settings"
      title="Settings"
    >
      <Settings class="w-4 h-4" />
    </a>

    {#if deferredInstallPrompt}
      <button
        type="button"
        class="hidden sm:inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-[var(--accent)]/40 bg-[var(--accent)]/10 text-xs font-medium text-[var(--accent)] hover:bg-[var(--accent)]/18 cursor-pointer"
        onclick={() => void triggerPwaInstall()}
        aria-label="Install app"
        title="Install Paisa app"
      >
        <Download class="w-3.5 h-3.5" />
        <span class="hidden lg:inline">Install</span>
      </button>
    {/if}

    {#if hasToken}
      <button
        type="button"
        class="hidden sm:inline-flex p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--loss)] cursor-pointer"
        onclick={() => void logout()}
        aria-label="Sign out"
        title="Sign out"
      >
        <LogOut class="w-4 h-4" />
      </button>
    {/if}

    <!-- Mobile Overflow Menu -->
    <div class="relative sm:hidden" bind:this={mobileMoreWrap}>
      <button
        type="button"
        class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
        onclick={() => {
          mobileMoreOpen = !mobileMoreOpen;
          if (mobileMoreOpen) {
            syncMenuOpen = false;
            jobsMenuOpen = false;
            alertsMenuOpen = false;
            collectionMenuOpen = false;
          }
        }}
        aria-label="More options"
        aria-expanded={mobileMoreOpen}
        title="More options"
      >
        <MoreHorizontal class="w-4 h-4" />
      </button>
      {#if mobileMoreOpen}
        <div
          class="absolute right-0 mt-1 w-52 rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg p-1.5 z-40 text-xs space-y-0.5"
        >
          {#if isFeatureEnabled($featuresStore, "global_ui", "obscure_mode")}
            <button
              type="button"
              class="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg hover:bg-[var(--surface-elevated)] cursor-pointer"
              onclick={() => {
                mobileMoreOpen = false;
                handleObscure();
              }}
            >
              {#if obscure}
                <EyeOff class="w-4 h-4 text-[var(--muted)]" />
                <span>Show numbers</span>
              {:else}
                <Eye class="w-4 h-4 text-[var(--muted)]" />
                <span>Hide numbers</span>
              {/if}
            </button>
          {/if}
          <button
            type="button"
            class="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg hover:bg-[var(--surface-elevated)] cursor-pointer"
            onclick={() => {
              mobileMoreOpen = false;
              theme = toggleTheme();
            }}
          >
            {#if theme === "dark"}
              <Sun class="w-4 h-4 text-[var(--muted)]" />
              <span>Light theme</span>
            {:else}
              <Moon class="w-4 h-4 text-[var(--muted)]" />
              <span>Dark theme</span>
            {/if}
          </button>
          <a
            href={appPath("/settings")}
            onclick={() => (mobileMoreOpen = false)}
            class="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg hover:bg-[var(--surface-elevated)]"
          >
            <Settings class="w-4 h-4 text-[var(--muted)]" />
            <span>Settings</span>
          </a>
          {#if deferredInstallPrompt}
            <button
              type="button"
              class="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-[var(--accent)] font-medium hover:bg-[var(--surface-elevated)] cursor-pointer"
              onclick={() => void triggerPwaInstall()}
            >
              <Download class="w-4 h-4" />
              <span>Install App</span>
            </button>
          {/if}
          {#if hasToken}
            <div class="border-t border-[var(--border)] my-1"></div>
            <button
              type="button"
              class="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-[var(--loss)] hover:bg-[var(--surface-elevated)] cursor-pointer"
              onclick={() => {
                mobileMoreOpen = false;
                void logout();
              }}
            >
              <LogOut class="w-4 h-4" />
              <span>Sign out</span>
            </button>
          {/if}
        </div>
      {/if}
    </div>
  </div>
{/snippet}

<div
  class="min-h-screen flex {useLeftSidebar
    ? 'flex-row'
    : 'flex-col'} bg-[var(--bg)] text-[var(--text)] pb-16 md:pb-0"
>
  {#if useLeftSidebar}
    <!-- Left Collapsible Sidebar -->
    <aside
      class="print:hidden hidden md:flex flex-col shrink-0 sticky top-0 h-screen bg-[var(--surface)] border-r border-[var(--border)] transition-[width] duration-200 z-30 {$sidebarCollapsed
        ? 'w-[60px]'
        : 'w-60'}"
      aria-label="Sidebar navigation"
    >
      <div
        class="h-13 px-3 flex items-center {$sidebarCollapsed
          ? 'justify-center'
          : 'justify-start'} border-b border-[var(--border)] shrink-0"
      >
        <a
          href={appPath("/")}
          title="Go to Dashboard"
          class="flex items-center gap-2 font-semibold text-base tracking-tight min-w-0"
        >
          <Logo size={22} animation={isSyncActive} />
          {#if !$sidebarCollapsed}
            <span class="truncate">Paisa</span>
          {/if}
        </a>
      </div>

      <button
        type="button"
        onclick={() => toggleSidebarCollapsed($sidebarCollapsed)}
        class="absolute -right-3 top-1/2 -translate-y-1/2 z-40 w-6 h-6 rounded-full bg-[var(--surface)] border border-[var(--border)] shadow-sm flex items-center justify-center text-[var(--muted)] hover:text-[var(--text)] hover:bg-[var(--surface-elevated)] transition-colors cursor-pointer"
        aria-label={$sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"}
        title={$sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"}
      >
        {#if $sidebarCollapsed}
          <ChevronRight class="w-3.5 h-3.5" />
        {:else}
          <ChevronLeft class="w-3.5 h-3.5" />
        {/if}
      </button>

      {#if isFeatureEnabled($featuresStore, "global_ui", "command_palette")}
        <div class="px-2.5 pt-3 pb-1 shrink-0">
          <button
            type="button"
            onclick={openCommandPalette}
            title="Search or jump to… (Ctrl+K)"
            class="w-full flex items-center {$sidebarCollapsed
              ? 'justify-center px-0 py-2'
              : 'justify-between px-2.5 py-1.5'} rounded-lg text-xs text-[var(--muted)] bg-[var(--surface-elevated)] border border-[var(--border)] hover:text-[var(--text)] cursor-pointer"
          >
            <span class="flex items-center gap-2 min-w-0">
              <Search class="w-3.5 h-3.5 shrink-0" />
              {#if !$sidebarCollapsed}
                <span class="truncate">Search…</span>
              {/if}
            </span>
            {#if !$sidebarCollapsed}
              <kbd
                class="px-1.5 py-0.5 text-[10px] rounded bg-[var(--surface)] border border-[var(--border)] shrink-0"
              >
                Ctrl K
              </kbd>
            {/if}
          </button>
        </div>
      {/if}

      <nav class="flex-1 overflow-y-auto px-2 py-2 space-y-3" aria-label="Primary">
        <div class="space-y-1">
          {#each visiblePillarItems as item}
            {@const Icon = item.icon}
            {@const active = isPillarNavActive(item.id, pathname, base)}
            {@const subItems = visibleSubItems(pillarSubItems[item.id])}
            <div>
              <a
                href={appPath(item.href)}
                title={item.label}
                class="flex items-center {$sidebarCollapsed
                  ? 'justify-center px-0 py-2'
                  : 'gap-2.5 px-2.5 py-2'} rounded-lg text-sm font-medium transition-colors {active
                  ? 'bg-[var(--accent)]/12 text-[var(--accent)] font-semibold'
                  : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/70 hover:text-[var(--text)]'}"
              >
                <Icon class="w-4 h-4 shrink-0" />
                {#if !$sidebarCollapsed}
                  <span class="truncate">{item.label}</span>
                {/if}
              </a>
              {#if subItems.length > 0}
                {#if $sidebarCollapsed}
                  <div class="space-y-0.5 mt-0.5 pt-0.5 border-t border-[var(--border)]/50">
                    {#each subItems as sub}
                      {@const SubIcon = sub.icon}
                      {@const subActive = isSubNavActive(
                        sub.href,
                        pathname,
                        $page.url.searchParams.get("tab")
                      )}
                      <a
                        href={appPath(sub.href)}
                        title={`${item.label} · ${sub.label}`}
                        class="flex items-center justify-center px-0 py-1.5 rounded-lg transition-colors {subActive
                          ? 'bg-[var(--accent)]/12 text-[var(--accent)]'
                          : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/70 hover:text-[var(--text)]'}"
                      >
                        <SubIcon class="w-4 h-4 shrink-0" />
                      </a>
                    {/each}
                  </div>
                {:else}
                  <div class="ml-4 pl-2.5 border-l border-[var(--border)] space-y-0.5 mt-0.5">
                    {#each subItems as sub}
                      {@const SubIcon = sub.icon}
                      {@const subActive = isSubNavActive(
                        sub.href,
                        pathname,
                        $page.url.searchParams.get("tab")
                      )}
                      <a
                        href={appPath(sub.href)}
                        class="flex items-center gap-2 px-2 py-1 rounded-md text-[13px] truncate transition-colors {subActive
                          ? 'bg-[var(--surface-elevated)] text-[var(--text)] font-semibold'
                          : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/60 hover:text-[var(--text)]'}"
                      >
                        <SubIcon class="w-3.5 h-3.5 shrink-0 opacity-80" />
                        <span class="truncate">{sub.label}</span>
                      </a>
                    {/each}
                  </div>
                {/if}
              {/if}
            </div>
          {/each}
        </div>
      </nav>

      <div class="border-t border-[var(--border)] p-2 space-y-1 shrink-0">
        <a
          href={appPath("/settings")}
          title="Settings"
          class="flex items-center {$sidebarCollapsed
            ? 'justify-center px-0 py-2'
            : 'gap-2.5 px-2.5 py-2'} rounded-lg text-sm font-medium transition-colors {isActive(
            '/settings',
            pathname
          )
            ? 'bg-[var(--accent)]/12 text-[var(--accent)] font-semibold'
            : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/70 hover:text-[var(--text)]'}"
        >
          <Settings class="w-4 h-4 shrink-0" />
          {#if !$sidebarCollapsed}
            <span class="truncate">Settings</span>
          {/if}
        </a>
        <a
          href={appPath("/settings?tab=about")}
          title="Paisa {buildInfo.version || 'v2'} ({isSyncActive
            ? 'Syncing…'
            : 'Synced'}) — View About"
          class="flex items-center {$sidebarCollapsed
            ? 'justify-center py-1.5'
            : 'gap-2 px-2.5 py-1.5'} rounded-lg text-[10px] font-mono text-[var(--muted)] hover:bg-[var(--surface-elevated)]/70 hover:text-[var(--text)] transition-colors"
        >
          <span
            class="w-2 h-2 rounded-full shrink-0 {isSyncActive
              ? 'bg-[var(--warning)] animate-pulse'
              : 'bg-[var(--gain)]'}"
          ></span>
          {#if !$sidebarCollapsed}
            <span class="truncate">v2 · {isSyncActive ? "Syncing" : "Synced"}</span>
          {/if}
        </a>
      </div>
    </aside>
  {/if}

  <div class="flex-1 min-w-0 flex flex-col">
    <!-- Top Navigation & Context Bar -->
    <header
      class="print:hidden sticky top-0 z-20 bg-[var(--surface)] border-b border-[var(--border)]"
    >
      <div
        class="w-full h-13 px-3 sm:px-6 lg:px-8 flex items-center justify-between gap-2 sm:gap-3"
      >
        <div class="flex items-center gap-2 min-w-0">
          <a
            href={appPath("/")}
            title="Go to Dashboard"
            class="{useLeftSidebar
              ? 'flex md:hidden'
              : 'flex'} items-center gap-2 font-semibold text-base tracking-tight shrink-0"
          >
            <Logo size={22} animation={isSyncActive} />
            <span>Paisa</span>
          </a>
          {#if !useLeftSidebar}
            <a
              href={appPath("/settings?tab=about")}
              title="Paisa {buildInfo.version || 'v2'} ({isSyncActive
                ? 'Syncing…'
                : 'Synced'}) — View About"
              class="hidden sm:inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[10px] font-mono bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] text-[var(--muted)] hover:text-[var(--text)] transition-colors shrink-0"
            >
              <span
                class="w-1.5 h-1.5 rounded-full {isSyncActive
                  ? 'bg-[var(--warning)] animate-pulse'
                  : 'bg-[var(--gain)]'}"
              ></span>
              <span>v2 · {isSyncActive ? "Syncing" : "Synced"}</span>
            </a>

            <nav
              class="hidden md:flex items-center gap-0.5 ml-2 overflow-x-auto"
              aria-label="Primary"
            >
              {#each visiblePillarItems as item}
                {@const Icon = item.icon}
                {@const active = isPillarNavActive(item.id, pathname, base)}
                {@const subItems = visibleSubItems(pillarSubItems[item.id])}
                <div
                  class="relative shrink-0"
                  role="none"
                  onmouseenter={(e) => showTopDropdown(item.id, e.currentTarget, subItems)}
                  onmouseleave={scheduleCloseTopDropdown}
                  onfocusin={(e) => showTopDropdown(item.id, e.currentTarget, subItems)}
                  onfocusout={scheduleCloseTopDropdown}
                >
                  <a
                    href={appPath(item.href)}
                    title={item.label}
                    class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap transition-colors {active
                      ? 'bg-[var(--surface-elevated)] text-[var(--text)] font-semibold'
                      : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/60 hover:text-[var(--text)]'}"
                  >
                    <Icon class="w-3.5 h-3.5 shrink-0" />
                    <span>{item.label}</span>
                    {#if subItems.length > 0}
                      <ChevronDown
                        class="w-3 h-3 opacity-60 transition-transform {openTopDropdown?.key ===
                        item.id
                          ? 'rotate-180'
                          : ''}"
                      />
                    {/if}
                  </a>
                </div>
              {/each}
            </nav>
            {#if openTopDropdown}
              <div
                role="menu"
                tabindex="-1"
                class="fixed z-50 pt-1 min-w-[195px]"
                style="left: {openTopDropdown.left}px; top: {openTopDropdown.top}px;"
                onmouseenter={cancelCloseTopDropdown}
                onmouseleave={scheduleCloseTopDropdown}
                onfocusin={cancelCloseTopDropdown}
                onfocusout={scheduleCloseTopDropdown}
              >
                <div
                  class="rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg py-1.5 px-1 space-y-0.5"
                >
                  {#each openTopDropdown.items as sub}
                    {@const SubIcon = sub.icon}
                    {@const subActive = isSubNavActive(
                      sub.href,
                      pathname,
                      $page.url.searchParams.get("tab")
                    )}
                    <a
                      href={appPath(sub.href)}
                      onclick={() => (openTopDropdown = null)}
                      class="flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs whitespace-nowrap transition-colors {subActive
                        ? 'bg-[var(--surface-elevated)] text-[var(--text)] font-semibold'
                        : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/70 hover:text-[var(--text)]'}"
                    >
                      <SubIcon class="w-3.5 h-3.5 shrink-0 opacity-80" />
                      <span>{sub.label}</span>
                    </a>
                  {/each}
                </div>
              </div>
            {/if}
          {:else if isFeatureEnabled($featuresStore, "global_ui", "command_palette")}
            <button
              type="button"
              class="md:hidden flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs text-[var(--muted)] bg-[var(--surface-elevated)] border border-[var(--border)] hover:text-[var(--text)] cursor-pointer"
              onclick={openCommandPalette}
              title="Search or jump to… (Ctrl+K)"
            >
              <Search class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>

        {@render headerControls()}
      </div>
    </header>

    {#if $globalAsOfDate}
      <div
        class="print:hidden bg-[var(--warning)]/12 border-b border-[var(--warning)]/30 px-4 sm:px-6 lg:px-8 py-1.5 flex items-center justify-between gap-2 text-xs"
      >
        <div class="flex items-center gap-2">
          <Calendar class="w-3.5 h-3.5 text-[var(--warning)] shrink-0" />
          <span>
            Time-travel active: viewing data as of
            <strong class="tabular-nums">{$globalAsOfDate}</strong>
          </span>
        </div>
        <button
          type="button"
          onclick={() => setGlobalAsOfDate("")}
          class="px-2 py-0.5 rounded bg-[var(--surface)] border border-[var(--border)] hover:border-[var(--accent)] font-medium cursor-pointer"
        >
          Reset to Today
        </button>
      </div>
    {/if}

    <main
      class="relative flex-1 w-full px-4 sm:px-6 lg:px-8 pt-6 pb-24 md:pb-6 transition-opacity duration-150 {showLoadingSpinner
        ? 'opacity-55 pointer-events-none'
        : ''}"
    >
      {#if currentRouteDisabled}
        <div
          class="max-w-md mx-auto mt-12 rounded-xl bg-[var(--surface)] border border-[var(--border)] p-6 text-center space-y-3"
        >
          <p class="text-base font-semibold">Feature Disabled</p>
          <p class="text-xs text-[var(--muted)]">
            This module is currently turned off in your configuration. You can re-enable it anytime
            in Settings.
          </p>
          <a
            href={appPath("/settings?tab=config")}
            class="inline-flex items-center px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--accent)] text-[var(--accent-fg)]"
          >
            Open Settings
          </a>
        </div>
      {:else}
        {#key renderKey}
          {@render children()}
        {/key}
      {/if}
    </main>

    {#if showLoadingSpinner}
      <div
        class="fixed inset-0 z-40 pointer-events-none flex items-center justify-center"
        aria-live="polite"
        aria-label="Loading data"
      >
        <div
          class="rounded-2xl bg-[var(--surface)]/90 border border-[var(--border)] shadow-lg p-4 backdrop-blur-xs"
        >
          <Logo size={56} animation />
        </div>
      </div>
    {/if}
  </div>
</div>

{#if !runtime.readonly && isFeatureEnabled($featuresStore, "global_ui", "quick_add") && !pathname.endsWith("/capture")}
  <a
    href={appPath("/capture")}
    class="print:hidden md:hidden fixed right-4 bottom-[calc(4.25rem+env(safe-area-inset-bottom))] z-30 w-12 h-12 rounded-full bg-[var(--accent)] text-[var(--accent-fg)] shadow-lg flex items-center justify-center hover:opacity-95 active:scale-95 transition-transform"
    aria-label="Quick Capture"
    title="Quick Capture"
  >
    <Plus class="w-5 h-5" />
  </a>
{/if}

<!-- Mobile Bottom Navigation -->
{#if !isLoginRoute}
  <nav
    class="print:hidden md:hidden fixed bottom-0 inset-x-0 z-30 bg-[var(--surface)] border-t border-[var(--border)] grid grid-cols-5 min-h-14 pb-[env(safe-area-inset-bottom)]"
    aria-label="Mobile navigation"
  >
    {#each visiblePillarItems as item}
      {@const Icon = item.icon}
      {@const active = isPillarNavActive(item.id, pathname, base)}
      <a
        href={appPath(item.href)}
        class="flex flex-col items-center justify-center gap-0.5 text-[11px] {active
          ? 'text-[var(--accent)] font-semibold'
          : 'text-[var(--muted)]'}"
      >
        <Icon class="w-4 h-4" />
        <span>{item.mobileLabel}</span>
      </a>
    {/each}
  </nav>
{/if}

<!-- Command Palette -->
{#if cmdOpen}
  <div class="fixed inset-0 z-50 flex items-start justify-center pt-20 px-4">
    <button
      type="button"
      class="fixed inset-0 bg-black/40"
      aria-label="Close command palette"
      onclick={() => (cmdOpen = false)}
    ></button>
    <div
      class="relative z-10 w-full max-w-md rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden"
    >
      <div class="flex items-center gap-2 px-3.5 py-2.5 border-b border-[var(--border)]">
        <Search class="w-4 h-4 text-[var(--muted)]" />
        <input
          bind:this={cmdInput}
          type="text"
          bind:value={cmdQuery}
          placeholder="Jump to page, tab, or account…"
          class="w-full bg-transparent text-sm outline-none placeholder:text-[var(--muted)]"
          onkeydown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              cmdSelectedIndex = nextCommandIndex(cmdSelectedIndex, cmdTargets.length, 1);
              scrollSelectedCommandIntoView();
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              cmdSelectedIndex = nextCommandIndex(cmdSelectedIndex, cmdTargets.length, -1);
              scrollSelectedCommandIntoView();
            } else if (e.key === "Enter") {
              e.preventDefault();
              const target = cmdTargets[cmdSelectedIndex] ?? cmdTargets[0];
              if (target) {
                cmdOpen = false;
                goto(appPath(target));
              }
            }
          }}
        />
      </div>
      <div bind:this={cmdListEl} class="p-1.5 max-h-80 overflow-y-auto" role="listbox">
        {#if cmdTargets.length === 0}
          <div class="px-3 py-6 text-center text-xs text-[var(--muted)]">No matching results</div>
        {/if}
        {#if filteredCommands.length > 0}
          <div
            class="px-3 pt-1 pb-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]"
          >
            Pages
          </div>
          {#each filteredCommands as item, idx}
            {@const Icon = item.icon}
            {@const selected = cmdSelectedIndex === idx}
            <button
              type="button"
              role="option"
              aria-selected={selected}
              data-cmd-index={idx}
              class="w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm text-left cursor-pointer {selected
                ? 'bg-[var(--surface-elevated)]'
                : 'hover:bg-[var(--surface-elevated)]'}"
              onmouseenter={() => (cmdSelectedIndex = idx)}
              onclick={() => {
                cmdOpen = false;
                goto(appPath(item.href));
              }}
            >
              <Icon class="w-4 h-4 text-[var(--muted)]" />
              <span>{item.label}</span>
            </button>
          {/each}
        {/if}
        {#if filteredTabs.length > 0}
          <div
            class="px-3 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]"
          >
            Tabs
          </div>
          {#each filteredTabs as item, i}
            {@const Icon = item.icon}
            {@const idx = filteredCommands.length + i}
            {@const selected = cmdSelectedIndex === idx}
            <button
              type="button"
              role="option"
              aria-selected={selected}
              data-cmd-index={idx}
              class="w-full flex items-center justify-between gap-3 px-3 py-1.5 rounded-lg text-sm text-left cursor-pointer {selected
                ? 'bg-[var(--surface-elevated)]'
                : 'hover:bg-[var(--surface-elevated)]'}"
              onmouseenter={() => (cmdSelectedIndex = idx)}
              onclick={() => {
                cmdOpen = false;
                goto(appPath(item.href));
              }}
            >
              <span class="flex items-center gap-3 min-w-0">
                <Icon class="w-4 h-4 text-[var(--muted)] shrink-0" />
                <span class="truncate">{item.label}</span>
              </span>
              {#if item.parent}
                <span class="text-xs text-[var(--muted)] shrink-0">{item.parent}</span>
              {/if}
            </button>
          {/each}
        {/if}
        {#if filteredAccounts.length > 0}
          <div
            class="px-3 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--muted)]"
          >
            Accounts
          </div>
          {#each filteredAccounts as acc, i}
            {@const idx = filteredCommands.length + filteredTabs.length + i}
            {@const selected = cmdSelectedIndex === idx}
            <button
              type="button"
              role="option"
              aria-selected={selected}
              data-cmd-index={idx}
              class="w-full flex items-center gap-3 px-3 py-1.5 rounded-lg text-xs text-left cursor-pointer truncate {selected
                ? 'bg-[var(--surface-elevated)]'
                : 'hover:bg-[var(--surface-elevated)]'}"
              onmouseenter={() => (cmdSelectedIndex = idx)}
              onclick={() => {
                cmdOpen = false;
                goto(appPath(`/accounts/${encodeURIComponent(acc)}`));
              }}
            >
              <Landmark class="w-3.5 h-3.5 text-[var(--muted)] shrink-0" />
              <span class="truncate">{acc}</span>
            </button>
          {/each}
        {/if}
      </div>
    </div>
  </div>
{/if}

{#if deferredInstallPrompt && !pwaInstallDismissed && !isLoginRoute}
  <div
    class="print:hidden fixed left-3 right-3 sm:left-auto sm:right-4 sm:w-80 bottom-[calc(4.25rem+env(safe-area-inset-bottom))] md:bottom-4 z-30 rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-lg p-3 flex items-center justify-between gap-3"
    role="region"
    aria-label="Install Paisa app"
  >
    <div class="flex items-center gap-2.5 min-w-0">
      <Logo size={24} />
      <div class="min-w-0">
        <p class="text-xs font-semibold truncate">Install Paisa</p>
        <p class="text-[11px] text-[var(--muted)] truncate">Add to home screen for quick access</p>
      </div>
    </div>
    <div class="flex items-center gap-1.5 shrink-0">
      <button
        type="button"
        onclick={() => void triggerPwaInstall()}
        class="px-2.5 py-1 rounded-lg text-xs font-medium bg-[var(--accent)] text-[var(--accent-fg)] hover:opacity-90 cursor-pointer"
      >
        Install
      </button>
      <button
        type="button"
        onclick={dismissPwaInstall}
        class="p-1 rounded-lg text-[var(--muted)] hover:text-[var(--text)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        aria-label="Dismiss install prompt"
        title="Dismiss"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  </div>
{/if}

<QuickAddModal bind:open={quickAddOpen} onSaved={() => (renderKey += 1)} />
