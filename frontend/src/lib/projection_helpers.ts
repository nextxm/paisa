import dayjs from "dayjs";

export interface LifeGoalConfig {
  name: string;
  icon?: string;
  type?: string;
  target_date: string;
  target_amount: number;
  start_date?: string;
  end_date?: string;
  frequency?: string;
  monthly_allocation?: number;
  inflation_rate?: number | null;
  priority?: number;
  funded_by?: string[];
}

export interface ProjectionPoint {
  date: string;
  balance: number;
}

export interface ProjectionTableRow {
  year: number;
  start: number;
  contribution: number;
  returnAmount: number;
  goalExpenses: number;
  goalNames: string[];
  livingWithdrawn: number;
  end: number;
  expenses: number;
  isFire: boolean;
  isRetired: boolean;
}

export interface MonthlyGoalOutflow {
  amount: number;
  names: string[];
}

export interface ProjectionSimParams {
  currentNetworth: number;
  annualExpenses: number;
  monthlyContribution: number;
  cagrPct: number;
  years: number;
  swr: number;
  inflationRate: number;
  adjustForInflation: boolean;
  fireYear?: number | null;
  outflowsByMonth: Map<number, MonthlyGoalOutflow>;
  startDate?: dayjs.Dayjs;
}

function parseMonthOffset(startMonth: dayjs.Dayjs, raw?: string): number | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!trimmed) return null;
  // Support both YYYY-MM and YYYY-MM-DD
  const normalized = /^\d{4}-\d{2}$/.test(trimmed) ? `${trimmed}-01` : trimmed;
  const parsed = dayjs(normalized);
  if (!parsed.isValid()) return null;
  const goalMonth = parsed.startOf("month");
  return (goalMonth.year() - startMonth.year()) * 12 + (goalMonth.month() - startMonth.month());
}

function adjustGoalAmount(
  amount: number,
  offsetMonths: number,
  goalInflationPct: number,
  globalInflationPct: number,
  adjustForInflation: boolean
): number {
  if (amount <= 0) return 0;
  const yearsFromStart = Math.max(0, offsetMonths) / 12;
  if (adjustForInflation) {
    const ratio = (1 + goalInflationPct / 100) / (1 + globalInflationPct / 100);
    return amount * Math.pow(ratio, yearsFromStart);
  }
  return amount * Math.pow(1 + goalInflationPct / 100, yearsFromStart);
}

/**
 * Expands configured life goals (milestone and recurring) into a map keyed by
 * 1-based projection month index (1 .. years * 12).
 */
export function buildGoalOutflowsByMonth(
  lifeGoals: LifeGoalConfig[],
  years: number,
  globalInflationPct: number,
  adjustForInflation: boolean,
  startDate: dayjs.Dayjs = dayjs()
): Map<number, MonthlyGoalOutflow> {
  const outflows = new Map<number, MonthlyGoalOutflow>();
  const totalMonths = years * 12;
  if (totalMonths <= 0 || lifeGoals.length === 0) return outflows;

  const startMonth = startDate.startOf("month");

  const addOutflow = (offset: number, rawAmount: number, goalInf: number, name: string) => {
    if (offset < 0 || rawAmount <= 0) return;
    const monthIndex = offset === 0 ? 1 : offset;
    if (monthIndex < 1 || monthIndex > totalMonths) return;

    const effective = adjustGoalAmount(
      rawAmount,
      offset,
      goalInf,
      globalInflationPct,
      adjustForInflation
    );
    if (effective <= 0) return;

    const existing = outflows.get(monthIndex);
    if (existing) {
      existing.amount += effective;
      if (name && !existing.names.includes(name)) {
        existing.names.push(name);
      }
    } else {
      outflows.set(monthIndex, {
        amount: effective,
        names: name ? [name] : []
      });
    }
  };

  for (const goal of lifeGoals) {
    const goalInf = goal.inflation_rate != null ? goal.inflation_rate : globalInflationPct;
    const goalType = goal.type || "milestone";

    if (goalType === "milestone") {
      const offset = parseMonthOffset(startMonth, goal.target_date);
      if (offset !== null) {
        addOutflow(offset, Number(goal.target_amount || 0), goalInf, goal.name);
      }
    } else if (goalType === "recurring") {
      const startOffset = parseMonthOffset(startMonth, goal.start_date);
      const endOffset = parseMonthOffset(startMonth, goal.end_date);
      const amount = Number(goal.monthly_allocation || 0);
      if (startOffset === null || endOffset === null || endOffset < startOffset || amount <= 0) {
        continue;
      }
      const step = goal.frequency === "quarterly" ? 3 : goal.frequency === "yearly" ? 12 : 1;
      for (let off = startOffset; off <= endOffset; off += step) {
        addOutflow(off, amount, goalInf, goal.name);
      }
    }
  }

  return outflows;
}

