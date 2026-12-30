import { describe, expect, test } from "bun:test";
import {
  collectLeafCategories,
  filterUnclassifiedItems,
  flattenCategoryOptions,
  formatDriftBadge,
  getPerformanceTileStyle,
  slugifyCategoryId,
  validateSplitWeights,
  type EvaluatedCategory
} from "./taxonomy_helpers";

describe("taxonomy_helpers", () => {
  const tree: EvaluatedCategory[] = [
    {
      id: "eq",
      name: "Equities",
      color: "#3b82f6",
      effective_target_pct: 70,
      direct_amount: 0,
      total_amount: 2650,
      actual_pct_total: 53,
      actual_pct_parent: 53,
      drift_pct: -17,
      children: [
        {
          id: "eq_dom",
          name: "Domestic",
          color: "#60a5fa",
          effective_target_pct: 52.5,
          direct_amount: 2250,
          total_amount: 2250,
          actual_pct_total: 45,
          actual_pct_parent: 84.9,
          drift_pct: -7.5
        },
        {
          id: "eq_intl",
          name: "International",
          color: "#2563eb",
          effective_target_pct: 17.5,
          direct_amount: 400,
          total_amount: 400,
          actual_pct_total: 8,
          actual_pct_parent: 15.1,
          drift_pct: -9.5
        }
      ]
    },
    {
      id: "debt",
      name: "Debt",
      color: "#10b981",
      effective_target_pct: 30,
      direct_amount: 1000,
      total_amount: 1000,
      actual_pct_total: 20,
      actual_pct_parent: 20,
      drift_pct: -10
    }
  ];

  test("flattenCategoryOptions preserves hierarchy depth and leaf flags", () => {
    const flat = flattenCategoryOptions(tree);
    expect(flat.map((f) => [f.id, f.depth, f.isLeaf])).toEqual([
      ["eq", 0, false],
      ["eq_dom", 1, true],
      ["eq_intl", 1, true],
      ["debt", 0, true]
    ]);
  });

  test("collectLeafCategories returns only leaf nodes", () => {
    const leaves = collectLeafCategories(tree);
    expect(leaves.map((l) => l.id)).toEqual(["eq_dom", "eq_intl", "debt"]);
  });

  test("validateSplitWeights handles exact, partial, over, and empty", () => {
    expect(validateSplitWeights({})).toEqual({ total: 0, status: "empty", valid: true });
    expect(validateSplitWeights({ a: 65, b: 35 })).toEqual({
      total: 100,
      status: "exact",
      valid: true
    });
    expect(validateSplitWeights({ a: 65 })).toEqual({
      total: 65,
      status: "partial",
      valid: true
    });
    expect(validateSplitWeights({ a: 70, b: 40 })).toEqual({
      total: 110,
      status: "over",
      valid: false
    });
  });

  test("formatDriftBadge classifies band vs overweight vs underweight", () => {
    expect(formatDriftBadge(1.2)).toEqual({ label: "+1.2%", tone: "success" });
    expect(formatDriftBadge(4.5)).toEqual({ label: "+4.5%", tone: "warning" });
    expect(formatDriftBadge(-5.0)).toEqual({ label: "-5.0%", tone: "info" });
  });

  test("filterUnclassifiedItems filters case-insensitively", () => {
    const items = [
      {
        account: "Assets:Brokerage:Zerodha",
        commodity: "NIFTYBEES",
        market_amount: 1000,
        assigned_pct: 0,
        unassigned_pct: 100,
        unassigned_amount: 1000
      },
      {
        account: "Assets:Bank:HDFC",
        commodity: "INR",
        market_amount: 500,
        assigned_pct: 0,
        unassigned_pct: 100,
        unassigned_amount: 500
      }
    ];
    expect(filterUnclassifiedItems(items, "nifty").length).toBe(1);
    expect(filterUnclassifiedItems(items, "hdfc").length).toBe(1);
    expect(filterUnclassifiedItems(items, "").length).toBe(2);
  });

  test("slugifyCategoryId normalizes names", () => {
    expect(slugifyCategoryId("Domestic Large & Mid")).toBe("domestic_large_mid");
  });

  test("getPerformanceTileStyle maps gains, losses, flat, and missing returns", () => {
    const missing = getPerformanceTileStyle(null);
    expect(missing.label).toBe("—");
    expect(missing.border).toBe("#94a3b8");

    const gain = getPerformanceTileStyle(15);
    expect(gain.label).toBe("+15.0%");
    expect(gain.border).toBe("#10b981");
    expect(gain.bg).toBe("rgba(16, 185, 129, 0.28)");

    const cappedGain = getPerformanceTileStyle(60);
    expect(cappedGain.bg).toBe("rgba(16, 185, 129, 0.42)");

    const loss = getPerformanceTileStyle(-15);
    expect(loss.label).toBe("-15.0%");
    expect(loss.border).toBe("#ef4444");
    expect(loss.bg).toBe("rgba(239, 68, 68, 0.28)");

    const flat = getPerformanceTileStyle(0);
    expect(flat.label).toBe("0.0%");
    expect(flat.border).toBe("#94a3b8");
  });
});
