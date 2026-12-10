import { describe, expect, test } from "bun:test";
import { buildBudgetPaceExplain, buildExplainUrl } from "./explain";

describe("explain helpers", () => {
  test("buildExplainUrl encodes query parameters cleanly", () => {
    const url = buildExplainUrl({
      metric: "alpha",
      scope: "account",
      account: "Assets:Equity:Fund A",
      asOfDate: "2025-01-01",
      benchmark: "NIFTY50"
    });
    expect(url).toBe(
      "/api/explain?metric=alpha&scope=account&account=Assets%3AEquity%3AFund+A&as_of_date=2025-01-01&benchmark=NIFTY50"
    );
  });

  test("buildBudgetPaceExplain computes formula, window, and steps for monthly budget", () => {
    const res = buildBudgetPaceExplain({
      account: "Expenses:Food:Dining",
      forecast: 1000,
      actual: 600,
      available: 400,
      selectedMonth: "2026-12",
      currency: "INR",
      now: new Date(2026, 11, 10)
    });

    expect(res.metric).toBe("budget_pace");
    expect(res.title).toBe("Budget Pace (Food:Dining)");
    expect(res.window_start).toBe("2026-12-01");
    expect(res.window_end).toBe("2026-12-10");
    expect(res.formula).toContain("Projected");
    expect(res.steps.some((s) => s.label === "Pace Variance")).toBe(true);
    expect(res.steps.some((s) => s.label === "Projected Month-End Spend")).toBe(true);
  });

  test("buildBudgetPaceExplain handles sinking fund with rollover reserve", () => {
    const res = buildBudgetPaceExplain({
      account: "Expenses:Insurance:Car",
      forecast: 12000,
      actual: 3000,
      available: 15000,
      rollover: 6000,
      cadence: "annual",
      sinkingFund: true,
      selectedMonth: "2026-11",
      currency: "INR",
      now: new Date(2026, 11, 10)
    });

    expect(res.formula).toContain("Rollover Reserve");
    expect(res.window_start).toBe("2026-11-01");
    expect(res.window_end).toBe("2026-11-30");
    expect(res.steps.some((s) => s.label === "Carried-Forward Reserve")).toBe(true);
    expect(res.steps.some((s) => s.label === "Prorated Monthly (annual)")).toBe(true);
  });
});
