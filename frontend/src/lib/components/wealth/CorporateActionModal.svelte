<script lang="ts">
  import { apiGet, apiPost, formatMoney } from "$lib/api";
  import { todayISODate } from "$lib/as_of_date";

  export type CorporateActionType = "split" | "bonus" | "merger" | "rename";

  interface CorporateActionPreview {
    dialect: string;
    action_type: string;
    current_units: number | string;
    current_cost_basis: number | string;
    base_currency: string;
    new_units: number | string;
    new_unit_cost: number | string;
    entry: string;
    warnings?: string[];
  }

  let {
    open = false,
    initialAccount = "",
    initialCommodity = "",
    onClose,
    onApplied
  }: {
    open: boolean;
    initialAccount?: string;
    initialCommodity?: string;
    onClose: () => void;
    onApplied?: () => void;
  } = $props();

  let actionType = $state<CorporateActionType>("split");
  let date = $state(todayISODate());
  let account = $state("");
  let commodity = $state("");
  let targetAccount = $state("");
  let targetCommodity = $state("");
  let numerator = $state("2");
  let denominator = $state("1");
  let cashInLieu = $state("");
  let cashAccount = $state("Assets:Bank");
  let adjustmentAccount = $state("Equity:CorporateActions");
  let narration = $state("");

  let accounts = $state<string[]>([]);
  let commodities = $state<string[]>([]);
  let preview = $state<CorporateActionPreview | null>(null);
  let previewLoading = $state(false);
  let applying = $state(false);
  let errorMsg = $state("");
  let successMsg = $state("");

  let assetAccounts = $derived(accounts.filter((a) => a.startsWith("Assets:") || a.includes(":")));

  let prevOpen = false;
  let prevInitKey = "";

  $effect(() => {
    const initKey = `${initialAccount}|${initialCommodity}`;
    const justOpened = open && (!prevOpen || initKey !== prevInitKey);
    prevOpen = open;
    prevInitKey = initKey;
    if (!justOpened) return;

    errorMsg = "";
    successMsg = "";
    preview = null;
    if (initialAccount) account = initialAccount;
    if (initialCommodity) commodity = initialCommodity;
    numerator = "2";
    denominator = "1";
    if (accounts.length === 0 || commodities.length === 0) {
      void loadOptions();
    }
  });

  async function loadOptions() {
    try {
      const cfg = await apiGet<{ accounts?: string[]; commodities?: string[] }>("/api/config");
      accounts = cfg.accounts ?? [];
      commodities = cfg.commodities ?? [];
      if (!account && assetAccounts.length > 0) {
        account = assetAccounts[0];
      }
      if (!commodity && commodities.length > 0) {
        commodity = commodities[0];
      }
    } catch {
      // Handled by apiGet toast
    }
  }

  function selectActionType(next: CorporateActionType) {
    actionType = next;
    preview = null;
    errorMsg = "";
    successMsg = "";
    if (next === "split") {
      numerator = "2";
      denominator = "1";
    } else if (next === "bonus") {
      numerator = "1";
      denominator = "1";
    } else if (next === "merger") {
      numerator = "1";
      denominator = "1";
    }
  }

  function buildPayload() {
    return {
      action_type: actionType,
      date,
      account: account.trim(),
      commodity: commodity.trim(),
      target_account: targetAccount.trim(),
      target_commodity: targetCommodity.trim(),
      numerator: numerator.trim(),
      denominator: denominator.trim(),
      cash_in_lieu: cashInLieu.trim(),
      cash_account: cashAccount.trim(),
      adjustment_account: adjustmentAccount.trim(),
      narration: narration.trim()
    };
  }

  async function runPreview() {
    if (!account.trim() || !commodity.trim() || !date.trim()) {
      errorMsg = "Account, commodity, and date are required.";
      return;
    }
    previewLoading = true;
    errorMsg = "";
    successMsg = "";
    try {
      preview = await apiPost<CorporateActionPreview>(
        "/api/corporate_action/preview",
        buildPayload()
      );
    } catch (e) {
      preview = null;
      errorMsg = e instanceof Error ? e.message : "Failed to preview corporate action.";
    } finally {
      previewLoading = false;
    }
  }

  async function applyAction() {
    if (!account.trim() || !commodity.trim() || !date.trim()) {
      errorMsg = "Account, commodity, and date are required.";
      return;
    }
    applying = true;
    errorMsg = "";
    successMsg = "";
    try {
      const res = await apiPost<{
        success: boolean;
        entry: string;
        errors?: Array<{ message?: string }>;
      }>("/api/corporate_action/apply", buildPayload());
      if (res.errors && res.errors.length > 0) {
        errorMsg = `Appended to journal, but validation reported: ${res.errors
          .map((e) => e.message || "syntax error")
          .join("; ")}`;
      } else {
        successMsg = "Corporate action appended to journal. Run Sync to update portfolio lots.";
      }
      onApplied?.();
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Failed to apply corporate action.";
    } finally {
      applying = false;
    }
  }
