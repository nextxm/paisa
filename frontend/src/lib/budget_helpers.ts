import dayjs from "dayjs";

export interface MonthProgress {
  isCurrentMonth: boolean;
  isPastMonth: boolean;
  elapsedPct: number;
  daysElapsed: number;
  totalDays: number;
}

export type BudgetPaceStatus = "on_track" | "watch" | "over";
export type BudgetCadence = "monthly" | "quarterly" | "annual";

export interface BudgetPaceEvaluation {
  spentPct: number;
  barPct: number;
  variancePct: number;
  projectedSpend: number;
  status: BudgetPaceStatus;
  label: string;
}

export function proratedMonthlyAmount(amount: number, cadence?: string): number {
  const amt = Number(amount) || 0;
  if (cadence === "quarterly") return Math.round((amt / 3) * 100) / 100;
  if (cadence === "annual") return Math.round((amt / 12) * 100) / 100;
  return amt;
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
  budget: {
    forecast: number;
    actual: number;
    available: number;
    rollover?: number;
    cadence?: string;
    sinking_fund?: boolean;
  },
  progress: MonthProgress
): BudgetPaceEvaluation {
  const forecast = Number(budget.forecast) || 0;
  const actual = Number(budget.actual) || 0;
  const available = Number(budget.available) || 0;
  const rollover = Math.max(0, Number(budget.rollover) || 0);
  const isSinkingFund = Boolean(budget.sinking_fund);
  const isNonMonthly = budget.cadence === "quarterly" || budget.cadence === "annual";
  const effectiveBudget = isSinkingFund ? forecast + rollover : forecast;

  const spentPct = effectiveBudget > 0 ? (actual / effectiveBudget) * 100 : actual > 0 ? 100 : 0;
  const barPct = Math.min(100, Math.max(0, spentPct));
  const variancePct = spentPct - progress.elapsedPct;
  const projectedSpend =
    !isSinkingFund && !isNonMonthly && progress.isCurrentMonth && progress.daysElapsed > 0
      ? (actual / progress.daysElapsed) * progress.totalDays
      : actual;

  if (available < 0 || (!isSinkingFund && forecast > 0 && actual > forecast)) {
    return {
      spentPct,
      barPct,
      variancePct,
      projectedSpend,
      status: "over",
      label: "Over Budget"
    };
  }

  if (
    !isSinkingFund &&
    !isNonMonthly &&
    progress.isCurrentMonth &&
    forecast > 0 &&
    variancePct > 10
  ) {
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
    label:
      isSinkingFund && actual === 0
        ? "Accruing"
        : progress.isPastMonth
          ? "Under Budget"
          : "On Track"
  };
}

export interface BudgetTreeNode<
  T extends {
    account: string;
    forecast: number;
    actual: number;
    available: number;
    rollover?: number;
  }
> {
  account: string;
  item: T | null;
  synthetic: boolean;
  children: BudgetTreeNode<T>[];
  rolledUpForecast: number;
  rolledUpActual: number;
  rolledUpAvailable: number;
  rolledUpRollover: number;
}

export function buildBudgetTree<
  T extends {
    account: string;
    forecast: number;
    actual: number;
    available: number;
    rollover?: number;
  }
>(items: T[]): BudgetTreeNode<T>[] {
  const byAccount = new Map<string, T>();
  for (const item of items) {
    byAccount.set(item.account, item);
  }

  const nodeMap = new Map<string, BudgetTreeNode<T>>();
  for (const item of items) {
    nodeMap.set(item.account, {
      account: item.account,
      item,
      synthetic: false,
      children: [],
      rolledUpForecast: Number(item.forecast) || 0,
      rolledUpActual: Number(item.actual) || 0,
      rolledUpAvailable: Number(item.available) || 0,
      rolledUpRollover: Number(item.rollover) || 0
    });
  }

  // Group orphan sibling accounts (2+ children sharing an Expenses:<Parent> prefix) under a synthetic parent
  const prefixCounts = new Map<string, number>();
  for (const item of items) {
    const parts = item.account.split(":");
    if (parts.length >= 3) {
      const parent = parts.slice(0, 2).join(":");
      if (!byAccount.has(parent)) {
        prefixCounts.set(parent, (prefixCounts.get(parent) || 0) + 1);
      }
    }
  }
  for (const [parent, count] of prefixCounts.entries()) {
    if (count >= 2 && !nodeMap.has(parent)) {
      nodeMap.set(parent, {
        account: parent,
        item: null,
        synthetic: true,
        children: [],
        rolledUpForecast: 0,
        rolledUpActual: 0,
        rolledUpAvailable: 0,
        rolledUpRollover: 0
      });
    }
  }

  const roots: BudgetTreeNode<T>[] = [];
  const sortedAccounts = Array.from(nodeMap.keys()).sort();

  for (const acc of sortedAccounts) {
    const node = nodeMap.get(acc)!;
    let parentAcc = "";
    const parts = acc.split(":");
    for (let len = parts.length - 1; len >= 1; len--) {
      const candidate = parts.slice(0, len).join(":");
      if (nodeMap.has(candidate)) {
        parentAcc = candidate;
        break;
      }
    }
    if (parentAcc) {
      nodeMap.get(parentAcc)!.children.push(node);
    } else {
      roots.push(node);
    }
  }

  function rollup(node: BudgetTreeNode<T>) {
    let forecast = node.item ? Number(node.item.forecast) || 0 : 0;
    let actual = node.item ? Number(node.item.actual) || 0 : 0;
    let available = node.item ? Number(node.item.available) || 0 : 0;
    let rollover = node.item ? Number(node.item.rollover) || 0 : 0;

    for (const child of node.children) {
      rollup(child);
      forecast += child.rolledUpForecast;
      actual += child.rolledUpActual;
      available += child.rolledUpAvailable;
      rollover += child.rolledUpRollover;
    }

    node.rolledUpForecast = forecast;
    node.rolledUpActual = actual;
    node.rolledUpAvailable = available;
    node.rolledUpRollover = rollover;
  }

  for (const root of roots) {
    rollup(root);
  }

  return roots;
}
