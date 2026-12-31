<script lang="ts">
  import { apiDelete, apiGet, apiPatch, apiPost, apiPut, formatMoney } from "$lib/api";
  import {
    flattenCategoryOptions,
    slugifyCategoryId,
    toNum,
    type TaxonomyConfig,
    type TaxonomyEvaluation,
    type TaxonomyTemplateMeta
  } from "$lib/taxonomy_helpers";
  import AssignmentSplitModal from "./AssignmentSplitModal.svelte";
  import EditTaxonomyModal, { type EditableCategoryDraft } from "./EditTaxonomyModal.svelte";
  import TaxonomyCharts from "./TaxonomyCharts.svelte";
  import TaxonomyRebalancePanel from "./TaxonomyRebalancePanel.svelte";
  import TaxonomyTreeTable from "./TaxonomyTreeTable.svelte";
  import WithoutClassificationPanel from "./WithoutClassificationPanel.svelte";
  import { AlertTriangle, Pencil, Plus, Trash2, X } from "lucide-svelte";

  let {
    asOfDate,
    includeClosed,
    reportCurrency = ""
  }: {
    asOfDate: string;
    includeClosed: boolean;
    reportCurrency?: string;
  } = $props();

  let taxonomies = $state<TaxonomyConfig[]>([]);
  let templates = $state<TaxonomyTemplateMeta[]>([]);
  let activeTaxonomyId = $state<string>("");
  let evaluation = $state<TaxonomyEvaluation | null>(null);
  let loading = $state(false);
  let saving = $state(false);
  let errorMsg = $state<string | null>(null);

  let expandedIds = $state<Set<string>>(new Set());
  let selectedCategoryId = $state<string | null>(null);
  let subView = $state<"tree" | "charts" | "rebalance">("tree");

  // Modals
  let showNewTaxModal = $state(false);
  let showEditTaxModal = $state(false);
  let newTaxName = $state("");
  let newTaxTemplate = $state("asset_classes");
  let importAllocTargets = $state(false);

  let showAddCatModal = $state(false);
  let addCatParent = $state("");
  let addCatName = $state("");
  let addCatColor = $state("#3b82f6");
  let addCatTarget = $state<string | number | null>("");

  let splitModalOpen = $state(false);
  let splitAccount = $state("");
  let splitCommodity = $state("");
  let splitMarketAmount = $state(0);
  let splitInitial = $state<Record<string, number>>({});

  async function loadTaxonomies() {
    loading = true;
    errorMsg = null;
    try {
      const [taxRes, tplRes] = await Promise.all([
        apiGet<{ taxonomies: TaxonomyConfig[] }>("/api/taxonomies"),
        apiGet<{ templates: TaxonomyTemplateMeta[] }>("/api/taxonomies/templates", {
          background: true
        })
      ]);
      taxonomies = taxRes.taxonomies ?? [];
      templates = tplRes.templates ?? [];
      if (taxonomies.length > 0 && !taxonomies.some((t) => t.id === activeTaxonomyId)) {
        activeTaxonomyId = taxonomies[0].id;
      } else if (taxonomies.length === 0) {
        activeTaxonomyId = "";
        evaluation = null;
      }
      if (activeTaxonomyId) {
        await evaluateActive(true);
      }
    } catch (err: any) {
      errorMsg = err?.message || "Failed to load taxonomies";
    } finally {
      loading = false;
    }
  }

  async function evaluateActive(background = false) {
    if (!activeTaxonomyId) {
      evaluation = null;
      return;
    }
    try {
      const params = new URLSearchParams();
      if (asOfDate) params.set("as_of_date", asOfDate);
      if (includeClosed) params.set("include_closed", "true");
      if (reportCurrency) params.set("report_currency", reportCurrency);
      evaluation = await apiGet<TaxonomyEvaluation>(
        `/api/taxonomies/${encodeURIComponent(activeTaxonomyId)}/evaluate?${params.toString()}`,
        { background }
      );
    } catch (err: any) {
      errorMsg = err?.message || "Failed to evaluate taxonomy";
    }
  }

  let loadedKey = "";
  $effect(() => {
    const key = `${asOfDate}|${includeClosed}|${reportCurrency}`;
    if (key === loadedKey) return;
    loadedKey = key;
    void loadTaxonomies();
  });

  async function handleCreateTaxonomy() {
    saving = true;
    errorMsg = null;
    try {
      const payload = importAllocTargets
        ? {
            id: slugifyCategoryId(newTaxName) || "allocation_targets",
            name: newTaxName.trim() || "Imported Allocation Targets",
            import_allocation_targets: true
          }
        : {
            id: slugifyCategoryId(newTaxName) || undefined,
            name: newTaxName.trim(),
            template_key: newTaxTemplate
          };
      const res = await apiPost<{ taxonomy: TaxonomyConfig }>("/api/taxonomies", payload);
      showNewTaxModal = false;
      newTaxName = "";
      importAllocTargets = false;
      activeTaxonomyId = res.taxonomy.id;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to create taxonomy";
    } finally {
      saving = false;
    }
  }

  async function handleDeleteTaxonomy() {
    if (!activeTaxonomyId) return;
    saving = true;
    try {
      await apiDelete(`/api/taxonomies/${encodeURIComponent(activeTaxonomyId)}`);
      activeTaxonomyId = "";
      selectedCategoryId = null;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to delete taxonomy";
    } finally {
      saving = false;
    }
  }

  function openAddCategory(parentId = "") {
    addCatParent = parentId;
    addCatName = "";
    addCatColor = "#3b82f6";
    addCatTarget = "";
    showAddCatModal = true;
  }

  async function handleAddCategory() {
    if (!activeTaxonomyId || !addCatName.trim()) return;
    saving = true;
    errorMsg = null;
    try {
      const rawTarget = String(addCatTarget ?? "").trim();
      const targetNum = rawTarget === "" ? null : Number(rawTarget);
      await apiPost(`/api/taxonomies/${encodeURIComponent(activeTaxonomyId)}/categories`, {
        parent_id: addCatParent,
        id: slugifyCategoryId(addCatName) || `cat_${Date.now()}`,
        name: addCatName.trim(),
        color: addCatColor,
        target: targetNum
      });
      if (addCatParent) {
        expandedIds = new Set([...expandedIds, addCatParent]);
      }
      showAddCatModal = false;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to add category";
    } finally {
      saving = false;
    }
  }

  async function handleDeleteCategory(catId: string) {
    if (!activeTaxonomyId) return;
    saving = true;
    try {
      await apiDelete(
        `/api/taxonomies/${encodeURIComponent(activeTaxonomyId)}/categories/${encodeURIComponent(catId)}`
      );
      if (selectedCategoryId === catId) selectedCategoryId = null;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to delete category";
    } finally {
      saving = false;
    }
  }

  function openSplitModal(account: string, commodity: string, marketAmount: number) {
    splitAccount = account;
    splitCommodity = commodity;
    splitMarketAmount = marketAmount;
    const initial: Record<string, number> = {};
    if (evaluation) {
      function collect(cats: TaxonomyEvaluation["categories"]) {
        for (const c of cats) {
          for (const h of c.assigned_holdings ?? []) {
            if (h.account === account && h.commodity === commodity) {
              initial[c.id] = h.weight_pct;
            }
          }
          if (c.children) collect(c.children);
        }
      }
      collect(evaluation.categories);
    }
    splitInitial = initial;
    splitModalOpen = true;
  }

  async function handleSaveSplits(splits: Array<{ category_id: string; weight: number }>) {
    if (!activeTaxonomyId) return;
    saving = true;
    errorMsg = null;
    try {
      await apiPut(`/api/taxonomies/${encodeURIComponent(activeTaxonomyId)}/assignments`, {
        account: splitAccount,
        commodity: splitCommodity,
        splits
      });
      splitModalOpen = false;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to save assignments";
    } finally {
      saving = false;
    }
  }

  let flatCategoryOptions = $derived(
    evaluation ? flattenCategoryOptions(evaluation.categories) : []
  );
  let activeTaxonomy = $derived(taxonomies.find((t) => t.id === activeTaxonomyId) ?? null);

  async function handleSaveEditTaxonomy(payload: {
    name: string;
    description: string;
    categories: EditableCategoryDraft[];
  }) {
    if (!activeTaxonomy) return;
    saving = true;
    errorMsg = null;
    try {
      if (
        payload.name !== activeTaxonomy.name ||
        payload.description !== (activeTaxonomy.description ?? "")
      ) {
        await apiPatch(`/api/taxonomies/${encodeURIComponent(activeTaxonomy.id)}`, {
          name: payload.name,
          description: payload.description
        });
      }
      for (const cat of payload.categories) {
        const rawTarget = String(cat.targetStr ?? "").trim();
        const nextTarget = rawTarget === "" ? null : Number(rawTarget);
        const targetChanged = nextTarget !== cat.origTarget;
        if (cat.name.trim() !== cat.origName || cat.color !== cat.origColor || targetChanged) {
          await apiPatch(
            `/api/taxonomies/${encodeURIComponent(activeTaxonomy.id)}/categories/${encodeURIComponent(cat.id)}`,
            {
              name: cat.name.trim(),
              color: cat.color,
              target: nextTarget,
              clear_target: targetChanged && nextTarget === null
            }
          );
        }
      }
      showEditTaxModal = false;
      await loadTaxonomies();
    } catch (err: any) {
      errorMsg = err?.message || "Failed to update taxonomy";
    } finally {
      saving = false;
    }
  }
