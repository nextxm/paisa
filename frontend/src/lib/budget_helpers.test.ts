import { describe, expect, test } from "bun:test";
import {
  buildBudgetTree,
  evaluateBudgetPace,
  getMonthProgress,
  proratedMonthlyAmount
} from "./budget_helpers";

describe("budget_helpers", () => {
  test("getMonthProgress computes elapsed percentage for current, past, and future months", () => {
    const now = new Date(2026, 3, 15); // 2026-04-15 (30 days)
    const current = getMonthProgress("2026-04", now);
    expect(current.isCurrentMonth).toBe(true);
    expect(current.isPastMonth).toBe(false);
    expect(current.daysElapsed).toBe(15);
    expect(current.totalDays).toBe(30);
    expect(current.elapsedPct).toBeCloseTo(50, 5);

    const past = getMonthProgress("2026-03", now);
    expect(past.isCurrentMonth).toBe(false);
    expect(past.isPastMonth).toBe(true);
    expect(past.elapsedPct).toBe(100);

    const future = getMonthProgress("2026-05", now);
    expect(future.isCurrentMonth).toBe(false);
    expect(future.isPastMonth).toBe(false);
    expect(future.elapsedPct).toBe(0);
  });

  test("evaluateBudgetPace flags over-budget, ahead-of-pace, and on-track categories", () => {
    const progress = getMonthProgress("2026-04", new Date(2026, 3, 15)); // 50% elapsed

    const over = evaluateBudgetPace({ forecast: 1000, actual: 1100, available: -100 }, progress);
    expect(over.status).toBe("over");
    expect(over.label).toBe("Over Budget");
    expect(over.barPct).toBe(100);

    const watch = evaluateBudgetPace({ forecast: 1000, actual: 750, available: 250 }, progress);
    expect(watch.status).toBe("watch");
    expect(watch.label).toBe("Ahead of Pace");
    expect(watch.projectedSpend).toBeCloseTo(1500, 5);

    const ok = evaluateBudgetPace({ forecast: 1000, actual: 400, available: 600 }, progress);
    expect(ok.status).toBe("on_track");
    expect(ok.label).toBe("On Track");
    expect(ok.projectedSpend).toBeCloseTo(800, 5);
  });

  test("evaluateBudgetPace labels past months under budget cleanly", () => {
    const past = getMonthProgress("2026-03", new Date(2026, 3, 15));
    const res = evaluateBudgetPace({ forecast: 1000, actual: 800, available: 200 }, past);
    expect(res.status).toBe("on_track");
    expect(res.label).toBe("Under Budget");
  });

  test("evaluateBudgetPace does not flag sinking-fund annual bills as ahead-of-pace mid-month", () => {
    const progress = getMonthProgress("2026-04", new Date(2026, 3, 2)); // ~6.7% elapsed
    const paidFromReserve = evaluateBudgetPace(
      {
        forecast: 1000,
        actual: 8000,
        rollover: 11000,
        available: 4000,
        cadence: "annual",
        sinking_fund: true
      },
      progress
    );
    expect(paidFromReserve.status).toBe("on_track");
    expect(paidFromReserve.label).toBe("On Track");

    const accruing = evaluateBudgetPace(
      {
        forecast: 1000,
        actual: 0,
        rollover: 3000,
        available: 4000,
        cadence: "annual",
        sinking_fund: true
      },
      progress
    );
    expect(accruing.status).toBe("on_track");
    expect(accruing.label).toBe("Accruing");
    expect(proratedMonthlyAmount(12000, "annual")).toBe(1000);
    expect(proratedMonthlyAmount(900, "quarterly")).toBe(300);
  });

  test("buildBudgetTree nests child targets under parents and rolls up totals", () => {
    const tree = buildBudgetTree([
      { account: "Expenses:Food", forecast: 5000, actual: 2000, available: 3000 },
      { account: "Expenses:Food:Dining", forecast: 2000, actual: 1500, available: 500 },
      { account: "Expenses:Utilities:Power", forecast: 1500, actual: 1000, available: 500 },
      { account: "Expenses:Utilities:Water", forecast: 500, actual: 300, available: 200 }
    ]);

    expect(tree.length).toBe(2);
    const food = tree.find((n) => n.account === "Expenses:Food")!;
    expect(food.synthetic).toBe(false);
    expect(food.children.length).toBe(1);
    expect(food.rolledUpForecast).toBe(7000);
    expect(food.rolledUpActual).toBe(3500);
    expect(food.rolledUpAvailable).toBe(3500);

    const util = tree.find((n) => n.account === "Expenses:Utilities")!;
    expect(util.synthetic).toBe(true);
    expect(util.children.length).toBe(2);
    expect(util.rolledUpForecast).toBe(2000);
    expect(util.rolledUpActual).toBe(1300);
  });
});
