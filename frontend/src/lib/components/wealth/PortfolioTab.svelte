<script lang="ts">
  import { formatMoney } from "$lib/api";

  export interface PortfolioAggregate {
    id: string;
    group: string;
    sub_group: string;
    amount: number;
    percentage: number;
    breakdowns?: Array<{
      commodity_name?: string;
      commodity?: string;
      amount?: number;
      percentage?: number;
    }>;
  }

  export interface ConcentrationWarning {
    kind: string;
    severity: string;
    name: string;
    percentage: number | string;
    message: string;
  }

  export interface AssetLocationSummary {
    wrapper: string;
    label: string;
    amount: number | string;
    percentage: number | string;
    account_count: number;
  }

  let {
    portfolioSecurityType,
    portfolioRating,
    portfolioIndustry,
    portfolioNameAndType,
    portfolioCommodities,
    selectedPortfolioCommodities = $bindable([]),
    concentrationWarnings = [],
    assetLocation = [],
    palette
  }: {
    portfolioSecurityType: PortfolioAggregate[];
    portfolioRating: PortfolioAggregate[];
    portfolioIndustry: PortfolioAggregate[];
    portfolioNameAndType: PortfolioAggregate[];
    portfolioCommodities: string[];
    selectedPortfolioCommodities: string[];
    concentrationWarnings?: ConcentrationWarning[];
    assetLocation?: AssetLocationSummary[];
    palette: string[];
  } = $props();

  let portfolioGroupTab = $state<"all" | "security_type" | "rating" | "industry" | "security">(
    "all"
  );
  let portfolioSearch = $state("");

  function filterPortfolioItems(items: PortfolioAggregate[]) {
    const q = portfolioSearch.trim().toLowerCase();
    const mapped = items
      .map((item) => {
        const rawBreakdowns = item.breakdowns || [];
        const filteredBreakdowns =
          rawBreakdowns.length > 0
            ? rawBreakdowns.filter((b) => {
                const name = b.commodity_name || b.commodity;
                return !name || selectedPortfolioCommodities.includes(name);
              })
            : [];
        const amount =
          rawBreakdowns.length > 0
            ? filteredBreakdowns.reduce((s, b) => s + (b.amount || 0), 0)
            : item.amount || 0;
        return {
          ...item,
          amount,
          filteredBreakdowns
        };
      })
      .filter((item) => item.amount > 0);

    const total = mapped.reduce((s, item) => s + item.amount, 0);
    return mapped
      .map((item) => ({
        ...item,
        percentage: total > 0 ? (item.amount / total) * 100 : 0,
        fundShares: item.filteredBreakdowns
          .map((b) => {
            const fund = b.commodity_name || b.commodity || "Other";
            const amt = b.amount || 0;
            return {
              fund,
              amount: amt,
              sharePct: item.amount > 0 ? (amt / item.amount) * 100 : 0
            };
          })
          .filter((f) => f.amount > 0)
          .sort((a, b) => b.amount - a.amount)
      }))
      .filter((item) => {
        if (!q) return true;
        return (
          (item.group || "").toLowerCase().includes(q) ||
          (item.sub_group || "").toLowerCase().includes(q) ||
          item.fundShares.some((f) => f.fund.toLowerCase().includes(q))
        );
      })
      .sort((a, b) => b.amount - a.amount);
  }

  function fundColor(fund: string): string {
    const idx = portfolioCommodities.indexOf(fund);
    return palette[(idx >= 0 ? idx : 0) % palette.length];
  }
</script>

