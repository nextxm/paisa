<script lang="ts">
  import dayjs from "dayjs";
  import { onMount } from "svelte";
  import { CheckCircle2, CloudOff, RefreshCw, Sparkles, Trash2 } from "lucide-svelte";
  import AutocompleteInput from "$lib/components/AutocompleteInput.svelte";
  import { apiPost, appPath, featuresStore, formatMoney, runtime, triggerSync } from "$lib/api";
  import {
    enqueueCaptureItem,
    isOfflineNetworkError,
    loadCaptureOutbox,
    pickQuickCaptureAccounts,
    removeCaptureItem,
    shortAccountLabel,
    type QueuedCaptureItem
  } from "$lib/capture_helpers";
  import { isFeatureEnabled } from "$lib/features";

  const quickAddEnabled = $derived(isFeatureEnabled($featuresStore, "global_ui", "quick_add"));
  const quickAccounts = $derived(pickQuickCaptureAccounts(runtime.accounts || []));

  let parserText = $state("");
  let parsing = $state(false);

  let amount = $state("");
  let commodity = $state(runtime.defaultCurrency || "INR");
  let date = $state(dayjs().format("YYYY-MM-DD"));
  let payee = $state("");
  let narration = $state("");
  let fromAccount = $state("");
  let toAccount = $state("");

  let saving = $state(false);
  let syncingOutbox = $state(false);
  let error = $state<string | null>(null);
  let successMessage = $state<string | null>(null);
  let outbox = $state<QueuedCaptureItem[]>([]);
  let isOnline = $state(typeof navigator === "undefined" ? true : navigator.onLine);

  async function flushOutbox() {
    if (syncingOutbox || outbox.length === 0 || runtime.readonly) return;
    syncingOutbox = true;
    error = null;
    let flushed = 0;
    try {
      for (const item of [...outbox]) {
        try {
          await apiPost("/api/transaction/add", item.payload, { background: true });
          outbox = removeCaptureItem(item.id);
          flushed += 1;
        } catch (err) {
          if (isOfflineNetworkError(err)) {
            break;
          }
          error = err instanceof Error ? err.message : "Failed to sync queued entry";
          break;
        }
      }
      if (flushed > 0) {
        successMessage = `Synced ${flushed} queued transaction${flushed > 1 ? "s" : ""}.`;
        await triggerSync().catch(() => {});
      }
    } finally {
      syncingOutbox = false;
    }
  }

  $effect(() => {
    if (!fromAccount && quickAccounts.sources.length > 0) {
      fromAccount = quickAccounts.sources[0];
    }
  });

  onMount(() => {
    outbox = loadCaptureOutbox();
    const handleOnline = () => {
      isOnline = true;
      void flushOutbox();
    };
    const handleOffline = () => {
      isOnline = false;
    };
    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    if (isOnline && outbox.length > 0) {
      void flushOutbox();
    }
    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
    };
  });

  async function parseNaturalText() {
    if (!parserText.trim()) return;
    parsing = true;
    error = null;
    try {
      const data = await apiPost<{
        result?: {
          date?: string;
          payee?: string;
          narration?: string;
          amount?: number | string;
          currency?: string;
          commodity?: string;
          from_account?: string;
          to_account?: string;
          warnings?: string[];
        };
        date?: string;
        payee?: string;
        narration?: string;
        amount?: number | string;
        currency?: string;
        commodity?: string;
        from_account?: string;
        to_account?: string;
        warnings?: string[];
      }>("/api/parser/parse", { text: parserText.trim() }, { background: true });
      const parsed = data.result ?? data;
      if (parsed.date && dayjs(parsed.date).isValid()) {
        date = dayjs(parsed.date).format("YYYY-MM-DD");
      }
      if (parsed.payee) payee = parsed.payee;
      if (parsed.narration) narration = parsed.narration;
      if (parsed.amount !== undefined && parsed.amount !== null && parsed.amount !== "") {
        amount = String(parsed.amount);
      }
      if (parsed.currency || parsed.commodity) {
        commodity = parsed.currency || parsed.commodity || commodity;
      }
      if (parsed.from_account) fromAccount = parsed.from_account;
      if (parsed.to_account) toAccount = parsed.to_account;
      if (parsed.warnings && parsed.warnings.length > 0) {
        error = parsed.warnings.join(" · ");
      }
    } catch {
      error = "Could not parse text — fill in fields below.";
    } finally {
      parsing = false;
    }
  }

  async function submitCapture(e: SubmitEvent) {
    e.preventDefault();
    if (!fromAccount.trim() || !toAccount.trim() || !amount.trim()) {
      error = "Amount, From account, and To account are required.";
      return;
    }

    saving = true;
    error = null;
    successMessage = null;
    const payload = {
      date,
      payee: payee.trim(),
      narration: narration.trim(),
      from_account: fromAccount.trim(),
      to_account: toAccount.trim(),
      amount: amount.trim(),
      commodity: commodity.trim() || runtime.defaultCurrency || "INR"
    };

    try {
      await apiPost("/api/transaction/add", payload);
      successMessage = `Saved ${formatMoney(Number(payload.amount) || 0, payload.commodity)} (${payload.payee || shortAccountLabel(payload.to_account)}).`;
      amount = "";
      payee = "";
      narration = "";
      parserText = "";
      await triggerSync().catch(() => {});
    } catch (err) {
      if (isOfflineNetworkError(err)) {
        outbox = enqueueCaptureItem(payload);
        successMessage = "Offline — saved to local queue. Will sync when online.";
        amount = "";
        payee = "";
        narration = "";
        parserText = "";
      } else {
        error = err instanceof Error ? err.message : "Failed to save transaction.";
      }
    } finally {
      saving = false;
    }
  }