function runMonthlySimulation(params: ProjectionSimParams): {
  points: ProjectionPoint[];
  rows: ProjectionTableRow[];
} {
  const {
    currentNetworth,
    annualExpenses,
    monthlyContribution,
    cagrPct,
    years,
    swr,
    inflationRate,
    adjustForInflation,
    fireYear = null,
    outflowsByMonth
  } = params;
  const now = params.startDate ?? dayjs();
  const monthlyRate = Math.pow(1 + cagrPct / 100, 1 / 12) - 1;

  let curr = currentNetworth;
  const points: ProjectionPoint[] = [];
  const rows: ProjectionTableRow[] = [];

  for (let y = 1; y <= years; y++) {
    const start = curr;
    const yearExpenses = adjustForInflation
      ? annualExpenses
      : annualExpenses * Math.pow(1 + inflationRate / 100, y - 1);
    const monthlyLivingExpense = yearExpenses / 12;
    const rowTarget = swr > 0 ? yearExpenses / (swr / 100) : 0;
    const isWithdrawing = fireYear !== null && y > fireYear;

    let contrib = 0;
    let ret = 0;
    let goalExpenses = 0;
    let livingWithdrawn = 0;
    const goalNames: string[] = [];

    for (let m = 0; m < 12; m++) {
      const monthIndex = (y - 1) * 12 + m + 1;
      const mr = curr * monthlyRate;
      const monthContrib = isWithdrawing ? 0 : monthlyContribution;
      const monthLiving = isWithdrawing ? monthlyLivingExpense : 0;

      const outflow = outflowsByMonth.get(monthIndex);
      const outflowAmt = outflow?.amount ?? 0;
      if (outflow) {
        goalExpenses += outflowAmt;
        for (const n of outflow.names) {
          if (!goalNames.includes(n)) goalNames.push(n);
        }
      }

      ret += mr;
      contrib += monthContrib;
      livingWithdrawn += monthLiving;
      curr += mr + monthContrib - monthLiving - outflowAmt;

      points.push({ date: now.add(monthIndex, "month").format("YYYY-MM-DD"), balance: curr });
    }

    rows.push({
      year: y,
      start,
      contribution: contrib,
      returnAmount: ret,
      goalExpenses,
      goalNames,
      livingWithdrawn,
      end: curr,
      expenses: yearExpenses,
      isFire: rowTarget > 0 && curr >= rowTarget,
      isRetired: isWithdrawing
    });
  }

  return { points, rows };
}

export function buildProjectionSeries(params: ProjectionSimParams): ProjectionPoint[] {
  return runMonthlySimulation(params).points;
}

export function buildProjectionTableRows(params: ProjectionSimParams): ProjectionTableRow[] {
  return runMonthlySimulation(params).rows;
}

export interface AllocatableAsset {
  group: string;
  marketAmount: number;
  balanceUnits?: number;
}

export interface MilestoneProjectionSummary {
  currentValue: number;
  projectedValue: number;
  targetAtDueDate: number;
  monthsRemaining: number;
  currentPct: number;
  projectedPct: number;
  fundedCount: number;
}

/**
 * Computes current funded balance and projected growth value at the milestone's
 * due date from its linked `funded_by` asset accounts and `monthly_allocation`.
 */