{#if portfolioSecurityType.length === 0 && portfolioRating.length === 0 && portfolioIndustry.length === 0 && portfolioNameAndType.length === 0 && assetLocation.length === 0}
  <div
    class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-8 text-center text-sm text-[var(--muted)]"
  >
    No underlying portfolio breakdown metadata available.
  </div>
{:else}
  {@const portfolioGroups = [
    {
      id: "security_type",
      title: "Security Type",
      items: filterPortfolioItems(portfolioSecurityType)
    },
    { id: "rating", title: "Credit Rating", items: filterPortfolioItems(portfolioRating) },
    { id: "industry", title: "Industry", items: filterPortfolioItems(portfolioIndustry) },
    {
      id: "security",
      title: "Security / Holding",
      items: filterPortfolioItems(portfolioNameAndType)
    }
  ].filter((g) => portfolioGroupTab === "all" || portfolioGroupTab === g.id)}
  <div class="space-y-5">
    {#if assetLocation.length > 0}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 space-y-3">
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            Asset Location (Tax Wrappers)
          </h4>
          <span class="text-[11px] text-[var(--muted)]">
            Configure <code class="px-1 rounded bg-[var(--surface-elevated)]"
              >accounts[].tax_wrapper</code
            > to override auto-detection
          </span>
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs tabular-nums">
          {#each assetLocation as loc}
            <div
              class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 p-3"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium">{loc.label}</span>
                <span class="font-semibold">{Number(loc.percentage).toFixed(1)}%</span>
              </div>
              <div class="text-sm font-semibold mt-1">{formatMoney(Number(loc.amount))}</div>
              <div class="text-[10px] text-[var(--muted)] mt-0.5">
                {loc.account_count} account{loc.account_count === 1 ? "" : "s"}
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    {#if concentrationWarnings.length > 0}
      <div class="rounded-xl bg-[var(--surface)] border border-amber-500/30 p-4 space-y-2 text-xs">
        <h4
          class="text-xs font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400"
        >
          Concentration Risk Signals ({concentrationWarnings.length})
        </h4>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
          {#each concentrationWarnings as w}
            <div
              class="rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)]/50 px-3 py-2 flex items-start justify-between gap-2"
            >
              <span>{w.message}</span>
              <span
                class="shrink-0 px-2 py-0.5 rounded-full text-[10px] font-semibold {w.severity ===
                'warning'
                  ? 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
                  : 'bg-amber-500/15 text-amber-600 dark:text-amber-400'}"
              >
                {Number(w.percentage).toFixed(1)}%
              </span>
            </div>
          {/each}
        </div>
      </div>
    {/if}
    <div
      class="rounded-xl bg-[var(--surface)] border border-[var(--border)] p-4 flex flex-wrap items-center justify-between gap-3 text-xs"
    >
      {#if portfolioCommodities.length > 0}
        <div class="flex flex-wrap items-center gap-3">
          <span class="font-semibold uppercase tracking-wider text-[var(--muted)]">Funds:</span>
          {#each portfolioCommodities as comm}
            <label class="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={selectedPortfolioCommodities.includes(comm)}
                onchange={() => {
                  selectedPortfolioCommodities = selectedPortfolioCommodities.includes(comm)
                    ? selectedPortfolioCommodities.filter((c) => c !== comm)
                    : [...selectedPortfolioCommodities, comm];
                }}
              />
              <span
                class="w-2.5 h-2.5 rounded-full inline-block"
                style="background: {fundColor(comm)}"
              ></span>
              <span>{comm}</span>
            </label>
          {/each}
        </div>
      {/if}

      <div class="flex flex-wrap items-center gap-2 ml-auto">
        <div
          class="inline-flex rounded-lg border border-[var(--border)] bg-[var(--surface-elevated)] p-0.5"
        >
          {#each [{ id: "all", label: "All" }, { id: "security_type", label: "Type" }, { id: "rating", label: "Rating" }, { id: "industry", label: "Industry" }, { id: "security", label: "Security" }] as pt}
            <button
              type="button"
              onclick={() => (portfolioGroupTab = pt.id as typeof portfolioGroupTab)}
              class="px-2.5 py-1 rounded-md cursor-pointer {portfolioGroupTab === pt.id
                ? 'bg-[var(--surface)] font-semibold'
                : 'text-[var(--muted)]'}"
            >
              {pt.label}
            </button>
          {/each}
        </div>
        <input
          type="search"
          bind:value={portfolioSearch}
          placeholder="Filter security, industry, or fund…"
          class="px-2.5 py-1 rounded-lg bg-[var(--surface-elevated)] border border-[var(--border)] outline-none w-52"
        />
      </div>
    </div>

    {#each portfolioGroups as group (group.id)}
      <div class="rounded-xl bg-[var(--surface)] border border-[var(--border)] overflow-hidden">
        <div class="px-4 py-3 border-b border-[var(--border)] flex items-center justify-between">
          <h3 class="text-xs font-semibold uppercase tracking-wider text-[var(--muted)]">
            {group.title} ({group.items.length})
          </h3>
        </div>
        {#if group.items.length === 0}
          <div class="p-6 text-center text-xs text-[var(--muted)]">No matching data.</div>
        {:else}
          <div class="overflow-x-auto max-h-[520px] overflow-y-auto">
            <table class="w-full text-xs text-left">
              <thead
                class="uppercase tracking-wider text-[var(--muted)] border-b border-[var(--border)] bg-[var(--surface-elevated)]/60 sticky top-0"
              >
                <tr>
                  <th class="py-2 px-4 font-medium">{group.title}</th>
                  {#if group.id === "security"}
                    <th class="py-2 px-3 font-medium">Type</th>
                  {/if}
                  <th class="py-2 px-3 text-right font-medium">Amount</th>
                  <th class="py-2 px-3 text-right font-medium">Portfolio %</th>
                  <th class="py-2 px-3 font-medium w-44">Stacked Share</th>
                  <th class="py-2 px-4 font-medium">Fund Share Breakdown</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[var(--border)] tabular-nums">
                {#each group.items as item}
                  <tr class="hover:bg-[var(--surface-elevated)]/40">
                    <td class="py-2 px-4 font-medium">
                      {item.group || item.sub_group || "Other"}
                    </td>
                    {#if group.id === "security"}
                      <td class="py-2 px-3 text-[var(--muted)]">{item.sub_group || "—"}</td>
                    {/if}
                    <td class="py-2 px-3 text-right font-semibold whitespace-nowrap">
                      {formatMoney(item.amount)}
                    </td>
                    <td class="py-2 px-3 text-right whitespace-nowrap">
                      {item.percentage.toFixed(2)}%
                    </td>
                    <td class="py-2 px-3">
                      <div
                        class="h-2.5 rounded-full bg-[var(--surface-elevated)] overflow-hidden flex"
                      >
                        {#each item.fundShares as fs}
                          <div
                            class="h-full"
                            style="width: {(fs.sharePct * item.percentage) /
                              100}%; background: {fundColor(fs.fund)}"
                            title="{fs.fund}: {formatMoney(fs.amount)} ({fs.sharePct.toFixed(
                              1
                            )}% of this row)"
                          ></div>
                        {/each}
                      </div>
                    </td>
                    <td class="py-2 px-4">
                      <div class="flex flex-wrap gap-1.5">
                        {#each item.fundShares as fs}
                          <span
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-[var(--surface-elevated)] border border-[var(--border)] text-[11px]"
                            title="{fs.fund}: {formatMoney(fs.amount)}"
                          >
                            <span
                              class="w-2 h-2 rounded-full shrink-0"
                              style="background: {fundColor(fs.fund)}"
                            ></span>
                            <span class="font-medium">{fs.fund}</span>
                            <span class="text-[var(--muted)]">{fs.sharePct.toFixed(1)}%</span>
                          </span>
                        {/each}
                      </div>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {/each}
  </div>
{/if}
