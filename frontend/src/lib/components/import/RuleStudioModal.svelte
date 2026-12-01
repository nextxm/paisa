<script lang="ts">
  import type { ImportRule, StagedTransaction } from "$lib/import_helpers";

  let {
    open = $bindable(false),
    ruleTab = $bindable<"list" | "edit">("list"),
    rules,
    rulesLoading,
    editingRule = $bindable(),
    rawRuleTags = $bindable(),
    stagedTransactions,
    ruleDryRun,
    onDeleteRule,
    onSaveRule
  }: {
    open: boolean;
    ruleTab: "list" | "edit";
    rules: ImportRule[];
    rulesLoading: boolean;
    editingRule: ImportRule;
    rawRuleTags: string;
    stagedTransactions: StagedTransaction[];
    ruleDryRun: { matchCount: number; overlappingRuleNames: string[] };
    onDeleteRule: (id?: number) => Promise<void> | void;
    onSaveRule: () => Promise<void> | void;
  } = $props();
</script>

{#if open}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-2xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Rule Studio</span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={() => (ruleTab = "list")}
            class="px-2.5 py-1 rounded {ruleTab === 'list'
              ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
              : 'border border-[var(--border)]'} cursor-pointer"
          >
            Rules ({rules.length})
          </button>
          <button
            type="button"
            onclick={() => {
              editingRule = {
                name: "",
                priority: 100,
                enabled: true,
                payee_pattern: "",
                payee_match_type: "contains",
                memo_pattern: "",
                memo_match_type: "contains",
                tx_type: "any",
                target_account: "Expenses:Misc",
                tags: [],
                flag_for_review: false
              };
              rawRuleTags = "";
              ruleTab = "edit";
            }}
            class="px-2.5 py-1 rounded {ruleTab === 'edit'
              ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
              : 'border border-[var(--border)]'} cursor-pointer"
          >
            New Rule
          </button>
          <button
            type="button"
            onclick={() => (open = false)}
            class="ml-2 text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
          >
        </div>
      </div>

      <div class="p-4 max-h-[70vh] overflow-y-auto">
        {#if ruleTab === "list"}
          {#if rulesLoading}
            <div class="py-6 text-center text-[var(--muted)]">Loading rules…</div>
          {:else if rules.length === 0}
            <div class="py-6 text-center text-[var(--muted)]">
              No auto-categorization rules yet.
            </div>
          {:else}
            <div class="divide-y divide-[var(--border)]">
              {#each rules as r}
                <div class="py-2.5 flex items-center justify-between gap-3">
                  <div class="min-w-0">
                    <div class="font-semibold truncate">{r.name}</div>
                    <div class="text-[11px] text-[var(--muted)] truncate">
                      Payee {r.payee_match_type}: "{r.payee_pattern}" →
                      <span class="font-mono">{r.target_account}</span>
                    </div>
                  </div>
                  <div class="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      onclick={() => {
                        editingRule = { ...r };
                        rawRuleTags = (r.tags || []).join(", ");
                        ruleTab = "edit";
                      }}
                      class="px-2 py-1 rounded border border-[var(--border)] cursor-pointer"
                    >
                      Edit
                    </button>
                    <button
                      type="button"
                      onclick={() => onDeleteRule(r.id)}
                      class="px-2 py-1 rounded border border-[var(--border)] text-[var(--loss)] cursor-pointer"
                    >
                      Delete
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {:else}
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-name">Rule Name</label>
              <input
                id="rule-name"
                type="text"
                bind:value={editingRule.name}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-acc">Target Account</label>
              <input
                id="rule-acc"
                type="text"
                list="all-accounts-datalist"
                bind:value={editingRule.target_account}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-payee">Payee Pattern</label>
              <input
                id="rule-payee"
                type="text"
                bind:value={editingRule.payee_pattern}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-match">Match Type</label>
              <select
                id="rule-match"
                bind:value={editingRule.payee_match_type}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value="contains">Contains</option>
                <option value="exact">Exact</option>
                <option value="regex">Regex</option>
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-txtype"
                >Transaction Type</label
              >
              <select
                id="rule-txtype"
                bind:value={editingRule.tx_type}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value="any">Any</option>
                <option value="debit">Debit (Outflow)</option>
                <option value="credit">Credit (Inflow)</option>
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="rule-tags"
                >Tags (comma separated)</label
              >
              <input
                id="rule-tags"
                type="text"
                bind:value={rawRuleTags}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </div>
          </div>
          {#if stagedTransactions.length > 0}
            <div
              class="mt-3 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3 py-2 text-[11px] flex flex-wrap items-center justify-between gap-2"
            >
              <span>
                Dry-run: matches <strong>{ruleDryRun.matchCount}</strong> staged row(s)
              </span>
              {#if ruleDryRun.overlappingRuleNames.length > 0}
                <span class="text-[var(--warning)]">
                  Overlaps higher/equal priority rule(s): {ruleDryRun.overlappingRuleNames.join(
                    ", "
                  )}
                </span>
              {/if}
            </div>
          {/if}
          <div class="mt-4 flex justify-end gap-2">
            <button
              type="button"
              onclick={() => (ruleTab = "list")}
              class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
              >Cancel</button
            >
            <button
              type="button"
              onclick={onSaveRule}
              class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
              >Save Rule</button
            >
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
