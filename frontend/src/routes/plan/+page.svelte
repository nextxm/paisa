<script lang="ts">
  import { page } from "$app/stores";
  import { onMount } from "svelte";
  import { featuresStore, getFullConfig, runtime } from "$lib/api";
  import { isFeatureEnabled, isModuleEnabled } from "$lib/features";
  import { readTabParam, setTabParam, setViewParam } from "$lib/tab_url";
  import FinancialReviewWorkspace from "$lib/components/FinancialReviewWorkspace.svelte";
  import PlanningWorkspace from "$lib/components/PlanningWorkspace.svelte";
  import TaxWorkspace from "$lib/components/TaxWorkspace.svelte";

  type PlanTab = "review" | "fire" | "tax_lots" | "schedules";
  type TaxJurisdiction = "IN" | "US" | "UK" | "AU";
  const planTabs: readonly PlanTab[] = ["review", "fire", "tax_lots", "schedules"];

  let activeTab = $state<PlanTab>(readTabParam($page.url, planTabs, "review"));
  let viewParam = $derived($page.url.searchParams.get("view") || "");
  let jurisdiction = $state<TaxJurisdiction>(
    runtime.defaultCurrency === "USD"
      ? "US"
      : runtime.defaultCurrency === "GBP"
        ? "UK"
        : runtime.defaultCurrency === "AUD"
          ? "AU"
          : "IN"
  );

  onMount(async () => {
    try {
      const cfg = await getFullConfig();
      const jur = String((cfg?.tax as { jurisdiction?: string } | undefined)?.jurisdiction || "")
        .trim()
        .toUpperCase();
      if (jur === "IN" || jur === "US" || jur === "UK" || jur === "AU") {
        jurisdiction = jur;
      }
    } catch {
      // keep inferred jurisdiction
    }
  });

  $effect(() => {
    const requested = readTabParam($page.url, planTabs, "review");
    if (requested === "schedules" && jurisdiction !== "IN") {
      activeTab = "tax_lots";
    } else {
      activeTab = requested;
    }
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
      {#if jurisdiction === "IN" && (isFeatureEnabled($featuresStore, "tax", "tax_planner") || isFeatureEnabled($featuresStore, "tax", "schedule_al") || isFeatureEnabled($featuresStore, "tax", "schedule_fa"))}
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
  {:else if activeTab === "tax_lots"}
    <TaxWorkspace
      embedded
      mode="lots"
      forcedSubView={viewParam === "harvest" ||
      viewParam === "capital_gains" ||
      viewParam === "lot_explorer"
        ? viewParam
        : "lot_explorer"}
      onJurisdictionChange={(j) => (jurisdiction = j)}
      onSubViewChange={(t) => setViewParam($page.url, t, "lot_explorer")}
    />
  {:else}
    <TaxWorkspace
      embedded
      mode="schedules"
      forcedSubView={viewParam === "schedule_al" ||
      viewParam === "schedule_fa" ||
      viewParam === "tax_planner"
        ? viewParam
        : "tax_planner"}
      onJurisdictionChange={(j) => (jurisdiction = j)}
      onSubViewChange={(t) => setViewParam($page.url, t, "tax_planner")}
    />
  {/if}
</div>
