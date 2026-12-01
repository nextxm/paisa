import dayjs from "dayjs";

export interface MonthProgress {
  isCurrentMonth: boolean;
  isPastMonth: boolean;
  elapsedPct: number;
  daysElapsed: number;
  totalDays: number;
}

export type BudgetPaceStatus = "on_track" | "watch" | "over";

export interface BudgetPaceEvaluation {
  spentPct: number;
  barPct: number;
  variancePct: number;
  projectedSpend: number;
  status: BudgetPaceStatus;
  label: string;
}

export function getMonthProgress(selectedMonth: string, now: Date = new Date()): MonthProgress {
  const ref = dayjs(now);
  const currentMonth = ref.format("YYYY-MM");
  const target = dayjs(`${selectedMonth}-01`);
  const totalDays = target.isValid() ? target.daysInMonth() : 30;

  if (selectedMonth === currentMonth) {
    const daysElapsed = Math.max(1, Math.min(totalDays, ref.date()));
    return {
      isCurrentMonth: true,
      isPastMonth: false,
      elapsedPct: (daysElapsed / totalDays) * 100,
      daysElapsed,
      totalDays
    };
  }

  if (selectedMonth < currentMonth) {
    return {
      isCurrentMonth: false,
      isPastMonth: true,
      elapsedPct: 100,
      daysElapsed: totalDays,
      totalDays
    };
  }

  return {
    isCurrentMonth: false,
    isPastMonth: false,
    elapsedPct: 0,
    daysElapsed: 0,
    totalDays
  };
}

export function evaluateBudgetPace(
  budget: { forecast: number; actual: number; available: number },
  progress: MonthProgress
): BudgetPaceEvaluation {
  const forecast = Number(budget.forecast) || 0;
  const actual = Number(budget.actual) || 0;
  const available = Number(budget.available) || 0;

  const spentPct = forecast > 0 ? (actual / forecast) * 100 : actual > 0 ? 100 : 0;
  const barPct = Math.min(100, Math.max(0, spentPct));
  const variancePct = spentPct - progress.elapsedPct;
  const projectedSpend =
    progress.isCurrentMonth && progress.daysElapsed > 0
      ? (actual / progress.daysElapsed) * progress.totalDays
      : actual;

  if (available < 0 || (forecast > 0 && actual > forecast)) {
    return {
      spentPct,
      barPct,
      variancePct,
      projectedSpend,
      status: "over",
      label: "Over Budget"
    };
  }

  if (progress.isCurrentMonth && forecast > 0 && variancePct > 10) {
    return {
      spentPct,
      barPct,
      variancePct,
      projectedSpend,
      status: "watch",
      label: "Ahead of Pace"
    };
  }

  return {
    spentPct,
    barPct,
    variancePct,
    projectedSpend,
    status: "on_track",
    label: progress.isPastMonth ? "Under Budget" : "On Track"
  };
}
