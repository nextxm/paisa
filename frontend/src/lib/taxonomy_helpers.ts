export interface TaxonomyAssignmentConfig {
  account?: string;
  commodity?: string;
  weight: number;
}

export interface TaxonomyCategoryConfig {
  id: string;
  name: string;
  color?: string;
  target?: number | null;
  children?: TaxonomyCategoryConfig[];
  assignments?: TaxonomyAssignmentConfig[];
}

export interface TaxonomyConfig {
  id: string;
  name: string;
  description?: string;
  template_key?: string;
  categories?: TaxonomyCategoryConfig[];
}

export interface TaxonomyTemplateMeta {
  key: string;
  name: string;
  description: string;
}

export interface TaxonomyAssignedHolding {
  account: string;
  commodity: string;
  cost_amount?: string | number;
  market_amount: string | number;
  weight_pct: number;
  allocated_cost_amount?: string | number;
  allocated_amount: string | number;
}

export interface TaxonomyUnclassifiedItem {
  account: string;
  commodity: string;
  market_amount: string | number;
  assigned_pct: number;
  unassigned_pct: number;
  unassigned_amount: string | number;
}

export interface TaxonomyWarning {
  kind: string;
  message: string;
  account?: string;
  commodity?: string;
  category_id?: string;
  total_pct?: number;
}

export interface EvaluatedCategory {
  id: string;
  name: string;
  color: string;
  target_pct?: number | null;
  effective_target_pct: number;
  direct_amount: string | number;
  total_amount: string | number;
  direct_cost_amount?: string | number;
  total_cost_amount?: string | number;
  gain_amount?: string | number;
  return_pct?: number | null;
  actual_pct_total: number;
  actual_pct_parent: number;
  drift_pct: number;
  assigned_holdings?: TaxonomyAssignedHolding[];
  children?: EvaluatedCategory[];
}

export interface TaxonomyTimelinePoint {
  date: string;
  categories: Record<string, string | number>;
  unclassified: string | number;
}

export interface TaxonomyEvaluation {
  taxonomy_id: string;
  taxonomy_name: string;
  as_of_date: string;
  total_portfolio: string | number;
  classified_amount: string | number;
  unclassified_amount: string | number;
  categories: EvaluatedCategory[];
  unclassified: TaxonomyUnclassifiedItem[];
  warnings: TaxonomyWarning[];
  timeline: TaxonomyTimelinePoint[];
}

export interface FlatCategoryOption {
  id: string;
  name: string;
  color: string;
  depth: number;
  isLeaf: boolean;
}

export function toNum(val: string | number | null | undefined): number {
  if (typeof val === "number") return Number.isFinite(val) ? val : 0;
  if (typeof val === "string" && val.trim() !== "") {
    const parsed = Number(val);
    return Number.isFinite(parsed) ? parsed : 0;
  }
  return 0;
}

export function flattenCategoryOptions(
  cats: Array<TaxonomyCategoryConfig | EvaluatedCategory> | undefined,
  depth = 0
): FlatCategoryOption[] {
  if (!cats || cats.length === 0) return [];
  const out: FlatCategoryOption[] = [];
  for (const c of cats) {
    const children = c.children ?? [];
    out.push({
      id: c.id,
      name: c.name,
      color: c.color || "#64748b",
      depth,
      isLeaf: children.length === 0
    });
    if (children.length > 0) {
      out.push(...flattenCategoryOptions(children, depth + 1));
    }
  }
  return out;
}

export function collectLeafCategories(cats: EvaluatedCategory[] | undefined): EvaluatedCategory[] {
  if (!cats || cats.length === 0) return [];
  const out: EvaluatedCategory[] = [];
  for (const c of cats) {
    if (c.children && c.children.length > 0) {
      out.push(...collectLeafCategories(c.children));
    } else {
      out.push(c);
    }
  }
  return out;
}

export function validateSplitWeights(splits: Record<string, number>): {
  total: number;
  status: "exact" | "partial" | "over" | "empty";
  valid: boolean;
} {
  let total = 0;
  for (const v of Object.values(splits)) {
    if (Number.isFinite(v) && v > 0) {
      total += v;
    }
  }
  const rounded = Math.round(total * 100) / 100;
  if (rounded === 0) {
    return { total: 0, status: "empty", valid: true };
  }
  if (rounded > 100.01) {
    return { total: rounded, status: "over", valid: false };
  }
  if (Math.abs(rounded - 100) <= 0.01) {
    return { total: 100, status: "exact", valid: true };
  }
  return { total: rounded, status: "partial", valid: true };
}

export function formatDriftBadge(driftPct: number): {
  label: string;
  tone: "success" | "warning" | "info";
} {
  const sign = driftPct > 0 ? "+" : "";
  const label = `${sign}${driftPct.toFixed(1)}%`;
  if (Math.abs(driftPct) <= 2.0) {
    return { label, tone: "success" };
  }
  if (driftPct > 2.0) {
    return { label, tone: "warning" };
  }
  return { label, tone: "info" };
}

export function filterUnclassifiedItems(
  items: TaxonomyUnclassifiedItem[],
  searchQuery: string
): TaxonomyUnclassifiedItem[] {
  const q = searchQuery.trim().toLowerCase();
  if (!q) return items;
  return items.filter(
    (item) => item.account.toLowerCase().includes(q) || item.commodity.toLowerCase().includes(q)
  );
}

export function slugifyCategoryId(name: string): string {
  return name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "");
}

export interface PerformanceTileStyle {
  bg: string;
  border: string;
  textClass: string;
  label: string;
}

export function getPerformanceTileStyle(
  returnPct: number | null | undefined
): PerformanceTileStyle {
  if (returnPct == null || !Number.isFinite(returnPct)) {
    return {
      bg: "rgba(148, 163, 184, 0.14)",
      border: "#94a3b8",
      textClass: "text-[var(--muted)]",
      label: "—"
    };
  }
  const intensity = Math.min(1, Math.abs(returnPct) / 30);
  const alpha = (0.14 + intensity * 0.28).toFixed(2);
  if (returnPct > 0.005) {
    return {
      bg: `rgba(16, 185, 129, ${alpha})`,
      border: "#10b981",
      textClass: "text-emerald-600 dark:text-emerald-400",
      label: `+${returnPct.toFixed(1)}%`
    };
  }
  if (returnPct < -0.005) {
    return {
      bg: `rgba(239, 68, 68, ${alpha})`,
      border: "#ef4444",
      textClass: "text-rose-600 dark:text-rose-400",
      label: `${returnPct.toFixed(1)}%`
    };
  }
  return {
    bg: "rgba(148, 163, 184, 0.14)",
    border: "#94a3b8",
    textClass: "text-[var(--muted)]",
    label: "0.0%"
  };
}
