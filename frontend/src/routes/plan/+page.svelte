<script lang="ts">
  import { page } from "$app/stores";
  import { featuresStore } from "$lib/api";
  import { isFeatureEnabled, isModuleEnabled } from "$lib/features";
  import { readTabParam, setTabParam, setViewParam } from "$lib/tab_url";
  import FinancialReviewWorkspace from "$lib/components/FinancialReviewWorkspace.svelte";
  import PlanningWorkspace from "$lib/components/PlanningWorkspace.svelte";
  import TaxWorkspace from "$lib/components/TaxWorkspace.svelte";

  type PlanTab = "review" | "fire" | "tax_lots" | "tax_schedules";
  const planTabs: readonly PlanTab[] = ["review", "fire", "tax_lots", "tax_schedules"];

  const showTaxSchedulesTab = $derived(
    isModuleEnabled($featuresStore, "tax") &&
      (isFeatureEnabled($featuresStore, "tax", "tax_planner") ||
        isFeatureEnabled($featuresStore, "tax", "schedule_al"))
  );

  let activeTab = $state<PlanTab>(readTabParam($page.url, planTabs, "review"));
  let viewParam = $derived($page.url.searchParams.get("view") || "");

  function isPlanTabEnabled(tab: PlanTab): boolean {
    if (tab === "review") return isModuleEnabled($featuresStore, "planning");
    if (tab === "fire") {
      return (
        isFeatureEnabled($featuresStore, "planning", "projection") ||
        isFeatureEnabled($featuresStore, "planning", "goals")
      );
    }
    if (tab === "tax_lots") return isModuleEnabled($featuresStore, "tax");
    if (tab === "tax_schedules") return showTaxSchedulesTab;
    return true;
  }

  $effect(() => {
    const requested = readTabParam($page.url, planTabs, "review");
    if (isPlanTabEnabled(requested)) {
      activeTab = requested;
      return;
    }
    activeTab = planTabs.find((t) => isPlanTabEnabled(t)) ?? "review";
  });

  function selectTab(tab: PlanTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "review");
  }
</script>

<div class="space-y-5">
  <div>
    <h1 class="text-xl font-semibold tracking-tight">Plan &amp; Tax</h1>
    <p class="text-xs text-[var(--muted)] mt-0.5">
      Financial health review, FIRE &amp; goal modeling, and tax-lot harvesting
    </p>
  </div>

  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
    <button
      type="button"
      class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'review'
        ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
        : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
      onclick={() => selectTab("review")}
    >
      Health &amp; Review
    </button>
    {#if isModuleEnabled($featuresStore, "planning")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'fire'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("fire")}
      >
        FIRE &amp; Goals
      </button>
    {/if}
    {#if isModuleEnabled($featuresStore, "tax")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'tax_lots'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("tax_lots")}
      >
        Tax &amp; Lots
      </button>
    {/if}
    {#if showTaxSchedulesTab}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5 {activeTab ===
        'tax_schedules'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("tax_schedules")}
      >
        <span>Tax Schedules</span>
        <span
          class="px-1.5 py-0.5 text-[10px] font-medium rounded bg-[var(--warning)]/15 text-[var(--warning)]"
        >
          *Alpha
        </span>
      </button>
    {/if}
  </div>

  {#if activeTab === "review"}
    <FinancialReviewWorkspace />
  {:else if activeTab === "fire"}
    <PlanningWorkspace
      embedded
      forcedTab={viewParam === "goals" ||
      viewParam === "whatif" ||
      viewParam === "drawdown" ||
      viewParam === "projection"
        ? viewParam
        : undefined}
      onTabChange={(t) => setViewParam($page.url, t, "projection")}
    />
  {:else if activeTab === "tax_schedules"}
    <TaxWorkspace
      embedded
      mode="schedules"
      forcedSubView={viewParam === "tax_planner" || viewParam === "schedule_al"
        ? viewParam
        : undefined}
      onSubViewChange={(t) => setViewParam($page.url, t, "tax_planner")}
    />
  {:else}
    <TaxWorkspace
      embedded
      mode="lots"
      forcedSubView={viewParam === "harvest" ||
      viewParam === "capital_gains" ||
      viewParam === "lot_explorer" ||
      viewParam === "schedule_fa"
        ? viewParam
        : "lot_explorer"}
      onSubViewChange={(t) => setViewParam($page.url, t, "lot_explorer")}
    />
  {/if}
</div>
