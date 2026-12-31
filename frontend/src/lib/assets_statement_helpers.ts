export type StatementBuiltinColId =
  | "symbol"
  | "shares"
  | "quote"
  | "native_quote"
  | "purchase_price"
  | "purchase_value"
  | "market_value"
  | "share_pct"
  | "val_1m"
  | "val_2m"
  | "val_1y"
  | "val_3y"
  | "chg_1d_abs"
  | "chg_1d_pct"
  | "irr_ytd"
  | "abs_ytd"
  | "irr_3y"
  | "irr_5y"
  | "irr_10y";

export interface CustomStatementColumn {
  id: string; // e.g. "val:2025-10-06", "since:2025-10-06", "irr:2023-01-01..2026-12-31"
  label: string;
  kind: "val" | "since" | "irr" | "abs";
}

export interface HorizonMetric {
  start_date: string;
  end_date: string;
  past_value: number | string;
  abs_perf: number | string;
  perf_pct?: number | null;
  xirr?: number | null;
}

export interface StatementRow {
  id: string;
  name: string;
  kind: "group" | "account" | "holding";
  color?: string;
  account?: string;
  commodity?: string;
  shares: number | string;
  native_quote: number | string;
  native_currency?: string;
  quote: number | string;
  purchase_price: number | string;
  purchase_value: number | string;
  market_value: number | string;
  share_pct: number;
  note?: string;
  horizons?: Record<string, HorizonMetric>;
  children?: StatementRow[];
}

export interface StatementResponse {
  as_of_date: string;
  report_currency: string;
  group_by: string;
  total_purchase: number | string;
  total_market: number | string;
  total_horizons?: Record<string, HorizonMetric>;
  rows: StatementRow[];
}

export interface StatementColMeta {
  id: StatementBuiltinColId;
  label: string;
  group: "Core" | "History" | "Performance";
  horizonKey?: string;
  align: "left" | "right";
}

export const STATEMENT_COLUMNS: StatementColMeta[] = [
  { id: "symbol", label: "Symbol", group: "Core", align: "left" },
  { id: "shares", label: "Shares", group: "Core", align: "right" },
  { id: "native_quote", label: "Quote**", group: "Core", align: "right" },
  { id: "quote", label: "Quote", group: "Core", align: "right" },
  { id: "purchase_price", label: "Purchase Price", group: "Core", align: "right" },
  { id: "purchase_value", label: "Purchase Value", group: "Core", align: "right" },
  { id: "market_value", label: "Market Value", group: "Core", align: "right" },
  { id: "share_pct", label: "Share %", group: "Core", align: "right" },
  { id: "val_1m", label: "Val 1M ago", group: "History", horizonKey: "1m", align: "right" },
  { id: "val_2m", label: "Val 2M ago", group: "History", horizonKey: "2m", align: "right" },
  { id: "val_1y", label: "Val 1Y ago", group: "History", horizonKey: "1y", align: "right" },
  { id: "val_3y", label: "Val 3Y ago", group: "History", horizonKey: "3y", align: "right" },
  {
    id: "chg_1d_abs",
    label: "Abs.Perf. 1D",
    group: "Performance",
    horizonKey: "1d",
    align: "right"
  },
  { id: "chg_1d_pct", label: "Perf. % 1D", group: "Performance", horizonKey: "1d", align: "right" },
  { id: "irr_ytd", label: "IRR YTD", group: "Performance", horizonKey: "ytd", align: "right" },
  {
    id: "abs_ytd",
    label: "Abs.Perf. YTD",
    group: "Performance",
    horizonKey: "ytd",
    align: "right"
  },
  { id: "irr_3y", label: "IRR 3Y", group: "Performance", horizonKey: "3y", align: "right" },
  { id: "irr_5y", label: "IRR 5Y", group: "Performance", horizonKey: "5y", align: "right" },
  { id: "irr_10y", label: "IRR 10Y", group: "Performance", horizonKey: "10y", align: "right" }
];

export const STATEMENT_PRESETS: Record<
  "standard" | "performance" | "historical",
  StatementBuiltinColId[]
> = {
  standard: [
    "symbol",
    "shares",
    "quote",
    "purchase_value",
    "market_value",
    "share_pct",
    "val_2m",
    "chg_1d_pct",
    "irr_ytd",
    "irr_3y"
  ],
  performance: [
    "symbol",
    "market_value",
    "share_pct",
    "chg_1d_abs",
    "chg_1d_pct",
    "irr_ytd",
    "abs_ytd",
    "irr_3y",
    "irr_5y",
    "irr_10y"
  ],
  historical: [
    "symbol",
    "shares",
    "purchase_value",
    "market_value",
    "val_1m",
    "val_2m",
    "val_1y",
    "val_3y"
  ]
};

