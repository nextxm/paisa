export type BucketKey = "b1" | "b2" | "b3" | "exclude";
export type RefillRule = "opportunistic" | "annual" | "threshold";
export type BucketScenario = "normal" | "crash" | "inflation";

export interface BucketHolding {
  id: string;
  account: string;
  commodity: string;
  value: number;
  auto_bucket: BucketKey;
  bucket: BucketKey;
  hint: string;
}

export interface BucketAccountGroup {
  account: string;
  totalValue: number;
  uniformBucket: BucketKey | "mixed";
  items: BucketHolding[];
}

export interface SavedBucketSettings {
  annualExpenses?: number;
  inflationRate?: number;
  b1TargetYears: number;
  b2TargetYears: number;
  refillRule: RefillRule;
  scenario: BucketScenario;
  overrides: Record<string, BucketKey>;
}

const STORAGE_KEY = "paisa:bucket_strategy_settings:v1";

export function loadSavedBucketSettings(): SavedBucketSettings {
  const defaults: SavedBucketSettings = {
    inflationRate: 6.0,
    b1TargetYears: 2.0,
    b2TargetYears: 5.0,
    refillRule: "opportunistic",
    scenario: "normal",
    overrides: {}
  };
  if (typeof window === "undefined") return defaults;
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return defaults;
    const parsed = JSON.parse(raw) as Partial<SavedBucketSettings>;
    return {
      ...defaults,
      ...parsed,
      inflationRate:
        typeof parsed.inflationRate === "number" && parsed.inflationRate > 0
          ? parsed.inflationRate
          : defaults.inflationRate,
      overrides: parsed.overrides && typeof parsed.overrides === "object" ? parsed.overrides : {}
    };
  } catch {
    return defaults;
  }
}

export function saveBucketSettings(settings: SavedBucketSettings): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
  } catch {
    // Ignore storage quota errors
  }
}

export function clearSavedBucketSettings(): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Ignore storage errors
  }
}

export function groupHoldingsByAccount(
  holdings: BucketHolding[],
  searchQuery = "",
  filter: "all" | "custom" | BucketKey = "all"
): BucketAccountGroup[] {
  const q = searchQuery.trim().toLowerCase();
  const byAccount = new Map<string, BucketHolding[]>();

  for (const h of holdings) {
    const matchesSearch =
      !q ||
      h.account.toLowerCase().includes(q) ||
      h.commodity.toLowerCase().includes(q) ||
      h.hint.toLowerCase().includes(q);
    const matchesFilter =
      filter === "all" ||
      (filter === "custom" && h.bucket !== h.auto_bucket) ||
      h.bucket === filter;
    if (!matchesSearch || !matchesFilter) continue;

    const list = byAccount.get(h.account) ?? [];
    list.push(h);
    byAccount.set(h.account, list);
  }

  const groups: BucketAccountGroup[] = [];
  for (const [account, items] of byAccount.entries()) {
    const totalValue = items.reduce((s, i) => s + (i.value || 0), 0);
    const distinct = new Set(items.map((i) => i.bucket));
    const uniformBucket = distinct.size === 1 ? items[0].bucket : "mixed";
    groups.push({ account, totalValue, uniformBucket, items });
  }
  groups.sort((a, b) => b.totalValue - a.totalValue);
  return groups;
}

export interface YearRow {
  year: number;
  market_regime: string;
  equity_return_pct: number;
  expense: number;
  b1_end: number;
  b2_end: number;
  b3_end: number;
  total_end: number;
  refill_action: string;
  shortfall: number;
}

export interface SetupTransfer {
  from: BucketKey;
  to: BucketKey;
  amount: number;
}

export interface BucketSimulationResult {
  total_corpus: number;
  annual_expenses: number;
  inflation_rate: number;
  crash_buffer_years: number;
  target_buffer_years: number;
  survived_years: number;
  end_corpus: number;
  b1_current: number;
  b2_current: number;
  b3_current: number;
  b1_target: number;
  b2_target: number;
  b3_target: number;
  setup_transfers?: SetupTransfer[];
  schedule: YearRow[];
}

export interface LocalSimulationParams {
  annualExpenses: number;
  inflationRate: number;
  horizonYears?: number;
  b1TargetYears: number;
  b2TargetYears: number;
  b1Return?: number;
  b2Return?: number;
  b3Return?: number;
  refillRule: RefillRule;
  scenario: BucketScenario;
  overrides: Record<string, BucketKey>;
  defaultCurrency?: string;
}

const VALID_BUCKETS = new Set<string>(["b1", "b2", "b3", "exclude"]);

function isValidBucket(value: unknown): value is BucketKey {
  return typeof value === "string" && VALID_BUCKETS.has(value);
}

function round2(v: number): number {
  return Math.round(v * 100) / 100;
}

