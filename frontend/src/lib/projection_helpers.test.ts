import { describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import {
  buildGoalOutflowsByMonth,
  buildProjectionSeries,
  buildProjectionTableRows,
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
      monthlyContribution: 50000,
      cagrPct: 10,
      years: 3,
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
});
