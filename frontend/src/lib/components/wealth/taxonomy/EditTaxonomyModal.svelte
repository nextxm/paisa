<script lang="ts">
  import type { TaxonomyCategoryConfig, TaxonomyConfig } from "$lib/taxonomy_helpers";
  import { X } from "lucide-svelte";

  export interface EditableCategoryDraft {
    id: string;
    parentId: string | null;
    name: string;
    color: string;
    targetStr: string | number | null;
    depth: number;
    isRoot: boolean;
    hasChildren: boolean;
    origName: string;
    origColor: string;
    origTarget: number | null;
  }

  let {
    open,
    taxonomy,
    saving = false,
    onClose,
    onSave
  }: {
    open: boolean;
    taxonomy: TaxonomyConfig | null;
    saving?: boolean;
    onClose: () => void;
    onSave: (payload: {
      name: string;
      description: string;
      categories: EditableCategoryDraft[];
    }) => void;
  } = $props();

  let draftName = $state("");
  let draftDesc = $state("");
  let draftCats = $state<EditableCategoryDraft[]>([]);

  $effect(() => {
    if (open && taxonomy) {
      draftName = taxonomy.name;
      draftDesc = taxonomy.description ?? "";
      const list: EditableCategoryDraft[] = [];
      function walk(
        cats: TaxonomyCategoryConfig[] | undefined,
        depth: number,
        parentId: string | null
      ) {
        for (const c of cats ?? []) {
          const origTarget = c.target ?? null;
          const hasChildren = (c.children?.length ?? 0) > 0;
          list.push({
            id: c.id,
            parentId,
            name: c.name,
            color: c.color || "#64748b",
            targetStr: origTarget !== null ? String(origTarget) : "",
            depth,
            isRoot: depth === 0,
            hasChildren,
            origName: c.name,
            origColor: c.color || "#64748b",
            origTarget
          });
          if (hasChildren) walk(c.children, depth + 1, c.id);
        }
      }
      walk(taxonomy.categories, 0, null);
      draftCats = list;
    }
  });

  let rootTargetSum = $derived.by(() => {
    let sum = 0;
    let hasAny = false;
    for (const c of draftCats) {
      if (!c.isRoot) continue;
      const raw = String(c.targetStr ?? "").trim();
      if (raw !== "") {
        hasAny = true;
        const n = Number(raw);
        if (Number.isFinite(n)) sum += n;
      }
    }
    return { sum: Math.round(sum * 100) / 100, hasAny };
  });

  let childSumByParent = $derived.by(() => {
    const map: Record<string, { sum: number; hasAny: boolean }> = {};
    for (const c of draftCats) {
      if (!c.parentId) continue;
      if (!map[c.parentId]) map[c.parentId] = { sum: 0, hasAny: false };
      const raw = String(c.targetStr ?? "").trim();
      if (raw !== "") {
        map[c.parentId].hasAny = true;
        const n = Number(raw);
        if (Number.isFinite(n)) map[c.parentId].sum += n;
      }
    }
    for (const k of Object.keys(map)) {
      map[k].sum = Math.round(map[k].sum * 100) / 100;
    }
    return map;
  });

  function handleSave() {
    if (!draftName.trim()) return;
    onSave({
      name: draftName.trim(),
      description: draftDesc.trim(),
      categories: draftCats
    });
  }
</script>

{#if open && taxonomy}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
  >
    <div
      class="w-full max-w-lg rounded-xl border border-[var(--border)] bg-[var(--surface)] shadow-xl overflow-hidden text-xs"
    >
      <div class="flex items-center justify-between px-4 py-3 border-b border-[var(--border)]">
        <h3 class="text-sm font-semibold text-[var(--text)]">Edit Taxonomy</h3>
        <button
          type="button"
          class="cursor-pointer text-[var(--muted)] hover:text-[var(--text)]"
          onclick={onClose}
          aria-label="Close"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-4 space-y-4 max-h-[68vh] overflow-y-auto">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label for="edit-tax-name" class="block font-medium mb-1 text-[var(--text)]">
              Taxonomy Name
            </label>
            <input
              id="edit-tax-name"
              type="text"
              bind:value={draftName}
              class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
            />
          </div>
          <div>
            <label for="edit-tax-desc" class="block font-medium mb-1 text-[var(--text)]">
              Description
            </label>
            <input
              id="edit-tax-desc"
              type="text"
              bind:value={draftDesc}
              placeholder="Optional description"
              class="w-full px-2.5 py-1.5 rounded border border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
            />
          </div>
        </div>

        <div class="space-y-2">
          <div class="flex items-center justify-between">
            <span class="font-medium text-[var(--text)]">
              Category Targets (% of portfolio; children sum to parent %)
            </span>
            {#if rootTargetSum.hasAny}
              <span
                class="tabular-nums font-medium {Math.abs(rootTargetSum.sum - 100) <= 0.1
                  ? 'text-emerald-600 dark:text-emerald-400'
                  : 'text-amber-600 dark:text-amber-400'}"
              >
                Top-level sum: {rootTargetSum.sum}%
              </span>
            {/if}
          </div>

          {#if draftCats.length === 0}
            <p class="text-[var(--muted)] py-3 text-center">No categories in this taxonomy yet.</p>
          {:else}
            <div class="space-y-1.5">
              {#each draftCats as cat (cat.id)}
                <div
                  class="flex items-center justify-between gap-2 p-2 rounded border border-[var(--border)] bg-[var(--bg)]"
                >
                  <div
                    class="flex items-center gap-2 min-w-0 flex-1"
                    style="padding-left: {cat.depth * 14}px"
                  >
                    <input
                      type="color"
                      bind:value={cat.color}
                      class="w-6 h-6 rounded border border-[var(--border)] bg-[var(--surface)] cursor-pointer shrink-0"
                      aria-label="Category color"
                    />
                    <input
                      type="text"
                      bind:value={cat.name}
                      class="w-full min-w-0 px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface)] text-[var(--text)]"
                    />
                  </div>
                  <div class="flex items-center gap-1.5 shrink-0">
                    {#if cat.hasChildren && childSumByParent[cat.id]?.hasAny}
                      {@const cSum = childSumByParent[cat.id].sum}
                      {@const pRaw = String(cat.targetStr ?? "").trim()}
                      {@const pVal = pRaw === "" ? null : Number(pRaw)}
                      {@const matches = pVal !== null && Math.abs(cSum - pVal) <= 0.1}
                      <span
                        class="text-[11px] tabular-nums px-1.5 py-0.5 rounded {matches
                          ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                          : 'bg-amber-500/15 text-amber-600 dark:text-amber-400'}"
                        title="Sum of child category targets"
                      >
                        Children: {cSum}%
                      </span>
                    {/if}
                    <input
                      type="number"
                      min="0"
                      max="100"
                      step="0.5"
                      bind:value={cat.targetStr}
                      placeholder="—"
                      class="w-16 px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface)] text-right tabular-nums text-[var(--text)]"
                    />
                    <span class="text-[var(--muted)]">%</span>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <div class="flex justify-end gap-2 px-4 py-3 border-t border-[var(--border)] bg-[var(--bg)]">
        <button
          type="button"
          class="px-3 py-1.5 rounded border border-[var(--border)] cursor-pointer"
          onclick={onClose}
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={saving || !draftName.trim()}
          class="px-3 py-1.5 rounded bg-[var(--accent)] text-white font-medium disabled:opacity-50 cursor-pointer"
          onclick={handleSave}
        >
          {saving ? "Saving..." : "Save Changes"}
        </button>
      </div>
    </div>
  </div>
{/if}
