import { describe, expect, test } from "bun:test";
import type { Posting } from "./api";
import { detectCategoryAnomalies } from "./expense_anomalies";

function mkPosting(account: string, amount: number, date = "2026-04-10"): Posting {
  return { date, account, amount };
}

describe("expense_anomalies", () => {
  test("flags categories significantly above trailing 6-month baseline", () => {
    const data: Record<string, Posting[]> = {
      "2026-01": [mkPosting("Expenses:Food:Dining", 100), mkPosting("Expenses:Rent", 1000)],
      "2026-02": [mkPosting("Expenses:Food:Dining", 110), mkPosting("Expenses:Rent", 1000)],
      "2026-03": [mkPosting("Expenses:Food:Dining", 90), mkPosting("Expenses:Rent", 1000)],
      "2026-04": [mkPosting("Expenses:Food:Dining", 250), mkPosting("Expenses:Rent", 1000)]
    };

    const anomalies = detectCategoryAnomalies(data, "2026-04", 1);
    const food = anomalies.get("Expenses:Food");
    expect(food !== undefined).toBe(true);
    expect(food!.isAnomaly).toBe(true);
    expect(food!.trailingAvg).toBeCloseTo(100, 5);
    expect(food!.pctAboveAvg).toBeCloseTo(150, 5);

    const rent = anomalies.get("Expenses:Rent");
    expect(rent !== undefined).toBe(true);
    expect(rent!.isAnomaly).toBe(false);
  });

  test("ignores categories with fewer than 2 prior months", () => {
    const data: Record<string, Posting[]> = {
      "2026-03": [mkPosting("Expenses:Travel", 100)],
      "2026-04": [mkPosting("Expenses:Travel", 500)]
    };
    const anomalies = detectCategoryAnomalies(data, "2026-04", 1);
    expect(anomalies.get("Expenses:Travel") === undefined).toBe(true);
  });
});
