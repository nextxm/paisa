<script lang="ts">
  import { page } from "$app/stores";
  import { featuresStore } from "$lib/api";
  import { isFeatureEnabled, isModuleEnabled } from "$lib/features";
  import { readTabParam, setTabParam } from "$lib/tab_url";
  import FinancialReviewWorkspace from "$lib/components/FinancialReviewWorkspace.svelte";
  import PlanningWorkspace from "$lib/components/PlanningWorkspace.svelte";
  import TaxWorkspace from "$lib/components/TaxWorkspace.svelte";

  type PlanTab = "review" | "fire" | "tax_lots" | "schedules";
  const planTabs: readonly PlanTab[] = ["review", "fire", "tax_lots", "schedules"];

  let activeTab = $state<PlanTab>(readTabParam($page.url, planTabs, "review"));

  $effect(() => {
    const requested = readTabParam($page.url, planTabs, "review");
    activeTab = requested;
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
      Financial health review, FIRE &amp; goal modeling, tax-lot harvesting, and statutory filing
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
      {#if isFeatureEnabled($featuresStore, "tax", "tax_planner") || isFeatureEnabled($featuresStore, "tax", "schedule_al") || isFeatureEnabled($featuresStore, "tax", "schedule_fa")}
        <button
          type="button"
          class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'schedules'
            ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
            : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
          onclick={() => selectTab("schedules")}
        >
          Filing &amp; Schedules
        </button>
      {/if}
    {/if}
  </div>

  {#if activeTab === "review"}
    <FinancialReviewWorkspace />
  {:else if activeTab === "fire"}
    <PlanningWorkspace embedded />
  {:else if activeTab === "tax_lots"}
    <TaxWorkspace embedded mode="lots" />
  {:else}
    <TaxWorkspace embedded mode="schedules" />
  {/if}
</div>
