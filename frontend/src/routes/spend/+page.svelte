<script lang="ts">
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { featuresStore } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import TransactionsWorkspace from "$lib/components/TransactionsWorkspace.svelte";
  import CashFlowWorkspace from "$lib/components/CashFlowWorkspace.svelte";
  import InvTimelineTab from "$lib/components/wealth/InvTimelineTab.svelte";

  type SpendTab = "activity" | "cashflow" | "expenses" | "budget" | "recurring";
  type CashFlowSubView = "cashflow" | "statement" | "sankey" | "income" | "inv_timeline";

  const spendTabs: readonly SpendTab[] = [
    "activity",
    "cashflow",
    "expenses",
    "budget",
    "recurring"
  ];
  const cfSubViews: readonly CashFlowSubView[] = [
    "cashflow",
    "statement",
    "sankey",
    "income",
    "inv_timeline"
  ];

  let activeTab = $state<SpendTab>(readTabParam($page.url, spendTabs, "activity"));
  let cfSubView = $state<CashFlowSubView>("cashflow");

  $effect(() => {
    const requested = readTabParam($page.url, spendTabs, "activity");
    activeTab = requested;
    const viewParam = $page.url.searchParams.get("view") as CashFlowSubView | null;
    if (viewParam && cfSubViews.includes(viewParam)) {
      cfSubView = viewParam;
    }
  });

  function selectTab(tab: SpendTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "activity");
  }

  function selectCfSubView(view: CashFlowSubView) {
    cfSubView = view;
    const next = new URL($page.url);
    next.searchParams.set("tab", "cashflow");
    if (view === "cashflow") {
      next.searchParams.delete("view");
    } else {
      next.searchParams.set("view", view);
    }
    void goto(`${next.pathname}${next.search}`, {
      replaceState: true,
      noScroll: true,
      keepFocus: true
    });
  }
</script>

<div class="space-y-5">
  <div>
    <h1 class="text-xl font-semibold tracking-tight">Spend &amp; Budget</h1>
    <p class="text-xs text-[var(--muted)] mt-0.5">
      Transactions, cash flow &amp; 90-day liquidity, category expenses, budgets, and recurring
      bills
    </p>
  </div>

  <!-- 5 Focused Tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
    <button
      type="button"
      class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'activity'
        ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
        : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
      onclick={() => selectTab("activity")}
    >
      Activity
    </button>
    {#if isFeatureEnabled($featuresStore, "cash_flow", "cashflow")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'cashflow'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("cashflow")}
      >
        Cash Flow
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "cash_flow", "expenses")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'expenses'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("expenses")}
      >
        Expenses
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "cash_flow", "budget")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'budget'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("budget")}
      >
        Budgets
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "cash_flow", "recurring")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'recurring'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("recurring")}
      >
        Recurring
      </button>
    {/if}
  </div>

  {#if activeTab === "activity"}
    <TransactionsWorkspace embedded />
  {:else if activeTab === "cashflow"}
    <div class="flex flex-wrap items-center gap-2">
      <div
        class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs overflow-x-auto"
      >
        {#each [{ id: "cashflow", label: "Timeline & Liquidity" }, { id: "statement", label: "P&L Statement" }, { id: "sankey", label: "Money Flow" }, { id: "income", label: "Income Timeline" }, { id: "inv_timeline", label: "Inv. Timeline" }].filter( (v) => (v.id === "inv_timeline" ? isFeatureEnabled($featuresStore, "wealth", "inv_timeline") : isFeatureEnabled($featuresStore, "cash_flow", v.id)) ) as view}
          <button
            type="button"
            onclick={() => selectCfSubView(view.id as CashFlowSubView)}
            class="px-3 py-1 rounded-md cursor-pointer whitespace-nowrap {cfSubView === view.id
              ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
              : 'text-[var(--muted)]'}"
          >
            {view.label}
          </button>
        {/each}
      </div>
    </div>
    {#if cfSubView === "inv_timeline"}
      <InvTimelineTab selfLoad />
    {:else}
      <CashFlowWorkspace embedded forcedTab={cfSubView} />
    {/if}
  {:else if activeTab === "expenses"}
    <CashFlowWorkspace embedded forcedTab="expenses" />
  {:else if activeTab === "budget"}
    <CashFlowWorkspace embedded forcedTab="budget" />
  {:else}
    <CashFlowWorkspace embedded forcedTab="recurring" />
  {/if}
</div>
