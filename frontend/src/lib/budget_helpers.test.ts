import { describe, expect, test } from "bun:test";
import { evaluateBudgetPace, getMonthProgress } from "./budget_helpers";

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
});
