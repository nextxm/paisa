<script lang="ts">
  import { runtime } from "$lib/api";
  import { generateLedgerText, type StagedTransaction } from "$lib/import_helpers";

  let {
    reviewLedgerOpen = $bindable(false),
    reviewLedgerContent = $bindable(""),
    groupByDate = $bindable(false),
    smartCommitting,
    stagedTransactions,
    includedStaged,
    baseAccount,
    flagForReview,
    onCommitLedger,
    templateSaveModalOpen = $bindable(false),
    saveTemplateAsName = $bindable(""),
    onSaveTemplate,
    saveToFileOpen = $bindable(false),
    destinationFile = $bindable(""),
    ledgerFiles,
    savingToFile,
    onSaveRenderedToFile
  }: {
    reviewLedgerOpen: boolean;
    reviewLedgerContent: string;
    groupByDate: boolean;
    smartCommitting: boolean;
    stagedTransactions: StagedTransaction[];
    includedStaged: Record<number, boolean>;
    baseAccount: string;
    flagForReview: boolean;
    onCommitLedger: () => Promise<void> | void;
    templateSaveModalOpen: boolean;
    saveTemplateAsName: string;
    onSaveTemplate: (name: string) => Promise<void> | void;
    saveToFileOpen: boolean;
    destinationFile: string;
    ledgerFiles: string[];
    savingToFile: boolean;
    onSaveRenderedToFile: () => Promise<void> | void;
  } = $props();
</script>

<!-- Review Generated Ledger Modal -->
{#if reviewLedgerOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Review &amp; Edit Generated Ledger Entries</span>
        <button
          type="button"
          onclick={() => (reviewLedgerOpen = false)}
          class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
        >
      </div>
      <div class="p-4 space-y-3">
        <div class="flex items-center justify-between">
          <span class="text-[var(--muted)]"
            >Edit generated postings before appending to your journal:</span
          >
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input
              type="checkbox"
              bind:checked={groupByDate}
              onchange={() => {
                const selected = stagedTransactions.filter((_, i) => includedStaged[i]);
                reviewLedgerContent = generateLedgerText(
                  selected,
                  baseAccount.trim(),
                  runtime.defaultCurrency || "INR",
                  groupByDate,
                  flagForReview
                );
              }}
            />
            <span>1 entry per date</span>
          </label>
        </div>
        <textarea
          bind:value={reviewLedgerContent}
          rows="16"
          spellcheck="false"
          class="w-full p-3 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] font-mono text-[11px] leading-relaxed outline-none"
        ></textarea>
      </div>
      <div class="px-4 py-3 border-t border-[var(--border)] flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (reviewLedgerOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={smartCommitting || !reviewLedgerContent.trim()}
          onclick={onCommitLedger}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
        >
          {smartCommitting ? "Committing…" : "Confirm & Append to Ledger"}
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Create Template Modal -->
{#if templateSaveModalOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-md rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl p-4 space-y-3 text-xs"
    >
      <div class="text-sm font-semibold">Save Template As</div>
      <input
        type="text"
        bind:value={saveTemplateAsName}
        placeholder="Template name…"
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
      />
      <div class="flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (templateSaveModalOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={!saveTemplateAsName.trim()}
          onclick={() => onSaveTemplate(saveTemplateAsName)}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
        >
          Save
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- Save Rendered Postings to File Modal -->
{#if saveToFileOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-md rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl p-4 space-y-3 text-xs"
    >
      <div class="text-sm font-semibold">Save Rendered Postings to Ledger File</div>
      <select
        bind:value={destinationFile}
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        {#each ledgerFiles as lf}
          <option value={lf}>{lf}</option>
        {/each}
      </select>
      <input
        type="text"
        bind:value={destinationFile}
        placeholder="Or enter relative ledger file path…"
        class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none font-mono"
      />
      <div class="flex justify-end gap-2">
        <button
          type="button"
          onclick={() => (saveToFileOpen = false)}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer">Cancel</button
        >
        <button
          type="button"
          disabled={savingToFile || !destinationFile.trim()}
          onclick={onSaveRenderedToFile}
          class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
        >
          {savingToFile ? "Saving…" : "Save"}
        </button>
      </div>
    </div>
  </div>
{/if}
