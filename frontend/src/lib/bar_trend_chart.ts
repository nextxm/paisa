import dayjs from "dayjs";
import type { Posting } from "./api";

export interface MonthlyBarPoint {
  date: string;
  income: number;
  expenses: number;
  investment: number;
  liabilities?: number;
  balance: number;
}

export interface BarTrendLabels {
  income?: string;
  expenses?: string;
  investment?: string;
  liabilities?: string;
}

export interface BarTrendVisibility {
  hasIncome: boolean;
  hasExpenses: boolean;
  hasInvestment: boolean;
  hasLiabilities: boolean;
}

export interface BarTrendTooltipEntry {
  key: "income" | "expenses" | "investment" | "liabilities";
  label: string;
  value: number;
  colorClass: string;
}

export interface TimelineBucket {
  date?: string;
  start_date?: string;
  end_date?: string;
  postings?: Posting[];
}

export function getBarTrendSeriesVisibility(data: MonthlyBarPoint[]): BarTrendVisibility {
  return {
    hasIncome: data.some((d) => Math.abs(d.income || 0) > 0.01),
    hasExpenses: data.some((d) => Math.abs(d.expenses || 0) > 0.01),
    hasInvestment: data.some((d) => Math.abs(d.investment || 0) > 0.01),
    hasLiabilities: data.some((d) => Math.abs(d.liabilities || 0) > 0.01)
  };
}

export function getBarTrendTooltipEntries(
  item: MonthlyBarPoint,
  visibility: BarTrendVisibility,
  labels: BarTrendLabels = {}
): BarTrendTooltipEntry[] {
  const entries: BarTrendTooltipEntry[] = [];
  if (visibility.hasIncome) {
    entries.push({
      key: "income",
      label: labels.income ?? "Income",
      value: item.income,
      colorClass: "text-[var(--gain)]"
    });
  }
  if (visibility.hasExpenses) {
    entries.push({
      key: "expenses",
      label: labels.expenses ?? "Expenses",
      value: item.expenses,
      colorClass: "text-[var(--loss)]"
    });
  }
  if (visibility.hasInvestment) {
    entries.push({
      key: "investment",
      label: labels.investment ?? "Investments",
      value: item.investment,
      colorClass: "text-[var(--accent)]"
    });
  }
  if (visibility.hasLiabilities && item.liabilities) {
    entries.push({
      key: "liabilities",
      label: labels.liabilities ?? "Liabilities",
      value: item.liabilities,
      colorClass: "text-[var(--warning)]"
    });
  }
  return entries;
}

function monthKey(dateStr: string): string {
  const parsed = dayjs(dateStr);
  return parsed.isValid() ? parsed.format("YYYY-MM") : dateStr.slice(0, 7);
}

/**
 * Builds monthly bar points for the Monthly Income Timeline chart.
 * Income postings are negative in ledger, while tax postings in tax_timeline
 * are grouped into yearly buckets on the backend and must be aggregated by
 * each posting's month.
 */
export function buildMonthlyIncomeBarPoints(
  incomeTimeline: Array<{ date: string; postings?: Posting[] }>,
  taxTimeline: TimelineBucket[]
): MonthlyBarPoint[] {
  const taxByMonth = new Map<string, number>();
  for (const bucket of taxTimeline) {
    for (const p of bucket.postings || []) {
      const key = monthKey(p.date || bucket.date || bucket.start_date || "");
      if (!key) continue;
      taxByMonth.set(key, (taxByMonth.get(key) || 0) + (p.amount || 0));
    }
  }

  return incomeTimeline.map((row) => {
    const inc = (row.postings || []).reduce((s, p) => s - (p.amount || 0), 0);
    const tax = taxByMonth.get(monthKey(row.date)) || 0;
    return {
      date: row.date,
      income: Math.max(0, inc),
      expenses: Math.max(0, tax),
      investment: 0,
      balance: 0
    };
  });
}
