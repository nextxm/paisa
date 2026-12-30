import type { AssetBreakdown } from "./api";

export interface BenchmarkSummary {
  benchmark: string;
  benchmark_xirr: number;
  alpha: number;
  benchmark_value: number;
}

export interface RiskMetrics {
  max_drawdown_pct: number | string;
  recovery_days: number;
  in_drawdown: boolean;
  volatility_pct: number | string;
  sharpe_ratio: number | string;
  sortino_ratio: number | string;
  rolling_1y_pct?: number | string | null;
  rolling_3y_pct?: number | string | null;
  rolling_5y_pct?: number | string | null;
}

export interface MonthlyReturnYear {
  year: number;
  months: Record<string, number>;
  ytd: number;
}

export interface PerformanceWaterfallPeriod {
  period: string;
  start_date: string;
  end_date: string;
  starting_value: number | string;
  contributions: number | string;
  withdrawals: number | string;
  net_flows: number | string;
  market_gain: number | string;
  fx_gain: number | string;
  price_gain: number | string;
  income: number | string;
  total_return: number | string;
  ending_value: number | string;
}

export interface WaterfallBar {
  id: string;
  label: string;
  amount: number;
  from: number;
  to: number;
  kind: "total" | "positive" | "negative";
}

export interface PortfolioPeriodSummary {
  start_date: string;
  end_date: string;
  twr: number;
  waterfall: PerformanceWaterfallPeriod;
}

export type ReportingPeriodPreset =
  | "1M"
  | "3M"
  | "6M"
  | "YTD"
  | "1Y"
  | "3Y"
  | "5Y"
  | "ALL"
  | "CUSTOM";

export function computePeriodStartDate(preset: ReportingPeriodPreset, endDateStr: string): string {
  if (preset === "ALL" || preset === "CUSTOM") return "";
  const base = endDateStr ? new Date(`${endDateStr}T00:00:00Z`) : new Date();
  if (Number.isNaN(base.getTime())) return "";
  const d = new Date(Date.UTC(base.getUTCFullYear(), base.getUTCMonth(), base.getUTCDate()));
  switch (preset) {
    case "1M":
      d.setUTCMonth(d.getUTCMonth() - 1);
      break;
    case "3M":
      d.setUTCMonth(d.getUTCMonth() - 3);
      break;
    case "6M":
      d.setUTCMonth(d.getUTCMonth() - 6);
      break;
    case "YTD":
      d.setUTCMonth(0, 1);
      break;
    case "1Y":
      d.setUTCFullYear(d.getUTCFullYear() - 1);
      break;
    case "3Y":
      d.setUTCFullYear(d.getUTCFullYear() - 3);
      break;
    case "5Y":
      d.setUTCFullYear(d.getUTCFullYear() - 5);
      break;
  }
  return d.toISOString().slice(0, 10);
}

export interface PortfolioTrade {
  account: string;
  commodity: string;
  status: "closed" | "open";
  entry_date: string;
  exit_date?: string;
  holding_days: number;
  units: number | string;
  entry_price: number | string;
  exit_price: number | string;
  cost_basis: number | string;
  proceeds: number | string;
  net_pnl: number | string;
  return_pct: number;
  match_method?: string;
}

export interface PortfolioTradesSummary {
  total_trades: number;
  closed_trades: number;
  open_trades: number;
  winning_closed: number;
  win_rate_pct: number;
  avg_holding_days: number;
  realized_pnl: number | string;
  unrealized_pnl: number | string;
  total_pnl: number | string;
}

export interface PortfolioTradesResponse {
  summary: PortfolioTradesSummary;
  trades: PortfolioTrade[];
}

export function filterPortfolioTrades(
  trades: PortfolioTrade[],
  statusFilter: "all" | "closed" | "open",
  query: string
): PortfolioTrade[] {
  const q = query.trim().toLowerCase();
  return trades.filter((t) => {
    if (statusFilter !== "all" && t.status !== statusFilter) return false;
    if (!q) return true;
    return t.commodity.toLowerCase().includes(q) || t.account.toLowerCase().includes(q);
  });
}