export function formatCompactBucketMoney(
  amount: number,
  currency = "INR",
  locale?: string,
  obscure = false
): string {
  if (obscure) return "••••";
  const curr = (currency || "INR").trim().toUpperCase();
  const abs = Math.abs(amount || 0);
  const sign = amount < 0 ? "-" : "";
  if (curr === "INR") {
    if (abs >= 1e7) return `${sign}₹${(abs / 1e7).toFixed(abs >= 1e8 ? 0 : 1)}Cr`;
    if (abs >= 1e5) return `${sign}₹${(abs / 1e5).toFixed(abs >= 1e6 ? 0 : 1)}L`;
    if (abs >= 1e3) return `${sign}₹${(abs / 1e3).toFixed(0)}K`;
    return `${sign}₹${Math.round(abs)}`;
  }
  try {
    return new Intl.NumberFormat(locale || "en-US", {
      style: "currency",
      currency: curr,
      notation: "compact",
      maximumFractionDigits: 1
    }).format(amount || 0);
  } catch {
    return `${sign}${Math.round(abs).toLocaleString()} ${curr}`;
  }
}

function defaultAnnualExpenses(defaultCurrency?: string): number {
  const curr = (defaultCurrency || "INR").trim().toUpperCase();
  return curr === "" || curr === "INR" ? 1200000 : 60000;
}

export function applyHoldingOverrides(
  holdings: BucketHolding[],
  overrides: Record<string, BucketKey>
): BucketHolding[] {
  return holdings.map((h) => {
    const byId = overrides?.[h.id];
    if (isValidBucket(byId)) return { ...h, bucket: byId };
    const byAcc = overrides?.[h.account];
    if (isValidBucket(byAcc)) return { ...h, bucket: byAcc };
    return { ...h, bucket: isValidBucket(h.auto_bucket) ? h.auto_bucket : "b3" };
  });
}

function computeSetupTransfers(
  b1Init: number,
  b2Init: number,
  b3Init: number,
  b1Target: number,
  b2Target: number
): SetupTransfer[] {
  let curB1 = b1Init;
  let curB2 = b2Init;
  let curB3 = b3Init;
  const transfers: SetupTransfer[] = [];
  const addTransfer = (from: BucketKey, to: BucketKey, amt: number) => {
    if (amt > 1) {
      transfers.push({ from, to, amount: round2(amt) });
    }
  };

  if (curB1 < b1Target) {
    let need = b1Target - curB1;
    const fromB2 = Math.min(curB2, need);
    if (fromB2 > 1) {
      curB2 -= fromB2;
      curB1 += fromB2;
      need -= fromB2;
      addTransfer("b2", "b1", fromB2);
    }
    if (need > 1 && curB3 > 0) {
      const fromB3 = Math.min(curB3, need);
      if (fromB3 > 1) {
        curB3 -= fromB3;
        curB1 += fromB3;
        addTransfer("b3", "b1", fromB3);
      }
    }
  }

  if (curB2 < b2Target) {
    let need = b2Target - curB2;
    const b1Surplus = Math.max(0, curB1 - b1Target);
    if (b1Surplus > 1) {
      const fromB1 = Math.min(b1Surplus, need);
      if (fromB1 > 1) {
        curB1 -= fromB1;
        curB2 += fromB1;
        need -= fromB1;
        addTransfer("b1", "b2", fromB1);
      }
    }
    if (need > 1 && curB3 > 0) {
      const fromB3 = Math.min(curB3, need);
      if (fromB3 > 1) {
        curB3 -= fromB3;
        curB2 += fromB3;
        addTransfer("b3", "b2", fromB3);
      }
    }
  }

  return transfers;
}

