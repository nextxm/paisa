<script lang="ts">
  import { ChevronDown, ChevronRight, Lock, Search } from "lucide-svelte";
  import {
    CORE_PILLAR_STATIC_MODULES,
    CORE_STATIC_MODULES,
    FEATURE_MODULES,
    getPillarFeatureGroups,
    isFeatureEnabled,
    isModuleEnabled,
    normalizeFeaturesForSave,
    type FeatureModuleId,
    type FeaturesConfig
  } from "$lib/features";
  import { uiLayout } from "$lib/ui_layout";

  let {
    features = {},
    readonly = false,
    onChange
  }: {
    features: FeaturesConfig;
    readonly?: boolean;
    onChange: (next: FeaturesConfig) => void;
  } = $props();

  let searchQuery = $state("");
  let expanded = $state<Record<string, boolean>>({
    cash_flow: true,
    planning: true,
    spend: true,
    plan: true
  });
  const pillarGroups = getPillarFeatureGroups();
  const activeCoreStaticModules = $derived(
    $uiLayout === "pillars" ? CORE_PILLAR_STATIC_MODULES : CORE_STATIC_MODULES
  );

  function cloneFeatures(src: FeaturesConfig): FeaturesConfig {
    return JSON.parse(JSON.stringify(src || {})) as FeaturesConfig;
  }

  function toggleModule(moduleId: FeatureModuleId) {
    if (readonly) return;
    const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
    if (!mod || mod.core) return;

    const next = cloneFeatures(features);
    const currentlyEnabled = isModuleEnabled(next, moduleId);
    const mc = next[moduleId] || {};
    if (currentlyEnabled) {
      mc.enabled = false;
    } else {
      delete mc.enabled;
    }
    next[moduleId] = mc;
    onChange(normalizeFeaturesForSave(next));
  }

  function toggleTab(moduleId: FeatureModuleId, tabId: string) {
    if (readonly) return;
    const mod = FEATURE_MODULES.find((m) => m.id === moduleId);
    const tab = mod?.tabs.find((t) => t.id === tabId);
    if (!mod || !tab || tab.core) return;
    if (!isModuleEnabled(features, moduleId)) return;

    const next = cloneFeatures(features);
    const mc = next[moduleId] || {};
    const tabs = { ...(mc.tabs || {}) };
    const currentlyEnabled = isFeatureEnabled(next, moduleId, tabId);
    if (currentlyEnabled) {
      if (tab.defaultDisabled) {
        delete tabs[tabId];
      } else {
        tabs[tabId] = false;
      }
    } else {
      if (tab.defaultDisabled) {
        tabs[tabId] = true;
      } else {
        delete tabs[tabId];
      }
    }
    mc.tabs = tabs;
    next[moduleId] = mc;
    onChange(normalizeFeaturesForSave(next));
  }

  function applyPreset(preset: "all" | "essential" | "no-india-tax") {
    if (readonly) return;
    if (preset === "all") {
      const next: FeaturesConfig = {};
      for (const mod of FEATURE_MODULES) {
        const optInTabs: Record<string, boolean> = {};
        for (const tab of mod.tabs) {
          if (tab.defaultDisabled) {
            optInTabs[tab.id] = true;
          }
        }
        if (Object.keys(optInTabs).length > 0) {
          next[mod.id] = { tabs: optInTabs };
        }
      }
      onChange(normalizeFeaturesForSave(next));
      return;
    }
    if (preset === "essential") {
      const next: FeaturesConfig = {
        planning: { enabled: false },
        tax: { enabled: false },
        ledger: { enabled: false },
        market_data: { enabled: false },
        cash_flow: {
          tabs: {
            statement: false,
            sankey: false,
            income: false,
            expenses: false,
            budget: false,
            recurring: false
          }
        },
        wealth: {
          tabs: {
            assets: false,
            investments: false,
            inv_timeline: false,
            allocation: false,
            portfolio: false,
            income: false
          }
        }
      };
      onChange(normalizeFeaturesForSave(next));
      return;
    }
    if (preset === "no-india-tax") {
      const next = cloneFeatures(features);
      const mc = next.tax || {};
      mc.tabs = { ...(mc.tabs || {}), schedule_al: false, schedule_fa: false };
      next.tax = mc;
      expanded = { ...expanded, tax: true };
      onChange(normalizeFeaturesForSave(next));
    }
  }

  const normalizedQuery = $derived(searchQuery.trim().toLowerCase());
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-2.5">
    <div class="relative flex-1 min-w-[200px]">
      <Search class="w-3.5 h-3.5 text-[var(--muted)] absolute left-3 top-1/2 -translate-y-1/2" />
      <input
        type="search"
        bind:value={searchQuery}
        placeholder="Filter modules or tabs (e.g. tax, sankey, budget)..."
        class="w-full pl-8 pr-3 py-1.5 text-xs rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] outline-none focus:border-[var(--accent)]"
      />
    </div>
    {#if !readonly}
      <div class="flex flex-wrap items-center gap-1.5 text-xs">
        <span class="text-[var(--muted)] mr-0.5">Presets:</span>
        <button
          type="button"
          onclick={() => applyPreset("all")}
          class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        >
          All On
        </button>
        <button
          type="button"
          onclick={() => applyPreset("essential")}
          class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        >
          Essential Only
        </button>
        <button
          type="button"
          onclick={() => applyPreset("no-india-tax")}
          class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        >
          Hide Schedule AL
        </button>
      </div>
    {/if}
  </div>

  <!-- Core Static Modules (always on) -->
  {#if !normalizedQuery || activeCoreStaticModules.some((m) => `${m.label} ${m.description}`
        .toLowerCase()
        .includes(normalizedQuery))}
    <div
      class="rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)]/30 px-3.5 py-2.5 flex flex-wrap items-center gap-2"
    >
      <span
        class="inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)] mr-1"
      >
        <Lock class="w-3 h-3" />
        Always On
      </span>
      {#each activeCoreStaticModules.filter((m) => !normalizedQuery || `${m.label} ${m.description}`
            .toLowerCase()
            .includes(normalizedQuery)) as coreMod}
        <span
          title={coreMod.description}
          class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md border border-[var(--border)]/80 bg-[var(--surface)] text-xs"
        >
          <span class="font-medium">{coreMod.label}</span>
          <span class="text-[10px] font-mono text-[var(--muted)]">{coreMod.route}</span>
        </span>
      {/each}
    </div>
  {/if}

  <!-- Two-level Configurable Modules -->
  <div class="space-y-2.5">
    {#if $uiLayout === "pillars"}
      {#each pillarGroups as group}
        {@const matchingItems = normalizedQuery
          ? group.items.filter((item) =>
              `${item.label ?? item.tab.label} ${item.tab.label} ${item.tab.description}`
                .toLowerCase()
                .includes(normalizedQuery)
            )
          : group.items}
        {@const groupMatches =
          !normalizedQuery ||
          `${group.label} ${group.description}`.toLowerCase().includes(normalizedQuery)}

        {#if groupMatches || matchingItems.length > 0}
          {@const enabledTabCount = group.items.filter((item) =>
            isFeatureEnabled(features, item.moduleId, item.tab.id)
          ).length}
          {@const moduleIds = group.sections
            .map((s) => s.moduleId)
            .filter((m): m is FeatureModuleId => Boolean(m))}
          {@const anySubModEnabled =
            moduleIds.length === 0 || moduleIds.some((m) => isModuleEnabled(features, m))}
          {@const isExpanded = normalizedQuery ? true : Boolean(expanded[group.id])}

          <div
            class="rounded-xl border border-[var(--border)] overflow-hidden {anySubModEnabled
              ? 'bg-[var(--surface)]'
              : 'bg-[var(--surface-elevated)]/40 opacity-80'}"
          >
            <div class="flex items-center justify-between gap-3 px-3.5 py-2.5">
              <button
                type="button"
                onclick={() => (expanded = { ...expanded, [group.id]: !isExpanded })}
                class="flex items-center gap-2.5 text-left min-w-0 flex-1 cursor-pointer"
              >
                {#if isExpanded}
                  <ChevronDown class="w-4 h-4 text-[var(--muted)] shrink-0" />
                {:else}
                  <ChevronRight class="w-4 h-4 text-[var(--muted)] shrink-0" />
                {/if}
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{group.label}</span>
                    <span class="text-xs font-mono text-[var(--muted)]">{group.route}</span>
                    {#if group.core}
                      <span
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] rounded border border-[var(--border)] text-[var(--muted)]"
                      >
                        <Lock class="w-2.5 h-2.5" />
                        Core
                      </span>
                    {/if}
                    <span
                      class="px-1.5 py-0.5 text-[11px] rounded border {!anySubModEnabled
                        ? 'text-[var(--muted)] border-[var(--border)]'
                        : enabledTabCount < group.items.length
                          ? 'text-[var(--warning)] border-[var(--warning)]/40'
                          : 'text-[var(--gain)] border-[var(--border)]'}"
                    >
                      {!anySubModEnabled
                        ? "All off"
                        : enabledTabCount === group.items.length
                          ? `${group.items.length} on`
                          : `${enabledTabCount}/${group.items.length} on`}
                    </span>
                  </div>
                  <p class="text-xs text-[var(--muted)] truncate">{group.description}</p>
                </div>
              </button>
            </div>

            {#if isExpanded}
              <div
                class="border-t border-[var(--border)] bg-[var(--surface-elevated)]/20 p-3 space-y-3"
              >
                {#each group.sections as section}
                  {@const sectionItems =
                    normalizedQuery && !groupMatches
                      ? section.items.filter((item) =>
                          `${item.label ?? item.tab.label} ${item.tab.label} ${item.tab.description}`
                            .toLowerCase()
                            .includes(normalizedQuery)
                        )
                      : section.items}
                  {#if sectionItems.length > 0}
                    {@const secModEnabled = section.moduleId
                      ? isModuleEnabled(features, section.moduleId)
                      : true}
                    <div class="space-y-2">
                      {#if group.sections.length > 1 || section.moduleId}
                        <div class="flex items-center justify-between gap-2 px-0.5">
                          <div class="min-w-0">
                            <span
                              class="text-[11px] font-semibold uppercase tracking-wider text-[var(--muted)]"
                            >
                              {section.label}
                            </span>
                            {#if section.description}
                              <span class="text-[11px] text-[var(--muted)] ml-2 hidden sm:inline">
                                · {section.description}
                              </span>
                            {/if}
                          </div>
                          {#if section.moduleId}
                            {@const secModId = section.moduleId}
                            <button
                              type="button"
                              role="switch"
                              aria-checked={secModEnabled}
                              aria-label="Toggle {section.label}"
                              disabled={readonly}
                              onclick={() => toggleModule(secModId)}
                              class="relative inline-flex h-4.5 w-8 shrink-0 items-center rounded-full transition-colors {secModEnabled
                                ? 'bg-[var(--accent)]'
                                : 'bg-[var(--border)]'} {readonly
                                ? 'opacity-45 cursor-not-allowed'
                                : 'cursor-pointer'}"
                            >
                              <span
                                class="inline-block h-3.5 w-3.5 rounded-full bg-[var(--surface)] shadow transition-transform {secModEnabled
                                  ? 'translate-x-4'
                                  : 'translate-x-0.5'}"
                              ></span>
                            </button>
                          {/if}
                        </div>
                      {/if}

                      <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
                        {#each sectionItems as item}
                          {@const tab = item.tab}
                          {@const displayLabel = item.label ?? tab.label}
                          {@const itemModEnabled = isModuleEnabled(features, item.moduleId)}
                          {@const tabEnabled = isFeatureEnabled(features, item.moduleId, tab.id)}
                          <div
                            class="flex items-center justify-between gap-3 rounded-lg border border-[var(--border)]/70 bg-[var(--surface)] px-3 py-2 {!itemModEnabled
                              ? 'opacity-50'
                              : ''}"
                          >
                            <div class="min-w-0">
                              <div class="flex items-center gap-1.5 flex-wrap">
                                <span class="text-xs font-medium">{displayLabel}</span>
                                {#if tab.core}
                                  <span
                                    class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] rounded border border-[var(--border)] text-[var(--muted)]"
                                  >
                                    <Lock class="w-2.5 h-2.5" />
                                    Core
                                  </span>
                                {/if}
                                {#if tab.alpha}
                                  <span
                                    class="inline-flex items-center px-1.5 py-0.5 text-[10px] font-medium rounded bg-[var(--warning)]/15 text-[var(--warning)]"
                                  >
                                    *Alpha
                                  </span>
                                {/if}
                              </div>
                              <div class="text-[11px] text-[var(--muted)] truncate">
                                {tab.description}
                              </div>
                            </div>

                            <button
                              type="button"
                              role="switch"
                              aria-checked={tabEnabled}
                              aria-label="Toggle {displayLabel}"
                              disabled={readonly || !itemModEnabled || Boolean(tab.core)}
                              onclick={() => toggleTab(item.moduleId, tab.id)}
                              class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors {tabEnabled
                                ? 'bg-[var(--accent)]'
                                : 'bg-[var(--border)]'} {readonly || !itemModEnabled || tab.core
                                ? 'opacity-45 cursor-not-allowed'
                                : 'cursor-pointer'}"
                            >
                              <span
                                class="inline-block h-4 w-4 rounded-full bg-[var(--surface)] shadow transition-transform {tabEnabled
                                  ? 'translate-x-4'
                                  : 'translate-x-0.5'}"
                              ></span>
                            </button>
                          </div>
                        {/each}
                      </div>
                    </div>
                  {/if}
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      {/each}
    {:else}
      {#each FEATURE_MODULES as mod}
        {@const matchingTabs = normalizedQuery
          ? mod.tabs.filter((t) =>
              `${t.label} ${t.description}`.toLowerCase().includes(normalizedQuery)
            )
          : mod.tabs}
        {@const modMatches =
          !normalizedQuery ||
          `${mod.label} ${mod.description}`.toLowerCase().includes(normalizedQuery)}

        {#if modMatches || matchingTabs.length > 0}
          {@const modEnabled = isModuleEnabled(features, mod.id)}
          {@const enabledTabCount = mod.tabs.filter((t) =>
            isFeatureEnabled(features, mod.id, t.id)
          ).length}
          {@const isExpanded = normalizedQuery ? true : Boolean(expanded[mod.id])}
          {@const tabsToShow = normalizedQuery && !modMatches ? matchingTabs : mod.tabs}

          <div
            class="rounded-xl border border-[var(--border)] overflow-hidden {modEnabled
              ? 'bg-[var(--surface)]'
              : 'bg-[var(--surface-elevated)]/40 opacity-80'}"
          >
            <div class="flex items-center justify-between gap-3 px-3.5 py-2.5">
              <button
                type="button"
                onclick={() => (expanded = { ...expanded, [mod.id]: !isExpanded })}
                class="flex items-center gap-2.5 text-left min-w-0 flex-1 cursor-pointer"
              >
                {#if isExpanded}
                  <ChevronDown class="w-4 h-4 text-[var(--muted)] shrink-0" />
                {:else}
                  <ChevronRight class="w-4 h-4 text-[var(--muted)] shrink-0" />
                {/if}
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-sm font-medium">{mod.label}</span>
                    <span class="text-xs font-mono text-[var(--muted)]">{mod.route}</span>
                    {#if mod.core}
                      <span
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] rounded border border-[var(--border)] text-[var(--muted)]"
                      >
                        <Lock class="w-2.5 h-2.5" />
                        Core
                      </span>
                    {/if}
                    <span
                      class="px-1.5 py-0.5 text-[11px] rounded border {!modEnabled
                        ? 'text-[var(--muted)] border-[var(--border)]'
                        : enabledTabCount < mod.tabs.length
                          ? 'text-[var(--warning)] border-[var(--warning)]/40'
                          : 'text-[var(--gain)] border-[var(--border)]'}"
                    >
                      {!modEnabled
                        ? "Module off"
                        : enabledTabCount === mod.tabs.length
                          ? `${mod.tabs.length} on`
                          : `${enabledTabCount}/${mod.tabs.length} on`}
                    </span>
                  </div>
                  <p class="text-xs text-[var(--muted)] truncate">{mod.description}</p>
                </div>
              </button>

              <button
                type="button"
                role="switch"
                aria-checked={modEnabled}
                aria-label="Toggle {mod.label}"
                disabled={readonly || Boolean(mod.core)}
                onclick={() => toggleModule(mod.id)}
                class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors {modEnabled
                  ? 'bg-[var(--accent)]'
                  : 'bg-[var(--border)]'} {readonly || mod.core
                  ? 'opacity-45 cursor-not-allowed'
                  : 'cursor-pointer'}"
              >
                <span
                  class="inline-block h-4 w-4 rounded-full bg-[var(--surface)] shadow transition-transform {modEnabled
                    ? 'translate-x-4'
                    : 'translate-x-0.5'}"
                ></span>
              </button>
            </div>

            {#if isExpanded}
              <div
                class="border-t border-[var(--border)] divide-y divide-[var(--border)]/60 bg-[var(--surface-elevated)]/20"
              >
                {#each tabsToShow as tab}
                  {@const tabEnabled = isFeatureEnabled(features, mod.id, tab.id)}
                  <div
                    class="flex items-center justify-between gap-3 pl-10 pr-3.5 py-2 {!modEnabled
                      ? 'opacity-50'
                      : ''}"
                  >
                    <div class="min-w-0">
                      <div class="flex items-center gap-2">
                        <span class="text-xs font-medium">{tab.label}</span>
                        {#if tab.core}
                          <span
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] rounded border border-[var(--border)] text-[var(--muted)]"
                          >
                            <Lock class="w-2.5 h-2.5" />
                            Core
                          </span>
                        {/if}
                        {#if tab.alpha}
                          <span
                            class="inline-flex items-center px-1.5 py-0.5 text-[10px] font-medium rounded bg-[var(--warning)]/15 text-[var(--warning)]"
                          >
                            *Alpha
                          </span>
                        {/if}
                      </div>
                      <div class="text-[11px] text-[var(--muted)]">{tab.description}</div>
                    </div>

                    <button
                      type="button"
                      role="switch"
                      aria-checked={tabEnabled}
                      aria-label="Toggle {tab.label}"
                      disabled={readonly || !modEnabled || Boolean(tab.core)}
                      onclick={() => toggleTab(mod.id, tab.id)}
                      class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors {tabEnabled
                        ? 'bg-[var(--accent)]'
                        : 'bg-[var(--border)]'} {readonly || !modEnabled || tab.core
                        ? 'opacity-45 cursor-not-allowed'
                        : 'cursor-pointer'}"
                    >
                      <span
                        class="inline-block h-4 w-4 rounded-full bg-[var(--surface)] shadow transition-transform {tabEnabled
                          ? 'translate-x-4'
                          : 'translate-x-0.5'}"
                      ></span>
                    </button>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      {/each}
    {/if}
  </div>
</div>