export function computeMilestoneProjection(
  goal: LifeGoalConfig,
  assetsByAccount: Map<string, AllocatableAsset>,
  growthPct: number,
  globalInflationPct: number,
  now: dayjs.Dayjs = dayjs()
): MilestoneProjectionSummary {
  const funded = goal.funded_by || [];
  let currentValue = 0;
  for (const acc of funded) {
    currentValue += Number(assetsByAccount.get(acc)?.marketAmount || 0);
  }

  const dueRaw = goal.type === "recurring" ? goal.end_date : goal.target_date;
  const offset = parseMonthOffset(now.startOf("month"), dueRaw);
  const monthsRemaining = offset != null ? Math.max(0, offset) : 0;
  const yearsRemaining = monthsRemaining / 12;

  const infPct =
    goal.inflation_rate != null && String(goal.inflation_rate) !== ""
      ? Number(goal.inflation_rate)
      : globalInflationPct;

  const baseTarget =
    goal.type === "recurring"
      ? Number(goal.monthly_allocation || 0)
      : Number(goal.target_amount || 0);
  const targetAtDueDate =
    baseTarget > 0 ? baseTarget * Math.pow(1 + infPct / 100, yearsRemaining) : 0;

  const monthlyAlloc = goal.type === "recurring" ? 0 : Number(goal.monthly_allocation || 0);
  const monthlyRate = growthPct / 100 / 12;
  let fvContrib = 0;
  if (monthlyAlloc > 0 && monthsRemaining > 0) {
    fvContrib =
      monthlyRate === 0
        ? monthlyAlloc * monthsRemaining
        : monthlyAlloc * ((Math.pow(1 + monthlyRate, monthsRemaining) - 1) / monthlyRate);
  }

  const projectedValue = currentValue * Math.pow(1 + growthPct / 100, yearsRemaining) + fvContrib;

  const currentPct =
    targetAtDueDate > 0 ? Math.min(100, (currentValue / targetAtDueDate) * 100) : 0;
  const projectedPct = targetAtDueDate > 0 ? (projectedValue / targetAtDueDate) * 100 : 0;

  return {
    currentValue,
    projectedValue,
    targetAtDueDate,
    monthsRemaining,
    currentPct,
    projectedPct,
    fundedCount: funded.length
  };
}

/**
 * Mirrors backend `utils.MatchAccount`: supports `regex:...`, `*` globs, and
 * exact or parent-prefix account matching.
 */
export function matchesAccountPattern(account: string, pattern: string): boolean {
  const acc = (account || "").trim();
  const pat = (pattern || "").trim();
  if (!acc || !pat) return false;
  if (pat.startsWith("regex:")) {
    try {
      return new RegExp(pat.slice(6)).test(acc);
    } catch {
      return false;
    }
  }
  if (pat.includes("*")) {
    const escaped = pat.replace(/[.+?^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*");
    try {
      return new RegExp(`^${escaped}$`).test(acc);
    } catch {
      return false;
    }
  }
  return acc === pat || acc.startsWith(`${pat}:`);
}

export const PROJECTION_SETTINGS_STORAGE_KEY = "paisa-projection-settings-v1";

export interface SavedProjectionSettings {
  mode?: "simple" | "montecarlo";
  activeScenario?: "expected" | "conservative" | "optimistic";
  years?: number;
  monthlyContribution?: number;
  monthlyExpenses?: number;
  expectedCagr?: number;
  fireYear?: number;
  swr?: number;
  inflationRate?: number;
  cagrSpread?: number;
  adjustForInflation?: boolean;
  volatility?: number;
}

export function sanitizeProjectionSettings(raw: unknown): SavedProjectionSettings | null {
  if (!raw || typeof raw !== "object") return null;
  const obj = raw as Record<string, unknown>;
  const out: SavedProjectionSettings = {};
  if (obj.mode === "simple" || obj.mode === "montecarlo") out.mode = obj.mode;
  if (
    obj.activeScenario === "expected" ||
    obj.activeScenario === "conservative" ||
    obj.activeScenario === "optimistic"
  ) {
    out.activeScenario = obj.activeScenario;
  }
  const numKeys = [
    "years",
    "monthlyContribution",
    "monthlyExpenses",
    "expectedCagr",
    "fireYear",
    "swr",
    "inflationRate",
    "cagrSpread",
    "volatility"
  ] as const;
  for (const k of numKeys) {
    if (typeof obj[k] === "number" && Number.isFinite(obj[k])) {
      out[k] = obj[k] as number;
    }
  }
  if (typeof obj.adjustForInflation === "boolean") {
    out.adjustForInflation = obj.adjustForInflation;
  }
  return Object.keys(out).length > 0 ? out : null;
}

export function loadSavedProjectionSettings(): SavedProjectionSettings | null {
  if (typeof localStorage === "undefined") return null;
  try {
    const raw = localStorage.getItem(PROJECTION_SETTINGS_STORAGE_KEY);
    if (!raw) return null;
    return sanitizeProjectionSettings(JSON.parse(raw));
  } catch {
    return null;
  }
}

export function saveProjectionSettings(settings: SavedProjectionSettings): void {
  if (typeof localStorage === "undefined") return;
  try {
    localStorage.setItem(PROJECTION_SETTINGS_STORAGE_KEY, JSON.stringify(settings));
  } catch {
    // Ignore storage quota errors
  }
}

export function clearSavedProjectionSettings(): void {
  if (typeof localStorage === "undefined") return;
  try {
    localStorage.removeItem(PROJECTION_SETTINGS_STORAGE_KEY);
  } catch {
    // Ignore storage errors
  }
}
