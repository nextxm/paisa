export interface RawRebalanceItem {
  name?: string;
  account?: string;
  target?: number | string;
  current?: number | string;
  market_amount?: number | string;
  target_amount?: number | string;
  action?: string;
  amount?: number | string;
  new_percent?: number | string;
  estimated_tax?: number | string;
  tax_drag_pct?: number | string;
  tax_note?: string;
}

export interface RawRebalancePlan {
  mode?: string;
  cash_amount?: number | string;
  total_before?: number | string;
  total_after?: number | string;
  total_estimated_tax?: number | string;
  items?: RawRebalanceItem[];
  suggestions?: RawRebalanceItem[];
  allocations?: RawRebalanceItem[];
}

export type RebalanceAction = "BUY" | "SELL" | "HOLD";

export interface NormalizedRebalanceItem {
  name: string;
  target: number;
  current: number;
  marketAmount: number;
  targetAmount: number;
  action: RebalanceAction;
  amount: number;
  newPercent: number;
  estimatedTax: number;
  taxDragPct: number;
  taxNote: string;
}

export interface NormalizedRebalancePlan {
  mode: string;
  cashAmount: number;
  totalBefore: number;
  totalAfter: number;
  totalEstimatedTax: number;
  items: NormalizedRebalanceItem[];
}

function toNumber(value: number | string | undefined | null): number {
  if (typeof value === "number") {
    return Number.isFinite(value) ? value : 0;
  }
  if (typeof value === "string" && value.trim() !== "") {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : 0;
  }
  return 0;
}

function normalizeAction(action: string | undefined, amount: number): RebalanceAction {
  const upper = (action || "").trim().toUpperCase();
  if (upper === "BUY" || upper === "SELL" || upper === "HOLD") {
    return upper;
  }
  return amount > 0 ? "BUY" : "HOLD";
}

/**
 * Normalizes a `/api/allocation/rebalance` response into numeric fields for table display.
 */
export function normalizeRebalancePlan(
  raw: RawRebalancePlan | null | undefined
): NormalizedRebalancePlan | null {
  if (!raw) {
    return null;
  }

  const rawItems = raw.items ?? raw.suggestions ?? raw.allocations ?? [];
  const items: NormalizedRebalanceItem[] = rawItems.map((item) => {
    const amount = Math.abs(toNumber(item.amount));
    return {
      name: item.name || item.account || "Asset",
      target: toNumber(item.target),
      current: toNumber(item.current),
      marketAmount: toNumber(item.market_amount),
      targetAmount: toNumber(item.target_amount),
      action: normalizeAction(item.action, amount),
      amount,
      newPercent: toNumber(item.new_percent),
      estimatedTax: toNumber(item.estimated_tax),
      taxDragPct: toNumber(item.tax_drag_pct),
      taxNote: item.tax_note || ""
    };
  });

  return {
    mode: raw.mode || (toNumber(raw.cash_amount) > 0 ? "cash_injection" : "full_rebalance"),
    cashAmount: toNumber(raw.cash_amount),
    totalBefore: toNumber(raw.total_before),
    totalAfter: toNumber(raw.total_after),
    totalEstimatedTax: toNumber(raw.total_estimated_tax),
    items
  };
}

export function formatRebalanceMode(mode: string): string {
  if (mode === "cash_injection") {
    return "Cash Injection";
  }
  if (mode === "full_rebalance") {
    return "Full Rebalance";
  }
  return mode.replaceAll("_", " ");
}
