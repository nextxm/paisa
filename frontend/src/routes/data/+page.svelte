<script lang="ts">
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { appPath, featuresStore } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import { readTabParam, setTabParam, setViewParam } from "$lib/tab_url";
  import LedgerWorkspace from "$lib/components/LedgerWorkspace.svelte";
  import MarketDataWorkspace from "$lib/components/MarketDataWorkspace.svelte";

  type DataTab = "import" | "editor" | "health" | "prices";
  const dataTabs: readonly DataTab[] = ["import", "editor", "health", "prices"];

  let activeTab = $state<DataTab>(readTabParam($page.url, dataTabs, "import"));
  let importSubView = $state<"import" | "sheets">("import");
  let marketView = $derived<"prices" | "fx">(
    $page.url.searchParams.get("view") === "fx" ? "fx" : "prices"
  );

  function isDataTabEnabled(tab: DataTab): boolean {
    if (tab === "import") {
      return (
        isFeatureEnabled($featuresStore, "ledger", "import") ||
        isFeatureEnabled($featuresStore, "ledger", "sheets")
      );
    }
    if (tab === "editor") return isFeatureEnabled($featuresStore, "ledger", "editor");
    if (tab === "health") return isFeatureEnabled($featuresStore, "ledger", "health");
    if (tab === "prices") return isFeatureEnabled($featuresStore, "market_data", "prices");
    return true;
  }

  $effect(() => {
    const requested = readTabParam($page.url, dataTabs, "import");
    if (isDataTabEnabled(requested)) {
      activeTab = requested;
    } else {
      activeTab = dataTabs.find((t) => isDataTabEnabled(t)) ?? "import";
    }
    const viewParam = $page.url.searchParams.get("view");
    if (viewParam === "sheets" || viewParam === "import") {
      importSubView = viewParam;
    } else if (
      !isFeatureEnabled($featuresStore, "ledger", "import") &&
      isFeatureEnabled($featuresStore, "ledger", "sheets")
    ) {
      importSubView = "sheets";
    }
  });

  function selectTab(tab: DataTab) {
    activeTab = tab;
    setTabParam($page.url, tab, "import");
  }
  function selectImportSubView(view: "import" | "sheets") {
    importSubView = view;
    setViewParam($page.url, view, "import");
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
      Bank imports &amp; sheets, 3-pane journal editor, Doctor diagnostics, and market prices
    </p>
  </div>

  <!-- 4 Consolidated Tabs -->
  <div class="border-b border-[var(--border)] flex items-center gap-6 text-sm overflow-x-auto">
    {#if isFeatureEnabled($featuresStore, "ledger", "import") || isFeatureEnabled($featuresStore, "ledger", "sheets")}
      <button
        type="button"
        class="pb-2.5 border-b-2 whitespace-nowrap cursor-pointer {activeTab === 'import'
          ? 'border-[var(--accent)] font-semibold text-[var(--text)]'
          : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
        onclick={() => selectTab("import")}
      >
        Import &amp; Sheets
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
    <div class="flex items-center gap-2">
      <div
        class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
      >
        {#if isFeatureEnabled($featuresStore, "ledger", "import")}
          <button
            type="button"
            onclick={() => selectImportSubView("import")}
            class="px-3 py-1 rounded-md cursor-pointer {importSubView === 'import'
              ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
              : 'text-[var(--muted)]'}"
          >
            Import
          </button>
        {/if}
        {#if isFeatureEnabled($featuresStore, "ledger", "sheets")}
          <button
            type="button"
            onclick={() => selectImportSubView("sheets")}
            class="px-3 py-1 rounded-md cursor-pointer {importSubView === 'sheets'
              ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
              : 'text-[var(--muted)]'}"
          >
            Sheets
          </button>
        {/if}
      </div>
    </div>
    <LedgerWorkspace embedded forcedTab={importSubView} onOpenEditor={handleOpenEditor} />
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
