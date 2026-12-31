<script lang="ts">
  import { page } from "$app/stores";
  import { onMount } from "svelte";
  import { ArrowLeft, CheckCircle2, StickyNote, Trash2 } from "lucide-svelte";
  import { buildAccountRegister, formatAccountMoney } from "$lib/account_register_helpers";
  import {
    apiGet,
    apiPost,
    appPath,
    featuresStore,
    formatShortDate,
    loadRuntimeConfig,
    runtime,
    triggerSync,
    type Transaction
  } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import { todayISODate } from "$lib/as_of_date";
  import { getClosedAccountDate, isAccountClosed } from "$lib/closed_accounts";
  import { resolveLayoutHref } from "$lib/ui_layout";
  import TransactionDrawer from "$lib/components/TransactionDrawer.svelte";

  const accountName = $derived.by(() => {
    const raw = $page.params.name || "";
    try {
      return decodeURIComponent(raw);
    } catch {
      return raw;
    }
  });
  const accountClosed = $derived(isAccountClosed(accountName, runtime.closedAccounts));
  const accountClosedDate = $derived(getClosedAccountDate(accountName, runtime.closedAccountDates));

  let loading = $state(true);
  let error = $state<string | null>(null);
  let transactions = $state<Transaction[]>([]);
  let visibleLimit = $state(100);
  let selectedTransaction = $state<Transaction | null>(null);
  let noteText = $state("");
  let noteSaving = $state(false);
  let noteStatus = $state<string | null>(null);

  let reconcileOpen = $state(false);
  let statementDate = $state(todayISODate());
  let statementBalance = $state<number>(0);
  let appendBalanceAssertion = $state(true);
  let selectedPendingIds = $state<Record<string, boolean>>({});
  let reconciling = $state(false);
  let reconcileMessage = $state<string | null>(null);
  let reconcileError = $state<string | null>(null);

  let closeAccountOpen = $state(false);
  let closeDate = $state(todayISODate());
  let closingAccount = $state(false);
  let closeMessage = $state<string | null>(null);
  let closeError = $state<string | null>(null);

  async function submitCloseAccount() {
    closingAccount = true;
    closeMessage = null;
    closeError = null;
    try {
      const res = await apiPost<{ directive?: string }>("/api/account/lifecycle", {
        action: "close",
        account: accountName,
        date: closeDate
      });
      closeMessage = `Closed account (${res.directive || closeDate}).`;
      closeAccountOpen = false;
      await triggerSync();
      await loadRuntimeConfig();
    } catch (e) {
      closeError = e instanceof Error ? e.message : "Failed to close account.";
    } finally {
      closingAccount = false;
    }
  }

  let accountLoadSeq = 0;

  async function loadAccountData() {
    if (!accountName) return;
    const reqSeq = ++accountLoadSeq;
    loading = true;
    error = null;
    try {
      const [txRes, noteRes] = await Promise.all([
        apiGet<{ transactions?: Transaction[] }>(
          `/api/transaction?account=${encodeURIComponent(accountName)}`
        ),
        isFeatureEnabled($featuresStore, "transactions_tools", "notes")
          ? apiGet<{ account_note?: { note?: string } | null }>(
              `/api/account_notes/${encodeURIComponent(accountName)}`
            ).catch(() => ({ account_note: null }))
          : Promise.resolve({ account_note: null })
      ]);
      if (reqSeq !== accountLoadSeq) return;
      transactions = (txRes.transactions || []).slice().reverse();
      noteText = noteRes.account_note?.note || "";
    } catch (e) {
      if (reqSeq !== accountLoadSeq) return;
      error = e instanceof Error ? e.message : "Failed to load account";
    } finally {
      if (reqSeq === accountLoadSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    const _acc = accountName;
    visibleLimit = 100;
    if (_acc) void loadAccountData();
  });

  async function saveNote() {
    noteSaving = true;
    noteStatus = null;
    try {
      await apiPost(
        "/api/account_notes/upsert",
        { account: accountName, note: noteText },
        { background: true }
      );
      noteStatus = "Note saved.";
    } catch {
      noteStatus = "Failed to save note.";
    } finally {
      noteSaving = false;
    }
  }

  async function deleteNote() {
    noteSaving = true;
    noteStatus = null;
    try {
      await apiPost("/api/account_notes/delete", { account: accountName }, { background: true });
      noteText = "";
      noteStatus = "Note deleted.";
    } catch {
      noteStatus = "Failed to delete note.";
    } finally {
      noteSaving = false;
    }
  }

  const registerSummary = $derived(buildAccountRegister(transactions, accountName));
  const accountCurrency = $derived(
    registerSummary.primaryCommodity || runtime.defaultCurrency || undefined
  );
  const fmtAccountAmount = (amount: number, currency?: string) =>
    formatAccountMoney(amount, currency ?? accountCurrency, {
      defaultCurrency: runtime.defaultCurrency,
      currencies: runtime.currencies,
      locale: runtime.locale,
      obscure: runtime.obscure
    });
  const netFlow = $derived(registerSummary.totalBalance);

  const selectedPendingCount = $derived.by(() => {
    let count = 0;
    for (const row of registerSummary.rows) {
      if (row.isPending && selectedPendingIds[String(row.tx.id)]) {
        count += 1;
      }
    }
    return count;
  });

  const selectedPendingTotal = $derived.by(() => {
    let sum = 0;
    for (const row of registerSummary.rows) {
      if (row.isPending && selectedPendingIds[String(row.tx.id)]) {
        sum += row.amount;
      }
    }
    return sum;
  });

  const projectedReconciledBalance = $derived(
    registerSummary.clearedBalance + selectedPendingTotal
  );
  const reconcileDifference = $derived(
    (Number(statementBalance) || 0) - projectedReconciledBalance
  );
  const isReconcileBalanced = $derived(Math.abs(reconcileDifference) < 0.01);
  const canSubmitReconcile = $derived(selectedPendingCount > 0 || appendBalanceAssertion);
  const reconcileButtonLabel = $derived.by(() => {
    if (reconciling) return "Reconciling…";
    const parts: string[] = [];
    if (selectedPendingCount > 0) parts.push(`${selectedPendingCount} pending`);
    if (appendBalanceAssertion) parts.push("balance");
    return parts.length > 0 ? `Reconcile & Save (${parts.join(" + ")})` : "Reconcile & Save";
  });

  function selectAllPending(checked: boolean) {
    if (!checked) {
      selectedPendingIds = {};
      return;
    }
    const next: Record<string, boolean> = {};
    for (const row of registerSummary.rows) {
      if (row.isPending) {
        next[String(row.tx.id)] = true;
      }
    }
    selectedPendingIds = next;
  }

  function toggleReconcilePanel() {
    reconcileOpen = !reconcileOpen;
    reconcileMessage = null;
    reconcileError = null;
    if (reconcileOpen) {
      statementBalance = Number(registerSummary.totalBalance.toFixed(2));
      const next: Record<string, boolean> = {};
      for (const row of registerSummary.rows) {
        if (row.isPending) {
          next[String(row.tx.id)] = true;
        }
      }
      selectedPendingIds = next;
    }
  }

  async function submitReconcile() {
    reconciling = true;
    reconcileMessage = null;
    reconcileError = null;
    try {
      const approveItems = registerSummary.rows
        .filter(
          (row) =>
            row.isPending &&
            selectedPendingIds[String(row.tx.id)] &&
            row.tx.fileName &&
            row.tx.beginLine
        )
        .map((row) => ({
          file_name: row.tx.fileName!,
          begin_line: row.tx.beginLine!
        }));

      const res = await apiPost<{
        approved_count?: number;
        assertion_written?: boolean;
      }>("/api/account/reconcile", {
        account: accountName,
        statement_date: statementDate,
        statement_balance: Number(statementBalance) || 0,
        currency: registerSummary.primaryCommodity || runtime.defaultCurrency || "INR",
        approve_items: approveItems,
        append_balance_assertion: appendBalanceAssertion
      });

      const parts: string[] = [];
      if (res.approved_count) parts.push(`cleared ${res.approved_count} pending`);
      if (res.assertion_written) parts.push("wrote balance assertion");
      reconcileMessage =
        parts.length > 0 ? `Reconciled: ${parts.join(", ")}.` : "No changes written.";
      selectedPendingIds = {};
      await triggerSync();
      await loadAccountData();
    } catch (e) {
      reconcileError = e instanceof Error ? e.message : "Failed to reconcile account.";
    } finally {
      reconciling = false;
    }
  }
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <a
        href={appPath(resolveLayoutHref("/transactions"))}
        class="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] hover:text-[var(--text)] mb-1"
      >
        <ArrowLeft class="w-3.5 h-3.5" />
        All Transactions
      </a>
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="text-xl font-semibold tracking-tight break-all">{accountName}</h1>
        {#if accountClosed}
          <span
            class="px-2 py-0.5 rounded-full text-[11px] font-medium bg-[var(--surface-elevated)] border border-[var(--border)] text-[var(--muted)]"
          >
            {accountClosedDate ? `Closed · ${formatShortDate(accountClosedDate)}` : "Closed"}
          </span>
        {/if}
      </div>
    </div>
    <div class="flex items-center gap-2">
      {#if !runtime.readonly}
        {#if isFeatureEnabled($featuresStore, "transactions_tools", "reconcile")}
          <button
            type="button"
            onclick={toggleReconcilePanel}
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-xs font-medium cursor-pointer {reconcileOpen
              ? 'border-[var(--accent)] bg-[var(--accent)]/12 text-[var(--accent)]'
              : 'border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)]'}"
          >
            <CheckCircle2 class="w-3.5 h-3.5" />
            {reconcileOpen ? "Close Reconcile" : "Reconcile"}
          </button>
        {/if}
        {#if isFeatureEnabled($featuresStore, "transactions_tools", "lifecycle") && !accountClosed}
          <button
            type="button"
            onclick={() => {
              closeAccountOpen = !closeAccountOpen;
              closeError = null;
            }}
            class="px-3 py-1.5 rounded-lg border text-xs font-medium cursor-pointer {closeAccountOpen
              ? 'border-[var(--loss)] bg-[var(--loss)]/12 text-[var(--loss)]'
              : 'border-[var(--border)] bg-[var(--surface)] hover:border-[var(--loss)] text-[var(--loss)]'}"
          >
            {closeAccountOpen ? "Cancel Close" : "Close Account"}
          </button>
        {/if}
      {/if}
      <a
        href={appPath(
          `${resolveLayoutHref("/transactions")}&account=${encodeURIComponent(accountName)}`
        )}
        class="px-3 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs font-medium hover:border-[var(--accent)]"
      >
        Filter in Transactions
      </a>
    </div>
  </div>

  {#if closeAccountOpen && !runtime.readonly}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--loss)]/40 p-4 flex flex-wrap items-end justify-between gap-3 text-xs"
    >
      <div>
        <h2 class="text-sm font-semibold text-[var(--loss)]">Close Account</h2>
        <p class="text-[var(--muted)]">
          Appends a <code>close</code> directive for <code>{accountName}</code> to your journal.
        </p>
      </div>
      <div class="flex items-end gap-2">
        <label class="space-y-1">
          <span class="block text-[var(--muted)]">Close Date</span>
          <input
            type="date"
            bind:value={closeDate}
            class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>
        <button
          type="button"
          disabled={closingAccount}
          onclick={submitCloseAccount}
          class="px-3.5 py-1.5 rounded-lg bg-[var(--loss)] text-white font-medium cursor-pointer disabled:opacity-50"
        >
          {closingAccount ? "Closing…" : "Confirm Close"}
        </button>
      </div>
    </div>
  {/if}
  {#if closeMessage}
    <p class="text-xs text-[var(--gain)]">{closeMessage}</p>
  {/if}
  {#if closeError}
    <p class="text-xs text-[var(--loss)]">{closeError}</p>
  {/if}

  {#if reconcileOpen && !runtime.readonly}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold">Reconcile Statement</h2>
          <p class="text-xs text-[var(--muted)]">
            Select pending (<code>!</code>) transactions to clear and optionally append a balance
            assertion.
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-3 text-xs tabular-nums">
          <span class="text-[var(--muted)]"
            >Cleared: <strong class="text-[var(--text)]"
              >{fmtAccountAmount(registerSummary.clearedBalance)}</strong
            ></span
          >
          <span class="text-[var(--muted)]"
            >Projected: <strong class="text-[var(--text)]"
              >{fmtAccountAmount(projectedReconciledBalance)}</strong
            ></span
          >
          {#if isReconcileBalanced}
            <span
              class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-[var(--gain)]/15 text-[var(--gain)] font-medium"
            >
              ✓ Balanced
            </span>
          {:else}
            <span class="text-[var(--muted)]"
              >Difference: <strong class="text-[var(--loss)]"
                >{fmtAccountAmount(reconcileDifference)}</strong
              ></span
            >
          {/if}
        </div>
      </div>

      <div class="flex flex-wrap items-end gap-3 text-xs">
        <label class="space-y-1">
          <span class="block text-[var(--muted)]">Statement Date</span>
          <input
            type="date"
            bind:value={statementDate}
            class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>
        <label class="space-y-1">
          <span class="block text-[var(--muted)]">Statement Balance</span>
          <input
            type="number"
            step="0.01"
            bind:value={statementBalance}
            class="w-36 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] tabular-nums"
          />
        </label>
        <label class="inline-flex items-center gap-2 py-1.5 cursor-pointer">
          <input type="checkbox" bind:checked={appendBalanceAssertion} />
          <span>Append balance assertion</span>
        </label>
        {#if registerSummary.pendingCount > 0}
          <button
            type="button"
            onclick={() => selectAllPending(selectedPendingCount < registerSummary.pendingCount)}
            class="px-2.5 py-1.5 rounded-lg border border-[var(--border)] hover:border-[var(--accent)] text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
          >
            {selectedPendingCount < registerSummary.pendingCount
              ? `Select All Pending (${registerSummary.pendingCount})`
              : "Clear Pending Selection"}
          </button>
        {/if}
        <button
          type="button"
          disabled={reconciling || !canSubmitReconcile}
          onclick={submitReconcile}
          class="ml-auto px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
        >
          {reconcileButtonLabel}
        </button>
      </div>

      {#if reconcileMessage}
        <p class="text-xs text-[var(--gain)]">{reconcileMessage}</p>
      {/if}
      {#if reconcileError}
        <p class="text-xs text-[var(--loss)]">{reconcileError}</p>
      {/if}
    </div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
    <div class="lg:col-span-4 space-y-4">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4">
        <div class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Transactions ({registerSummary.rows.length})
        </div>
        <div class="text-2xl font-semibold tabular-nums mt-1">
          {fmtAccountAmount(netFlow)}
        </div>
        <p class="text-xs text-[var(--muted)] mt-0.5">
          Cleared: {fmtAccountAmount(registerSummary.clearedBalance)}
          {#if registerSummary.pendingCount > 0}
            · {registerSummary.pendingCount} pending
          {/if}
        </p>
      </div>

      {#if isFeatureEnabled($featuresStore, "transactions_tools", "notes")}
        <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
          <div class="flex items-center justify-between">
            <span
              class="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-[var(--muted)]"
            >
              <StickyNote class="w-3.5 h-3.5" />
              Account Note
            </span>
            {#if !runtime.readonly && noteText}
              <button
                type="button"
                onclick={deleteNote}
                class="text-xs text-[var(--loss)] hover:underline inline-flex items-center gap-1 cursor-pointer"
              >
                <Trash2 class="w-3 h-3" />
                Delete
              </button>
            {/if}
          </div>
          <textarea
            bind:value={noteText}
            readonly={runtime.readonly}
            rows="4"
            placeholder="Add notes, IFSC/account metadata, or reminders…"
            class="w-full p-2.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-xs outline-none focus:border-[var(--accent)]"
          ></textarea>
          {#if !runtime.readonly}
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs text-[var(--muted)]">{noteStatus || ""}</span>
              <button
                type="button"
                disabled={noteSaving}
                onclick={saveNote}
                class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] text-xs font-medium cursor-pointer disabled:opacity-50"
              >
                {noteSaving ? "Saving…" : "Save Note"}
              </button>
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <div
      class="lg:col-span-8 rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden"
    >
      {#if loading}
        <div class="h-48 animate-pulse"></div>
      {:else if error}
        <div class="p-6 text-sm text-[var(--loss)]">{error}</div>
      {:else if transactions.length === 0}
        <div class="p-8 text-center text-sm text-[var(--muted)]">
          No transactions for this account.
        </div>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-sm text-left">
            <thead
              class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
            >
              <tr>
                {#if reconcileOpen}
                  <th class="py-2.5 px-3 font-medium w-10">Clear</th>
                {/if}
                <th class="py-2.5 px-4 font-medium">Date</th>
                <th class="py-2.5 px-3 font-medium text-center w-14">Status</th>
                <th class="py-2.5 px-4 font-medium">Payee / Narration</th>
                <th class="py-2.5 px-4 text-right font-medium">Amount</th>
                <th class="py-2.5 px-4 text-right font-medium">Balance</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)] tabular-nums">
              {#each registerSummary.rows.slice(0, visibleLimit) as row}
                {@const tx = row.tx}
                {@const amt = row.amount}
                <tr
                  class="hover:bg-[var(--surface-elevated)]/50 cursor-pointer"
                  onclick={() => (selectedTransaction = tx)}
                >
                  {#if reconcileOpen}
                    <td
                      class="py-2 px-3 text-center"
                      onclick={(e) => {
                        e.stopPropagation();
                      }}
                    >
                      {#if row.isPending}
                        <input
                          type="checkbox"
                          checked={Boolean(selectedPendingIds[String(tx.id)])}
                          onchange={(e) => {
                            selectedPendingIds = {
                              ...selectedPendingIds,
                              [String(tx.id)]: e.currentTarget.checked
                            };
                          }}
                          aria-label={`Clear transaction ${tx.payee || tx.date}`}
                        />
                      {:else}
                        <span class="text-xs text-[var(--muted)]">*</span>
                      {/if}
                    </td>
                  {/if}
                  <td class="py-2 px-4 text-xs text-[var(--muted)] whitespace-nowrap">
                    {formatShortDate(tx.date)}
                  </td>
                  <td class="py-2 px-3 text-center">
                    <span
                      class="inline-flex items-center px-1.5 py-0.5 rounded text-[11px] font-mono {row.isPending
                        ? 'bg-[var(--warning)]/15 text-[var(--warning)]'
                        : 'bg-[var(--surface-elevated)] text-[var(--muted)]'}"
                      title={row.isPending ? "Pending (!)" : "Cleared"}
                    >
                      {row.status || "*"}
                    </span>
                  </td>
                  <td class="py-2 px-4">
                    <div class="font-medium">{tx.payee || "—"}</div>
                    {#if tx.narration}
                      <div class="text-xs text-[var(--muted)]">{tx.narration}</div>
                    {/if}
                  </td>
                  <td
                    class="py-2 px-4 text-right font-semibold {amt >= 0
                      ? 'text-[var(--gain)]'
                      : 'text-[var(--loss)]'}"
                  >
                    {fmtAccountAmount(amt, row.commodity || accountCurrency)}
                  </td>
                  <td class="py-2 px-4 text-right font-medium text-[var(--text)]">
                    {fmtAccountAmount(row.runningBalance)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if registerSummary.rows.length > 0}
          <div
            class="px-4 py-3 border-t border-[var(--border)] bg-[var(--surface-elevated)]/40 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--muted)]"
          >
            <span class="tabular-nums">
              Showing {Math.min(visibleLimit, registerSummary.rows.length)} of
              {registerSummary.rows.length} transactions
            </span>
            {#if visibleLimit < registerSummary.rows.length}
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  onclick={() => (visibleLimit += 100)}
                  class="px-2.5 py-1 rounded border border-[var(--border)] bg-[var(--surface)] hover:text-[var(--text)] cursor-pointer"
                >
                  Show 100 more
                </button>
                <button
                  type="button"
                  onclick={() => (visibleLimit = registerSummary.rows.length)}
                  class="px-2.5 py-1 rounded bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
                >
                  Show all
                </button>
              </div>
            {/if}
          </div>
        {/if}
      {/if}
    </div>
  </div>
</div>

<TransactionDrawer
  bind:transaction={selectedTransaction}
  currency={registerSummary.primaryCommodity || runtime.defaultCurrency || "INR"}
  onSaved={() => void loadAccountData()}
/>
