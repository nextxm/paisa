<script lang="ts">
  import { page } from "$app/stores";
  import { onDestroy, onMount } from "svelte";
  import { Bookmark, Download, Pencil, Search, SlidersHorizontal, Trash2, X } from "lucide-svelte";
  import AutocompleteInput from "$lib/components/AutocompleteInput.svelte";
  import TransactionDrawer from "$lib/components/TransactionDrawer.svelte";
  import {
    apiDelete,
    apiGet,
    apiPost,
    featuresStore,
    formatMoney,
    formatShortDate,
    runtime,
    triggerSync,
    type Transaction
  } from "$lib/api";
  import { isFeatureEnabled } from "$lib/features";
  import IncludeClosedToggle from "$lib/components/IncludeClosedToggle.svelte";
  import { filterClosedAccountNames, includeClosedAccounts } from "$lib/closed_accounts";

  let { embedded = false }: { embedded?: boolean } = $props();

  interface SavedSearch {
    name: string;
    query: string;
    fromDate: string;
    toDate: string;
    accountFilter: string;
    tagFilter: string;
    amountMin?: string;
    amountMax?: string;
    commodityFilter?: string;
    statusFilter?: string;
  }

  const PAGE_SIZE = 100;

  let transactions = $state<Transaction[]>([]);
  let totalCount = $state(0);
  let runningBalances = $state<Record<string, number>>({});
  let runningBalanceByCommodity = $state<Record<string, Record<string, number>>>({});
  let runningBalanceCommodity = $state("");
  let filteredTotal = $state<number | null>(null);
  let filteredTotals = $state<Record<string, number>>({});
  let runningBalanceMode = $state<"account" | "filtered" | "">("");
  let loadingMore = $state(false);
  let query = $state("");
  let fromDate = $state("");
  let toDate = $state("");
  let accountFilter = $state($page.url.searchParams.get("account") || "");
  let tagFilter = $state("");
  let backendTags = $state<string[]>([]);
  let amountMin = $state("");
  let amountMax = $state("");
  let commodityFilter = $state("");
  let statusFilter = $state("");
  let savedSearches = $state<SavedSearch[]>([]);
  let reloadTimer: ReturnType<typeof setTimeout> | null = null;

  let bulkOpen = $state(false);
  let bulkAction = $state<"rename_account" | "rename_payee">("rename_payee");
  let bulkFrom = $state("");
  let bulkTo = $state("");
  let bulkRunning = $state(false);

  let rulesOpen = $state(false);
  let rules = $state<
    Array<{
      id: string;
      name?: string;
      payee_pattern?: string;
      target_account?: string;
      enabled?: boolean;
    }>
  >([]);
  let newRuleName = $state("");
  let newRulePayee = $state("");
  let newRuleAccount = $state("Expenses:Misc");
  let rulesSaving = $state(false);

  let loading = $state(true);
  let error = $state<string | null>(null);
  let selectedTransaction = $state<Transaction | null>(null);

  let selectedIds = $state<Record<string, boolean>>({});
  let triageTag = $state("");
  let triageFromAccount = $state("");
  let triageToAccount = $state("");
  let triageMode = $state<"tag" | "account">("tag");
  let triageRunning = $state(false);
  let triageStatus = $state<string | null>(null);

  let openAccountOpen = $state(false);
  let newAccountName = $state("");
  let newAccountDate = $state(new Date().toISOString().slice(0, 10));
  let newAccountCurrency = $state(runtime.defaultCurrency || "INR");
  let openingAccount = $state(false);
  let openAccountStatus = $state<string | null>(null);

  async function submitOpenAccount() {
    if (!newAccountName.trim()) return;
    openingAccount = true;
    openAccountStatus = null;
    try {
      const res = await apiPost<{ directive?: string }>("/api/account/lifecycle", {
        action: "open",
        account: newAccountName.trim(),
        date: newAccountDate,
        currency: newAccountCurrency.trim()
      });
      openAccountStatus = `Opened account: ${res.directive || newAccountName.trim()}`;
      newAccountName = "";
      openAccountOpen = false;
      await triggerSync();
      await loadTransactions();
    } catch (e) {
      openAccountStatus = e instanceof Error ? e.message : "Failed to open account.";
    } finally {
      openingAccount = false;
    }
  }

  function buildTransactionQueryParams(offset: number): URLSearchParams {
    const params = new URLSearchParams();
    if (query.trim()) params.set("q", query.trim());
    if (fromDate) params.set("date_from", fromDate);
    if (toDate) params.set("date_to", toDate);
    if (accountFilter) params.set("account", accountFilter);
    if (tagFilter) params.set("tag", tagFilter);
    if (commodityFilter) params.set("commodity", commodityFilter);
    if (amountMin.trim()) params.set("amount_min", amountMin.trim());
    if (amountMax.trim()) params.set("amount_max", amountMax.trim());
    if (statusFilter) params.set("status", statusFilter);
    params.set("limit", String(PAGE_SIZE));
    params.set("offset", String(offset));
    return params;
  }

  let txRequestSeq = 0;

  async function loadTransactions(append = false) {
    const reqSeq = ++txRequestSeq;
    if (append) {
      loadingMore = true;
    } else {
      loading = true;
    }
    error = null;
    try {
      const offset = append ? transactions.length : 0;
      const params = buildTransactionQueryParams(offset);
      const res = await apiGet<{
        transactions?: Transaction[];
        total_count?: number;
        running_balances?: Record<string, number>;
        running_balance_by_commodity?: Record<string, Record<string, number>>;
        running_balance_commodity?: string;
        filtered_total?: number;
        filtered_totals?: Record<string, number>;
        running_balance_mode?: "account" | "filtered" | "";
      }>(`/api/transaction?${params.toString()}`, append ? { background: true } : undefined);
      if (reqSeq !== txRequestSeq) return;
      const batch = res.transactions || [];
      transactions = append ? [...transactions, ...batch] : batch;
      runningBalances = append
        ? { ...runningBalances, ...(res.running_balances || {}) }
        : res.running_balances || {};
      runningBalanceByCommodity = append
        ? { ...runningBalanceByCommodity, ...(res.running_balance_by_commodity || {}) }
        : res.running_balance_by_commodity || {};
      runningBalanceCommodity = res.running_balance_commodity || "";
      filteredTotal = res.filtered_total ?? null;
      filteredTotals = res.filtered_totals || {};
      runningBalanceMode = res.running_balance_mode || "";
      totalCount = res.total_count ?? transactions.length;
    } catch (e) {
      if (reqSeq !== txRequestSeq) return;
      error = e instanceof Error ? e.message : "Failed to load transactions";
    } finally {
      if (reqSeq === txRequestSeq) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  onDestroy(() => {
    if (reloadTimer) {
      clearTimeout(reloadTimer);
      reloadTimer = null;
    }
  });

  function triggerReload(immediate = false) {
    if (reloadTimer) {
      clearTimeout(reloadTimer);
      reloadTimer = null;
    }
    if (immediate) {
      void loadTransactions(false);
      return;
    }
    reloadTimer = setTimeout(() => {
      reloadTimer = null;
      void loadTransactions(false);
    }, 250);
  }

  onMount(() => {
    try {
      const raw = localStorage.getItem("paisa-v2-saved-searches");
      if (raw) savedSearches = JSON.parse(raw);
    } catch {}
    void apiGet<{ tags?: Array<{ tag: string; count: number }>; links?: string[] }>("/api/tags", {
      background: true
    })
      .then((res) => {
        const list = [
          ...(res.tags || []).map((t) => t.tag),
          ...(res.links || []).map((l) => `^${l}`)
        ];
        backendTags = list;
      })
      .catch(() => {});
    void loadTransactions();
  });

  const allAccounts = $derived.by(() => {
    const set = new Set<string>(runtime.accounts || []);
    for (const tx of transactions) {
      for (const p of tx.postings || []) {
        if (p.account) set.add(p.account);
      }
    }
    return Array.from(set).sort();
  });

  const allTags = $derived.by(() => {
    const set = new Set<string>(backendTags);
    for (const tx of transactions) {
      for (const t of tx.tags || []) set.add(t);
      for (const l of tx.links || []) set.add(`^${l}`);
    }
    return Array.from(set).sort();
  });

  const allCommodities = $derived.by(() => {
    const set = new Set<string>(runtime.commodities || []);
    if (runtime.defaultCurrency) set.add(runtime.defaultCurrency);
    for (const tx of transactions) {
      for (const p of tx.postings || []) {
        if (p.commodity) set.add(p.commodity);
      }
    }
    return Array.from(set).sort();
  });

  const filtered = $derived(transactions);

  let viewMode = $state<"transactions" | "postings">("transactions");
  const visible = $derived(filtered);
  const visiblePostings = $derived.by(() => {
    const rows: Array<{ tx: Transaction; posting: Transaction["postings"][number] }> = [];
    for (const tx of filtered) {
      for (const p of tx.postings || []) {
        if (
          accountFilter &&
          p.account !== accountFilter &&
          !p.account.startsWith(accountFilter + ":")
        ) {
          continue;
        }
        rows.push({ tx, posting: p });
      }
    }
    return rows;
  });

  function saveCurrentSearch() {
    const label =
      query ||
      accountFilter ||
      tagFilter ||
      commodityFilter ||
      statusFilter ||
      (amountMin || amountMax ? `${amountMin || "0"}..${amountMax || "∞"}` : "") ||
      "Filtered View";
    const entry: SavedSearch = {
      name: label,
      query,
      fromDate,
      toDate,
      accountFilter,
      tagFilter,
      amountMin,
      amountMax,
      commodityFilter,
      statusFilter
    };
    savedSearches = [entry, ...savedSearches.filter((s) => s.name !== label)].slice(0, 8);
    try {
      localStorage.setItem("paisa-v2-saved-searches", JSON.stringify(savedSearches));
    } catch {}
  }

  function applySavedSearch(s: SavedSearch) {
    query = s.query || "";
    fromDate = s.fromDate || "";
    toDate = s.toDate || "";
    accountFilter = s.accountFilter || "";
    tagFilter = s.tagFilter || "";
    amountMin = s.amountMin || "";
    amountMax = s.amountMax || "";
    commodityFilter = s.commodityFilter || "";
    statusFilter = s.statusFilter || "";
    triggerReload(true);
  }

  function removeSavedSearch(name: string) {
    savedSearches = savedSearches.filter((s) => s.name !== name);
    try {
      localStorage.setItem("paisa-v2-saved-searches", JSON.stringify(savedSearches));
    } catch {}
  }

  async function applyBulkReplace() {
    if (!bulkFrom.trim() || !bulkTo.trim()) return;
    bulkRunning = true;
    error = null;
    try {
      const res = await apiPost<{
        success?: boolean;
        message?: string;
        errors?: Array<{ message?: string }>;
      }>(
        "/api/editor/bulk_replace",
        { action: bulkAction, from: bulkFrom.trim(), to: bulkTo.trim() },
        { background: true }
      );
      if (!res?.success) {
        const firstErr = res?.errors?.[0]?.message;
        throw new Error(firstErr || res?.message || "Bulk replace failed");
      }
      await triggerSync({ journal: true });
      bulkOpen = false;
      await loadTransactions();
    } catch (e) {
      error = e instanceof Error ? e.message : "Bulk replace failed";
    } finally {
      bulkRunning = false;
    }
  }

  function exportCSV() {
    const rows = [
      ["Date", "Payee", "Narration", "Account", "Amount", "Commodity"].join(","),
      ...filtered.map((tx) => {
        const p = tx.postings[0];
        const esc = (s: string) => `"${(s || "").replaceAll('"', '""')}"`;
        return [
          tx.date,
          esc(tx.payee || ""),
          esc(tx.narration || ""),
          esc(p?.account || ""),
          p?.amount ?? 0,
          p?.commodity || runtime.defaultCurrency
        ].join(",");
      })
    ].join("\n");

    const blob = new Blob([rows], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "paisa-transactions.csv";
    link.click();
    URL.revokeObjectURL(url);
  }

  function exportJSON() {
    const blob = new Blob([JSON.stringify(filtered, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "paisa-transactions.json";
    link.click();
    URL.revokeObjectURL(url);
  }

  const selectedVisibleTxs = $derived(
    visible.filter((tx) => selectedIds[String(tx.id)] && tx.fileName && tx.beginLine && tx.endLine)
  );

  const allVisibleSelected = $derived(
    visible.length > 0 && visible.every((tx) => Boolean(selectedIds[String(tx.id)]))
  );

  function toggleSelectAllVisible() {
    if (allVisibleSelected) {
      selectedIds = {};
      return;
    }
    const next: Record<string, boolean> = {};
    for (const tx of visible) {
      if (tx.fileName && tx.beginLine && tx.endLine) {
        next[String(tx.id)] = true;
      }
    }
    selectedIds = next;
  }

  async function runBulkTriage(
    action: "set_status" | "add_tag" | "remove_tag" | "replace_account",
    extra: { status?: string; tag?: string; from_account?: string; to_account?: string } = {}
  ) {
    if (selectedVisibleTxs.length === 0) return;
    triageRunning = true;
    triageStatus = null;
    try {
      const res = await apiPost<{ updated_count?: number }>("/api/transaction/bulk-triage", {
        items: selectedVisibleTxs.map((tx) => ({
          file_name: tx.fileName!,
          begin_line: tx.beginLine!,
          end_line: tx.endLine!
        })),
        action,
        ...extra
      });
      triageStatus = `Updated ${res.updated_count ?? 0} transaction(s).`;
      selectedIds = {};
      await triggerSync();
      await loadTransactions();
    } catch (e) {
      triageStatus = e instanceof Error ? e.message : "Bulk triage failed.";
    } finally {
      triageRunning = false;
    }
  }
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      {#if !embedded}
        <h1 class="text-xl font-semibold tracking-tight">Transactions &amp; Postings</h1>
      {/if}
      <p class="text-xs text-[var(--muted)] mt-0.5 tabular-nums">
        {#if viewMode === "postings"}
          Showing {visiblePostings.length.toLocaleString()} postings across {visible.length.toLocaleString()}
          of {totalCount.toLocaleString()} matching transactions
        {:else if totalCount > visible.length}
          Showing {visible.length.toLocaleString()} of {totalCount.toLocaleString()} matching transactions
        {:else}
          {totalCount.toLocaleString()} matching transactions
        {/if}
        {#if accountFilter.trim() && (Object.keys(filteredTotals).length > 0 || filteredTotal !== null)}
          ·
          <span class="font-medium text-[var(--text)]">
            {runningBalanceMode === "filtered" ? "Filtered Total" : "Account Balance"}:
            {#if Object.keys(filteredTotals).length > 0}
              {Object.entries(filteredTotals)
                .map(([comm, val]) => formatMoney(val, comm || undefined))
                .join(" · ")}
            {:else if filteredTotal !== null}
              {formatMoney(filteredTotal, runningBalanceCommodity || undefined)}
            {/if}
          </span>
        {/if}
      </p>
    </div>

    <div
      class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs"
    >
      <button
        type="button"
        onclick={() => (viewMode = "transactions")}
        class="px-3 py-1.5 rounded-md cursor-pointer {viewMode === 'transactions'
          ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
          : 'text-[var(--muted)]'}"
      >
        Transactions
      </button>
      <button
        type="button"
        onclick={() => (viewMode = "postings")}
        class="px-3 py-1.5 rounded-md cursor-pointer {viewMode === 'postings'
          ? 'bg-[var(--surface-elevated)] font-semibold text-[var(--text)]'
          : 'text-[var(--muted)]'}"
      >
        Postings
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      {#if !runtime.readonly}
        {#if isFeatureEnabled($featuresStore, "transactions_tools", "lifecycle")}
          <button
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
            onclick={() => {
              openAccountOpen = !openAccountOpen;
              openAccountStatus = null;
            }}
          >
            <span>+ New Account</span>
          </button>
        {/if}
        {#if isFeatureEnabled($featuresStore, "transactions_tools", "bulk_triage")}
          <button
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
            onclick={() => (bulkOpen = !bulkOpen)}
          >
            <Pencil class="w-3.5 h-3.5" />
            <span>Bulk Edit</span>
          </button>
        {/if}
      {/if}
      {#if isFeatureEnabled($featuresStore, "transactions_tools", "rules")}
        <button
          type="button"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
          onclick={async () => {
            rulesOpen = !rulesOpen;
            if (rulesOpen && rules.length === 0) {
              const r = await apiGet<{ rules?: typeof rules }>("/api/rules").catch(() => ({
                rules: []
              }));
              rules = r.rules || [];
            }
          }}
        >
          <SlidersHorizontal class="w-3.5 h-3.5" />
          <span>Rules</span>
        </button>
      {/if}
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        onclick={async () => {
          const res = await apiGet<{ balancedPostings?: unknown[] }>(
            "/api/transaction/balanced"
          ).catch(() => null);
          if (!res) return;
          const blob = new Blob([JSON.stringify(res.balancedPostings || [], null, 2)], {
            type: "application/json"
          });
          const url = URL.createObjectURL(blob);
          const a = document.createElement("a");
          a.href = url;
          a.download = "paisa-balanced-postings.json";
          a.click();
          URL.revokeObjectURL(url);
        }}
      >
        <Download class="w-3.5 h-3.5" />
        <span>Balanced</span>
      </button>
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        onclick={exportCSV}
      >
        <Download class="w-3.5 h-3.5" />
        <span>CSV</span>
      </button>
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--surface)] border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        onclick={exportJSON}
      >
        <Download class="w-3.5 h-3.5" />
        <span>JSON</span>
      </button>
    </div>
  </div>

  {#if (openAccountOpen && !runtime.readonly) || openAccountStatus}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      {#if openAccountOpen && !runtime.readonly}
        <div class="flex flex-wrap items-end gap-3">
          <label class="flex-1 min-w-52 space-y-1">
            <span class="block text-[var(--muted)]">Account Name</span>
            <input
              type="text"
              bind:value={newAccountName}
              placeholder="Assets:Bank:HDFC"
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
          <label class="space-y-1">
            <span class="block text-[var(--muted)]">Open Date</span>
            <input
              type="date"
              bind:value={newAccountDate}
              class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
          <label class="w-24 space-y-1">
            <span class="block text-[var(--muted)]">Currency</span>
            <input
              type="text"
              bind:value={newAccountCurrency}
              placeholder="INR"
              class="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
          <button
            type="button"
            disabled={openingAccount || !newAccountName.trim()}
            onclick={submitOpenAccount}
            class="px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
          >
            {openingAccount ? "Opening…" : "Open Account"}
          </button>
        </div>
      {/if}
      {#if openAccountStatus}
        <p class="text-[var(--muted)]">{openAccountStatus}</p>
      {/if}
    </div>
  {/if}

  {#if rulesOpen}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      <div class="font-semibold">Auto-Categorization Rules ({rules.length})</div>
      {#if !runtime.readonly}
        <div class="flex flex-wrap items-center gap-2">
          <input
            type="text"
            bind:value={newRuleName}
            placeholder="Rule name…"
            class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
          <input
            type="text"
            bind:value={newRulePayee}
            placeholder="Match payee…"
            class="flex-1 min-w-36 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
          <input
            type="text"
            bind:value={newRuleAccount}
            placeholder="Target account…"
            class="flex-1 min-w-36 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
          <button
            type="button"
            disabled={rulesSaving || !newRulePayee.trim()}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            onclick={async () => {
              rulesSaving = true;
              error = null;
              try {
                await apiPost(
                  "/api/rules",
                  {
                    name: newRuleName.trim() || `Rule: ${newRulePayee.trim()}`,
                    payee_pattern: newRulePayee.trim(),
                    target_account: newRuleAccount.trim(),
                    enabled: true
                  },
                  { background: true }
                );
                newRuleName = "";
                newRulePayee = "";
                const r = await apiGet<{ rules?: typeof rules }>("/api/rules");
                rules = r.rules || [];
              } catch (e) {
                error = e instanceof Error ? e.message : "Failed to add rule";
              } finally {
                rulesSaving = false;
              }
            }}
          >
            Add Rule
          </button>
        </div>
      {/if}
      {#if rules.length > 0}
        <div class="divide-y divide-[var(--border)] max-h-48 overflow-y-auto">
          {#each rules as rule}
            <div class="py-1.5 flex items-center justify-between gap-2">
              <div class="truncate">
                <span class="font-medium">{rule.name || rule.payee_pattern}</span>
                <span class="text-[var(--muted)] ml-2">→ {rule.target_account}</span>
              </div>
              {#if !runtime.readonly}
                <button
                  type="button"
                  class="text-[var(--loss)] hover:underline cursor-pointer shrink-0"
                  onclick={async () => {
                    error = null;
                    try {
                      await apiDelete(`/api/rules/${encodeURIComponent(rule.id)}`, undefined, {
                        background: true
                      });
                      rules = rules.filter((r) => r.id !== rule.id);
                    } catch (e) {
                      error = e instanceof Error ? e.message : "Failed to delete rule";
                    }
                  }}
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  {/if}

  {#if bulkOpen}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3 text-xs">
      <div class="font-semibold">Bulk Replace Across Ledger</div>
      <div class="flex flex-wrap items-center gap-2">
        <select
          bind:value={bulkAction}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
        >
          <option value="rename_payee">Rename Payee / Text</option>
          <option value="rename_account">Rename Account</option>
        </select>
        {#if bulkAction === "rename_account"}
          <div class="flex-1 min-w-40">
            <AutocompleteInput
              value={bulkFrom}
              suggestions={allAccounts}
              placeholder="Find exact text…"
              inputClass="w-full px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
              onChange={(next) => (bulkFrom = next)}
            />
          </div>
        {:else}
          <input
            type="text"
            bind:value={bulkFrom}
            placeholder="Find exact text…"
            class="flex-1 min-w-40 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        {/if}
        <input
          type="text"
          bind:value={bulkTo}
          placeholder="Replace with…"
          class="flex-1 min-w-40 px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
        />
        <button
          type="button"
          disabled={bulkRunning}
          class="px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
          onclick={applyBulkReplace}
        >
          {bulkRunning ? "Applying…" : "Apply"}
        </button>
      </div>
    </div>
  {/if}

  <!-- Filter Bar -->
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 flex flex-wrap items-center gap-2.5"
  >
    <div class="relative flex-1 min-w-48">
      <Search class="w-4 h-4 text-[var(--muted)] absolute left-3 top-1/2 -translate-y-1/2" />
      <input
        type="search"
        bind:value={query}
        oninput={() => triggerReload(false)}
        placeholder="Search payee, narration, or account…"
        class="w-full pl-9 pr-3 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none focus:border-[var(--accent)]"
      />
    </div>

    <input
      type="date"
      bind:value={fromDate}
      onchange={() => triggerReload(true)}
      aria-label="From date"
      class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
    />
    <input
      type="date"
      bind:value={toDate}
      onchange={() => triggerReload(true)}
      aria-label="To date"
      class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
    />
    <select
      bind:value={accountFilter}
      onchange={() => triggerReload(true)}
      aria-label="Filter by account"
      class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none max-w-48"
    >
      <option value="">All accounts</option>
      {#each filterClosedAccountNames(allAccounts, runtime.closedAccounts, $includeClosedAccounts) as acc}
        <option value={acc}>{acc}</option>
      {/each}
    </select>
    <IncludeClosedToggle />

    <select
      bind:value={statusFilter}
      onchange={() => triggerReload(true)}
      aria-label="Filter by status"
      class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
    >
      <option value="">All statuses</option>
      <option value="cleared">Cleared (*)</option>
      <option value="pending">Pending (!)</option>
      <option value="unmarked">Unmarked</option>
    </select>

    {#if allCommodities.length > 0}
      <select
        bind:value={commodityFilter}
        onchange={() => triggerReload(true)}
        aria-label="Filter by commodity"
        class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
      >
        <option value="">All commodities</option>
        {#each allCommodities as comm}
          <option value={comm}>{comm}</option>
        {/each}
      </select>
    {/if}

    <input
      type="number"
      min="0"
      step="any"
      bind:value={amountMin}
      oninput={() => triggerReload(false)}
      placeholder="Min amt"
      aria-label="Minimum amount"
      class="w-24 px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none tabular-nums"
    />
    <input
      type="number"
      min="0"
      step="any"
      bind:value={amountMax}
      oninput={() => triggerReload(false)}
      placeholder="Max amt"
      aria-label="Maximum amount"
      class="w-24 px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none tabular-nums"
    />

    {#if allTags.length > 0}
      <select
        bind:value={tagFilter}
        onchange={() => triggerReload(true)}
        aria-label="Filter by tag"
        class="px-2.5 py-1.5 rounded-lg text-xs bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
      >
        <option value="">All tags</option>
        {#each allTags as t}
          <option value={t}>#{t}</option>
        {/each}
      </select>
    {/if}

    {#if query || fromDate || toDate || accountFilter || tagFilter || commodityFilter || amountMin || amountMax || statusFilter}
      <button
        type="button"
        class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-xs border border-[var(--border)] hover:bg-[var(--surface-elevated)] cursor-pointer"
        onclick={saveCurrentSearch}
      >
        <Bookmark class="w-3 h-3" />
        <span>Save</span>
      </button>
      <button
        type="button"
        class="px-2.5 py-1.5 rounded-lg text-xs text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
        onclick={() => {
          query = "";
          fromDate = "";
          toDate = "";
          accountFilter = "";
          tagFilter = "";
          commodityFilter = "";
          amountMin = "";
          amountMax = "";
          statusFilter = "";
          triggerReload(true);
        }}
      >
        Clear
      </button>
    {/if}
  </div>

  {#if savedSearches.length > 0 && isFeatureEnabled($featuresStore, "transactions_tools", "saved_searches")}
    <div class="flex flex-wrap items-center gap-1.5 text-xs">
      {#each savedSearches as s}
        <span
          class="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-[var(--surface)] border border-[var(--border)]"
        >
          <button
            type="button"
            class="cursor-pointer hover:text-[var(--accent)]"
            onclick={() => applySavedSearch(s)}
          >
            {s.name}
          </button>
          <button
            type="button"
            class="text-[var(--muted)] hover:text-[var(--loss)] cursor-pointer"
            onclick={() => removeSavedSearch(s.name)}
            aria-label="Remove saved search"
          >
            <X class="w-3 h-3" />
          </button>
        </span>
      {/each}
    </div>
  {/if}

  {#if loading}
    <div
      class="h-64 rounded-xl bg-[var(--surface)] border border-[var(--border)] animate-pulse"
    ></div>
  {:else if error}
    <div class="rounded-xl border border-[var(--loss)]/30 bg-[var(--loss)]/10 p-4 text-sm">
      <p class="font-medium text-[var(--loss)]">Could not load transactions</p>
      <p class="text-xs text-[var(--muted)] mt-1">{error}</p>
    </div>
  {:else if viewMode === "postings"}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              <th class="py-2.5 px-4 font-medium">Date</th>
              <th class="py-2.5 px-4 font-medium">Account</th>
              <th class="py-2.5 px-4 font-medium">Payee / Narration</th>
              <th class="py-2.5 px-4 text-right font-medium">Original / FX</th>
              <th class="py-2.5 px-4 text-right font-medium">Default ({runtime.defaultCurrency})</th
              >
              {#if accountFilter.trim()}
                <th class="py-2.5 px-4 text-right font-medium">
                  {runningBalanceMode === "filtered" ? "Running Total" : "Balance"}
                </th>
              {/if}
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each visiblePostings as row}
              {@const p = row.posting}
              {@const isForeign =
                Boolean(p.commodity) &&
                p.commodity !== runtime.defaultCurrency &&
                p.quantity !== undefined}
              {@const fxRate =
                isForeign && Math.abs(p.quantity || 0) > 0
                  ? Math.abs((p.amount || 0) / (p.quantity || 1))
                  : null}
              <tr
                class="hover:bg-[var(--surface-elevated)]/50 transition-colors cursor-pointer"
                onclick={() => (selectedTransaction = row.tx)}
              >
                <td class="py-2 px-4 text-xs text-[var(--muted)] whitespace-nowrap">
                  {formatShortDate(row.tx.date)}
                </td>
                <td class="py-2 px-4 text-xs font-medium">{p.account}</td>
                <td class="py-2 px-4 text-xs text-[var(--muted)] max-w-xs truncate">
                  {row.tx.payee || row.tx.narration || "—"}
                </td>
                <td class="py-2 px-4 text-right text-xs whitespace-nowrap text-[var(--muted)]">
                  {#if isForeign}
                    <span class="font-medium text-[var(--text)]">
                      {formatMoney(p.quantity ?? 0, p.commodity)}
                    </span>
                    {#if fxRate !== null}
                      <span class="ml-1 text-[10px]">(@ {fxRate.toFixed(2)})</span>
                    {/if}
                  {:else}
                    <span>—</span>
                  {/if}
                </td>
                <td
                  class="py-2 px-4 text-right text-xs font-semibold whitespace-nowrap {(p.amount ||
                    0) < 0
                    ? 'text-[var(--loss)]'
                    : 'text-[var(--gain)]'}"
                >
                  {formatMoney(p.amount)}
                </td>
                {#if accountFilter.trim()}
                  {@const acctNorm = accountFilter.trim().toLowerCase()}
                  {@const matchesAcct =
                    p.account.toLowerCase() === acctNorm ||
                    p.account.toLowerCase().startsWith(acctNorm + ":")}
                  {@const balMap = runningBalanceByCommodity[String(row.tx.id)]}
                  {@const commKey = (p.commodity || "").trim()}
                  <td
                    class="py-2 px-4 text-right text-xs font-medium whitespace-nowrap text-[var(--text)]"
                  >
                    {#if matchesAcct && balMap && balMap[commKey] !== undefined}
                      {formatMoney(balMap[commKey], commKey || undefined)}
                    {:else if matchesAcct && runningBalances[String(row.tx.id)] !== undefined}
                      {formatMoney(
                        runningBalances[String(row.tx.id)],
                        runningBalanceCommodity || undefined
                      )}
                    {:else}
                      —
                    {/if}
                  </td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {:else}
    {#if !runtime.readonly && (selectedVisibleTxs.length > 0 || triageStatus)}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--accent)]/40 p-3 flex flex-wrap items-center gap-2.5 text-xs"
      >
        <span class="font-semibold text-[var(--accent)]">
          {selectedVisibleTxs.length} selected
        </span>
        {#if selectedVisibleTxs.length > 0}
          <button
            type="button"
            disabled={triageRunning}
            onclick={() => runBulkTriage("set_status", { status: "*" })}
            class="px-2.5 py-1 rounded-md border border-[var(--border)] bg-[var(--surface-elevated)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
          >
            Mark Cleared (*)
          </button>
          <button
            type="button"
            disabled={triageRunning}
            onclick={() => runBulkTriage("set_status", { status: "!" })}
            class="px-2.5 py-1 rounded-md border border-[var(--border)] bg-[var(--surface-elevated)] hover:border-[var(--accent)] cursor-pointer disabled:opacity-50"
          >
            Mark Pending (!)
          </button>
          <select
            bind:value={triageMode}
            class="px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)]"
          >
            <option value="tag">Tag</option>
            <option value="account">Move Account</option>
          </select>
          {#if triageMode === "tag"}
            <input
              type="text"
              bind:value={triageTag}
              placeholder="#tag"
              class="w-28 px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
            <button
              type="button"
              disabled={triageRunning || !triageTag.trim()}
              onclick={() => runBulkTriage("add_tag", { tag: triageTag })}
              class="px-2.5 py-1 rounded-md bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            >
              Add Tag
            </button>
            <button
              type="button"
              disabled={triageRunning || !triageTag.trim()}
              onclick={() => runBulkTriage("remove_tag", { tag: triageTag })}
              class="px-2.5 py-1 rounded-md border border-[var(--border)] hover:border-[var(--loss)] text-[var(--loss)] cursor-pointer disabled:opacity-50"
            >
              Remove Tag
            </button>
          {:else}
            <div class="w-44">
              <AutocompleteInput
                value={triageFromAccount}
                suggestions={allAccounts}
                placeholder="From account…"
                inputClass="w-full px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
                onChange={(next) => (triageFromAccount = next)}
              />
            </div>
            <div class="w-44">
              <AutocompleteInput
                value={triageToAccount}
                suggestions={allAccounts}
                placeholder="To account…"
                inputClass="w-full px-2 py-1 rounded-md bg-[var(--surface-elevated)] border border-[var(--border)] text-xs"
                onChange={(next) => (triageToAccount = next)}
              />
            </div>
            <button
              type="button"
              disabled={triageRunning || !triageFromAccount.trim() || !triageToAccount.trim()}
              onclick={() =>
                runBulkTriage("replace_account", {
                  from_account: triageFromAccount,
                  to_account: triageToAccount
                })}
              class="px-2.5 py-1 rounded-md bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer disabled:opacity-50"
            >
              Move
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (selectedIds = {})}
            class="ml-auto text-[var(--muted)] hover:text-[var(--text)] cursor-pointer"
          >
            Clear selection
          </button>
        {/if}
        {#if triageStatus}
          <span class="text-[var(--muted)] ml-auto">{triageStatus}</span>
        {/if}
      </div>
    {/if}

    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              {#if !runtime.readonly}
                <th class="py-2.5 px-3 w-8">
                  <input
                    type="checkbox"
                    checked={allVisibleSelected}
                    onchange={toggleSelectAllVisible}
                    aria-label="Select all visible transactions"
                  />
                </th>
              {/if}
              <th class="py-2.5 px-4 font-medium">Date</th>
              <th class="py-2.5 px-4 font-medium">Payee / Narration</th>
              <th class="py-2.5 px-4 font-medium">Postings (Debit / Credit)</th>
              <th class="py-2.5 px-4 text-right font-medium">Original / FX</th>
              <th class="py-2.5 px-4 text-right font-medium">Default ({runtime.defaultCurrency})</th
              >
              {#if accountFilter.trim()}
                <th class="py-2.5 px-4 text-right font-medium">
                  {runningBalanceMode === "filtered" ? "Running Total" : "Balance"}
                </th>
              {/if}
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each visible as tx (tx.id)}
              <tr
                class="hover:bg-[var(--surface-elevated)]/50 transition-colors cursor-pointer align-top"
                onclick={() => (selectedTransaction = tx)}
              >
                {#if !runtime.readonly}
                  <td
                    class="py-2.5 px-3"
                    onclick={(e) => {
                      e.stopPropagation();
                    }}
                  >
                    {#if tx.fileName && tx.beginLine && tx.endLine}
                      <input
                        type="checkbox"
                        checked={Boolean(selectedIds[String(tx.id)])}
                        onchange={(e) => {
                          selectedIds = {
                            ...selectedIds,
                            [String(tx.id)]: e.currentTarget.checked
                          };
                        }}
                        aria-label={`Select ${tx.payee || tx.date}`}
                      />
                    {/if}
                  </td>
                {/if}
                <td class="py-2.5 px-4 text-xs text-[var(--muted)] whitespace-nowrap">
                  {formatShortDate(tx.date)}
                </td>
                <td class="py-2.5 px-4 font-medium max-w-xs">
                  <div class="truncate">{tx.payee || "—"}</div>
                  {#if tx.narration}
                    <div class="text-xs font-normal text-[var(--muted)] truncate">
                      {tx.narration}
                    </div>
                  {/if}
                  {#if (tx.tags && tx.tags.length > 0) || (tx.links && tx.links.length > 0)}
                    <div class="flex flex-wrap gap-1 mt-1">
                      {#each tx.tags || [] as t}
                        <button
                          type="button"
                          onclick={(e) => {
                            e.stopPropagation();
                            tagFilter = tagFilter === t ? "" : t;
                            triggerReload(true);
                          }}
                          class="px-1.5 py-0.5 rounded bg-[var(--accent)]/10 text-[var(--accent)] text-[10px] font-medium hover:bg-[var(--accent)]/20 cursor-pointer"
                        >
                          #{t}
                        </button>
                      {/each}
                      {#each tx.links || [] as l}
                        <button
                          type="button"
                          onclick={(e) => {
                            e.stopPropagation();
                            const tok = `^${l}`;
                            tagFilter = tagFilter === tok ? "" : tok;
                            triggerReload(true);
                          }}
                          class="px-1.5 py-0.5 rounded bg-sky-500/10 text-sky-600 dark:text-sky-400 text-[10px] font-medium hover:bg-sky-500/20 cursor-pointer"
                        >
                          ^{l}
                        </button>
                      {/each}
                    </div>
                  {/if}
                </td>
                <td class="py-2.5 px-4 text-xs space-y-1">
                  {#each tx.postings as p}
                    <div class="truncate text-[var(--muted)]" title={p.account}>
                      <span
                        class="inline-block w-1.5 h-1.5 rounded-full mr-1.5 {(p.amount || 0) >= 0
                          ? 'bg-[var(--gain)]'
                          : 'bg-[var(--loss)]'}"
                      ></span>
                      {p.account}
                    </div>
                  {/each}
                </td>
                <td class="py-2.5 px-4 text-right text-xs whitespace-nowrap space-y-1">
                  {#each tx.postings as p}
                    {@const isForeign =
                      Boolean(p.commodity) &&
                      p.commodity !== runtime.defaultCurrency &&
                      p.quantity !== undefined}
                    {@const fxRate =
                      isForeign && Math.abs(p.quantity || 0) > 0
                        ? Math.abs((p.amount || 0) / (p.quantity || 1))
                        : null}
                    <div class="text-[var(--muted)]">
                      {#if isForeign}
                        <span class="font-medium text-[var(--text)]">
                          {formatMoney(p.quantity ?? 0, p.commodity)}
                        </span>
                        {#if fxRate !== null}
                          <span class="ml-1 text-[10px]">
                            (@ {fxRate.toFixed(2)})
                          </span>
                        {/if}
                      {:else}
                        <span>—</span>
                      {/if}
                    </div>
                  {/each}
                </td>
                <td class="py-2.5 px-4 text-right font-medium whitespace-nowrap space-y-1 text-xs">
                  {#each tx.postings as p}
                    <div class={(p.amount || 0) < 0 ? "text-[var(--loss)]" : "text-[var(--gain)]"}>
                      {formatMoney(p.amount)}
                    </div>
                  {/each}
                </td>
                {#if accountFilter.trim()}
                  {@const balMap = runningBalanceByCommodity[String(tx.id)]}
                  <td
                    class="py-2.5 px-4 text-right font-medium whitespace-nowrap text-xs text-[var(--text)] space-y-1"
                  >
                    {#if balMap && Object.keys(balMap).length > 0}
                      {#each Object.entries(balMap) as [comm, val]}
                        <div>{formatMoney(val, comm || undefined)}</div>
                      {/each}
                    {:else if runningBalances[String(tx.id)] !== undefined}
                      {formatMoney(
                        runningBalances[String(tx.id)],
                        runningBalanceCommodity || undefined
                      )}
                    {:else}
                      —
                    {/if}
                  </td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  {#if !loading && !error && transactions.length < totalCount}
    <div
      class="flex items-center justify-between gap-3 rounded-xl bg-[var(--surface)] border border-[var(--border)] px-4 py-3 text-xs"
    >
      <span class="text-[var(--muted)] tabular-nums">
        Loaded {transactions.length.toLocaleString()} of {totalCount.toLocaleString()} matching transactions
      </span>
      <button
        type="button"
        disabled={loadingMore}
        onclick={() => void loadTransactions(true)}
        class="px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium hover:opacity-90 cursor-pointer disabled:opacity-50"
      >
        {loadingMore
          ? "Loading…"
          : `Load next ${Math.min(PAGE_SIZE, totalCount - transactions.length)}`}
      </button>
    </div>
  {/if}
</div>

<TransactionDrawer bind:transaction={selectedTransaction} onSaved={loadTransactions} />
