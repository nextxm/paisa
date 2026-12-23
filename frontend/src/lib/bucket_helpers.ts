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
  b1TargetYears: number;
  b2TargetYears: number;
  refillRule: RefillRule;
  scenario: BucketScenario;
  overrides: Record<string, BucketKey>;
}

const STORAGE_KEY = "paisa:bucket_strategy_settings:v1";

export function loadSavedBucketSettings(): SavedBucketSettings {
  const defaults: SavedBucketSettings = {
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
