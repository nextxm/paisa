<script lang="ts">
  import { runtime } from "$lib/api";
  import { includeClosedAccounts, setIncludeClosedAccounts } from "$lib/closed_accounts";

  let {
    count = runtime.closedAccounts.length
  }: {
    count?: number;
  } = $props();
</script>

{#if count > 0}
  <label
    class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer select-none"
    title="Closed and inactive accounts are hidden by default"
  >
    <input
      type="checkbox"
      checked={$includeClosedAccounts}
      onchange={(e) => setIncludeClosedAccounts(e.currentTarget.checked)}
      class="rounded border-[var(--border)] accent-[var(--accent)]"
    />
    <span>Include closed ({count})</span>
  </label>
{/if}
