import { describe, expect, test } from "bun:test";
import {
  buildMonthlyIncomeBarPoints,
  getBarTrendSeriesVisibility,
  getBarTrendTooltipEntries,
  type MonthlyBarPoint
} from "./bar_trend_chart";

describe("bar_trend_chart", () => {
  test("hides inactive series (expenses/investments = 0) from tooltip entries", () => {
    const data: MonthlyBarPoint[] = [
      { date: "2026-01-01", income: 100000, expenses: 0, investment: 0, balance: 0 },
      { date: "2026-02-01", income: 120000, expenses: 0, investment: 0, balance: 0 }
    ];

    const visibility = getBarTrendSeriesVisibility(data);
    expect(visibility).toEqual({
      hasIncome: true,
      hasExpenses: false,
      hasInvestment: false,
      hasLiabilities: false
    });

    const entries = getBarTrendTooltipEntries(data[0], visibility, {
      income: "Gross Income",
      expenses: "Tax"
    });
    expect(entries).toEqual([
      {
        key: "income",
        label: "Gross Income",
        value: 100000,
        colorClass: "text-[var(--gain)]"
      }
    ]);
  });

  test("uses custom labels when tax series is active and still omits investments", () => {
    const data: MonthlyBarPoint[] = [
      { date: "2026-01-01", income: 100000, expenses: 15000, investment: 0, balance: 0 },
      { date: "2026-02-01", income: 100000, expenses: 0, investment: 0, balance: 0 }
    ];

    const visibility = getBarTrendSeriesVisibility(data);
    expect(visibility.hasExpenses).toBe(true);
    expect(visibility.hasInvestment).toBe(false);

    const entries = getBarTrendTooltipEntries(data[1], visibility, {
      income: "Gross Income",
      expenses: "Tax"
    });
    expect(entries.map((e) => `${e.label}:${e.value}`)).toEqual(["Gross Income:100000", "Tax:0"]);
  });

  test("aggregates yearly tax_timeline postings by posting month for monthly income timeline", () => {
    const incomeTimeline = [
      {
        date: "2026-01-01T00:00:00Z",
        postings: [{ date: "2026-01-15T00:00:00Z", account: "Income:Salary", amount: -100000 }]
      },
      {
        date: "2026-02-01T00:00:00Z",
        postings: [{ date: "2026-02-15T00:00:00Z", account: "Income:Salary", amount: -120000 }]
      }
    ];

    const taxTimeline = [
      {
        start_date: "2025-04-01T00:00:00Z",
        end_date: "2026-03-31T00:00:00Z",
        postings: [
          { date: "2026-01-15T00:00:00Z", account: "Expenses:Tax", amount: 10000 },
          { date: "2026-01-20T00:00:00Z", account: "Expenses:Tax", amount: 5000 }
        ]
      }
    ];

    const points = buildMonthlyIncomeBarPoints(incomeTimeline, taxTimeline);
    expect(points).toEqual([
      {
        date: "2026-01-01T00:00:00Z",
        income: 100000,
        expenses: 15000,
        investment: 0,
        balance: 0
      },
      {
        date: "2026-02-01T00:00:00Z",
        income: 120000,
        expenses: 0,
        investment: 0,
        balance: 0
      }
    ]);
  });
});
