<script lang="ts">
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { appPath, featuresStore } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import { readTabParam, setTabParam, setViewParam } from "$lib/tab_url";
  import LedgerWorkspace from "$lib/components/LedgerWorkspace.svelte";
  import MarketDataWorkspace from "$lib/components/MarketDataWorkspace.svelte";

  type DataTab = "import" | "sheets" | "editor" | "health" | "prices";
  const dataTabs: readonly DataTab[] = ["import", "sheets", "editor", "health", "prices"];

  let activeTab = $state<DataTab>(readTabParam($page.url, dataTabs, "import"));
  let marketView = $derived<"prices" | "fx">(
    $page.url.searchParams.get("view") === "fx" ? "fx" : "prices"
  );

  function isDataTabEnabled(tab: DataTab): boolean {
    if (tab === "import") return isFeatureEnabled($featuresStore, "ledger", "import");
    if (tab === "sheets") return isFeatureEnabled($featuresStore, "ledger", "sheets");
    if (tab === "editor") return isFeatureEnabled($featuresStore, "ledger", "editor");
    if (tab === "health") return isFeatureEnabled($featuresStore, "ledger", "health");
    if (tab === "prices") {
      return (
        isFeatureEnabled($featuresStore, "market_data", "prices") ||
        isFeatureEnabled($featuresStore, "market_data", "fx")
      );
    }
    return true;
  }

  $effect(() => {
    const rawTab = $page.url.searchParams.get("tab") || "";
    const rawView = $page.url.searchParams.get("view") || "";
    if (rawTab === "import" && rawView === "sheets") {
      void goto(appPath("/data?tab=sheets"), {
        replaceState: true,
        noScroll: true,
        keepFocus: true
      });
      return;
    }

    const requested = readTabParam($page.url, dataTabs, "import");
    if (isDataTabEnabled(requested)) {
      activeTab = requested;
    } else {
      activeTab = dataTabs.find((t) => isDataTabEnabled(t)) ?? "import";
    }
  });

  function selectTab(tab: DataTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "import");
  }

  function handleOpenEditor(fileName: string, lineNumber: number) {
    activeTab = "editor";
    const params = new URLSearchParams();
    params.set("tab", "editor");
    if (fileName) params.set("file", fileName);
    if (lineNumber > 0) params.set("line", String(lineNumber));
    void goto(appPath(`/data?${params.toString()}`), { noScroll: true, keepFocus: true });
  }
</script>

<div class="space-y-5">
  <div>
    <h1 class="text-xl font-semibold tracking-tight">Data &amp; Ledger</h1>
    <p class="text-xs text-[var(--muted)] mt-0.5">
      Bank imports, query sheets, 3-pane journal editor, Doctor diagnostics, and market prices
    </p>
  </div>

  <!-- 5 Focused Tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
    {#if isFeatureEnabled($featuresStore, "ledger", "import")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'import'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("import")}
      >
        Import
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "ledger", "sheets")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'sheets'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("sheets")}
      >
        Sheets
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "ledger", "editor")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'editor'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("editor")}
      >
        Journal Editor
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "ledger", "health")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'health'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("health")}
      >
        Data Health
      </button>
    {/if}
    {#if isFeatureEnabled($featuresStore, "market_data", "prices") || isFeatureEnabled($featuresStore, "market_data", "fx")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'prices'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("prices")}
      >
        Market Prices
      </button>
    {/if}
  </div>

  {#if activeTab === "import"}
    <LedgerWorkspace embedded forcedTab="import" onOpenEditor={handleOpenEditor} />
  {:else if activeTab === "sheets"}
    <LedgerWorkspace embedded forcedTab="sheets" onOpenEditor={handleOpenEditor} />
  {:else if activeTab === "editor"}
    <LedgerWorkspace embedded forcedTab="editor" onOpenEditor={handleOpenEditor} />
  {:else if activeTab === "health"}
    <LedgerWorkspace embedded forcedTab="health" onOpenEditor={handleOpenEditor} />
  {:else}
    <MarketDataWorkspace
      embedded
      forcedTab={marketView}
      onTabChange={(t) => setViewParam($page.url, t, "prices")}
    />
  {/if}
</div>
