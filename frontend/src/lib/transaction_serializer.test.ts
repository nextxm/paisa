import { describe, expect, test } from "bun:test";
import { serializeStructuredTransaction } from "./transaction_serializer";

describe("serializeStructuredTransaction", () => {
  test("formats Beancount transactions with quotes, status flag, and tags/links", () => {
    const out = serializeStructuredTransaction({
      dialect: "beancount",
      date: "2026-12-09",
      status: "!",
      payee: "Blue Tokai",
      narration: 'Morning "Coffee"',
      tags: "trip-2026 ^receipt-12",
      postings: [
        { account: "Expenses:Food", amount: "250", commodity: "INR" },
        { account: "Assets:Checking:SBI", amount: "-250", commodity: "INR", comment: "UPI" }
      ]
    });

    expect(out).toBe(
      [
        '2026-12-09 ! "Blue Tokai" "Morning \\"Coffee\\"" #trip-2026 ^receipt-12',
        "  Expenses:Food  250 INR",
        "  Assets:Checking:SBI  -250 INR  ; UPI"
      ].join("\n")
    );
  });

  test("formats Ledger transactions without Beancount quotes and preserves status & tags", () => {
    const out = serializeStructuredTransaction({
      dialect: "ledger",
      date: "2026-12-09",
      status: "*",
      payee: "Blue Tokai",
      narration: "Coffee",
      tags: "#cafe",
      postings: [
        { account: "Expenses:Food", amount: "250", commodity: "INR" },
        { account: "Assets:Checking:SBI", amount: "-250", commodity: "INR" }
      ]
    });

    expect(out).toBe(
      [
        "2026-12-09 * Blue Tokai | Coffee ; #cafe",
        "    Expenses:Food    250 INR",
        "    Assets:Checking:SBI    -250 INR"
      ].join("\n")
    );
  });
});
