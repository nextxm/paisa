<script lang="ts">
  import { formatMoney, runtime } from "$lib/api";

  export interface PendingTransactionItem {
    transaction_id: string;
    date: string;
    payee: string;
    file_name: string;
    begin_line: number;
    end_line: number;
    postings: Array<{ account: string; amount: number; commodity: string; note?: string }>;
  }

  let {
    open = $bindable(false),
    pendingTransactions,
    pendingLoading,
    approvingPending,
    onApprove
  }: {
    open: boolean;
    pendingTransactions: PendingTransactionItem[];
    pendingLoading: boolean;
    approvingPending: boolean;
    onApprove: (items: Array<{ file_name: string; begin_line: number }>) => Promise<void> | void;
  } = $props();
</script>

{#if open}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div
        class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between gap-2"
      >
        <div>
          <span class="text-sm font-semibold"
            >Pending Review Queue ({pendingTransactions.length})</span
          >
          <p class="text-[11px] text-[var(--muted)]">
            Entries marked with <code class="font-mono">!</code> awaiting review. Approve to mark as
            <code class="font-mono">*</code>.
          </p>
        </div>
        <div class="flex items-center gap-2">
          {#if pendingTransactions.length > 0 && !runtime.readonly}
            <button
              type="button"
              disabled={approvingPending}
              onclick={() =>
                onApprove(
                  pendingTransactions.map((t) => ({
                    file_name: t.file_name,
                    begin_line: t.begin_line
                  }))
                )}
              class="px-2.5 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            >
              {approvingPending ? "Approving…" : `Approve All (${pendingTransactions.length})`}
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (open = false)}
            class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
          >
        </div>
      </div>

      <div class="p-4 max-h-[70vh] overflow-y-auto">
        {#if pendingLoading}
          <div class="py-8 text-center text-[var(--muted)]">Loading flagged transactions…</div>
        {:else if pendingTransactions.length === 0}
          <div class="py-8 text-center text-[var(--muted)]">
            No pending <code class="font-mono">!</code> transactions found.
          </div>
        {:else}
          <div class="divide-y divide-[var(--border)]">
            {#each pendingTransactions as ptx}
              <div class="py-3 flex items-start justify-between gap-3">
                <div class="min-w-0 space-y-1">
                  <div class="flex items-center gap-2">
                    <span class="font-mono text-[var(--muted)]">{ptx.date}</span>
                    <span
                      class="px-1.5 py-0.5 rounded bg-[var(--warning)]/15 text-[var(--warning)] font-mono text-[10px]"
                      >!</span
                    >
                    <span class="font-semibold truncate">{ptx.payee}</span>
                    <span class="text-[10px] text-[var(--muted)] font-mono truncate">
                      {ptx.file_name}:{ptx.begin_line}
                    </span>
                  </div>
                  <div class="space-y-0.5 pl-2 border-l border-[var(--border)]">
                    {#each ptx.postings as post}
                      <div class="flex items-center justify-between gap-4 font-mono text-[11px]">
                        <span class="truncate text-[var(--muted)]">{post.account}</span>
                        <span class="shrink-0">
                          {formatMoney(post.amount)}
                          {post.commodity}
                          {#if post.note}
                            <span class="text-[var(--muted)]"> ; {post.note}</span>
                          {/if}
                        </span>
                      </div>
                    {/each}
                  </div>
                </div>
                {#if !runtime.readonly}
                  <button
                    type="button"
                    disabled={approvingPending}
                    onclick={() =>
                      onApprove([{ file_name: ptx.file_name, begin_line: ptx.begin_line }])}
                    class="px-2.5 py-1 rounded border border-[var(--gain)]/50 text-[var(--gain)] hover:bg-[var(--gain)]/10 cursor-pointer shrink-0 disabled:opacity-50"
                  >
                    Approve (*)
                  </button>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
