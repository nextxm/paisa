import dayjs from "dayjs";

export interface LifeGoalConfig {
  name: string;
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
  end: number;
  expenses: number;
  isFire: boolean;
}

export interface MonthlyGoalOutflow {
  amount: number;
  names: string[];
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

export function buildProjectionSeries(params: {
  currentNetworth: number;
  monthlyContribution: number;
  cagrPct: number;
  years: number;
  outflowsByMonth: Map<number, MonthlyGoalOutflow>;
  startDate?: dayjs.Dayjs;
}): ProjectionPoint[] {
  const { currentNetworth, monthlyContribution, cagrPct, years, outflowsByMonth } = params;
  const now = params.startDate ?? dayjs();
  const monthlyRate = Math.pow(1 + cagrPct / 100, 1 / 12) - 1;
  let curr = currentNetworth;
  const pts: ProjectionPoint[] = [];

  for (let m = 1; m <= years * 12; m++) {
    const outflow = outflowsByMonth.get(m)?.amount ?? 0;
    curr = curr * (1 + monthlyRate) + monthlyContribution - outflow;
    pts.push({ date: now.add(m, "month").format("YYYY-MM-DD"), balance: curr });
  }
  return pts;
}

export function buildProjectionTableRows(params: {
  currentNetworth: number;
  annualExpenses: number;
  monthlyContribution: number;
  cagrPct: number;
  years: number;
  swr: number;
  inflationRate: number;
  adjustForInflation: boolean;
  outflowsByMonth: Map<number, MonthlyGoalOutflow>;
}): ProjectionTableRow[] {
  const {
    currentNetworth,
    annualExpenses,
    monthlyContribution,
    cagrPct,
    years,
    swr,
    inflationRate,
    adjustForInflation,
    outflowsByMonth
  } = params;

  const monthlyRate = Math.pow(1 + cagrPct / 100, 1 / 12) - 1;
  let curr = currentNetworth;
  const rows: ProjectionTableRow[] = [];

  for (let y = 1; y <= years; y++) {
    const start = curr;
    let ret = 0;
    let goalExpenses = 0;
    const goalNames: string[] = [];

    for (let m = 0; m < 12; m++) {
      const monthIndex = (y - 1) * 12 + m + 1;
      const mr = curr * monthlyRate;
      const outflow = outflowsByMonth.get(monthIndex);
      const outflowAmt = outflow?.amount ?? 0;
      if (outflow) {
        goalExpenses += outflowAmt;
        for (const n of outflow.names) {
          if (!goalNames.includes(n)) goalNames.push(n);
        }
      }
      ret += mr;
      curr += mr + monthlyContribution - outflowAmt;
    }

    const exp = adjustForInflation
      ? annualExpenses
      : annualExpenses * Math.pow(1 + inflationRate / 100, y - 1);
    const rowTarget = swr > 0 ? exp / (swr / 100) : 0;

    rows.push({
      year: y,
      start,
      contribution: monthlyContribution * 12,
      returnAmount: ret,
      goalExpenses,
      goalNames,
      end: curr,
      expenses: exp,
      isFire: rowTarget > 0 && curr >= rowTarget
    });
  }

  return rows;
}
