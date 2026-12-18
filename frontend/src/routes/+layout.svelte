<script lang="ts">
  import "../app.css";
  import { page } from "$app/stores";
  import { goto, invalidateAll } from "$app/navigation";
  import {
    Activity,
    ArrowLeftRight,
    BookOpen,
    Calendar,
    Coins,
    Compass,
    Eye,
    EyeOff,
    FileText,
    Home,
    Landmark,
    LogOut,
    Moon,
    MoreHorizontal,
    Plus,
    Receipt,
    RefreshCw,
    Search,
    Settings,
    Sun,
    TrendingUp,
    X
  } from "lucide-svelte";
  import Logo from "$lib/components/Logo.svelte";
  import QuickAddModal from "$lib/components/QuickAddModal.svelte";
  import { base } from "$app/paths";
  import {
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
    triggerSync
  } from "$lib/api";
  import {
    FEATURE_MODULES,
    isFeatureEnabled,
    isModuleEnabled,
    type FeatureModuleId
  } from "$lib/features";
  import { buildCommandPaletteTargets, nextCommandIndex } from "$lib/command_palette";
  import { globalAsOfDate, setGlobalAsOfDate, todayISODate } from "$lib/as_of_date";
  import {
    isPillarNavActive,
    resolveLayoutHref,
    setUiLayout,
    uiLayout,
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
  let theme = $state<"light" | "dark">("light");
  let obscure = $state(false);
  let syncing = $state(false);
  let syncMenuOpen = $state(false);
  let jobsMenuOpen = $state(false);
  let syncMenuWrap = $state<HTMLDivElement | null>(null);
  let jobsMenuWrap = $state<HTMLDivElement | null>(null);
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

  const navItems: NavItem[] = [
    { label: "Dashboard", href: "/", icon: Home },
    { label: "Transactions", href: "/transactions", icon: ArrowLeftRight },
    { label: "Cash Flow", href: "/cash-flow", icon: TrendingUp, featureModule: "cash_flow" },
    { label: "Wealth", href: "/wealth", icon: Landmark, featureModule: "wealth" },
    { label: "Planning", href: "/planning", icon: Compass, featureModule: "planning" },
    { label: "Tax", href: "/tax", icon: Receipt, featureModule: "tax" },
    { label: "Reports", href: "/reports", icon: FileText },
    { label: "Ledger", href: "/ledger", icon: BookOpen, featureModule: "ledger" },
    { label: "Market Data", href: "/market-data", icon: Coins, featureModule: "market_data" },
    { label: "Settings", href: "/settings", icon: Settings }
  ];

  function hasAnyEnabledTab(moduleId: FeatureModuleId): boolean {
    const meta = FEATURE_MODULES.find((m) => m.id === moduleId);
    if (!meta) return true;
    if (!isModuleEnabled($featuresStore, moduleId)) return false;
    return meta.tabs.some((t) => isFeatureEnabled($featuresStore, moduleId, t.id));
  }

  const visibleNavItems = $derived(
    navItems.filter((item) => !item.featureModule || hasAnyEnabledTab(item.featureModule))
  );

  interface PillarNavItem {
    id: PillarId;
    label: string;
    mobileLabel: string;
    href: string;
    icon: typeof Home;
    featureModule?: FeatureModuleId;
  }

  const pillarNavItems: PillarNavItem[] = [
    { id: "today", label: "Today", mobileLabel: "Today", href: "/", icon: Home },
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
  const mobilePrimaryItems = $derived(
    visibleNavItems.length <= 5 ? visibleNavItems : visibleNavItems.slice(0, 4)
  );
  const mobileOverflowItems = $derived(visibleNavItems.length <= 5 ? [] : visibleNavItems.slice(4));
  const mobileOverflowActive = $derived(
    mobileOverflowItems.some((item) => isActive(item.href, pathname))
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
  const currentRouteDisabled = $derived.by(() => {
    const clean = base && pathname.startsWith(base) ? pathname.slice(base.length) || "/" : pathname;
    if (clean.startsWith("/planning")) return !hasAnyEnabledTab("planning");
    if (clean.startsWith("/tax")) return !hasAnyEnabledTab("tax");
    if (clean.startsWith("/ledger")) return !hasAnyEnabledTab("ledger");
    if (clean.startsWith("/market-data")) return !hasAnyEnabledTab("market_data");
    if (clean.startsWith("/spend")) return !hasAnyEnabledTab("cash_flow");
    if (clean.startsWith("/plan")) return false;
    if (clean.startsWith("/data"))
      return !hasAnyEnabledTab("ledger") && !hasAnyEnabledTab("market_data");
    return false;
  });

  const filteredCommands = $derived.by(() => {
    const q = cmdQuery.trim().toLowerCase();
    const baseItems =
      $uiLayout === "pillars"
        ? [
            ...visiblePillarItems.map((p) => ({ label: p.label, href: p.href, icon: p.icon })),
            { label: "Settings", href: "/settings", icon: Settings }
          ]
        : visibleNavItems;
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
        href: resolveLayoutHref(item.href, $uiLayout)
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
    theme = getTheme();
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
      renderKey += 1;
    });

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
        }
      } catch {}
    };
    try {
      es = new EventSource(appPath("/api/jobs/stream"));
      es.addEventListener("job", handleJobMessage);
      es.onmessage = handleJobMessage;
    } catch {}
    return () => {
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
  }

  async function handleSync(opts: { journal?: boolean; prices?: boolean; portfolios?: boolean }) {
    syncMenuOpen = false;
    syncing = true;
    try {
      await triggerSync(opts);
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

  function isActive(href: string, current: string): boolean {
    const clean = base && current.startsWith(base) ? current.slice(base.length) || "/" : current;
    if (href === "/") return clean === "/";
    return clean.startsWith(href);
  }
</script>

<svelte:window onkeydown={handleKeydown} onclick={handleWindowClick} />

<div class="min-h-screen flex flex-col bg-[var(--bg)] text-[var(--text)] pb-16 md:pb-0">
  <!-- Top Navigation & Context Bar -->
  <header
    class="print:hidden sticky top-0 z-20 bg-[var(--surface)] border-b border-[var(--border)]"
  >
    <div class="w-full h-13 px-4 sm:px-6 lg:px-8 flex items-center justify-between gap-3">
      <div class="flex items-center gap-2 min-w-0">
        <a
          href={appPath("/")}
          title="Go to Dashboard"
          class="flex items-center gap-2 font-semibold text-base tracking-tight shrink-0"
        >
          <Logo size={22} animation={isSyncActive} />
          <span>Paisa</span>
        </a>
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

        <nav class="hidden md:flex items-center gap-0.5 ml-2 overflow-x-auto" aria-label="Primary">
          {#if $uiLayout === "pillars"}
            {#each visiblePillarItems as item}
              {@const Icon = item.icon}
              {@const active = isPillarNavActive(item.id, pathname, base)}
              <a
                href={appPath(item.href)}
                title={item.label}
                class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap transition-colors shrink-0 {active
                  ? 'bg-[var(--surface-elevated)] text-[var(--text)] font-semibold'
                  : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/60 hover:text-[var(--text)]'}"
              >
                <Icon class="w-3.5 h-3.5 shrink-0" />
                <span>{item.label}</span>
              </a>
            {/each}
          {:else}
            {#each visibleNavItems as item}
              {@const Icon = item.icon}
              {@const active = isActive(item.href, pathname)}
              <a
                href={appPath(item.href)}
                title={item.label}
                class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap transition-colors shrink-0 {active
                  ? 'bg-[var(--surface-elevated)] text-[var(--text)]'
                  : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)]/60 hover:text-[var(--text)]'}"
              >
                <Icon class="w-3.5 h-3.5 shrink-0" />
                <span class="hidden lg:inline">{item.label}</span>
              </a>
            {/each}
          {/if}
        </nav>
      </div>

      <div class="flex items-center gap-1.5 shrink-0">
        <!-- Layout Mode Switcher (Classic vs 5-Pillar) -->
        <div
          class="hidden sm:inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5 text-[11px]"
          title="Switch navigation layout between Classic (10 items) and 5-Pillar preview"
        >
          <button
            type="button"
            onclick={() => setUiLayout("classic")}
            class="px-2 py-0.5 rounded-md cursor-pointer transition-colors {$uiLayout === 'classic'
              ? 'bg-[var(--surface)] text-[var(--text)] font-semibold shadow-2xs'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            Classic
          </button>
          <button
            type="button"
            onclick={() => setUiLayout("pillars")}
            class="px-2 py-0.5 rounded-md cursor-pointer transition-colors {$uiLayout === 'pillars'
              ? 'bg-[var(--surface)] text-[var(--text)] font-semibold shadow-2xs'
              : 'text-[var(--muted)] hover:text-[var(--text)]'}"
          >
            5-Pillar
          </button>
        </div>

        {#if $uiLayout === "pillars"}
          <a
            href={appPath("/settings")}
            class="p-2 rounded-lg transition-colors {isActive('/settings', pathname)
              ? 'bg-[var(--surface-elevated)] text-[var(--text)]'
              : 'text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)]'}"
            aria-label="Settings"
            title="Settings"
          >
            <Settings class="w-4 h-4" />
          </a>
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
        {#if isFeatureEnabled($featuresStore, "global_ui", "command_palette")}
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
            class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
            onclick={() => {
              syncMenuOpen = !syncMenuOpen;
              if (syncMenuOpen) jobsMenuOpen = false;
            }}
            aria-label="Sync options"
            aria-expanded={syncMenuOpen}
            title="Sync"
          >
            <RefreshCw class="w-4 h-4 {syncing ? 'animate-spin' : ''}" />
          </button>
          {#if syncMenuOpen}
            <div
              class="absolute right-0 mt-1 w-44 rounded-lg bg-[var(--surface)] border border-[var(--border)] shadow-lg p-1 text-xs z-30"
            >
              <button
                type="button"
                class="w-full text-left px-3 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
                onclick={() => handleSync({ journal: true })}
              >
                Sync Journal
              </button>
              {#if isFeatureEnabled($featuresStore, "market_data", "prices")}
                <button
                  type="button"
                  class="w-full text-left px-3 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
                  onclick={() => handleSync({ prices: true })}
                >
                  Refresh Prices
                </button>
              {/if}
              {#if isFeatureEnabled($featuresStore, "wealth", "portfolio")}
                <button
                  type="button"
                  class="w-full text-left px-3 py-1.5 rounded-md hover:bg-[var(--surface-elevated)] cursor-pointer"
                  onclick={() => handleSync({ portfolios: true })}
                >
                  Refresh Portfolios
                </button>
              {/if}
            </div>
          {/if}
        </div>

        {#if isFeatureEnabled($featuresStore, "global_ui", "obscure_mode")}
          <button
            type="button"
            class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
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
          class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--text)] cursor-pointer"
          onclick={() => (theme = toggleTheme())}
          aria-label="Toggle theme"
        >
          {#if theme === "dark"}
            <Sun class="w-4 h-4" />
          {:else}
            <Moon class="w-4 h-4" />
          {/if}
        </button>

        <!-- Jobs Monitor -->
        <div class="relative" bind:this={jobsMenuWrap}>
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
                      await apiPost("/api/jobs/clear", undefined, { background: true }).catch(
                        () => {}
                      );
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

        {#if hasToken}
          <button
            type="button"
            class="p-2 rounded-lg text-[var(--muted)] hover:bg-[var(--surface-elevated)] hover:text-[var(--loss)] cursor-pointer"
            onclick={() => void logout()}
            aria-label="Sign out"
            title="Sign out"
          >
            <LogOut class="w-4 h-4" />
          </button>
        {/if}
      </div>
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
          This module is currently turned off in your configuration. You can re-enable it anytime in
          Settings.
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

{#if mobileMoreOpen && mobileOverflowItems.length > 0}
  <div class="print:hidden md:hidden fixed inset-0 z-30">
    <button
      type="button"
      class="fixed inset-0 bg-black/35"
      aria-label="Close mobile menu"
      onclick={() => (mobileMoreOpen = false)}
    ></button>
    <div
      class="fixed inset-x-3 bottom-[calc(4rem+env(safe-area-inset-bottom))] rounded-2xl bg-[var(--surface)] border border-[var(--border)] shadow-xl p-2 grid grid-cols-2 gap-1.5"
    >
      {#each mobileOverflowItems as item}
        {@const Icon = item.icon}
        {@const active = isActive(item.href, pathname)}
        <a
          href={appPath(item.href)}
          onclick={() => (mobileMoreOpen = false)}
          class="flex items-center gap-2.5 px-3 py-2.5 rounded-xl text-xs transition-colors {active
            ? 'bg-[var(--accent)]/12 text-[var(--accent)] font-semibold'
            : 'text-[var(--text)] hover:bg-[var(--surface-elevated)]'}"
        >
          <Icon class="w-4 h-4 shrink-0" />
          <span class="truncate">{item.label}</span>
        </a>
      {/each}
    </div>
  </div>
{/if}

<!-- Mobile Bottom Navigation -->
<nav
  class="print:hidden md:hidden fixed bottom-0 inset-x-0 z-30 bg-[var(--surface)] border-t border-[var(--border)] grid grid-cols-5 min-h-14 pb-[env(safe-area-inset-bottom)]"
  aria-label="Mobile navigation"
>
  {#if $uiLayout === "pillars"}
    {#each visiblePillarItems as item}
      {@const Icon = item.icon}
      {@const active = isPillarNavActive(item.id, pathname, base)}
      <a
        href={appPath(item.href)}
        onclick={() => (mobileMoreOpen = false)}
        class="flex flex-col items-center justify-center gap-0.5 text-[11px] {active
          ? 'text-[var(--accent)] font-semibold'
          : 'text-[var(--muted)]'}"
      >
        <Icon class="w-4 h-4" />
        <span>{item.mobileLabel}</span>
      </a>
    {/each}
  {:else}
    {#each mobilePrimaryItems as item}
      {@const Icon = item.icon}
      {@const active = isActive(item.href, pathname)}
      <a
        href={appPath(item.href)}
        onclick={() => (mobileMoreOpen = false)}
        class="flex flex-col items-center justify-center gap-0.5 text-[11px] {active
          ? 'text-[var(--accent)] font-semibold'
          : 'text-[var(--muted)]'}"
      >
        <Icon class="w-4 h-4" />
        <span>{item.label}</span>
      </a>
    {/each}
    {#if mobileOverflowItems.length > 0}
      <button
        type="button"
        onclick={() => (mobileMoreOpen = !mobileMoreOpen)}
        class="flex flex-col items-center justify-center gap-0.5 text-[11px] cursor-pointer {mobileMoreOpen ||
        mobileOverflowActive
          ? 'text-[var(--accent)] font-semibold'
          : 'text-[var(--muted)]'}"
        aria-expanded={mobileMoreOpen}
        aria-label="More navigation items"
      >
        <MoreHorizontal class="w-4 h-4" />
        <span>More</span>
      </button>
    {/if}
  {/if}
</nav>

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

<QuickAddModal bind:open={quickAddOpen} onSaved={() => (renderKey += 1)} />
