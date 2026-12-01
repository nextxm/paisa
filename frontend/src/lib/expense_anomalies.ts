import dayjs from "dayjs";
import type { Posting } from "./api";

export interface CategoryAnomaly {
  category: string;
  current: number;
  trailingAvg: number;
  pctAboveAvg: number;
  zScore: number;
  isAnomaly: boolean;
}

function categoryKey(account: string, groupDepth: 1 | 2): string {
  const parts = account.split(":");
  return groupDepth === 1 ? parts.slice(0, 2).join(":") : parts.slice(0, 3).join(":");
}

export function detectCategoryAnomalies(
  monthWiseExpenses: Record<string, Posting[]>,
  selectedMonth: string,
  groupDepth: 1 | 2 = 1
): Map<string, CategoryAnomaly> {
  const result = new Map<string, CategoryAnomaly>();
  const ref = dayjs(`${selectedMonth}-01`);
  if (!ref.isValid()) return result;

  const priorMonths: string[] = [];
  for (let i = 1; i <= 6; i++) {
    priorMonths.push(ref.subtract(i, "month").format("YYYY-MM"));
  }

  const currentTotals = new Map<string, number>();
  for (const p of monthWiseExpenses[selectedMonth] || []) {
    const key = categoryKey(p.account || "Expenses:Other", groupDepth);
    currentTotals.set(key, (currentTotals.get(key) || 0) + (p.amount || 0));
  }

  const historyByCategory = new Map<string, number[]>();
  for (const month of priorMonths) {
    const monthTotals = new Map<string, number>();
    for (const p of monthWiseExpenses[month] || []) {
      const key = categoryKey(p.account || "Expenses:Other", groupDepth);
      monthTotals.set(key, (monthTotals.get(key) || 0) + (p.amount || 0));
    }
    for (const [cat, total] of monthTotals.entries()) {
      if (total <= 0) continue;
      const list = historyByCategory.get(cat) || [];
      list.push(total);
      historyByCategory.set(cat, list);
    }
  }

  for (const [cat, current] of currentTotals.entries()) {
    const history = historyByCategory.get(cat);
    if (!history || history.length < 2 || current <= 0) continue;

    const mean = history.reduce((s, v) => s + v, 0) / history.length;
    if (mean <= 0) continue;

    const variance = history.reduce((s, v) => s + (v - mean) ** 2, 0) / history.length;
    const stdDev = Math.sqrt(variance);
    const zScore = stdDev > 0 ? (current - mean) / stdDev : 0;
    const pctAboveAvg = ((current - mean) / mean) * 100;

    const isAnomaly =
      current >= mean * 1.4 && (stdDev === 0 ? current >= mean * 1.5 : zScore >= 1.5);

    result.set(cat, {
      category: cat,
      current,
      trailingAvg: mean,
      pctAboveAvg,
      zScore,
      isAnomaly
    });
  }

  return result;
}
