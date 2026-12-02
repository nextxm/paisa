import { describe, expect, test } from "bun:test";
import { normalizeRecurringItems } from "./recurring_helpers";

describe("normalizeRecurringItems", () => {
  test("normalizes backend transaction_sequences with nextDate and postings", () => {
    const items = normalizeRecurringItems(
      [
        {
          key: "Netflix",
          period: "monthly",
          interval: 30,
          transactions: [
            {
              id: 1,
              date: "2026-11-01T00:00:00Z",
              payee: "Netflix",
              narration: "Subscription",
              postings: [
                {
                  date: "2026-11-01",
                  account: "Expenses:Entertainment",
                  amount: 649,
                  commodity: "INR"
                },
                { date: "2026-11-01", account: "Assets:Checking", amount: -649, commodity: "INR" }
              ]
            }
          ]
        }
      ],
      "INR",
      "2026-12-02"
    );

    expect(items.length).toBe(1);
    expect(items[0].title).toBe("Netflix");
    expect(items[0].frequency).toBe("Monthly");
    expect(items[0].lastDate).toBe("2026-11-01");
    expect(items[0].nextDate).toBe("2026-12-01");
    expect(items[0].isDue).toBe(true);
    expect(items[0].amount).toBe(649);
    expect(items[0].postings.length).toBe(2);
  });
});
