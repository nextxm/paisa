<script lang="ts">
  import { formatMoney } from "$lib/api";
  import {
    formatDriftBadge,
    toNum,
    type EvaluatedCategory,
    type TaxonomyAssignedHolding
  } from "$lib/taxonomy_helpers";
  import { ChevronDown, ChevronRight, Plus, Trash2 } from "lucide-svelte";

  let {
    categories,
    expandedIds = $bindable<Set<string>>(new Set()),
    selectedCategoryId = $bindable<string | null>(null),
    onAddChild,
    onDeleteCategory,
    onEditSplit
  }: {
    categories: EvaluatedCategory[];
    expandedIds: Set<string>;
    selectedCategoryId: string | null;
    onAddChild: (parentId: string) => void;
    onDeleteCategory: (catId: string, name: string) => void;
    onEditSplit: (account: string, commodity: string, marketAmount: number) => void;
  } = $props();

  interface FlatRow {
    node: EvaluatedCategory;
    depth: number;
  }

  let flatRows = $derived.by(() => {
    const rows: FlatRow[] = [];
    function walk(list: EvaluatedCategory[], depth: number) {
      for (const node of list) {
        rows.push({ node, depth });
        if (node.children && node.children.length > 0 && expandedIds.has(node.id)) {
          walk(node.children, depth + 1);
        }
      }
    }
    walk(categories, 0);
    return rows;
  });

  let selectedCategory = $derived.by(() => {
    if (!selectedCategoryId) return null;
    function find(list: EvaluatedCategory[]): EvaluatedCategory | null {
      for (const c of list) {
        if (c.id === selectedCategoryId) return c;
        if (c.children) {
          const hit = find(c.children);
          if (hit) return hit;
        }
      }
      return null;
    }
    return find(categories);
  });

  function toggleExpand(id: string) {
    const next = new Set(expandedIds);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    expandedIds = next;
  }

  function expandAll() {
    const next = new Set<string>();
    function collect(list: EvaluatedCategory[]) {
      for (const c of list) {
        if (c.children && c.children.length > 0) {
          next.add(c.id);
          collect(c.children);
        }
      }
    }
    collect(categories);
    expandedIds = next;
  }

  function collapseAll() {
    expandedIds = new Set();
  }

  function driftClasses(tone: "success" | "warning" | "info"): string {
    if (tone === "success") return "text-emerald-600 dark:text-emerald-400";
    if (tone === "warning") return "text-amber-600 dark:text-amber-400";
    return "text-sky-600 dark:text-sky-400";
  }
</script>

