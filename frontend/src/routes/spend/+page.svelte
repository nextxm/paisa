<script lang="ts">
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { appPath, featuresStore } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import TransactionsWorkspace from "$lib/components/TransactionsWorkspace.svelte";
  import CashFlowWorkspace from "$lib/components/CashFlowWorkspace.svelte";

  type SpendTab = "activity" | "cashflow" | "income" | "expenses" | "budget" | "recurring";
  type CashFlowSubView = "cashflow" | "statement" | "sankey";

  const spendTabs: readonly SpendTab[] = [
    "cashflow",
    "income",
    "expenses",
    "activity",
    "budget",
    "recurring"
  ];
  const cfSubViews: readonly CashFlowSubView[] = ["cashflow", "statement", "sankey"];

  let activeTab = $state<SpendTab>(readTabParam($page.url, spendTabs, "cashflow"));
  let cfSubView = $state<CashFlowSubView>("cashflow");

  $effect(() => {
    const viewParam = $page.url.searchParams.get("view") || "";
    const tabParam = $page.url.searchParams.get("tab") || "cashflow";

    // Preserve old deep links cleanly after moving Inv. Timeline to Wealth and promoting Income.
    if (tabParam === "cashflow" && viewParam === "inv_timeline") {
      void goto(appPath("/wealth?tab=inv_timeline"), {
        replaceState: true,
        noScroll: true,
        keepFocus: true
      });
      return;
    }
    if (tabParam === "cashflow" && viewParam === "income") {
      void goto(appPath("/spend?tab=income"), {
        replaceState: true,
        noScroll: true,
        keepFocus: true
      });
      return;
    }

    const requested = readTabParam($page.url, spendTabs, "cashflow");
    activeTab = requested;
    if (viewParam && cfSubViews.includes(viewParam as CashFlowSubView)) {
      cfSubView = viewParam as CashFlowSubView;
    }
  });

  function selectTab(tab: SpendTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "cashflow");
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
      Cash flow &amp; liquidity, income, expenses, transactions, budgets, and recurring bills
    </p>
  </div>

  <!-- 6 Focused Tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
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
    {#if isFeatureEnabled($featuresStore, "cash_flow", "income")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'income'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("income")}
      >
        Income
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
    <button
      type="button"
      class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'activity'
        ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
        : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
      onclick={() => selectTab("activity")}
    >
      Activity
    </button>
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
        {#each [{ id: "cashflow", label: "Timeline & Liquidity" }, { id: "statement", label: "P&L Statement" }, { id: "sankey", label: "Money Flow" }].filter( (v) => isFeatureEnabled($featuresStore, "cash_flow", v.id) ) as view}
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
    <CashFlowWorkspace embedded forcedTab={cfSubView} />
  {:else if activeTab === "income"}
    {#if isFeatureEnabled($featuresStore, "wealth", "income")}
      <p class="text-xs text-[var(--muted)]">
        Showing all income sources. Looking for dividends, interest &amp; fixed-income maturities?
        <a
          href={appPath("/wealth?tab=income")}
          class="text-[var(--accent)] hover:underline font-medium"
        >
          Open Wealth → Investment Income
        </a>
      </p>
    {/if}
    <CashFlowWorkspace embedded forcedTab="income" />
  {:else if activeTab === "expenses"}
    <CashFlowWorkspace embedded forcedTab="expenses" />
  {:else if activeTab === "budget"}
    <CashFlowWorkspace embedded forcedTab="budget" />
  {:else}
    <CashFlowWorkspace embedded forcedTab="recurring" />
  {/if}
</div>