export function buildWaterfallBars(w: PerformanceWaterfallPeriod): WaterfallBar[] {
  const start = Number(w.starting_value) || 0;
  const netFlows = Number(w.net_flows) || 0;
  const priceGain = Number(w.price_gain) || 0;
  const marketGain = Number(w.market_gain) || 0;
  const fxGain = Number(w.fx_gain) || 0;
  const end = Number(w.ending_value) || 0;

  const afterFlows = start + netFlows;
  const bars: WaterfallBar[] = [
    { id: "start", label: "Start", amount: start, from: 0, to: start, kind: "total" },
    {
      id: "flows",
      label: "Net Flows",
      amount: netFlows,
      from: start,
      to: afterFlows,
      kind: netFlows >= 0 ? "positive" : "negative"
    }
  ];

  const hasFxSplit = Math.abs(fxGain) > 0.01 && Math.abs(marketGain + fxGain - priceGain) < 1.0;
  if (hasFxSplit) {
    const afterMarket = afterFlows + marketGain;
    bars.push(
      {
        id: "market",
        label: "Market",
        amount: marketGain,
        from: afterFlows,
        to: afterMarket,
        kind: marketGain >= 0 ? "positive" : "negative"
      },
      {
        id: "fx",
        label: "FX",
        amount: fxGain,
        from: afterMarket,
        to: end,
        kind: fxGain >= 0 ? "positive" : "negative"
      }
    );
  } else {
    bars.push({
      id: "gain",
      label: "Price Gain",
      amount: priceGain,
      from: afterFlows,
      to: end,
      kind: priceGain >= 0 ? "positive" : "negative"
    });
  }

  bars.push({ id: "end", label: "End", amount: end, from: 0, to: end, kind: "total" });
  return bars;
}

export interface HeatmapCellStyle {
  bg: string;
  textClass: string;
  label: string;
}

export function getHeatmapCellStyle(
  pct: number | null | undefined,
  scaleMax = 10
): HeatmapCellStyle {
  if (pct == null || !Number.isFinite(pct)) {
    return {
      bg: "transparent",
      textClass: "text-[var(--muted)]/60",
      label: "—"
    };
  }
  const intensity = Math.min(1, Math.abs(pct) / scaleMax);
  const alpha = (0.1 + intensity * 0.35).toFixed(2);
  if (pct > 0.005) {
    return {
      bg: `rgba(16, 185, 129, ${alpha})`,
      textClass: "text-emerald-700 dark:text-emerald-300 font-medium",
      label: `+${pct.toFixed(1)}%`
    };
  }
  if (pct < -0.005) {
    return {
      bg: `rgba(239, 68, 68, ${alpha})`,
      textClass: "text-rose-700 dark:text-rose-300 font-medium",
      label: `${pct.toFixed(1)}%`
    };
  }
  return {
    bg: "rgba(148, 163, 184, 0.12)",
    textClass: "text-[var(--muted)]",
    label: "0.0%"
  };
}

export interface BenchmarkPoint {
  date: string;
  portfolio_value: number;
  benchmark_value: number;
}

export type GainCurrencyMode = "default" | "asset";

export interface AssetCurrencyValues {
  investmentAmount: number;
  withdrawalAmount: number;
  marketAmount: number;
  gainAmount: number;
  priceAppreciation: number;
  assetReturn: number;
  incomeReceived: number;
  totalReturn: number;
  ttmYield: number;
  twr: number;
}

export interface RawAssetCurrencyValues {
  investmentAmount?: number | string;
  withdrawalAmount?: number | string;
  marketAmount?: number | string;
  gainAmount?: number | string;
  price_appreciation?: number | string;
  asset_return?: number | string;
  income_received?: number | string;
  total_return?: number | string;
  ttm_yield?: number | string;
  twr?: number | string;
}

export interface NormalizedGainRow {
  account: string;
  balanceUnits: number;
  investmentAmount: number;
  marketAmount: number;
  gainAmount: number;
  xirr: number;
  assetXirr: number;
  assetCurrency: string;
  assetValues: AssetCurrencyValues | null;
  twr: number;
  priceAppreciation: number;
  assetReturn: number;
  fxReturn: number;
  incomeReceived: number;
  totalReturn: number;
  ttmYield: number;
  benchmark: BenchmarkSummary | null;
}

export interface RawGainRow {
  account: string;
  balanceUnits?: number | string;
  investmentAmount?: number | string;
  marketAmount?: number | string;
  gainAmount?: number | string;
  networth?: {
    investmentAmount?: number | string;
    balanceAmount?: number | string;
    marketAmount?: number | string;
    gainAmount?: number | string;
    balanceUnits?: number | string;
    investment_return?: number | string;
    fx_impact?: number | string;
  };
  xirr?: number | string;
  asset_xirr?: number | string;
  asset_currency?: string;
  asset_values?: RawAssetCurrencyValues | null;
  twr?: number | string;
  price_appreciation?: number | string;
  asset_return?: number | string;
  fx_return?: number | string;
  income_received?: number | string;
  total_return?: number | string;
  ttm_yield?: number | string;
  benchmark?: {
    benchmark?: string;
    benchmark_xirr?: number | string;
    alpha?: number | string;
    benchmark_value?: number | string;
  } | null;
}

