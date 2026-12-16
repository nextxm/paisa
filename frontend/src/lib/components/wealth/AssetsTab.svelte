<script lang="ts">
  import { appPath, formatMoney, type AssetBreakdown } from "$lib/api";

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
    assetSortField,
    assetSortAsc,
    toggleAssetSort
  }: {
    filteredAssets: AssetBreakdown[];
    flatAssets: boolean;
    reportCurrency?: string;
    assetSortField: AssetSortField;
    assetSortAsc: boolean;
    toggleAssetSort: (field: AssetSortField) => void;
  } = $props();
</script>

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
              Investment {assetSortField === "investmentAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
            </button>
          </th>
          <th class="py-2.5 px-3 text-right font-medium">
            <button
              type="button"
              class="cursor-pointer hover:text-[var(--text)]"
              onclick={() => toggleAssetSort("withdrawalAmount")}
            >
              Withdrawal {assetSortField === "withdrawalAmount" ? (assetSortAsc ? "▲" : "▼") : ""}
            </button>
          </th>
          <th class="py-2.5 px-3 text-right font-medium">
            <button
              type="button"
              class="cursor-pointer hover:text-[var(--text)]"
              onclick={() => toggleAssetSort("balanceUnits")}
            >
              Balance Units {assetSortField === "balanceUnits" ? (assetSortAsc ? "▲" : "▼") : ""}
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
              Abs. Return {assetSortField === "absoluteReturn" ? (assetSortAsc ? "▲" : "▼") : ""}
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
              {asset.gainAmount ? formatMoney(asset.gainAmount, reportCurrency || undefined) : ""}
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
