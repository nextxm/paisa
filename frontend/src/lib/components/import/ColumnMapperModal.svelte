<script lang="ts">
  import type { ColumnMapping } from "$lib/import_helpers";

  let {
    open = $bindable(false),
    tableData,
    mapperDraft = $bindable(),
    mapperHeaderColumns,
    mapperAmountMode = $bindable(),
    smartDateFormat = $bindable(),
    smartNumberFormat = $bindable(),
    savePresetWithMapping = $bindable(),
    savePresetName = $bindable(),
    onReset,
    onApply
  }: {
    open: boolean;
    tableData: string[][];
    mapperDraft: ColumnMapping;
    mapperHeaderColumns: Array<{ index: number; label: string }>;
    mapperAmountMode: "split" | "single";
    smartDateFormat: string;
    smartNumberFormat: string;
    savePresetWithMapping: boolean;
    savePresetName: string;
    onReset: () => Promise<void> | void;
    onApply: () => Promise<void> | void;
  } = $props();
</script>

{#if open}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50">
    <div
      class="w-full max-w-3xl rounded-xl bg-[var(--surface)] border border-[var(--border)] shadow-xl overflow-hidden text-xs"
    >
      <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
        <span class="text-sm font-semibold">Map Statement Columns</span>
        <button
          type="button"
          onclick={() => (open = false)}
          class="text-[var(--muted)] hover:text-[var(--text)] cursor-pointer">✕</button
        >
      </div>
      <div class="p-4 space-y-4 max-h-[75vh] overflow-y-auto">
        <div>
          <div class="font-semibold mb-1">1. Header Row (click a row to select)</div>
          <div class="border border-[var(--border)] rounded-lg overflow-auto max-h-44">
            <table class="w-full text-[11px] text-left">
              <tbody>
                {#each tableData.slice(0, 80) as row, idx}
                  <tr
                    onclick={() => (mapperDraft.header_row = idx)}
                    class="cursor-pointer border-b border-[var(--border)]/50 {mapperDraft.header_row ===
                    idx
                      ? 'bg-[var(--accent)]/15 font-semibold'
                      : 'hover:bg-[var(--surface-elevated)]'}"
                  >
                    <td class="py-1 px-2 whitespace-nowrap text-[var(--muted)]">Row {idx + 1}</td>
                    {#each row.slice(0, 8) as cell}
                      <td class="py-1 px-2 max-w-[130px] truncate">{cell}</td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-date"
              >Date Column (required)</label
            >
            <select
              id="cm-date"
              bind:value={mapperDraft.date}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              {#each mapperHeaderColumns as col}
                <option value={col.index}>{col.label}</option>
              {/each}
            </select>
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-desc"
              >Description / Payee Column</label
            >
            <select
              id="cm-desc"
              bind:value={mapperDraft.description}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value={-1}>— None —</option>
              {#each mapperHeaderColumns as col}
                <option value={col.index}>{col.label}</option>
              {/each}
            </select>
          </div>
        </div>

        <div class="flex items-center gap-4">
          <span class="font-semibold">Amount Format:</span>
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="radio" value="split" bind:group={mapperAmountMode} />
            <span>Separate Debit &amp; Credit</span>
          </label>
          <label class="inline-flex items-center gap-1.5 cursor-pointer">
            <input type="radio" value="single" bind:group={mapperAmountMode} />
            <span>Single Amount (+ optional Dr/Cr)</span>
          </label>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {#if mapperAmountMode === "split"}
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-deb">Debit / Outflow</label>
              <select
                id="cm-deb"
                bind:value={mapperDraft.debit}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-cred">Credit / Inflow</label>
              <select
                id="cm-cred"
                bind:value={mapperDraft.credit}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
          {:else}
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-amt">Amount Column</label>
              <select
                id="cm-amt"
                bind:value={mapperDraft.amount}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
            <div>
              <label class="block text-[var(--muted)] mb-1" for="cm-drcr">Dr / Cr Indicator</label>
              <select
                id="cm-drcr"
                bind:value={mapperDraft.dr_cr}
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
              >
                <option value={-1}>— None —</option>
                {#each mapperHeaderColumns as col}
                  <option value={col.index}>{col.label}</option>
                {/each}
              </select>
            </div>
          {/if}
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-2 border-t border-[var(--border)]">
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-date-fmt">Date Format</label>
            <select
              id="cm-date-fmt"
              bind:value={smartDateFormat}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value="">Auto-detect</option>
              <option value="DD/MM/YYYY">DD/MM/YYYY</option>
              <option value="MM/DD/YYYY">MM/DD/YYYY</option>
              <option value="YYYY-MM-DD">YYYY-MM-DD</option>
              <option value="DD-MM-YYYY">DD-MM-YYYY</option>
              <option value="DD-MM-YY">DD-MM-YY</option>
              <option value="D MMM YYYY">D MMM YYYY</option>
              <option value="DD-MMM-YYYY">DD-MMM-YYYY</option>
            </select>
          </div>
          <div>
            <label class="block text-[var(--muted)] mb-1" for="cm-num-fmt">Number Format</label>
            <select
              id="cm-num-fmt"
              bind:value={smartNumberFormat}
              class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)]"
            >
              <option value="">Auto / 1,234.56</option>
              <option value="1,234.56">1,234.56 (US/IN)</option>
              <option value="1.234,56">1.234,56 (EU)</option>
            </select>
          </div>
          <div class="space-y-1.5">
            <label class="inline-flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" bind:checked={savePresetWithMapping} />
              <span class="font-medium">Save as Bank / CC / Broker Profile</span>
            </label>
            {#if savePresetWithMapping}
              <input
                type="text"
                bind:value={savePresetName}
                placeholder="e.g. HDFC Savings CSV"
                class="w-full px-2.5 py-1.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] outline-none"
              />
            {/if}
          </div>
        </div>
      </div>
      <div class="px-4 py-3 border-t border-[var(--border)] flex items-center justify-between">
        <button
          type="button"
          onclick={onReset}
          class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
        >
          Reset to Auto-Detect
        </button>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={() => (open = false)}
            class="px-3 py-1.5 rounded-lg border border-[var(--border)] cursor-pointer"
          >
            Cancel
          </button>
          <button
            type="button"
            onclick={onApply}
            class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] font-medium cursor-pointer"
          >
            Apply &amp; Parse
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