function num(v: number | string | undefined | null, fallback = 0): number {
  if (v === undefined || v === null || v === "") return fallback;
  const n = Number(v);
  return Number.isFinite(n) ? n : fallback;
}

export function normalizeGainRow(raw: RawGainRow): NormalizedGainRow {
  const nw = raw.networth;
  const investmentAmount = num(raw.investmentAmount ?? nw?.investmentAmount);
  const marketAmount = num(raw.marketAmount ?? nw?.balanceAmount ?? nw?.marketAmount);
  const gainAmount = num(raw.gainAmount ?? nw?.gainAmount);
  const priceAppreciation = num(raw.price_appreciation, gainAmount);
  const assetReturn = num(raw.asset_return ?? nw?.investment_return, priceAppreciation);
  const fxReturn = num(raw.fx_return ?? nw?.fx_impact, 0);
  const incomeReceived = num(raw.income_received, 0);
  const totalReturn = num(raw.total_return, priceAppreciation + incomeReceived);
  const xirr = num(raw.xirr, 0);

  const assetValues: AssetCurrencyValues | null = raw.asset_values
    ? {
        investmentAmount: num(raw.asset_values.investmentAmount, investmentAmount),
        withdrawalAmount: num(raw.asset_values.withdrawalAmount, 0),
        marketAmount: num(raw.asset_values.marketAmount, marketAmount),
        gainAmount: num(raw.asset_values.gainAmount, gainAmount),
        priceAppreciation: num(raw.asset_values.price_appreciation, priceAppreciation),
        assetReturn: num(raw.asset_values.asset_return, assetReturn),
        incomeReceived: num(raw.asset_values.income_received, incomeReceived),
        totalReturn: num(raw.asset_values.total_return, totalReturn),
        ttmYield: num(raw.asset_values.ttm_yield, 0),
        twr: num(raw.asset_values.twr, 0)
      }
    : null;

  return {
    account: raw.account,
    balanceUnits: num(raw.balanceUnits ?? nw?.balanceUnits, 0),
    investmentAmount,
    marketAmount,
    gainAmount,
    xirr,
    assetXirr: num(raw.asset_xirr, xirr),
    assetCurrency: raw.asset_currency ?? "",
    assetValues,
    twr: num(raw.twr, 0),
    priceAppreciation,
    assetReturn,
    fxReturn,
    incomeReceived,
    totalReturn,
    ttmYield: num(raw.ttm_yield, 0),
    benchmark: raw.benchmark?.benchmark
      ? {
          benchmark: raw.benchmark.benchmark,
          benchmark_xirr: num(raw.benchmark.benchmark_xirr, 0),
          alpha: num(raw.benchmark.alpha, 0),
          benchmark_value: num(raw.benchmark.benchmark_value, 0)
        }
      : null
  };
}