export function simulateBucketsLocal(
  holdings: BucketHolding[],
  params: LocalSimulationParams
): { holdings: BucketHolding[]; simulation: BucketSimulationResult } {
  const resolved = applyHoldingOverrides(holdings, params.overrides);

  let b1Init = 0;
  let b2Init = 0;
  let b3Init = 0;
  for (const h of resolved) {
    if (h.bucket === "b1") b1Init += h.value || 0;
    else if (h.bucket === "b2") b2Init += h.value || 0;
    else if (h.bucket === "b3") b3Init += h.value || 0;
  }
  const totalCorpus = b1Init + b2Init + b3Init;

  const annualExp0 =
    params.annualExpenses > 0
      ? params.annualExpenses
      : defaultAnnualExpenses(params.defaultCurrency);
  const rawHorizon = params.horizonYears ?? 30;
  const horizonYears = rawHorizon <= 0 ? 30 : Math.min(60, Math.round(rawHorizon));
  const b1TargetYears = params.b1TargetYears > 0 ? params.b1TargetYears : 2.0;
  const b2TargetYears = params.b2TargetYears > 0 ? params.b2TargetYears : 5.0;

  let inflationPct = params.inflationRate > 0 ? params.inflationRate : 6.0;
  const scenario: BucketScenario =
    params.scenario === "crash" || params.scenario === "inflation" ? params.scenario : "normal";
  const refillRule: RefillRule =
    params.refillRule === "annual" || params.refillRule === "threshold"
      ? params.refillRule
      : "opportunistic";
  if (scenario === "inflation" && inflationPct < 8.5) {
    inflationPct = 8.5;
  }

  const b1Ret = (params.b1Return ?? 4.0) / 100;
  const b2Ret = (params.b2Return ?? 7.0) / 100;
  const b3BaseRet = (params.b3Return ?? 11.5) / 100;
  const inflation = inflationPct / 100;

  const b1Target = annualExp0 * b1TargetYears;
  const b2Target = annualExp0 * b2TargetYears;
  const b3Target = Math.max(0, totalCorpus - b1Target - b2Target);
  const transfers = computeSetupTransfers(b1Init, b2Init, b3Init, b1Target, b2Target);

  let b1 = b1Init;
  let b2 = b2Init;
  let b3 = b3Init;
  const schedule: YearRow[] = [];
  let survivedYears = 0;
  let depleted = false;

  for (let yr = 1; yr <= horizonYears; yr++) {
    const exp = annualExp0 * Math.pow(1 + inflation, yr - 1);
    let eqRet = b3BaseRet;
    let regime = `Normal (${eqRet >= 0 ? "+" : ""}${(eqRet * 100).toFixed(1)}%)`;

    if (scenario === "crash") {
      if (yr === 1) {
        eqRet = -0.25;
        regime = "Crash (-25.0%)";
      } else if (yr === 2) {
        eqRet = -0.1;
        regime = "Bear (-10.0%)";
      } else if (yr === 3) {
        eqRet = 0.18;
        regime = "Rebound (+18.0%)";
      }
    }

    b1 *= 1 + b1Ret;
    b2 *= 1 + b2Ret;
    b3 *= 1 + eqRet;

    let rem = exp;
    const fromB1 = Math.min(b1, rem);
    b1 -= fromB1;
    rem -= fromB1;
    if (rem > 0) {
      const fromB2 = Math.min(b2, rem);
      b2 -= fromB2;
      rem -= fromB2;
    }
    let fromB3 = 0;
    if (rem > 0) {
      fromB3 = Math.min(b3, rem);
      b3 -= fromB3;
      rem -= fromB3;
    }
    if (!depleted) {
      if (rem <= 1) {
        survivedYears = yr;
      } else {
        depleted = true;
      }
    }

    const actions: string[] = [];
    const b1TargetYr = exp * b1TargetYears;
    const b2TargetYr = exp * b2TargetYears;

    const shouldRefillB1 = refillRule === "threshold" ? b1 < exp : b1 < b1TargetYr;
    if (shouldRefillB1 && b2 > 0) {
      const xfer = Math.min(b2, b1TargetYr - b1);
      if (xfer > 1) {
        b2 -= xfer;
        b1 += xfer;
        actions.push("B2→B1");
      }
    }

    const allowB3Sell = refillRule === "annual" ? true : eqRet >= 0.08;
    if (allowB3Sell && b2 < b2TargetYr && b3 > 0) {
      const xfer2 = Math.min(b3, b2TargetYr - b2);
      if (xfer2 > 1) {
        b3 -= xfer2;
        b2 += xfer2;
        actions.push("B3→B2");
      }
    } else if (eqRet < 0 && b3 > 0 && fromB3 <= 1) {
      actions.push("B3 Protected");
    }
    if (fromB3 > 1) {
      actions.push("B3 Drawdown");
    }

    const action = actions.length > 0 ? actions.join(", ") : "Hold";

    schedule.push({
      year: yr,
      market_regime: regime,
      equity_return_pct: round2(eqRet * 100),
      expense: round2(exp),
      b1_end: round2(b1),
      b2_end: round2(b2),
      b3_end: round2(b3),
      total_end: round2(b1 + b2 + b3),
      refill_action: action,
      shortfall: round2(rem)
    });
  }

  return {
    holdings: resolved,
    simulation: {
      total_corpus: round2(totalCorpus),
      annual_expenses: round2(annualExp0),
      inflation_rate: round2(inflationPct),
      crash_buffer_years: round2((b1Init + b2Init) / annualExp0),
      target_buffer_years: round2(b1TargetYears + b2TargetYears),
      survived_years: survivedYears,
      end_corpus: schedule.length > 0 ? schedule[schedule.length - 1].total_end : 0,
      b1_current: round2(b1Init),
      b2_current: round2(b2Init),
      b3_current: round2(b3Init),
      b1_target: round2(b1Target),
      b2_target: round2(b2Target),
      b3_target: round2(b3Target),
      setup_transfers: transfers,
      schedule
    }
  };
}
