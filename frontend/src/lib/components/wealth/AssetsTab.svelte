<script lang="ts">
  import { apiGet, appPath, formatMoney, type AssetBreakdown } from "$lib/api";
  import {
    buildStatementHorizonsParam,
    flattenStatementRows,
    sortStatementRows,
    STATEMENT_COLUMNS,
    STATEMENT_PRESETS,
    type CustomStatementColumn,
    type HorizonMetric,
    type SavedStatementView,
    type StatementBuiltinColId,
    type StatementResponse,
    type StatementRow
  } from "$lib/assets_statement_helpers";
  import AssetsColumnPicker from "$lib/components/wealth/AssetsColumnPicker.svelte";
  import { ChevronDown, ChevronRight, Settings2 } from "lucide-svelte";

  type AssetSortField =
    | "group"
    | "investmentAmount"
    | "withdrawalAmount"
    | "balanceUnits"
    | "marketAmount"
    | "gainAmount"
    | "xirr"
    | "absoluteReturn";

  let {
    filteredAssets,
    flatAssets,
    reportCurrency = "",
    asOfDate = "",
    includeClosed = false,
    assetSortField,
    assetSortAsc,
    toggleAssetSort
  }: {
    filteredAssets: AssetBreakdown[];
    flatAssets: boolean;
    reportCurrency?: string;
    asOfDate?: string;
    includeClosed?: boolean;
    assetSortField: AssetSortField;
    assetSortAsc: boolean;
    toggleAssetSort: (field: AssetSortField) => void;
  } = $props();

  const STORAGE_KEY = "paisa_assets_statement_prefs_v1";
  const VIEWS_STORAGE_KEY = "paisa_assets_saved_views_v1";
  let viewMode = $state<"simple" | "statement">("simple");
  let groupBy = $state<string>("flat");
  let taxonomies = $state<Array<{ id: string; name: string }>>([]);
  let savedViews = $state<SavedStatementView[]>([]);
  let activeViewId = $state<string>("");
  let newViewName = $state("");
  let visibleCols = $state<StatementBuiltinColId[]>([...STATEMENT_PRESETS.standard]);
  let customCols = $state<CustomStatementColumn[]>([]);
  let showColPicker = $state(false);
  let statementData = $state<StatementResponse | null>(null);
  let statementLoading = $state(false);
  let expandedRows = $state<Set<string>>(new Set());
  let stmtSortKey = $state<string>("market_value");
  let stmtSortAsc = $state<boolean>(false);

  function toggleStatementSort(key: string) {
    if (stmtSortKey === key) {
      stmtSortAsc = !stmtSortAsc;
    } else {
      stmtSortKey = key;
      stmtSortAsc = key === "name" || key === "symbol";
    }
  }

  let flattenedRows = $derived(
    statementData
      ? flattenStatementRows(
          sortStatementRows(statementData.rows, stmtSortKey, stmtSortAsc),
          expandedRows
        )
      : []
  );

  let totalStatementRow = $derived<StatementRow | null>(
    statementData
      ? {
          id: "__total__",
          name: "Total Portfolio",
          kind: "group",
          shares: 0,
          native_quote: 0,
          quote: 0,
          purchase_price: 0,
          purchase_value: statementData.total_purchase,
          market_value: statementData.total_market,
          share_pct: 100,
          horizons: statementData.total_horizons
        }
      : null
  );

  function loadPrefs() {
    if (typeof localStorage === "undefined") return;
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      if (!raw) return;
      const parsed = JSON.parse(raw);
      if (parsed.viewMode === "simple" || parsed.viewMode === "statement") {
        viewMode = parsed.viewMode;
      }
      if (typeof parsed.groupBy === "string" && parsed.groupBy) {
        groupBy = parsed.groupBy;
      }
      if (Array.isArray(parsed.visibleCols) && parsed.visibleCols.length > 0) {
        visibleCols = parsed.visibleCols;
      }
      if (Array.isArray(parsed.customCols)) {
        customCols = parsed.customCols;
      }
      const rawViews = localStorage.getItem(VIEWS_STORAGE_KEY);
      if (rawViews) {
        const parsedViews = JSON.parse(rawViews);
        if (Array.isArray(parsedViews)) savedViews = parsedViews;
      }
    } catch {
      // ignore malformed localStorage
    }
  }

  function savePrefs() {
    if (typeof localStorage === "undefined") return;
    try {
      localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({ viewMode, groupBy, visibleCols, customCols })
      );
    } catch {
      // ignore storage errors
    }
  }

  function saveSavedViews() {
    if (typeof localStorage === "undefined") return;
    try {
      localStorage.setItem(VIEWS_STORAGE_KEY, JSON.stringify(savedViews));
    } catch {
      // ignore
    }
  }

  function saveCurrentAsView() {
    const name = newViewName.trim();
    if (!name) return;
    const id = `view_${Date.now()}`;
    const view: SavedStatementView = {
      id,
      name,
      groupBy,
      visibleCols: [...visibleCols],
      customCols: [...customCols]
    };
    savedViews = [...savedViews, view];
    activeViewId = id;
    newViewName = "";
    saveSavedViews();
  }

  function applySavedView(id: string) {
    activeViewId = id;
    const v = savedViews.find((sv) => sv.id === id);
    if (!v) return;
    groupBy = v.groupBy;
    visibleCols = [...v.visibleCols];
    customCols = [...v.customCols];
    savePrefs();
    void fetchStatement();
  }

  loadPrefs();

  async function loadTaxonomiesList() {
    if (taxonomies.length > 0) return;
    try {
      const res = await apiGet<{ taxonomies: Array<{ id: string; name: string }> }>(
        "/api/taxonomies",
        { background: true }
      );
      taxonomies = res.taxonomies ?? [];
    } catch {
      // taxonomy feature may be disabled
    }
  }

  async function fetchStatement() {
    if (viewMode !== "statement") return;
    statementLoading = true;
    try {
      const params = new URLSearchParams();
      if (asOfDate) params.set("as_of_date", asOfDate);
      if (reportCurrency) params.set("report_currency", reportCurrency);
      params.set("group_by", groupBy);
      if (includeClosed) params.set("include_closed", "true");
      const horizons = buildStatementHorizonsParam(visibleCols, customCols);
      if (horizons) params.set("horizons", horizons);
      statementData = await apiGet<StatementResponse>(`/api/assets/statement?${params.toString()}`);
    } catch {
      statementData = null;
    } finally {
      statementLoading = false;
    }
  }

  $effect(() => {
    void viewMode;
    void groupBy;
    void asOfDate;
    void reportCurrency;
    void includeClosed;
    if (viewMode === "statement") {
      void loadTaxonomiesList();
    }
    void fetchStatement();
  });

  function toggleExpand(id: string) {
    const next = new Set(expandedRows);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    expandedRows = next;
  }

  function activeBuiltinMetas() {
    return STATEMENT_COLUMNS.filter((c) => visibleCols.includes(c.id));
  }

  function fmtPctVal(v: number | null | undefined): string {
    if (v == null || !Number.isFinite(v)) return "—";
    return `${v > 0 ? "+" : ""}${v.toFixed(2)}%`;
  }

  function pctClass(v: number | null | undefined): string {
    if (v == null || !Number.isFinite(v)) return "text-[var(--muted)]";
    return v >= 0 ? "text-[var(--gain)] font-medium" : "text-[var(--loss)] font-medium";
  }

  function renderBuiltinCell(
    row: StatementRow,
    colId: StatementBuiltinColId,
    curr: string
  ): { text: string; cls?: string } {
    const h = row.horizons ?? {};
    const mkt = Number(row.market_value) || 0;
    const purch = Number(row.purchase_value) || 0;
    const shares = Number(row.shares) || 0;
    const isGroup = row.kind !== "holding";

    switch (colId) {
      case "symbol":
        return { text: isGroup ? "" : row.commodity || "", cls: "font-mono text-[var(--muted)]" };
      case "shares":
        return {
          text:
            isGroup || shares === 0
              ? "—"
              : shares.toLocaleString(undefined, { maximumFractionDigits: 4 })
        };
      case "native_quote":
        return {
          text:
            isGroup || Number(row.native_quote) === 0
              ? ""
              : formatMoney(Number(row.native_quote), row.native_currency || curr)
        };
      case "quote":
        return {
          text: isGroup || Number(row.quote) === 0 ? "" : formatMoney(Number(row.quote), curr)
        };
      case "purchase_price":
        return {
          text:
            isGroup || Number(row.purchase_price) === 0
              ? ""
              : formatMoney(Number(row.purchase_price), curr)
        };
      case "purchase_value":
        return { text: formatMoney(purch, curr), cls: "text-[var(--muted)]" };
      case "market_value":
        return { text: formatMoney(mkt, curr), cls: "font-semibold" };
      case "share_pct":
        return { text: `${(row.share_pct ?? 0).toFixed(1)}%` };
      case "val_1m":
        return { text: h["1m"] ? formatMoney(Number(h["1m"].past_value) || 0, curr) : "—" };
      case "val_2m":
        return { text: h["2m"] ? formatMoney(Number(h["2m"].past_value) || 0, curr) : "—" };
      case "val_1y":
        return { text: h["1y"] ? formatMoney(Number(h["1y"].past_value) || 0, curr) : "—" };
      case "val_3y":
        return { text: h["3y"] ? formatMoney(Number(h["3y"].past_value) || 0, curr) : "—" };
      case "chg_1d_abs": {
        const hm = h["1d"];
        if (!hm) return { text: "—" };
        const v = Number(hm.abs_perf) || 0;
        return { text: `${v >= 0 ? "+" : ""}${formatMoney(v, curr)}`, cls: pctClass(v) };
      }
      case "chg_1d_pct":
        return { text: fmtPctVal(h["1d"]?.perf_pct), cls: pctClass(h["1d"]?.perf_pct) };
      case "irr_ytd":
        return { text: fmtPctVal(h["ytd"]?.xirr), cls: pctClass(h["ytd"]?.xirr) };
      case "abs_ytd": {
        const hm = h["ytd"];
        if (!hm) return { text: "—" };
        const v = Number(hm.abs_perf) || 0;
        return { text: `${v >= 0 ? "+" : ""}${formatMoney(v, curr)}`, cls: pctClass(v) };
      }
      case "irr_3y":
        return { text: fmtPctVal(h["3y"]?.xirr), cls: pctClass(h["3y"]?.xirr) };
      case "irr_5y":
        return { text: fmtPctVal(h["5y"]?.xirr), cls: pctClass(h["5y"]?.xirr) };
      case "irr_10y":
        return { text: fmtPctVal(h["10y"]?.xirr), cls: pctClass(h["10y"]?.xirr) };
    }
  }

  function renderCustomCell(
    horizons: Record<string, HorizonMetric> | undefined,
    col: CustomStatementColumn,
    curr: string
  ): { text: string; cls?: string } {
    const hm = horizons?.[col.id];
    if (!hm) return { text: "—" };
    if (col.kind === "val") {
      return { text: formatMoney(Number(hm.past_value) || 0, curr) };
    }
    if (col.kind === "irr") {
      return { text: fmtPctVal(hm.xirr), cls: pctClass(hm.xirr) };
    }
    const v = Number(hm.abs_perf) || 0;
    return { text: `${v >= 0 ? "+" : ""}${formatMoney(v, curr)}`, cls: pctClass(v) };
  }
