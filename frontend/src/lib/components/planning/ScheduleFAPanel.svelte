<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, authHeaders, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";

  interface ScheduleFAEntry {
    account: string;
    commodity: string;
    source_currency: string;
    base_currency: string;
    first_acquired_date: string;
    initial_value: number | string;
    peak_value: number | string;
    peak_date: string;
    closing_value: number | string;
    closing_units: number | string;
    gross_proceeds: number | string;
    gross_dividends: number | string;
  }

  interface ScheduleFAResponse {
    calendar_year: number;
    available_years: number[];
    base_currency: string;
    period_start: string;
    period_end: string;
    entries: ScheduleFAEntry[];
    total_peak: number | string;
    total_closing: number | string;
    total_proceeds: number | string;
    total_dividends: number | string;
  }

  let selectedYear = $state<number>(0);
  let loading = $state(true);
  let data = $state<ScheduleFAResponse | null>(null);

  async function loadFA() {
    loading = true;
    try {
      const q = selectedYear > 0 ? `?year=${selectedYear}` : "";
      const url = appendAsOfParam(`/api/tax/schedule_fa${q}`, $globalAsOfDate);
      const res = await apiGet<ScheduleFAResponse>(url, { background: true });
      data = res;
      if (selectedYear === 0 && res.calendar_year) {
        selectedYear = res.calendar_year;
      }
    } catch {
      // Handled by apiGet toast
    } finally {
      loading = false;
    }
  }

  let downloading = $state(false);
  let lastAsOf = $state<string | null>(null);

  async function downloadCSV() {
    downloading = true;
    try {
      const yr = selectedYear || data?.calendar_year || new Date().getFullYear();
      const url = appPath(
        appendAsOfParam(`/api/tax/schedule_fa?year=${yr}&format=csv`, $globalAsOfDate)
      );
      const res = await fetch(url, {
        method: "GET",
        credentials: "same-origin",
        headers: authHeaders()
      });
      if (!res.ok) {
        throw new Error(`Export failed (${res.status})`);
      }
      const blob = await res.blob();
      const blobUrl = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = blobUrl;
      a.download = `foreign_assets_${yr}.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(blobUrl);
    } catch {
      // ignore download error
    } finally {
      downloading = false;
    }
  }

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    void loadFA();
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadFA();
    }
  });
</script>

<div class="space-y-4">
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 flex flex-wrap items-center justify-between gap-3 text-xs"
  >
    <div class="flex items-center gap-2.5">
      <span class="font-semibold uppercase tracking-wider text-[10px] text-[var(--muted)]">
        Foreign Assets (Calendar Year Jan–Dec)
      </span>
      <select
        bind:value={selectedYear}
        onchange={() => void loadFA()}
        class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        {#each data?.available_years ?? [] as yr}
          <option value={yr}>CY {yr}</option>
        {/each}
      </select>
    </div>
    <div class="flex items-center gap-2">
      {#if data}
        <span class="text-[11px] text-[var(--muted)]">
          {formatShortDate(data.period_start)} – {formatShortDate(data.period_end)}
        </span>
      {/if}
      <button
        type="button"
        onclick={downloadCSV}
        disabled={downloading}
        class="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-white font-medium hover:opacity-90 cursor-pointer disabled:opacity-50"
      >
        {downloading ? "Exporting…" : "Export CSV"}
      </button>
    </div>
  </div>

  {#if loading && !data}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-xs text-[var(--muted)]"
    >
      Computing foreign asset peak & closing balances…
    </div>
  {:else if data && data.entries.length === 0}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-xs text-[var(--muted)] space-y-1"
    >
      <p class="font-medium text-[var(--text)]">
        No foreign-currency holdings found for CY {data.calendar_year}.
      </p>
      <p>
        Foreign Assets automatically detects assets quoted in or denominated in currencies other
        than your base currency ({data.base_currency}).
      </p>
    </div>
  {:else if data}
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 text-xs tabular-nums">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">Total Peak Value</div>
        <div class="text-base font-semibold mt-1">{formatMoney(Number(data.total_peak))}</div>
      </div>
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Total Closing Value
        </div>
        <div class="text-base font-semibold mt-1">{formatMoney(Number(data.total_closing))}</div>
      </div>
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Gross Sale Proceeds
        </div>
        <div class="text-base font-semibold mt-1">{formatMoney(Number(data.total_proceeds))}</div>
      </div>
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[10px] uppercase tracking-wider text-[var(--muted)]">
          Gross Dividends / Int.
        </div>
        <div class="text-base font-semibold mt-1 text-[var(--gain)]">
          {formatMoney(Number(data.total_dividends))}
        </div>
      </div>
    </div>

    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-x-auto">
      <table class="w-full text-xs tabular-nums">
        <thead>
          <tr class="border-b border-[var(--border)] text-[var(--muted)] text-left">
            <th class="py-2.5 px-3 font-medium">Account / Asset</th>
            <th class="py-2.5 px-3 font-medium">Currency</th>
            <th class="py-2.5 px-3 font-medium">First Acquired</th>
            <th class="py-2.5 px-3 text-right font-medium">Initial Value</th>
            <th class="py-2.5 px-3 text-right font-medium">Peak Value (Date)</th>
            <th class="py-2.5 px-3 text-right font-medium">Closing Value</th>
            <th class="py-2.5 px-3 text-right font-medium">Proceeds</th>
            <th class="py-2.5 px-3 text-right font-medium">Dividends</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[var(--border)]">
          {#each data.entries as e}
            <tr class="hover:bg-[var(--surface-elevated)]/40">
              <td class="py-2 px-3">
                <div class="font-medium">{e.commodity}</div>
                <div class="text-[11px] text-[var(--muted)]">{e.account}</div>
              </td>
              <td class="py-2 px-3">{e.source_currency}</td>
              <td class="py-2 px-3"
                >{e.first_acquired_date ? formatShortDate(e.first_acquired_date) : "—"}</td
              >
              <td class="py-2 px-3 text-right">{formatMoney(Number(e.initial_value))}</td>
              <td class="py-2 px-3 text-right">
                <div class="font-semibold">{formatMoney(Number(e.peak_value))}</div>
                <div class="text-[10px] text-[var(--muted)]">{formatShortDate(e.peak_date)}</div>
              </td>
              <td class="py-2 px-3 text-right font-medium"
                >{formatMoney(Number(e.closing_value))}</td
              >
              <td class="py-2 px-3 text-right">{formatMoney(Number(e.gross_proceeds))}</td>
              <td class="py-2 px-3 text-right text-[var(--gain)]"
                >{formatMoney(Number(e.gross_dividends))}</td
              >
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