<div class="rounded-xl border border-[var(--border)] bg-[var(--surface)] overflow-hidden min-w-0">
  <div
    class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-b border-[var(--border)]"
  >
    <div>
      <h3 class="text-sm font-semibold text-[var(--text)]">Category Hierarchy</h3>
      <p class="text-xs text-[var(--muted)]">
        Click a category row to inspect assigned holdings and split weights
      </p>
    </div>
    <div class="flex items-center gap-2 text-xs">
      <button
        type="button"
        class="px-2.5 py-1 rounded border border-[var(--border)] hover:bg-[var(--bg)] text-[var(--muted)] cursor-pointer"
        onclick={expandAll}
      >
        Expand All
      </button>
      <button
        type="button"
        class="px-2.5 py-1 rounded border border-[var(--border)] hover:bg-[var(--bg)] text-[var(--muted)] cursor-pointer"
        onclick={collapseAll}
      >
        Collapse
      </button>
    </div>
  </div>

  {#if flatRows.length === 0}
    <div class="p-8 text-center text-xs text-[var(--muted)]">
      No categories yet. Click <strong>+ Add Category</strong> to start building this taxonomy.
    </div>
  {:else}
    <div class="overflow-x-auto">
      <table class="w-full text-left border-collapse text-xs">
        <thead>
          <tr class="border-b border-[var(--border)] text-[var(--muted)] bg-[var(--bg)]">
            <th class="py-2.5 px-3 font-medium">Category</th>
            <th class="py-2.5 px-3 font-medium text-right">Actual Value</th>
            <th class="py-2.5 px-3 font-medium text-right">Actual %</th>
            <th class="py-2.5 px-3 font-medium text-right">Target %</th>
            <th class="py-2.5 px-3 font-medium text-right">Drift</th>
            <th class="py-2.5 px-3 font-medium text-right">Actions</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[var(--border)]">
          {#each flatRows as { node, depth } (node.id)}
            {@const hasKids = (node.children?.length ?? 0) > 0}
            {@const isExp = expandedIds.has(node.id)}
            {@const drift = formatDriftBadge(node.drift_pct)}
            {@const isSelected = selectedCategoryId === node.id}
            <tr
              class="cursor-pointer transition-colors hover:bg-[var(--bg)]/70 {isSelected
                ? 'bg-[var(--bg)]'
                : ''}"
              onclick={() => (selectedCategoryId = isSelected ? null : node.id)}
            >
              <td class="py-2.5 px-3">
                <div class="flex items-center gap-2" style="padding-left: {depth * 18}px">
                  {#if hasKids}
                    <button
                      type="button"
                      class="w-4 h-4 flex items-center justify-center rounded hover:bg-[var(--border)] text-[var(--muted)] cursor-pointer"
                      onclick={(e) => {
                        e.stopPropagation();
                        toggleExpand(node.id);
                      }}
                      aria-label={isExp ? "Collapse category" : "Expand category"}
                    >
                      {#if isExp}
                        <ChevronDown class="w-3.5 h-3.5" />
                      {:else}
                        <ChevronRight class="w-3.5 h-3.5" />
                      {/if}
                    </button>
                  {:else}
                    <span class="w-4 inline-block shrink-0"></span>
                  {/if}
                  <span
                    class="w-2.5 h-2.5 rounded-full shrink-0"
                    style="background-color: {node.color || '#64748b'}"
                  ></span>
                  <span class="font-medium text-[var(--text)]">{node.name}</span>
                  {#if hasKids}
                    <span class="text-[var(--muted)]">({node.children?.length})</span>
                  {/if}
                </div>
              </td>
              <td class="py-2.5 px-3 text-right tabular-nums font-medium text-[var(--text)]">
                {formatMoney(toNum(node.total_amount))}
              </td>
              <td class="py-2.5 px-3 text-right tabular-nums text-[var(--text)]">
                {node.actual_pct_total.toFixed(1)}%
              </td>
              <td class="py-2.5 px-3 text-right tabular-nums text-[var(--muted)]">
                {node.target_pct != null || node.effective_target_pct > 0
                  ? `${node.effective_target_pct.toFixed(1)}%`
                  : "—"}
              </td>
              <td
                class="py-2.5 px-3 text-right tabular-nums font-medium {driftClasses(drift.tone)}"
              >
                {node.target_pct != null || node.effective_target_pct > 0 ? drift.label : "—"}
              </td>
              <td class="py-2.5 px-3 text-right">
                <div class="inline-flex items-center gap-2">
                  <button
                    type="button"
                    class="inline-flex items-center gap-0.5 text-[var(--accent)] hover:underline cursor-pointer"
                    onclick={(e) => {
                      e.stopPropagation();
                      onAddChild(node.id);
                    }}
                    title="Add child category"
                  >
                    <Plus class="w-3 h-3" />
                    Child
                  </button>
                  <button
                    type="button"
                    class="text-[var(--muted)] hover:text-rose-500 cursor-pointer"
                    onclick={(e) => {
                      e.stopPropagation();
                      onDeleteCategory(node.id, node.name);
                    }}
                    title="Delete category"
                    aria-label="Delete category"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#if selectedCategory}
    {@const holdings = selectedCategory.assigned_holdings ?? []}
    <div class="border-t border-[var(--border)] bg-[var(--bg)] px-4 py-3 space-y-2">
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2 text-xs">
          <span
            class="w-2.5 h-2.5 rounded-full inline-block"
            style="background-color: {selectedCategory.color || '#64748b'}"
          ></span>
          <span class="font-semibold text-[var(--text)]">
            {selectedCategory.name} — Direct Assignments ({holdings.length})
          </span>
        </div>
        <button
          type="button"
          class="text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
          onclick={() => (selectedCategoryId = null)}
        >
          Close
        </button>
      </div>
      {#if holdings.length === 0}
        <p class="text-xs text-[var(--muted)]">
          No direct holdings assigned (value rolled up from child categories).
        </p>
      {:else}
        <div class="space-y-1.5 text-xs">
          {#each holdings as item (`${item.account}:${item.commodity}`)}
            <div
              class="flex items-center justify-between gap-2 py-1.5 px-2.5 rounded border border-[var(--border)] bg-[var(--surface)]"
            >
              <div class="min-w-0 truncate">
                <span class="font-medium text-[var(--text)]">{item.commodity}</span>
                <span class="text-[var(--muted)] ml-1.5">{item.account}</span>
              </div>
              <div class="flex items-center gap-3 shrink-0 tabular-nums">
                <span class="px-1.5 py-0.5 rounded bg-[var(--bg)] border border-[var(--border)]">
                  {item.weight_pct.toFixed(0)}%
                </span>
                <span class="font-medium text-[var(--text)]">
                  {formatMoney(toNum(item.allocated_amount))}
                </span>
                <button
                  type="button"
                  class="text-[var(--accent)] hover:underline cursor-pointer"
                  onclick={() =>
                    onEditSplit(item.account, item.commodity, toNum(item.market_amount))}
                >
                  Split
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>