</script>

<div class="space-y-3">
  <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
    <div class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5">
      <button
        type="button"
        onclick={() => {
          viewMode = "simple";
          savePrefs();
        }}
        class="px-2.5 py-1 rounded-md cursor-pointer transition-colors {viewMode === 'simple'
          ? 'bg-[var(--accent)] text-white font-medium'
          : 'text-[var(--muted)] hover:text-[var(--text)]'}"
      >
        Simple
      </button>
      <button
        type="button"
        onclick={() => {
          viewMode = "statement";
          savePrefs();
        }}
        class="px-2.5 py-1 rounded-md cursor-pointer transition-colors {viewMode === 'statement'
          ? 'bg-[var(--accent)] text-white font-medium'
          : 'text-[var(--muted)] hover:text-[var(--text)]'}"
      >
        Statement of Assets
      </button>
    </div>

    {#if viewMode === "statement"}
      <div class="flex flex-wrap items-center gap-2">
        {#if savedViews.length > 0}
          <select
            value={activeViewId}
            onchange={(e) => applySavedView((e.currentTarget as HTMLSelectElement).value)}
            class="px-2.5 py-1 rounded-lg bg-[var(--surface)] border border-[var(--border)]"
          >
            <option value="">Saved Views…</option>
            {#each savedViews as sv (sv.id)}
              <option value={sv.id}>{sv.name}</option>
            {/each}
          </select>
        {/if}
        <select
          bind:value={groupBy}
          onchange={savePrefs}
          class="px-2.5 py-1 rounded-lg bg-[var(--surface)] border border-[var(--border)]"
        >
          <option value="flat">Group: Flat Holdings</option>
          <option value="tree">Group: Account Tree</option>
          {#each taxonomies as t (t.id)}
            <option value="taxonomy:{t.id}">Group: {t.name}</option>
          {/each}
        </select>
        <button
          type="button"
          onclick={() => (showColPicker = !showColPicker)}
          class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] hover:border-[var(--accent)] cursor-pointer font-medium"
        >
          <Settings2 class="w-3.5 h-3.5" />
          Columns
        </button>
      </div>
    {/if}
  </div>

  {#if viewMode === "statement" && showColPicker}
    <AssetsColumnPicker
      bind:visibleCols
      bind:customCols
      onChange={() => {
        savePrefs();
        void fetchStatement();
      }}
    />
    <div class="flex flex-wrap items-center gap-2 text-xs">
      <input
        type="text"
        bind:value={newViewName}
        placeholder="Save current layout as view…"
        class="px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-xs w-52"
      />
      <button
        type="button"
        onclick={saveCurrentAsView}
        class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] hover:border-[var(--accent)] cursor-pointer font-medium"
      >
        Save View
      </button>
    </div>
  {/if}

  {#if viewMode === "simple"}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm text-left">
          <thead
            class="text-xs uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/50"
          >
            <tr>
              <th class="py-2.5 px-4 font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("group")}
                >
                  Account {assetSortField === "group" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("investmentAmount")}
                >
                  Investment {assetSortField === "investmentAmount"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("withdrawalAmount")}
                >
                  Withdrawal {assetSortField === "withdrawalAmount"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("balanceUnits")}
                >
                  Balance Units {assetSortField === "balanceUnits"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">Original Value</th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("marketAmount")}
                >
                  Market Value {assetSortField === "marketAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("gainAmount")}
                >
                  Change {assetSortField === "gainAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-3 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("xirr")}
                >
                  XIRR {assetSortField === "xirr" ? (assetSortAsc ? "▲" : "▼") : ""}
                </button>
              </th>
              <th class="py-2.5 px-4 text-right font-medium">
                <button
                  type="button"
                  class="cursor-pointer hover:text-[var(--text)]"
                  onclick={() => toggleAssetSort("absoluteReturn")}
                >
                  Abs. Return {assetSortField === "absoluteReturn"
                    ? assetSortAsc
                      ? "▲"
                      : "▼"
                    : ""}
                </button>
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border)] tabular-nums">
            {#each filteredAssets as asset}
              {@const depth = Math.max(0, asset.group.split(":").length - 2)}
              <tr class="hover:bg-[var(--surface-elevated)]/50">
                <td class="py-2.5 px-4 font-medium whitespace-nowrap">
                  <a
                    href={appPath(`/accounts/${encodeURIComponent(asset.group)}`)}
                    class="hover:text-[var(--accent)] hover:underline"
                    style={!flatAssets ? `padding-left: ${depth * 16}px` : ""}
                  >
                    {!flatAssets ? asset.group.split(":").pop() : asset.group}
                  </a>
                </td>
                <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                  {asset.investmentAmount
                    ? formatMoney(asset.investmentAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs text-[var(--muted)]">
                  {asset.withdrawalAmount
                    ? formatMoney(asset.withdrawalAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs">
                  {asset.balanceUnits
                    ? asset.balanceUnits.toLocaleString(undefined, { maximumFractionDigits: 4 })
                    : ""}
                </td>
                <td class="py-2.5 px-3 text-right text-xs font-medium whitespace-nowrap">
                  {#if asset.originalBalances && asset.originalBalances.length > 0}
                    {#each asset.originalBalances as ob}
                      <div>{formatMoney(ob.amount, ob.currency)}</div>
                    {/each}
                  {/if}
                </td>
                <td class="py-2.5 px-3 text-right font-semibold">
                  {asset.marketAmount
                    ? formatMoney(asset.marketAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td
                  class="py-2.5 px-3 text-right text-xs {(asset.gainAmount || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.gainAmount
                    ? formatMoney(asset.gainAmount, reportCurrency || undefined)
                    : ""}
                </td>
                <td
                  class="py-2.5 px-3 text-right text-xs {(asset.xirr || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.xirr ? `${asset.xirr.toFixed(2)}%` : ""}
                </td>
                <td
                  class="py-2.5 px-4 text-right text-xs {(asset.absoluteReturn || 0) >= 0
                    ? 'text-[var(--gain)]'
                    : 'text-[var(--loss)]'}"
                >
                  {asset.absoluteReturn ? `${(asset.absoluteReturn * 100).toFixed(2)}%` : ""}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {:else}
    {@const activeCols = activeBuiltinMetas()}
    {@const stmtCurr = statementData?.report_currency || reportCurrency || undefined}
    <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
      {#if statementLoading && !statementData}
        <div class="p-6 text-center text-xs text-[var(--muted)]">Loading Statement of Assets…</div>
      {:else if !statementData || statementData.rows.length === 0}
        <div class="p-6 text-center text-xs text-[var(--muted)]">No asset holdings found.</div>
      {:else}
        <div class="overflow-x-auto">
          <table class="w-full text-xs tabular-nums border-collapse">
            <thead
              class="border-b border-[var(--border)] bg-[var(--surface-elevated)]/60 text-[var(--muted)]"
            >
              <tr>
                <th
                  class="py-2.5 px-3 text-left font-medium sticky left-0 bg-[var(--surface)] whitespace-nowrap"
                >
                  <button
                    type="button"
                    class="cursor-pointer hover:text-[var(--text)]"
                    onclick={() => toggleStatementSort("name")}
                  >
                    Account / Holding {stmtSortKey === "name" ? (stmtSortAsc ? "▲" : "▼") : ""}
                  </button>
                </th>
                {#each activeCols as col (col.id)}
                  <th class="py-2.5 px-2.5 text-{col.align} font-medium whitespace-nowrap">
                    <button
                      type="button"
                      class="cursor-pointer hover:text-[var(--text)]"
                      onclick={() => toggleStatementSort(col.id)}
                    >
                      {col.label}
                      {stmtSortKey === col.id ? (stmtSortAsc ? "▲" : "▼") : ""}
                    </button>
                  </th>
                {/each}
                {#each customCols as cc (cc.id)}
                  <th class="py-2.5 px-2.5 text-right font-medium whitespace-nowrap">
                    <button
                      type="button"
                      class="cursor-pointer hover:text-[var(--text)]"
                      onclick={() => toggleStatementSort(cc.id)}
                    >
                      {cc.label}
                      {stmtSortKey === cc.id ? (stmtSortAsc ? "▲" : "▼") : ""}
                    </button>
                  </th>
                {/each}
              </tr>
            </thead>
            <tbody class="divide-y divide-[var(--border)]/60">
              {#each flattenedRows as item (item.row.id)}
                {@const row = item.row}
                {@const isExpanded = expandedRows.has(row.id)}
                <tr
                  class="hover:bg-[var(--surface-elevated)]/40 {item.hasChildren
                    ? 'font-medium bg-[var(--surface-elevated)]/25'
                    : ''}"
                >
                  <td
                    class="py-2 pr-3 sticky left-0 bg-[var(--surface)] whitespace-nowrap"
                    style="padding-left: {12 + item.depth * 18}px"
                  >
                    {#if item.hasChildren}
                      <button
                        type="button"
                        onclick={() => toggleExpand(row.id)}
                        class="inline-flex items-center gap-1.5 cursor-pointer hover:text-[var(--accent)]"
                      >
                        {#if isExpanded}
                          <ChevronDown class="w-3.5 h-3.5" />
                        {:else}
                          <ChevronRight class="w-3.5 h-3.5" />
                        {/if}
                        {#if row.color}
                          <span
                            class="w-2 h-2 rounded-full shrink-0"
                            style="background-color: {row.color}"
                          ></span>
                        {/if}
                        <span>{row.name}</span>
                      </button>
                    {:else}
                      <a
                        href={appPath(`/accounts/${encodeURIComponent(row.account || row.name)}`)}
                        class="hover:text-[var(--accent)] hover:underline"
                      >
                        {row.name}
                      </a>
                    {/if}
                  </td>
                  {#each activeCols as col (col.id)}
                    {@const cell = renderBuiltinCell(row, col.id, stmtCurr || "")}
                    <td class="py-2 px-2.5 text-{col.align} whitespace-nowrap {cell.cls || ''}">
                      {cell.text}
                    </td>
                  {/each}
                  {#each customCols as cc (cc.id)}
                    {@const cell = renderCustomCell(row.horizons, cc, stmtCurr || "")}
                    <td class="py-2 px-2.5 text-right whitespace-nowrap {cell.cls || ''}">
                      {cell.text}
                    </td>
                  {/each}
                </tr>
              {/each}
            </tbody>
            <tfoot
              class="border-t-2 border-[var(--border)] bg-[var(--surface-elevated)]/50 font-semibold"
            >
              {#if totalStatementRow}
                <tr>
                  <td class="py-2.5 px-3 sticky left-0 bg-[var(--surface)]">Total Portfolio</td>
                  {#each activeCols as col (col.id)}
                    {@const cell = renderBuiltinCell(totalStatementRow, col.id, stmtCurr || "")}
                    <td class="py-2.5 px-2.5 text-{col.align} whitespace-nowrap {cell.cls || ''}">
                      {cell.text}
                    </td>
                  {/each}
                  {#each customCols as cc (cc.id)}
                    {@const cell = renderCustomCell(totalStatementRow.horizons, cc, stmtCurr || "")}
                    <td class="py-2.5 px-2.5 text-right whitespace-nowrap {cell.cls || ''}">
                      {cell.text}
                    </td>
                  {/each}
                </tr>
              {/if}
            </tfoot>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</div>
