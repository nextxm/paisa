<script lang="ts">
  import { Download } from "lucide-svelte";
  import { appPath, authHeaders, runtime } from "$lib/api";

  let {
    defaultFY = "",
    defaultJurisdiction = "",
    availableFYs = []
  }: {
    defaultFY?: string;
    defaultJurisdiction?: string;
    availableFYs?: string[];
  } = $props();

  function inferDefaultJurisdiction(): string {
    if (defaultJurisdiction) return defaultJurisdiction;
    const curr = (runtime.defaultCurrency || "INR").toUpperCase();
    if (curr === "USD") return "US";
    if (curr === "GBP") return "UK";
    if (curr === "AUD") return "AU";
    return "IN";
  }

  function buildFYOptions(jur: string): string[] {
    const now = new Date();
    const y = now.getFullYear();
    const m = now.getMonth() + 1;
    const list: string[] = [];

    if (jur === "US") {
      for (let i = 0; i < 6; i++) {
        list.push(`${y - i}`);
      }
    } else {
      let currentStart = y;
      if (jur === "AU") {
        if (m < 7) currentStart = y - 1;
      } else {
        if (m < 4) currentStart = y - 1;
      }
      for (let i = 0; i < 6; i++) {
        const sy = currentStart - i;
        list.push(`${sy}-${String((sy + 1) % 100).padStart(2, "0")}`);
      }
    }

    for (const extra of availableFYs) {
      if (extra && !list.includes(extra)) {
        list.push(extra);
      }
    }
    return list;
  }

  let jurisdiction = $state(inferDefaultJurisdiction());
  let fyOptions = $derived(buildFYOptions(jurisdiction));
  let selectedFY = $state("");
  let downloading = $state(false);
  let errorMsg = $state("");

  $effect(() => {
    if (defaultJurisdiction) jurisdiction = defaultJurisdiction;
  });

  $effect(() => {
    if (defaultFY) {
      selectedFY = defaultFY;
    } else if (!selectedFY || !fyOptions.includes(selectedFY)) {
      selectedFY = fyOptions[0] ?? "";
    }
  });

  async function downloadPack() {
    downloading = true;
    errorMsg = "";
    try {
      const params = new URLSearchParams();
      if (selectedFY) params.set("fy", selectedFY);
      if (jurisdiction) params.set("jurisdiction", jurisdiction);
      const res = await fetch(appPath(`/api/export/tax_pack?${params.toString()}`), {
        method: "GET",
        credentials: "same-origin",
        headers: authHeaders()
      });
      if (!res.ok) {
        const text = await res.text();
        throw new Error(text || `Export failed (${res.status})`);
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `paisa-tax-pack-${selectedFY || "current"}.zip`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Failed to export FY Tax Pack";
    } finally {
      downloading = false;
    }
  }
</script>

<div class="inline-flex flex-wrap items-center gap-1.5 text-xs">
  <select
    bind:value={selectedFY}
    aria-label="Tax Pack Financial Year"
    class="px-2 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
  >
    {#each fyOptions as opt}
      <option value={opt}>{opt}</option>
    {/each}
  </select>

  <button
    type="button"
    onclick={downloadPack}
    disabled={downloading}
    class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] hover:border-[var(--accent)] font-medium cursor-pointer disabled:opacity-50"
    title="Download ZIP with Income Statement, Balance Sheet, Capital Gains, and Open Lots CSVs"
  >
    <Download class="w-3.5 h-3.5" />
    {downloading ? "Exporting…" : "FY Tax Pack (ZIP)"}
  </button>

  {#if errorMsg}
    <span class="text-red-500 text-[11px]">{errorMsg}</span>
  {/if}
</div>
