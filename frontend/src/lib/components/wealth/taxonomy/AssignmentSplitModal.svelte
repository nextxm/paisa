<script lang="ts">
  import { formatMoney } from "$lib/api";
  import {
    flattenCategoryOptions,
    validateSplitWeights,
    type EvaluatedCategory
  } from "$lib/taxonomy_helpers";
  import { X } from "lucide-svelte";

  let {
    open,
    account,
    commodity,
    marketAmount,
    categories,
    initialSplits,
    saving = false,
    onClose,
    onSave
  }: {
    open: boolean;
    account: string;
    commodity: string;
    marketAmount: number;
    categories: EvaluatedCategory[];
    initialSplits: Record<string, number>;
    saving?: boolean;
    onClose: () => void;
    onSave: (splits: Array<{ category_id: string; weight: number }>) => void;
  } = $props();

  let draftSplits = $state<Record<string, number>>({});
  let scope = $state<"holding" | "commodity">("holding");

  $effect(() => {
    if (open) {
      draftSplits = { ...initialSplits };
      scope = account ? "holding" : "commodity";
    }
  });

  let options = $derived(flattenCategoryOptions(categories));
  let validation = $derived(validateSplitWeights(draftSplits));

  function fillRemaining(catId: string) {
    const current = draftSplits[catId] || 0;
    const rem = Math.max(0, 100 - (validation.total - current));
    draftSplits = { ...draftSplits, [catId]: Math.round(rem * 100) / 100 };
  }

  function handleSave() {
    if (!validation.valid) return;
    const list = Object.entries(draftSplits)
      .filter(([, w]) => Number.isFinite(w) && w > 0)
      .map(([category_id, weight]) => ({ category_id, weight }));
    onSave(list);
  }
</script>

{#if open}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
  >
    <div
      class="w-full max-w-md rounded-xl border border-[var(--border)] bg-[var(--surface)] shadow-xl overflow-hidden"
    >
      <div class="flex items-center justify-between px-4 py-3 border-b border-[var(--border)]">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold text-[var(--text)]">Assign &amp; Split Holding</h3>
          <p class="text-xs text-[var(--muted)] truncate">
            {commodity} ({account}) · {formatMoney(marketAmount)}
          </p>
        </div>
        <button
          type="button"
          class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
          onclick={onClose}
          aria-label="Close"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-4 space-y-3 max-h-[60vh] overflow-y-auto text-xs">
        <div
          class="flex items-center justify-between px-3 py-2 rounded border border-[var(--border)] bg-[var(--bg)]"
        >
          <span class="text-[var(--muted)]">Total Assigned Weight</span>
          <span
            class="font-semibold tabular-nums {validation.status === 'exact'
              ? 'text-emerald-600 dark:text-emerald-400'
              : validation.status === 'over'
                ? 'text-rose-600 dark:text-rose-400'
                : 'text-amber-600 dark:text-amber-400'}"
          >
            {validation.total}%
          </span>
        </div>

        <div class="space-y-1.5">
          {#each options as opt (opt.id)}
            <div
              class="flex items-center justify-between gap-2 p-2 rounded border border-[var(--border)] bg-[var(--bg)]"
            >
              <div class="flex items-center gap-2 min-w-0" style="padding-left: {opt.depth * 14}px">
                <span
                  class="w-2.5 h-2.5 rounded-full shrink-0"
                  style="background-color: {opt.color}"
                ></span>
                <span class="truncate font-medium text-[var(--text)]">{opt.name}</span>
              </div>
              <div class="flex items-center gap-1.5 shrink-0">
                {#if validation.total < 100}
                  <button
                    type="button"
                    class="text-[11px] text-[var(--accent)] hover:underline cursor-pointer"
                    onclick={() => fillRemaining(opt.id)}
                  >
                    Fill
                  </button>
                {/if}
                <input
                  type="number"
                  min="0"
                  max="100"
                  step="1"
                  value={draftSplits[opt.id] ?? 0}
                  oninput={(e) => {
                    const val = Math.max(0, Math.min(100, Number(e.currentTarget.value) || 0));
                    draftSplits = { ...draftSplits, [opt.id]: val };
                  }}
                  class="w-16 px-2 py-1 rounded border border-[var(--border)] bg-[var(--surface)] text-right tabular-nums text-[var(--text)]"
                />
                <span class="text-[var(--muted)]">%</span>
              </div>
            </div>
          {/each}
        </div>
      </div>

      <div
        class="flex items-center justify-end gap-2 px-4 py-3 border-t border-[var(--border)] bg-[var(--bg)] text-xs"
      >
        <button
          type="button"
          class="px-3 py-1.5 rounded border border-[var(--border)] hover:bg-[var(--surface)] text-[var(--text)] cursor-pointer"
          onclick={onClose}
        >
          Cancel
        </button>
        <button
          type="button"
          disabled={!validation.valid || saving}
          class="px-3 py-1.5 rounded bg-[var(--accent)] text-white font-medium disabled:opacity-50 cursor-pointer"
          onclick={handleSave}
        >
          {saving ? "Saving..." : "Save Assignments"}
        </button>
      </div>
    </div>
  </div>
{/if}