</script>

<div class="max-w-lg mx-auto space-y-4 pb-6">
  <div class="flex items-center justify-between gap-2">
    <div>
      <h1 class="text-xl font-semibold tracking-tight">Quick Capture</h1>
      <p class="text-xs text-[var(--muted)]">Fast mobile &amp; offline-ready transaction entry</p>
    </div>
    <a
      href={appPath("/transactions")}
      class="px-3 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs font-medium hover:border-[var(--accent)]"
    >
      Transactions
    </a>
  </div>

  {#if !quickAddEnabled || runtime.readonly}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-5 text-sm text-[var(--muted)]"
    >
      {runtime.readonly
        ? "Quick Capture is unavailable in read-only mode."
        : "Quick Add is currently disabled in Settings → Features."}
    </div>
  {:else}
    {#if !isOnline || outbox.length > 0}
      <div
        class="rounded-xl border border-[var(--warning)]/40 bg-[var(--warning)]/10 p-3 text-xs space-y-2"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="inline-flex items-center gap-1.5 font-medium text-[var(--warning)]">
            <CloudOff class="w-4 h-4" />
            {#if !isOnline}
              Offline mode
            {/if}
            {#if outbox.length > 0}
              {outbox.length} queued transaction{outbox.length > 1 ? "s" : ""}
            {/if}
          </span>
          {#if outbox.length > 0 && isOnline}
            <button
              type="button"
              disabled={syncingOutbox}
              onclick={flushOutbox}
              class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            >
              <RefreshCw class="w-3 h-3 {syncingOutbox ? 'animate-spin' : ''}" />
              {syncingOutbox ? "Syncing…" : "Sync Now"}
            </button>
          {/if}
        </div>
        {#if outbox.length > 0}
          <div class="space-y-1">
            {#each outbox as item (item.id)}
              <div
                class="flex items-center justify-between gap-2 rounded-lg bg-[var(--surface)] px-2.5 py-1.5 border border-[var(--border)]"
              >
                <span class="truncate">
                  {item.payload.date} · {item.payload.payee ||
                    shortAccountLabel(item.payload.to_account)} ·
                  <strong>{item.payload.amount} {item.payload.commodity}</strong>
                </span>
                <button
                  type="button"
                  onclick={() => (outbox = removeCaptureItem(item.id))}
                  class="text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
                  aria-label="Discard queued transaction"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {/if}

    <form
      onsubmit={submitCapture}
      class="rounded-2xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-4"
    >
      <div class="flex gap-2">
        <input
          type="text"
          bind:value={parserText}
          placeholder="e.g. 150 coffee from SBI"
          class="flex-1 min-w-0 px-3 py-2.5 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
        />
        <button
          type="button"
          onclick={parseNaturalText}
          disabled={parsing || !parserText.trim()}
          class="inline-flex items-center gap-1.5 px-3.5 py-2.5 rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)] text-xs font-medium cursor-pointer disabled:opacity-50"
        >
          <Sparkles class="w-3.5 h-3.5 text-[var(--accent)]" />
          {parsing ? "…" : "Parse"}
        </button>
      </div>

      <div class="grid grid-cols-3 gap-2.5">
        <label class="col-span-2 space-y-1">
          <span class="block text-xs text-[var(--muted)]">Amount</span>
          <input
            type="text"
            inputmode="decimal"
            bind:value={amount}
            placeholder="0.00"
            class="w-full px-3 py-3 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-xl font-semibold tabular-nums outline-none focus:border-[var(--accent)]"
          />
        </label>
        <label class="space-y-1">
          <span class="block text-xs text-[var(--muted)]">Currency</span>
          <input
            type="text"
            bind:value={commodity}
            class="w-full px-3 py-3 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm font-medium uppercase outline-none focus:border-[var(--accent)]"
          />
        </label>
      </div>

      <div class="space-y-1.5">
        <span class="block text-xs text-[var(--muted)]">From Account</span>
        {#if quickAccounts.sources.length > 0}
          <div class="flex flex-wrap gap-1.5">
            {#each quickAccounts.sources as acc}
              <button
                type="button"
                onclick={() => (fromAccount = acc)}
                class="px-2.5 py-1 rounded-full border text-xs cursor-pointer transition-colors {fromAccount ===
                acc
                  ? 'border-[var(--accent)] bg-[var(--accent)]/12 text-[var(--accent)] font-medium'
                  : 'border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--muted)]'}"
              >
                {shortAccountLabel(acc)}
              </button>
            {/each}
          </div>
        {/if}
        <AutocompleteInput
          value={fromAccount}
          suggestions={runtime.accounts || []}
          onChange={(next) => (fromAccount = next)}
          placeholder="Assets:Checking"
          inputClass="w-full px-3 py-2.5 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
        />
      </div>

      <div class="space-y-1.5">
        <span class="block text-xs text-[var(--muted)]">To Account</span>
        {#if quickAccounts.expenses.length > 0}
          <div class="flex flex-wrap gap-1.5">
            {#each quickAccounts.expenses as acc}
              <button
                type="button"
                onclick={() => (toAccount = acc)}
                class="px-2.5 py-1 rounded-full border text-xs cursor-pointer transition-colors {toAccount ===
                acc
                  ? 'border-[var(--accent)] bg-[var(--accent)]/12 text-[var(--accent)] font-medium'
                  : 'border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--muted)]'}"
              >
                {shortAccountLabel(acc)}
              </button>
            {/each}
          </div>
        {/if}
        <AutocompleteInput
          value={toAccount}
          suggestions={runtime.accounts || []}
          onChange={(next) => (toAccount = next)}
          placeholder="Expenses:Food"
          inputClass="w-full px-3 py-2.5 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
        />
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
        <label class="space-y-1">
          <span class="block text-xs text-[var(--muted)]">Payee</span>
          <input
            type="text"
            bind:value={payee}
            placeholder="Merchant or description"
            class="w-full px-3 py-2.5 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
          />
        </label>
        <label class="space-y-1">
          <span class="block text-xs text-[var(--muted)]">Date</span>
          <input
            type="date"
            bind:value={date}
            class="w-full px-3 py-2.5 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
          />
        </label>
      </div>

      <label class="block space-y-1">
        <span class="block text-xs text-[var(--muted)]">Note / #tag (optional)</span>
        <input
          type="text"
          bind:value={narration}
          placeholder="Optional note or #tag"
          class="w-full px-3 py-2 rounded-xl bg-[var(--surface-elevated)] border border-[var(--border)] text-sm outline-none focus:border-[var(--accent)]"
        />
      </label>

      {#if error}
        <p class="text-xs text-[var(--loss)]">{error}</p>
      {/if}
      {#if successMessage}
        <p class="text-xs text-[var(--gain)] inline-flex items-center gap-1.5">
          <CheckCircle2 class="w-4 h-4" />
          {successMessage}
        </p>
      {/if}

      <button
        type="submit"
        disabled={saving}
        class="w-full py-3 rounded-xl bg-[var(--accent)] text-[var(--accent-fg)] text-sm font-semibold cursor-pointer disabled:opacity-50"
      >
        {saving ? "Saving…" : "Save Transaction"}
      </button>
    </form>
  {/if}
</div>
