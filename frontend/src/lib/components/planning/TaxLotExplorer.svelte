<script lang="ts">
  import { onMount } from "svelte";
  import { apiGet, appPath, formatMoney, formatShortDate } from "$lib/api";
  import { appendAsOfParam, globalAsOfDate } from "$lib/as_of_date";
  import TaxPackExportButton from "$lib/components/planning/TaxPackExportButton.svelte";

  let {
    jurisdictionOverride = "",
    onJurisdictionChange
  }: {
    jurisdictionOverride?: string;
    onJurisdictionChange?: (code: string) => void;
  } = $props();

  interface JurisdictionPreset {
    code: string;
    name: string;
    fy_label: string;
    default_ltcg_days: number;
    notes: string;
  }

  interface TaxLotEntry {
    id: string;
    status: "unrealized" | "realized";
    account: string;
    commodity: string;
    tax_category: string;
    purchase_date: string;
    sell_date?: string;
    fy: string;
    holding_days: number;
    ltcg_threshold_days: number;
    days_to_ltcg: number;
    ltcg_eligible_date: string;
    term: string;
    units: number | string;
    purchase_unit_price: number | string;
    cost_basis: number | string;
    current_unit_price: number | string;
    proceeds_or_value: number | string;
    gain: number | string;
    base_currency?: string;
    source_currency?: string;
    is_multi_currency?: boolean;
    buy_fx_rate?: number | string;
    sell_fx_rate?: number | string;
    source_cost_basis?: number | string;
    source_proceeds_or_value?: number | string;
    source_gain?: number | string;
    asset_gain_base?: number | string;
    fx_gain_base?: number | string;
    wash_sale_risk?: boolean;
  }

  interface TaxHarvestAnalysis {
    active_fy: string;
    ltcg_exemption_limit: number | string;
    ltcg_exemption_used: number | string;
    ltcg_exemption_remaining: number | string;
    harvestable_unrealized_ltcg: number | string;
    recommended_gain_harvest: number | string;
    gross_realized_stcg: number | string;
    gross_realized_stcl: number | string;
    gross_realized_ltcg: number | string;
    gross_realized_ltcl: number | string;
    carry_forward_stcl: number | string;
    carry_forward_ltcl: number | string;
    set_off_applied: number | string;
    net_stcg: number | string;
    net_ltcg: number | string;
    net_taxable_ltcg: number | string;
    unused_stcl_carry_forward: number | string;
    unused_ltcl_carry_forward: number | string;
    wash_sale_window_days: number;
  }

  interface TaxLotInsight {
    kind: string;
    severity: string;
    title: string;
    description: string;
    account: string;
    commodity: string;
    units: number | string;
    gain: number | string;
    days_to_ltcg?: number;
  }

  interface TaxLotsResponse {
    jurisdiction: string;
    jurisdictions: JurisdictionPreset[];
    available_fys: string[];
    selected_fy: string;
    summary: {
      unrealized_gain: number | string;
      unrealized_ltcg: number | string;
      unrealized_stcg: number | string;
      realized_gain: number | string;
      realized_ltcg: number | string;
      realized_stcg: number | string;
      realized_asset_gain_base?: number | string;
      realized_fx_gain_base?: number | string;
      unrealized_asset_gain_base?: number | string;
      unrealized_fx_gain_base?: number | string;
      open_cost_basis: number | string;
      open_market_value: number | string;
      total_open_lots: number;
      total_realized_lots: number;
      approaching_ltcg_count: number;
      loss_harvest_count: number;
      gain_harvest_count?: number;
      wash_sale_warning_count?: number;
    };
    harvest?: TaxHarvestAnalysis;
    lots: TaxLotEntry[];
    insights: TaxLotInsight[];
  }

  let jurisdiction = $state("");
  let selectedFY = $state("");
  let statusFilter = $state<"all" | "unrealized" | "realized">("all");
  let termFilter = $state<"all" | "LTCG" | "STCG" | "approaching" | "loss" | "gain_harvest">("all");
  let search = $state("");
  let loading = $state(true);
  let data = $state<TaxLotsResponse | null>(null);

  async function loadLots() {
    loading = true;
    try {
      const params = new URLSearchParams();
      if (jurisdiction) params.set("jurisdiction", jurisdiction);
      if (selectedFY) params.set("fy", selectedFY);
      const q = params.toString();
      const url = appendAsOfParam(`/api/tax_lots${q ? `?${q}` : ""}`, $globalAsOfDate);
      const res = await apiGet<TaxLotsResponse>(url, { background: true });
      data = res;
      if (!jurisdiction && res.jurisdiction) {
        jurisdiction = res.jurisdiction;
      }
    } catch {
      // Handled by apiGet toast
    } finally {
      loading = false;
    }
  }

  let lastAsOf = $state<string | null>(null);
  let lastOverride = $state("");

  onMount(() => {
    lastAsOf = $globalAsOfDate;
    if (jurisdictionOverride) {
      jurisdiction = jurisdictionOverride;
      lastOverride = jurisdictionOverride;
    }
    void loadLots();
  });

  $effect(() => {
    if (jurisdictionOverride && jurisdictionOverride !== lastOverride) {
      lastOverride = jurisdictionOverride;
      if (jurisdiction !== jurisdictionOverride) {
        jurisdiction = jurisdictionOverride;
        selectedFY = "";
        void loadLots();
      }
    }
  });

  $effect(() => {
    const currentAsOf = $globalAsOfDate;
    if (lastAsOf !== null && currentAsOf !== lastAsOf) {
      lastAsOf = currentAsOf;
      void loadLots();
    }
  });

  let filteredLots = $derived.by(() => {
    const lots = data?.lots ?? [];
    const q = search.trim().toLowerCase();
    return lots.filter((lot) => {
      if (statusFilter !== "all" && lot.status !== statusFilter) return false;
      if (termFilter === "LTCG" && lot.term !== "LTCG" && lot.term !== "LONG") return false;
      if (
        termFilter === "STCG" &&
        lot.term !== "STCG" &&
        lot.term !== "SHORT" &&
        lot.term !== "SLAB"
      )
        return false;
      if (
        termFilter === "approaching" &&
        !(lot.status === "unrealized" && lot.days_to_ltcg > 0 && lot.days_to_ltcg <= 60)
      )
        return false;
      if (termFilter === "loss" && Number(lot.gain) >= 0) return false;
      if (
        termFilter === "gain_harvest" &&
        !(
          lot.status === "unrealized" &&
          (lot.term === "LTCG" || lot.term === "LONG") &&
          Number(lot.gain) > 100
        )
      )
        return false;
      if (q && !lot.account.toLowerCase().includes(q) && !lot.commodity.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  });

  let activePreset = $derived(
    (data?.jurisdictions ?? []).find((j) => j.code === (jurisdiction || data?.jurisdiction))
  );
  let hasMultiCurrencyLots = $derived((data?.lots ?? []).some((lot) => lot.is_multi_currency));
</script>

<div class="space-y-4">
  <!-- Jurisdiction & Filters -->
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3 flex flex-wrap items-center justify-between gap-3 text-xs"
  >
    <div class="flex flex-wrap items-center gap-2.5">
      <label class="inline-flex items-center gap-1.5">
        <span class="text-[var(--muted)] font-medium">Jurisdiction:</span>
        <select
          bind:value={jurisdiction}
          onchange={() => {
            selectedFY = "";
            onJurisdictionChange?.(jurisdiction);
            void loadLots();
          }}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
        >
          {#each data?.jurisdictions ?? [] as j}
            <option value={j.code}>{j.name}</option>
          {/each}
        </select>
      </label>

      <label class="inline-flex items-center gap-1.5">
        <span class="text-[var(--muted)] font-medium">FY:</span>
        <select
          bind:value={selectedFY}
          onchange={() => void loadLots()}
          class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
        >
          <option value="">All FYs</option>
          {#each data?.available_fys ?? [] as fy}
            <option value={fy}>{fy}</option>
          {/each}
        </select>
      </label>

      <select
        bind:value={statusFilter}
        class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        <option value="all">All Lots (Open + Realized)</option>
        <option value="unrealized">Unrealized (Open)</option>
        <option value="realized">Realized (Sold)</option>
      </select>

      <select
        bind:value={termFilter}
        class="px-2.5 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)]"
      >
        <option value="all">All Terms</option>
        <option value="LTCG">Long-Term (LTCG)</option>
        <option value="STCG">Short-Term (STCG / Slab)</option>
        <option value="approaching">Approaching LTCG (≤ 60d)</option>
        <option value="loss">Loss Harvest Candidates</option>
        <option value="gain_harvest">Gain Harvest Candidates (LTCG)</option>
      </select>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <input
        type="search"
        bind:value={search}
        placeholder="Filter account or ticker…"
        class="px-3 py-1.5 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] min-w-[12rem]"
      />
      <TaxPackExportButton
        defaultFY={selectedFY}
        defaultJurisdiction={jurisdiction || data?.jurisdiction || ""}
        availableFYs={data?.available_fys ?? []}
      />
    </div>
  </div>

  {#if activePreset}
    <p class="text-[11px] text-[var(--muted)] px-1">
      <strong>{activePreset.name}</strong> ({activePreset.fy_label}): {activePreset.notes}
    </p>
  {/if}

  {#if loading && !data}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-xs text-[var(--muted)]"
    >
      Loading tax lots…
    </div>
  {:else if data}
    <!-- KPI Summary -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3 text-xs tabular-nums">
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
          Unrealized Gain ({data.summary.total_open_lots} open)
        </div>
        <div
          class="text-base font-semibold mt-1 {Number(data.summary.unrealized_gain) >= 0
            ? 'text-[var(--gain)]'
            : 'text-[var(--loss)]'}"
        >
          {formatMoney(Number(data.summary.unrealized_gain))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          LTCG: {formatMoney(Number(data.summary.unrealized_ltcg))} · STCG: {formatMoney(
            Number(data.summary.unrealized_stcg)
          )}
        </div>
        {#if hasMultiCurrencyLots}
          <div class="text-[10px] text-[var(--muted)] mt-0.5">
            Price: {formatMoney(Number(data.summary.unrealized_asset_gain_base ?? 0))} · FX: {formatMoney(
              Number(data.summary.unrealized_fx_gain_base ?? 0)
            )}
          </div>
        {/if}
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
          Realized Gain ({data.summary.total_realized_lots} lots)
        </div>
        <div
          class="text-base font-semibold mt-1 {Number(data.summary.realized_gain) >= 0
            ? 'text-[var(--gain)]'
            : 'text-[var(--loss)]'}"
        >
          {formatMoney(Number(data.summary.realized_gain))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          LTCG: {formatMoney(Number(data.summary.realized_ltcg))} · STCG: {formatMoney(
            Number(data.summary.realized_stcg)
          )}
        </div>
        {#if hasMultiCurrencyLots}
          <div class="text-[10px] text-[var(--muted)] mt-0.5">
            Price: {formatMoney(Number(data.summary.realized_asset_gain_base ?? 0))} · FX: {formatMoney(
              Number(data.summary.realized_fx_gain_base ?? 0)
            )}
          </div>
        {/if}
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
          Open Cost / Market Value
        </div>
        <div class="text-base font-semibold mt-1">
          {formatMoney(Number(data.summary.open_market_value))}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          Basis: {formatMoney(Number(data.summary.open_cost_basis))}
        </div>
      </div>

      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-3.5">
        <div class="text-[var(--muted)] uppercase tracking-wider text-[10px]">
          Optimization Signals
        </div>
        <div class="text-base font-semibold mt-1">
          {data.summary.approaching_ltcg_count} near LTCG · {data.summary.loss_harvest_count} loss
          {#if (data.summary.gain_harvest_count ?? 0) > 0}
            · {data.summary.gain_harvest_count} gain
          {/if}
        </div>
        <div class="text-[11px] text-[var(--muted)] mt-0.5">
          {#if (data.summary.wash_sale_warning_count ?? 0) > 0}
            <span class="text-rose-500 font-medium"
              >{data.summary.wash_sale_warning_count} wash-sale warning(s)</span
            >
          {:else}
            Lots ≤60d to LTCG, loss, or tax-free gain harvest
          {/if}
        </div>
      </div>
    </div>

    <!-- FY Exemption Headroom & Loss Set-Off -->
    {#if data.harvest}
      {@const h = data.harvest}
      {@const exLimit = Number(h.ltcg_exemption_limit)}
      {@const exUsed = Number(h.ltcg_exemption_used)}
      {@const exRem = Number(h.ltcg_exemption_remaining)}
      {@const exPct = exLimit > 0 ? Math.min(100, (exUsed / exLimit) * 100) : 0}
      <div
        class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 grid grid-cols-1 lg:grid-cols-2 gap-4 text-xs tabular-nums"
      >
        <div class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <span class="font-semibold uppercase tracking-wider text-[10px] text-[var(--muted)]">
              FY {h.active_fy} LTCG Exemption Headroom
            </span>
            {#if exLimit > 0}
              <span class="text-[11px] font-medium">
                {formatMoney(exUsed)} / {formatMoney(exLimit)} used
              </span>
            {:else}
              <span class="text-[11px] text-[var(--muted)]">Not configured</span>
            {/if}
          </div>
          {#if exLimit > 0}
            <div class="h-2 rounded-full bg-[var(--surface-elevated)] overflow-hidden">
              <div
                class="h-full rounded-full transition-all {exPct >= 95
                  ? 'bg-amber-500'
                  : 'bg-emerald-500'}"
                style="width: {exPct.toFixed(1)}%"
              ></div>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
              <span class="text-[var(--muted)]">
                Remaining tax-free headroom:
                <strong class="text-[var(--text)]">{formatMoney(exRem)}</strong>
              </span>
              {#if Number(h.recommended_gain_harvest) > 0}
                <span class="text-emerald-600 dark:text-emerald-400 font-medium">
                  Harvest up to {formatMoney(Number(h.recommended_gain_harvest))} tax-free
                </span>
              {/if}
            </div>
          {:else}
            <p class="text-[11px] text-[var(--muted)]">
              Set <code class="px-1 rounded bg-[var(--surface-elevated)]"
                >tax.annual_ltcg_exemption</code
              >
              in <code class="px-1 rounded bg-[var(--surface-elevated)]">paisa.yaml</code> to track annual
              exemption headroom.
            </p>
          {/if}
        </div>

        <div
          class="space-y-1.5 border-t lg:border-t-0 lg:border-l border-[var(--border)] pt-3 lg:pt-0 lg:pl-4"
        >
          <div class="font-semibold uppercase tracking-wider text-[10px] text-[var(--muted)]">
            Loss Set-Off & Net Taxable Summary (FY {h.active_fy})
          </div>
          <div class="grid grid-cols-2 sm:grid-cols-3 gap-2 pt-1">
            <div>
              <div class="text-[10px] text-[var(--muted)]">Net STCG</div>
              <div class="font-semibold">{formatMoney(Number(h.net_stcg))}</div>
            </div>
            <div>
              <div class="text-[10px] text-[var(--muted)]">Net Taxable LTCG</div>
              <div class="font-semibold">{formatMoney(Number(h.net_taxable_ltcg))}</div>
            </div>
            <div>
              <div class="text-[10px] text-[var(--muted)]">Set-Off Applied</div>
              <div class="font-semibold text-sky-600 dark:text-sky-400">
                {formatMoney(Number(h.set_off_applied))}
              </div>
            </div>
          </div>
          {#if Number(h.unused_stcl_carry_forward) > 0 || Number(h.unused_ltcl_carry_forward) > 0}
            <div class="text-[11px] text-[var(--muted)] pt-0.5">
              Carry-forward losses remaining — STCL:
              <strong>{formatMoney(Number(h.unused_stcl_carry_forward))}</strong> · LTCL:
              <strong>{formatMoney(Number(h.unused_ltcl_carry_forward))}</strong>
            </div>
          {/if}
        </div>
      </div>
    {/if}

    <!-- Optimization Insights -->
    {#if data.insights && data.insights.length > 0}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-2">
        <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
          Optimization Insights ({data.insights.length})
        </h4>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-2.5 text-xs">
          {#each data.insights.slice(0, 6) as ins}
            <div
              class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/60 p-3 space-y-1"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-semibold">{ins.title}</span>
                <span
                  class="px-2 py-0.5 rounded-full text-[10px] font-medium {ins.kind ===
                  'approaching_ltcg'
                    ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
                    : ins.kind === 'tax_gain_harvest'
                      ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                      : ins.kind === 'wash_sale_warning'
                        ? 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
                        : 'bg-sky-500/15 text-sky-600 dark:text-sky-400'}"
                >
                  {ins.kind === "approaching_ltcg"
                    ? `${ins.days_to_ltcg}d left`
                    : ins.kind === "tax_gain_harvest"
                      ? "Gain Harvest"
                      : ins.kind === "wash_sale_warning"
                        ? "Wash Sale"
                        : "Loss Harvest"}
                </span>
              </div>
              <p class="text-[11px] text-[var(--muted)]">{ins.description}</p>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Unified Lot Table -->
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-x-auto">
      {#if filteredLots.length === 0}
        <div class="p-8 text-center text-xs text-[var(--muted)]">
          No tax lots match the selected filters.
        </div>
      {:else}
        <table class="w-full text-xs tabular-nums">
          <thead>
            <tr class="border-b border-[var(--border)] text-[var(--muted)] text-left">
              <th class="py-2.5 px-3 font-medium">Status</th>
              <th class="py-2.5 px-3 font-medium">Account / Ticker</th>
              <th class="py-2.5 px-3 font-medium">Acquired</th>
              <th class="py-2.5 px-3 font-medium">LTCG Countdown</th>
              <th class="py-2.5 px-3 text-right font-medium">Units</th>
              <th class="py-2.5 px-3 text-right font-medium">Cost Basis</th>
              <th class="py-2.5 px-3 text-right font-medium">Value / Proceeds</th>
              <th class="py-2.5 px-3 text-right font-medium">Gain / Loss</th>
              <th class="py-2.5 px-3 text-center font-medium">Term</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)]">
            {#each filteredLots as lot (lot.id)}
              <tr class="hover:bg-[var(--surface-elevated)]/40">
                <td class="py-2 px-3">
                  <span
                    class="px-2 py-0.5 rounded-full text-[10px] font-medium {lot.status ===
                    'unrealized'
                      ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                      : 'bg-[var(--surface-elevated)] text-[var(--muted)]'}"
                  >
                    {lot.status === "unrealized" ? "Open" : `Sold (${lot.fy})`}
                  </span>
                </td>
                <td class="py-2 px-3">
                  <div class="font-medium">{lot.commodity}</div>
                  <div class="text-[11px] text-[var(--muted)] truncate max-w-[14rem]">
                    {lot.account}
                  </div>
                </td>
                <td class="py-2 px-3">
                  <div>{formatShortDate(lot.purchase_date)}</div>
                  {#if lot.sell_date}
                    <div class="text-[11px] text-[var(--muted)]">
                      Sold {formatShortDate(lot.sell_date)}
                    </div>
                  {/if}
                </td>
                <td class="py-2 px-3">
                  {#if lot.status === "unrealized"}
                    {#if lot.days_to_ltcg === 0}
                      <span class="text-emerald-600 dark:text-emerald-400 font-medium">
                        LTCG eligible ({lot.holding_days}d)
                      </span>
                    {:else}
                      <div>
                        <span class="font-medium">{lot.days_to_ltcg}d</span>
                        <span class="text-[var(--muted)]">
                          to LTCG ({lot.holding_days}/{lot.ltcg_threshold_days}d)
                        </span>
                      </div>
                    {/if}
                  {:else}
                    <span class="text-[var(--muted)]">{lot.holding_days}d held</span>
                  {/if}
                </td>
                <td class="py-2 px-3 text-right">{Number(lot.units).toFixed(2)}</td>
                <td class="py-2 px-3 text-right">{formatMoney(Number(lot.cost_basis))}</td>
                <td class="py-2 px-3 text-right">{formatMoney(Number(lot.proceeds_or_value))}</td>
                <td
                  class="py-2 px-3 text-right font-semibold {Number(lot.gain) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  <div>{formatMoney(Number(lot.gain))}</div>
                  {#if lot.is_multi_currency && lot.source_currency}
                    <div class="text-[10px] font-normal text-[var(--muted)]">
                      {Number(lot.source_gain ?? 0) >= 0 ? "+" : ""}{Number(
                        lot.source_gain ?? 0
                      ).toFixed(2)}
                      {lot.source_currency} · FX {Number(lot.fx_gain_base ?? 0) >= 0
                        ? "+"
                        : ""}{formatMoney(Number(lot.fx_gain_base ?? 0))}
                    </div>
                  {/if}
                </td>
                <td class="py-2 px-3 text-center">
                  <div class="inline-flex flex-col items-center gap-1">
                    <span
                      class="px-2 py-0.5 rounded text-[10px] font-semibold {lot.term === 'LTCG' ||
                      lot.term === 'LONG'
                        ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                        : 'bg-amber-500/15 text-amber-600 dark:text-amber-400'}"
                    >
                      {lot.term}
                    </span>
                    {#if lot.wash_sale_risk}
                      <span
                        class="px-1.5 py-0.5 rounded text-[9px] font-medium bg-rose-500/15 text-rose-600 dark:text-rose-400"
                      >
                        Wash Sale
                      </span>
                    {/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>
  {/if}
</div>
