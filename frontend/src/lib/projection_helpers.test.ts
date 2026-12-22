import { describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import {
  buildGoalOutflowsByMonth,
  buildProjectionSeries,
  buildProjectionTableRows,
  computeMilestoneProjection,
  matchesAccountPattern,
  sanitizeProjectionSettings,
  type AllocatableAsset,
  type LifeGoalConfig
} from "./projection_helpers";

describe("projection_helpers", () => {
  const startDate = dayjs("2026-01-15");

  test("expands milestone and recurring life goals and adjusts for inflation", () => {
    const goals: LifeGoalConfig[] = [
      {
        name: "House Down Payment",
        type: "milestone",
        target_date: "2027-06", // month offset 17 (Year 2)
        target_amount: 500000
      },
      {
        name: "College Tuition",
        type: "recurring",
        target_date: "",
        target_amount: 0,
        start_date: "2027-01-01", // month offset 12 (Year 1)
        end_date: "2028-01-01", // month offset 24 (Year 2)
        frequency: "yearly",
        monthly_allocation: 100000,
        inflation_rate: 8
      },
      {
        name: "Past Goal",
        type: "milestone",
        target_date: "2025-05",
        target_amount: 99999
      }
    ];

    // Real (today's money) mode with global inflation = 6%
    const realOutflows = buildGoalOutflowsByMonth(goals, 3, 6, true, startDate);
    expect(realOutflows.has(17)).toBe(true);
    expect(realOutflows.get(17)?.amount).toBeCloseTo(500000, 2);
    expect(realOutflows.get(17)?.names).toEqual(["House Down Payment"]);

    // Year 1 (offset 12): 100000 * ((1.08 / 1.06)^1)
    expect(realOutflows.get(12)?.amount).toBeCloseTo(100000 * (1.08 / 1.06), 2);
    // Year 2 (offset 24): 100000 * ((1.08 / 1.06)^2)
    expect(realOutflows.get(24)?.amount).toBeCloseTo(100000 * Math.pow(1.08 / 1.06, 2), 2);

    // Nominal mode with global inflation = 6%
    const nominalOutflows = buildGoalOutflowsByMonth(goals, 3, 6, false, startDate);
    expect(nominalOutflows.get(17)?.amount).toBeCloseTo(500000 * Math.pow(1.06, 17 / 12), 2);
    expect(nominalOutflows.get(12)?.amount).toBeCloseTo(100000 * 1.08, 2);
  });

  test("reduces ending balance by goal expenses and matches chart series", () => {
    const goals: LifeGoalConfig[] = [
      {
        name: "Car Purchase",
        type: "milestone",
        target_date: "2027-01", // month 12 -> Year 1
        target_amount: 300000
      }
    ];

    const outflows = buildGoalOutflowsByMonth(goals, 3, 6, true, startDate);
    const rows = buildProjectionTableRows({
      currentNetworth: 1000000,
      annualExpenses: 400000,
      monthlyContribution: 50000,
      cagrPct: 10,
      years: 3,
      swr: 4,
      inflationRate: 6,
      adjustForInflation: true,
      outflowsByMonth: outflows
    });

    const series = buildProjectionSeries({
      currentNetworth: 1000000,
      annualExpenses: 400000,
      monthlyContribution: 50000,
      cagrPct: 10,
      years: 3,
      swr: 4,
      inflationRate: 6,
      adjustForInflation: true,
      outflowsByMonth: outflows,
      startDate
    });

    expect(rows.length).toBe(3);
    expect(rows[0].goalExpenses).toBeCloseTo(300000, 2);
    expect(rows[0].goalNames).toEqual(["Car Purchase"]);
    expect(rows[1].goalExpenses).toBe(0);
    expect(rows[2].goalExpenses).toBe(0);

    // Arithmetic identity: start + contribution + return - goalExpenses == end
    for (const r of rows) {
      expect(r.start + r.contribution + r.returnAmount - r.goalExpenses).toBeCloseTo(r.end, 6);
    }

    // Year-end balances match chart series endpoints
    expect(rows[0].end).toBeCloseTo(series[11].balance, 6);
    expect(rows[1].end).toBeCloseTo(series[23].balance, 6);
    expect(rows[2].end).toBeCloseTo(series[35].balance, 6);
  });

  test("does not withdraw living expenses until after chosen fireYear", () => {
    const emptyOutflows = buildGoalOutflowsByMonth([], 4, 6, false, startDate);
    const rows = buildProjectionTableRows({
      currentNetworth: 5000000,
      annualExpenses: 400000,
      monthlyContribution: 50000,
      cagrPct: 10,
      years: 4,
      swr: 4,
      inflationRate: 6,
      adjustForInflation: false,
      fireYear: 2,
      outflowsByMonth: emptyOutflows,
      startDate
    });

    // Years 1 & 2 (<= fireYear): contributions active, no living expenses withdrawn
    expect(rows[0].isRetired).toBe(false);
    expect(rows[0].contribution).toBe(600000);
    expect(rows[0].livingWithdrawn).toBe(0);
    expect(rows[1].isRetired).toBe(false);
    expect(rows[1].contribution).toBe(600000);
    expect(rows[1].livingWithdrawn).toBe(0);

    // Years 3 & 4 (> fireYear): contributions stop, inflated living expenses withdrawn
    expect(rows[2].isRetired).toBe(true);
    expect(rows[2].contribution).toBe(0);
    expect(rows[2].livingWithdrawn).toBeCloseTo(400000 * Math.pow(1.06, 2), 2);
    expect(rows[3].isRetired).toBe(true);
    expect(rows[3].contribution).toBe(0);
    expect(rows[3].livingWithdrawn).toBeCloseTo(400000 * Math.pow(1.06, 3), 2);

    for (const r of rows) {
      expect(
        r.start + r.contribution + r.returnAmount - r.livingWithdrawn - r.goalExpenses
      ).toBeCloseTo(r.end, 6);
    }
  });

  test("keeps numbers uninflated in Real CAGR mode", () => {
    const goals: LifeGoalConfig[] = [
      {
        name: "Milestone",
        type: "milestone",
        target_date: "2028-01", // 24 months
        target_amount: 500000
      }
    ];
    const realOutflows = buildGoalOutflowsByMonth(goals, 3, 6, true, startDate);
    const rows = buildProjectionTableRows({
      currentNetworth: 5000000,
      annualExpenses: 400000,
      monthlyContribution: 50000,
      cagrPct: 4,
      years: 3,
      swr: 4,
      inflationRate: 6,
      adjustForInflation: true,
      fireYear: 1,
      outflowsByMonth: realOutflows,
      startDate
    });

    expect(rows[0].expenses).toBe(400000);
    expect(rows[1].expenses).toBe(400000);
    expect(rows[2].expenses).toBe(400000);
    expect(rows[1].livingWithdrawn).toBeCloseTo(400000, 2);
    expect(rows[1].goalExpenses).toBeCloseTo(500000, 2);
  });

  test("computeMilestoneProjection computes current funded value and projected growth by due date", () => {
    const assets = new Map<string, AllocatableAsset>([
      ["Assets:Equity:VTI", { group: "Assets:Equity:VTI", marketAmount: 200000 }],
      ["Assets:Debt:PPF", { group: "Assets:Debt:PPF", marketAmount: 100000 }]
    ]);
    const goal: LifeGoalConfig = {
      name: "House Down Payment",
      type: "milestone",
      target_date: "2028-01", // 24 months = 2 years from 2026-01-15
      target_amount: 400000,
      monthly_allocation: 0,
      inflation_rate: 5,
      funded_by: ["Assets:Equity:VTI", "Assets:Debt:PPF"]
    };

    const summary = computeMilestoneProjection(goal, assets, 12, 6, startDate);
    expect(summary.fundedCount).toBe(2);
    expect(summary.monthsRemaining).toBe(24);
    expect(summary.currentValue).toBe(300000);
    expect(summary.targetAtDueDate).toBeCloseTo(400000 * Math.pow(1.05, 2), 2);
    expect(summary.projectedValue).toBeCloseTo(300000 * Math.pow(1.12, 2), 2);
    expect(summary.projectedPct).toBeGreaterThan(80);
  });

  test("matchesAccountPattern handles regex, glob, and parent-prefix patterns", () => {
    expect(matchesAccountPattern("Assets:Equity:VTI", "regex:^Assets:Equity:.*")).toBe(true);
    expect(matchesAccountPattern("Assets:Debt:PPF", "regex:^Assets:Equity:.*")).toBe(false);
    expect(matchesAccountPattern("Assets:MF:HDFC", "Assets:MF:*")).toBe(true);
    expect(matchesAccountPattern("Assets:Bank:HDFC", "Assets:MF:*")).toBe(false);
    expect(matchesAccountPattern("Assets:Retirement:EPF", "Assets:Retirement")).toBe(true);
    expect(matchesAccountPattern("Assets:Retirement", "Assets:Retirement")).toBe(true);
    expect(matchesAccountPattern("Assets:Retirement2", "Assets:Retirement")).toBe(false);
  });

  test("sanitizeProjectionSettings validates and preserves finite projection settings", () => {
    expect(sanitizeProjectionSettings(null)).toBe(null);
    expect(sanitizeProjectionSettings({ years: Number.NaN, mode: "invalid" })).toBe(null);
    expect(
      sanitizeProjectionSettings({
        mode: "montecarlo",
        activeScenario: "conservative",
        years: 25,
        monthlyContribution: 75000,
        monthlyExpenses: 40000,
        expectedCagr: 11.5,
        fireYear: 12,
        swr: 3.5,
        inflationRate: 5.5,
        cagrSpread: 2.5,
        adjustForInflation: false,
        volatility: 18
      })
    ).toEqual({
      mode: "montecarlo",
      activeScenario: "conservative",
      years: 25,
      monthlyContribution: 75000,
      monthlyExpenses: 40000,
      expectedCagr: 11.5,
      fireYear: 12,
      swr: 3.5,
      inflationRate: 5.5,
      cagrSpread: 2.5,
      adjustForInflation: false,
      volatility: 18
    });
  });
});