</script>

{#if open}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="corp-action-title"
  >
    <div
      class="w-full max-w-2xl max-h-[90vh] overflow-y-auto rounded-2xl bg-[var(--surface)] border border-[var(--border)] shadow-2xl p-5 space-y-4 text-sm"
    >
      <div class="flex items-center justify-between border-b border-[var(--border)] pb-3">
        <div>
          <h2 id="corp-action-title" class="text-base font-semibold">Corporate Action Template</h2>
          <p class="text-xs text-[var(--muted)] mt-0.5">
            Generate dialect-safe journal entries for splits, bonus issues, mergers, and ticker
            renames.
          </p>
        </div>
        <button
          type="button"
          onclick={onClose}
          class="px-2.5 py-1 rounded-lg border border-[var(--border)] text-xs hover:bg-[var(--surface-elevated)] cursor-pointer"
        >
          Close
        </button>
      </div>

      <!-- Template selector -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
        {#each [{ id: "split", label: "Stock Split" }, { id: "bonus", label: "Bonus Issue" }, { id: "merger", label: "Merger / Demerger" }, { id: "rename", label: "Ticker Rename" }] as item}
          <button
            type="button"
            onclick={() => selectActionType(item.id as CorporateActionType)}
            class="px-3 py-2 rounded-lg border text-xs font-medium cursor-pointer transition-colors {actionType ===
            item.id
              ? 'border-[var(--accent)] bg-[var(--accent)]/10 text-[var(--accent)]'
              : 'border-[var(--border)] bg-[var(--surface-elevated)] text-[var(--muted)] hover:text-[var(--ink)]'}"
          >
            {item.label}
          </button>
        {/each}
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
        <label class="space-y-1">
          <span class="text-[var(--muted)] font-medium block">Effective Date</span>
          <input
            type="date"
            bind:value={date}
            class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>

        <label class="space-y-1">
          <span class="text-[var(--muted)] font-medium block">Holding Account</span>
          <input
            type="text"
            list="corp-action-accounts"
            bind:value={account}
            placeholder="Assets:Stocks:AAPL"
            class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
          <datalist id="corp-action-accounts">
            {#each assetAccounts as acc}
              <option value={acc}></option>
            {/each}
          </datalist>
        </label>

        <label class="space-y-1">
          <span class="text-[var(--muted)] font-medium block">Source Commodity / Ticker</span>
          <input
            type="text"
            list="corp-action-commodities"
            bind:value={commodity}
            placeholder="AAPL"
            class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
          <datalist id="corp-action-commodities">
            {#each commodities as comm}
              <option value={comm}></option>
            {/each}
          </datalist>
        </label>

        {#if actionType === "split" || actionType === "bonus" || actionType === "merger"}
          <div class="grid grid-cols-2 gap-2">
            <label class="space-y-1">
              <span class="text-[var(--muted)] font-medium block">
                {actionType === "bonus" ? "Bonus Shares" : "New Ratio"}
              </span>
              <input
                type="text"
                bind:value={numerator}
                placeholder="2"
                class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </label>
            <label class="space-y-1">
              <span class="text-[var(--muted)] font-medium block">
                {actionType === "bonus" ? "Per Held Shares" : "Old Ratio"}
              </span>
              <input
                type="text"
                bind:value={denominator}
                placeholder="1"
                class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
              />
            </label>
          </div>
        {/if}

        {#if actionType === "merger" || actionType === "rename"}
          <label class="space-y-1">
            <span class="text-[var(--muted)] font-medium block">Target Commodity / Ticker</span>
            <input
              type="text"
              bind:value={targetCommodity}
              placeholder="NEWCO"
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
          <label class="space-y-1">
            <span class="text-[var(--muted)] font-medium block">
              Target Account <span class="font-normal">(optional)</span>
            </span>
            <input
              type="text"
              list="corp-action-accounts"
              bind:value={targetAccount}
              placeholder={account || "Defaults to same account"}
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
        {/if}

        {#if actionType === "merger"}
          <label class="space-y-1">
            <span class="text-[var(--muted)] font-medium block">
              Cash in Lieu <span class="font-normal">(optional)</span>
            </span>
            <input
              type="text"
              bind:value={cashInLieu}
              placeholder="0.00"
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
          <label class="space-y-1">
            <span class="text-[var(--muted)] font-medium block">Cash Account</span>
            <input
              type="text"
              list="corp-action-accounts"
              bind:value={cashAccount}
              placeholder="Assets:Bank"
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
        {/if}

        {#if actionType === "bonus"}
          <label class="space-y-1">
            <span class="text-[var(--muted)] font-medium block">Offset Account</span>
            <input
              type="text"
              bind:value={adjustmentAccount}
              placeholder="Equity:CorporateActions"
              class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
            />
          </label>
        {/if}

        <label class="space-y-1 sm:col-span-2">
          <span class="text-[var(--muted)] font-medium block">
            Narration <span class="font-normal">(optional override)</span>
          </span>
          <input
            type="text"
            bind:value={narration}
            placeholder="Auto-generated if left blank"
            class="w-full px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
          />
        </label>
      </div>

      {#if errorMsg}
        <div
          class="rounded-lg border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-500"
        >
          {errorMsg}
        </div>
      {/if}
      {#if successMsg}
        <div
          class="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-600 dark:text-emerald-400"
        >
          {successMsg}
        </div>
      {/if}

      {#if preview}
        <div
          class="rounded-xl border border-[var(--border)] bg-[var(--surface-elevated)] p-3 space-y-2 text-xs"
        >
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 tabular-nums">
            <div>
              <div class="text-[var(--muted)]">Open Units</div>
              <div class="font-semibold">{Number(preview.current_units).toFixed(4)}</div>
            </div>
            <div>
              <div class="text-[var(--muted)]">Cost Basis</div>
              <div class="font-semibold">{formatMoney(Number(preview.current_cost_basis))}</div>
            </div>
            <div>
              <div class="text-[var(--muted)]">New Units</div>
              <div class="font-semibold">{Number(preview.new_units).toFixed(4)}</div>
            </div>
            <div>
              <div class="text-[var(--muted)]">New Unit Cost</div>
              <div class="font-semibold">
                {Number(preview.new_unit_cost).toFixed(4)}
                {preview.base_currency}
              </div>
            </div>
          </div>

          {#if preview.warnings && preview.warnings.length > 0}
            <div class="text-amber-600 dark:text-amber-400">
              {#each preview.warnings as w}
                <div>Warning: {w}</div>
              {/each}
            </div>
          {/if}

          <pre
            class="overflow-x-auto rounded-lg bg-[var(--surface)] border border-[var(--border)] p-2.5 font-mono text-[11px] leading-relaxed">{preview.entry.trim()}</pre>
        </div>
      {/if}

      <div class="flex items-center justify-end gap-2 pt-2 border-t border-[var(--border)]">
        <button
          type="button"
          onclick={runPreview}
          disabled={previewLoading}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] hover:bg-[var(--surface-elevated)] text-xs font-medium cursor-pointer disabled:opacity-50"
        >
          {previewLoading ? "Previewing…" : "Preview Entry"}
        </button>
        <button
          type="button"
          onclick={applyAction}
          disabled={applying}
          class="px-3.5 py-1.5 rounded-lg bg-[var(--accent)] text-white text-xs font-medium cursor-pointer hover:opacity-90 disabled:opacity-50"
        >
          {applying ? "Applying…" : "Append to Journal"}
        </button>
      </div>
    </div>
  </div>
{/if}
