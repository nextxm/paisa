import { describe, expect, test } from "bun:test";
import { formatRebalanceMode, normalizeRebalancePlan } from "./rebalance_helpers";

describe("normalizeRebalancePlan", () => {
  test("normalizes backend RebalancePlan with decimal strings", () => {
    const plan = normalizeRebalancePlan({
      mode: "cash_injection",
      cash_amount: "50000",
      total_before: "100000",
      total_after: "150000",
      items: [
        {
          name: "Equity",
          target: "60",
          current: "50",
          market_amount: "50000",
          target_amount: "90000",
          action: "BUY",
          amount: "40000",
          new_percent: "60"
        },
        {
          name: "Debt",
          target: "40",
          current: "50",
          market_amount: "50000",
          target_amount: "60000",
          action: "BUY",
          amount: "10000",
          new_percent: "40"
        }
      ]
    });

    expect(plan).toEqual({
      mode: "cash_injection",
      cashAmount: 50000,
      totalBefore: 100000,
      totalAfter: 150000,
      totalEstimatedTax: 0,
      items: [
        {
          name: "Equity",
          target: 60,
          current: 50,
          marketAmount: 50000,
          targetAmount: 90000,
          action: "BUY",
          amount: 40000,
          newPercent: 60,
          estimatedTax: 0,
          taxDragPct: 0,
          taxNote: ""
        },
        {
          name: "Debt",
          target: 40,
          current: 50,
          marketAmount: 50000,
          targetAmount: 60000,
          action: "BUY",
          amount: 10000,
          newPercent: 40,
          estimatedTax: 0,
          taxDragPct: 0,
          taxNote: ""
        }
      ]
    });
  });

  test("handles empty items and null input", () => {
    expect(normalizeRebalancePlan(null)).toBe(null);
    expect(
      normalizeRebalancePlan({
        mode: "full_rebalance",
        cash_amount: "0",
        total_before: "0",
        total_after: "0",
        items: []
      })
    ).toEqual({
      mode: "full_rebalance",
      cashAmount: 0,
      totalBefore: 0,
      totalAfter: 0,
      totalEstimatedTax: 0,
      items: []
    });
  });

  test("formats mode labels", () => {
    expect(formatRebalanceMode("cash_injection")).toBe("Cash Injection");
    expect(formatRebalanceMode("full_rebalance")).toBe("Full Rebalance");
  });
});