export function buildBenchmarkChartPaths(
  points: BenchmarkPoint[],
  width = 560,
  height = 180
): {
  portfolioPath: string;
  benchmarkPath: string;
  minVal: number;
  maxVal: number;
} {
  if (points.length === 0) {
    return { portfolioPath: "", benchmarkPath: "", minVal: 0, maxVal: 0 };
  }

  let minVal = Infinity;
  let maxVal = -Infinity;
  for (const pt of points) {
    const pv = Number(pt.portfolio_value) || 0;
    const bv = Number(pt.benchmark_value) || 0;
    if (pv < minVal) minVal = pv;
    if (bv < minVal) minVal = bv;
    if (pv > maxVal) maxVal = pv;
    if (bv > maxVal) maxVal = bv;
  }
  if (!Number.isFinite(minVal) || !Number.isFinite(maxVal)) {
    return { portfolioPath: "", benchmarkPath: "", minVal: 0, maxVal: 0 };
  }
  const span = maxVal - minVal || 1;
  const pad = 12;
  const plotW = Math.max(40, width - pad * 2);
  const plotH = Math.max(40, height - pad * 2);

  const toPath = (getVal: (p: BenchmarkPoint) => number) =>
    points
      .map((pt, idx) => {
        const x = points.length <= 1 ? pad : pad + (idx / (points.length - 1)) * plotW;
        const y = pad + plotH - ((getVal(pt) - minVal) / span) * plotH;
        return `${idx === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");

  return {
    portfolioPath: toPath((p) => Number(p.portfolio_value) || 0),
    benchmarkPath: toPath((p) => Number(p.benchmark_value) || 0),
    minVal,
    maxVal
  };
}

export function hasNonZeroAssetBalance(asset: AssetBreakdown): boolean {
  if (Math.abs(Number(asset.balanceUnits) || 0) > 1e-6) {
    return true;
  }
  if (asset.originalBalances?.some((ob) => Math.abs(Number(ob.amount) || 0) > 1e-6)) {
    return true;
  }
  if (asset.originalBalances === undefined && asset.balanceUnits === undefined) {
    return Math.abs(Number(asset.marketAmount) || 0) > 0.01;
  }
  return false;
}

export function filterNormalizedGains(
  rows: NormalizedGainRow[],
  search: string,
  hideZero = false
): NormalizedGainRow[] {
  const q = search.trim().toLowerCase();
  return rows.filter((row) => {
    if (hideZero) {
      const hasUnits = Math.abs(row.balanceUnits) > 1e-6;
      const hasAssetMv = Math.abs(row.assetValues?.marketAmount ?? 0) > 1e-6;
      const hasDefaultMv = Math.abs(row.marketAmount) > 1e-6;
      if (!hasUnits && !hasAssetMv && !hasDefaultMv) return false;
    }
    if (q && !row.account.toLowerCase().includes(q)) return false;
    return true;
  });
}

export type GainSortField =
  | "account"
  | "balanceUnits"
  | "investmentAmount"
  | "marketAmount"
  | "assetReturn"
  | "fxReturn"
  | "incomeReceived"
  | "totalReturn"
  | "ttmYield"
  | "twr"
  | "xirr"
  | "assetXirr"
  | "alpha";

export interface ResolvedGainDisplay {
  currency: string | undefined;
  investmentAmount: number;
  marketAmount: number;
  assetReturn: number;
  fxReturn: number;
  incomeReceived: number;
  totalReturn: number;
  ttmYield: number;
  twr: number;
  xirr: number;
  secondaryXirr: number;
}

export function resolveGainDisplay(
  row: NormalizedGainRow,
  mode: GainCurrencyMode = "default"
): ResolvedGainDisplay {
  if (mode === "asset") {
    const av = row.assetValues;
    return {
      currency: row.assetCurrency || undefined,
      investmentAmount: av ? av.investmentAmount : row.investmentAmount,
      marketAmount: av ? av.marketAmount : row.marketAmount,
      assetReturn: av ? av.assetReturn : row.assetReturn,
      fxReturn: av ? 0 : row.fxReturn,
      incomeReceived: av ? av.incomeReceived : row.incomeReceived,
      totalReturn: av ? av.totalReturn : row.totalReturn,
      ttmYield: av ? av.ttmYield : row.ttmYield,
      twr: av ? av.twr : row.twr,
      xirr: row.assetXirr,
      secondaryXirr: row.xirr
    };
  }
  return {
    currency: undefined,
    investmentAmount: row.investmentAmount,
    marketAmount: row.marketAmount,
    assetReturn: row.assetReturn,
    fxReturn: row.fxReturn,
    incomeReceived: row.incomeReceived,
    totalReturn: row.totalReturn,
    ttmYield: row.ttmYield,
    twr: row.twr,
    xirr: row.xirr,
    secondaryXirr: row.assetXirr
  };
}

export function sortNormalizedGains(
  rows: NormalizedGainRow[],
  field: GainSortField,
  asc: boolean,
  mode: GainCurrencyMode = "default"
): NormalizedGainRow[] {
  const dir = asc ? 1 : -1;
  return [...rows].sort((a, b) => {
    if (field === "account") {
      return a.account.localeCompare(b.account) * dir;
    }
    if (field === "alpha") {
      const av = a.benchmark ? a.benchmark.alpha : Number.NEGATIVE_INFINITY;
      const bv = b.benchmark ? b.benchmark.alpha : Number.NEGATIVE_INFINITY;
      if (av === bv) return 0;
      return (av - bv) * dir;
    }
    if (field === "balanceUnits") {
      return (a.balanceUnits - b.balanceUnits) * dir;
    }
    const da = resolveGainDisplay(a, mode);
    const db = resolveGainDisplay(b, mode);
    if (field === "assetXirr") {
      return (da.secondaryXirr - db.secondaryXirr) * dir;
    }
    return (da[field] - db[field]) * dir;
  });
}