export function buildStatementHorizonsParam(
  visibleCols: StatementBuiltinColId[],
  customCols: CustomStatementColumn[]
): string {
  const keys = new Set<string>();
  const metaMap = new Map(STATEMENT_COLUMNS.map((c) => [c.id, c]));
  for (const id of visibleCols) {
    const meta = metaMap.get(id);
    if (meta?.horizonKey) keys.add(meta.horizonKey);
  }
  for (const c of customCols) {
    if (c.id) keys.add(c.id);
  }
  return Array.from(keys).join(",");
}

export function buildCustomColumnSpec(
  kind: "val" | "since" | "irr" | "abs",
  startDate: string,
  endDate = ""
): CustomStatementColumn | null {
  const s = startDate.trim();
  const e = endDate.trim();
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return null;
  if (kind === "val") {
    return { id: `val:${s}`, label: `Val ${s}`, kind };
  }
  if (kind === "since") {
    return { id: `since:${s}`, label: `Since ${s}`, kind };
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(e) || s > e) return null;
  if (kind === "irr") {
    return { id: `irr:${s}..${e}`, label: `IRR ${s}..${e}`, kind };
  }
  return { id: `abs:${s}..${e}`, label: `Abs ${s}..${e}`, kind };
}

export interface SavedStatementView {
  id: string;
  name: string;
  groupBy: string;
  visibleCols: StatementBuiltinColId[];
  customCols: CustomStatementColumn[];
}

export interface FlattenedStatementRow {
  row: StatementRow;
  depth: number;
  hasChildren: boolean;
}

export function flattenStatementRows(
  rows: StatementRow[],
  expandedIds: Set<string>,
  depth = 0
): FlattenedStatementRow[] {
  const out: FlattenedStatementRow[] = [];
  for (const r of rows) {
    const hasChildren = (r.children?.length ?? 0) > 0;
    out.push({ row: r, depth, hasChildren });
    if (hasChildren && expandedIds.has(r.id)) {
      out.push(...flattenStatementRows(r.children ?? [], expandedIds, depth + 1));
    }
  }
  return out;
}

export function getStatementSortValue(row: StatementRow, sortKey: string): string | number | null {
  const h = row.horizons ?? {};
  switch (sortKey) {
    case "name":
      return row.name.toLowerCase();
    case "symbol":
      return (row.commodity || "").toLowerCase();
    case "shares":
      return Number(row.shares) || 0;
    case "native_quote":
      return Number(row.native_quote) || 0;
    case "quote":
      return Number(row.quote) || 0;
    case "purchase_price":
      return Number(row.purchase_price) || 0;
    case "purchase_value":
      return Number(row.purchase_value) || 0;
    case "market_value":
      return Number(row.market_value) || 0;
    case "share_pct":
      return row.share_pct ?? 0;
    case "val_1m":
      return h["1m"] ? Number(h["1m"].past_value) || 0 : null;
    case "val_2m":
      return h["2m"] ? Number(h["2m"].past_value) || 0 : null;
    case "val_1y":
      return h["1y"] ? Number(h["1y"].past_value) || 0 : null;
    case "val_3y":
      return h["3y"] ? Number(h["3y"].past_value) || 0 : null;
    case "chg_1d_abs":
      return h["1d"] ? Number(h["1d"].abs_perf) || 0 : null;
    case "chg_1d_pct":
      return h["1d"]?.perf_pct ?? null;
    case "irr_ytd":
      return h["ytd"]?.xirr ?? null;
    case "abs_ytd":
      return h["ytd"] ? Number(h["ytd"].abs_perf) || 0 : null;
    case "irr_3y":
      return h["3y"]?.xirr ?? null;
    case "irr_5y":
      return h["5y"]?.xirr ?? null;
    case "irr_10y":
      return h["10y"]?.xirr ?? null;
    default: {
      const hm = h[sortKey];
      if (!hm) return null;
      if (sortKey.startsWith("val:")) return Number(hm.past_value) || 0;
      if (sortKey.startsWith("irr:")) return hm.xirr ?? null;
      return Number(hm.abs_perf) || 0;
    }
  }
}

export function sortStatementRows(
  rows: StatementRow[],
  sortKey: string,
  asc: boolean
): StatementRow[] {
  const dir = asc ? 1 : -1;
  const sorted = rows.map((r) =>
    r.children && r.children.length > 0
      ? { ...r, children: sortStatementRows(r.children, sortKey, asc) }
      : r
  );
  sorted.sort((a, b) => {
    const va = getStatementSortValue(a, sortKey);
    const vb = getStatementSortValue(b, sortKey);
    if (va == null && vb == null) return 0;
    if (va == null) return 1;
    if (vb == null) return -1;
    if (typeof va === "string" && typeof vb === "string") {
      return va.localeCompare(vb) * dir;
    }
    return ((va as number) - (vb as number)) * dir;
  });
  return sorted;
}