</script>

<div class="space-y-4">
  {#if errorMsg}
    <div
      class="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-600 dark:text-rose-400 flex items-center justify-between"
    >
      <span>{errorMsg}</span>
      <button type="button" class="cursor-pointer" onclick={() => (errorMsg = null)}>
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  {/if}

  <!-- Top Lens Selector & Actions -->
  <div
    class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3"
  >
    <div class="flex flex-wrap items-center gap-2 min-w-0">
      <label for="taxonomy-lens-select" class="text-xs font-medium text-[var(--muted)]">
        Taxonomy Lens
      </label>
      {#if taxonomies.length > 0}
        <select
          id="taxonomy-lens-select"
          bind:value={activeTaxonomyId}
          onchange={() => {
            selectedCategoryId = null;
            void evaluateActive();
          }}
          class="text-sm font-medium bg-[var(--bg)] text-[var(--text)] border border-[var(--border)] rounded-lg px-3 py-1.5"
        >
          {#each taxonomies as t (t.id)}
            <option value={t.id}>{t.name}</option>
          {/each}
        </select>
      {:else}
        <span class="text-xs text-[var(--muted)]">No taxonomies configured</span>
      {/if}
    </div>

    <div class="flex flex-wrap items-center gap-2">
      {#if activeTaxonomyId}
        <button
          type="button"
          class="inline-flex items-center gap-1 text-xs px-3 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--bg)] hover:bg-[var(--surface)] text-[var(--text)] font-medium cursor-pointer"
          onclick={() => openAddCategory("")}
        >
          <Plus class="w-3.5 h-3.5" />
          Add Category
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 text-xs px-3 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--bg)] hover:bg-[var(--surface)] text-[var(--text)] font-medium cursor-pointer"
          onclick={() => (showEditTaxModal = true)}
        >
          <Pencil class="w-3.5 h-3.5" />
          Edit Taxonomy
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--bg)] hover:text-rose-500 text-[var(--muted)] cursor-pointer"
          onclick={handleDeleteTaxonomy}
          title="Delete taxonomy"
        >
          <Trash2 class="w-3.5 h-3.5" />
        </button>
      {/if}
      <button
        type="button"
        class="inline-flex items-center gap-1 text-xs px-3 py-1.5 rounded-lg bg-[var(--accent)] text-white font-medium hover:opacity-90 cursor-pointer"
        onclick={() => (showNewTaxModal = true)}
      >
        <Plus class="w-3.5 h-3.5" />
        New Taxonomy
      </button>
    </div>
  </div>

  {#if loading && !evaluation}
    <div
      class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-8 text-center text-xs text-[var(--muted)]"
    >
      Evaluating taxonomy...
    </div>
  {:else if taxonomies.length === 0}
    <div
      class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-8 text-center space-y-3"
    >
      <h3 class="text-sm font-semibold text-[var(--text)]">Create Your First Taxonomy</h3>
      <p class="text-xs text-[var(--muted)] max-w-md mx-auto">
        Classify your portfolio across multiple lenses (Asset Classes, Regions, GICS Sectors) with
        split-weight assignments and target drift tracking.
      </p>
      <button
        type="button"
        class="inline-flex items-center gap-1 text-xs px-4 py-2 rounded-lg bg-[var(--accent)] text-white font-medium cursor-pointer"
        onclick={() => (showNewTaxModal = true)}
      >
        <Plus class="w-3.5 h-3.5" />
        Create from Template
      </button>
    </div>
  {:else if evaluation}
    {#if (evaluation.warnings?.length ?? 0) > 0}
      <div
        class="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300 space-y-1"
      >
        {#each evaluation.warnings as w, idx (idx)}
          <div class="flex items-center gap-2">
            <AlertTriangle class="w-3.5 h-3.5 shrink-0" />
            <span>{w.message}</span>
          </div>
        {/each}
      </div>
    {/if}

    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
      <div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3">
        <div class="text-[var(--muted)]">Total Portfolio</div>
        <div class="text-base font-semibold tabular-nums text-[var(--text)] mt-0.5">
          {formatMoney(toNum(evaluation.total_portfolio))}
        </div>
      </div>
      <div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3">
        <div class="text-[var(--muted)]">Classified</div>
        <div
          class="text-base font-semibold tabular-nums text-emerald-600 dark:text-emerald-400 mt-0.5"
        >
          {formatMoney(toNum(evaluation.classified_amount))}
        </div>
      </div>
      <div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3">
        <div class="text-[var(--muted)]">Without Classification</div>
        <div class="text-base font-semibold tabular-nums text-amber-600 dark:text-amber-400 mt-0.5">
          {formatMoney(toNum(evaluation.unclassified_amount))}
        </div>
      </div>
    </div>

    <div
      class="flex items-center justify-between gap-2 border-b border-[var(--border)] overflow-x-auto whitespace-nowrap"
    >
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="px-3.5 py-2 text-xs font-semibold border-b-2 transition cursor-pointer {subView ===
          'tree'
            ? 'border-[var(--accent)] text-[var(--accent)]'
            : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
          onclick={() => (subView = "tree")}
        >
          Tree &amp; Classification
        </button>
        <button
          type="button"
          class="px-3.5 py-2 text-xs font-semibold border-b-2 transition cursor-pointer {subView ===
          'charts'
            ? 'border-[var(--accent)] text-[var(--accent)]'
            : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
          onclick={() => (subView = "charts")}
        >
          Charts
        </button>
        <button
          type="button"
          class="px-3.5 py-2 text-xs font-semibold border-b-2 transition cursor-pointer {subView ===
          'rebalance'
            ? 'border-[var(--accent)] text-[var(--accent)]'
            : 'border-transparent text-[var(--muted)] hover:text-[var(--text)]'}"
          onclick={() => (subView = "rebalance")}
        >
          Rebalance &amp; Drift
        </button>
      </div>
      {#if (evaluation.unclassified?.length ?? 0) > 0}
        <span
          class="text-xs px-2.5 py-0.5 mb-1 rounded-full bg-amber-500/15 text-amber-600 dark:text-amber-400 font-medium"
        >
          {evaluation.unclassified.length} Unclassified
        </span>
      {:else}
        <span
          class="text-xs px-2.5 py-0.5 mb-1 rounded-full bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 font-medium"
        >
          100% Classified
        </span>
      {/if}
    </div>

    {#if subView === "tree"}
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <div class="lg:col-span-8 min-w-0">
          <TaxonomyTreeTable
            categories={evaluation.categories}
            bind:expandedIds
            bind:selectedCategoryId
            onAddChild={openAddCategory}
            onDeleteCategory={(id) => handleDeleteCategory(id)}
            onEditSplit={openSplitModal}
          />
        </div>
        <div class="lg:col-span-4 min-w-0">
          <WithoutClassificationPanel
            items={evaluation.unclassified ?? []}
            unclassifiedAmount={toNum(evaluation.unclassified_amount)}
            onAssign={openSplitModal}
          />
        </div>
      </div>
    {:else if subView === "charts"}
      <TaxonomyCharts {evaluation} />
    {:else}
      <TaxonomyRebalancePanel taxonomyId={activeTaxonomyId} {asOfDate} {includeClosed} />
    {/if}
  {/if}
</div>

<!-- Modal: New Taxonomy -->
{#if showNewTaxModal}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
  >
    <div
      class="w-full max-w-md rounded-xl border border-[var(--border)] bg-[var(--surface)] shadow-xl overflow-hidden text-xs"
    >
      <div class="flex items-center justify-between px-4 py-3 border-b border-[var(--border)]">
        <h3 class="text-sm font-semibold text-[var(--text)]">Create New Taxonomy</h3>
        <button
          type="button"
          class="cursor-pointer text-[var(--muted)]"
          onclick={() => (showNewTaxModal = false)}
        >
          <X class="w-4 h-4" />
        </button>
      </div>
      <div class="p-4 space-y-3">
        <div>
          <label for="new-tax-name" class="block font-medium mb-1 text-[var(--text)]">Name</label>
          <input
            id="new-tax-name"
            type="text"
            bind:value={newTaxName}
            placeholder="e.g. Asset Classes (leave blank for template default)"
            class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
          />
        </div>
        <label class="flex items-center gap-2 cursor-pointer">
          <input type="checkbox" bind:checked={importAllocTargets} class="accent-[var(--accent)]" />
          <span class="text-[var(--text)]"
            >Import from existing <code>allocation_targets</code></span
          >
        </label>
        {#if !importAllocTargets}
          <div class="space-y-1.5">
            <span class="block font-medium text-[var(--text)]">Template</span>
            {#each templates as tpl (tpl.key)}
              <label
                class="flex items-start gap-2 p-2 rounded border border-[var(--border)] bg-[var(--bg)] cursor-pointer"
              >
                <input
                  type="radio"
                  name="tax-tpl"
                  value={tpl.key}
                  bind:group={newTaxTemplate}
                  class="mt-0.5 accent-[var(--accent)]"
                />
                <div>
                  <div class="font-medium text-[var(--text)]">{tpl.name}</div>
                  <div class="text-[var(--muted)]">{tpl.description}</div>
                </div>
              </label>
            {/each}
          </div>
        {/if}
      </div>
      <div class="flex justify-end gap-2 px-4 py-3 border-t border-[var(--border)] bg-[var(--bg)]">
        <button
          type="button"
          class="px-3 py-1.5 rounded border border-[var(--border)] cursor-pointer"
          onclick={() => (showNewTaxModal = false)}
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={saving}
          class="px-3 py-1.5 rounded bg-[var(--accent)] text-white font-medium disabled:opacity-50 cursor-pointer"
          onclick={handleCreateTaxonomy}
        >
          {saving ? "Creating..." : "Create"}
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Modal: Add Category -->
{#if showAddCatModal}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
  >
    <div
      class="w-full max-w-sm rounded-xl border border-[var(--border)] bg-[var(--surface)] shadow-xl overflow-hidden text-xs"
    >
      <div class="flex items-center justify-between px-4 py-3 border-b border-[var(--border)]">
        <h3 class="text-sm font-semibold text-[var(--text)]">Add Category</h3>
        <button
          type="button"
          class="cursor-pointer text-[var(--muted)]"
          onclick={() => (showAddCatModal = false)}
        >
          <X class="w-4 h-4" />
        </button>
      </div>
      <div class="p-4 space-y-3">
        <div>
          <label for="cat-parent" class="block font-medium mb-1 text-[var(--text)]"
            >Parent Category</label
          >
          <select
            id="cat-parent"
            bind:value={addCatParent}
            class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
          >
            <option value="">(Top-level category)</option>
            {#each flatCategoryOptions as opt (opt.id)}
              <option value={opt.id}>{"— ".repeat(opt.depth)}{opt.name}</option>
            {/each}
          </select>
        </div>
        <div>
          <label for="cat-name" class="block font-medium mb-1 text-[var(--text)]"
            >Category Name</label
          >
          <input
            id="cat-name"
            type="text"
            bind:value={addCatName}
            placeholder="e.g. Small Cap"
            class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
          />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="cat-color" class="block font-medium mb-1 text-[var(--text)]">Color</label>
            <input
              id="cat-color"
              type="color"
              bind:value={addCatColor}
              class="w-full h-8 rounded border border-[var(--border)] bg-[var(--bg)] cursor-pointer"
            />
          </div>
          <div>
            <label for="cat-target" class="block font-medium mb-1 text-[var(--text)]"
              >Target %</label
            >
            <input
              id="cat-target"
              type="number"
              min="0"
              max="100"
              bind:value={addCatTarget}
              placeholder="Optional"
              class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)] tabular-nums"
            />
          </div>
        </div>
      </div>
      <div class="flex justify-end gap-2 px-4 py-3 border-t border-[var(--border)] bg-[var(--bg)]">
        <button
          type="button"
          class="px-3 py-1.5 rounded border border-[var(--border)] cursor-pointer"
          onclick={() => (showAddCatModal = false)}
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={saving || !addCatName.trim()}
          class="px-3 py-1.5 rounded bg-[var(--accent)] text-white font-medium disabled:opacity-50 cursor-pointer"
          onclick={handleAddCategory}
        >
          {saving ? "Adding..." : "Add Category"}
        </button>
      </div>
    </div>
  </div>
{/if}

<AssignmentSplitModal
  open={splitModalOpen}
  account={splitAccount}
  commodity={splitCommodity}
  marketAmount={splitMarketAmount}
  categories={evaluation?.categories ?? []}
  initialSplits={splitInitial}
  {saving}
  onClose={() => (splitModalOpen = false)}
  onSave={handleSaveSplits}
/>

<EditTaxonomyModal
  open={showEditTaxModal}
  taxonomy={activeTaxonomy}
  {saving}
  onClose={() => (showEditTaxModal = false)}
  onSave={handleSaveEditTaxonomy}
/>
