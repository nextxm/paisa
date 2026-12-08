import { describe, expect, test } from "bun:test";
import {
  enqueueCaptureItem,
  isOfflineNetworkError,
  loadCaptureOutbox,
  pickQuickCaptureAccounts,
  removeCaptureItem,
  saveCaptureOutbox,
  shortAccountLabel
} from "./capture_helpers";

describe("pickQuickCaptureAccounts", () => {
  test("selects checking/card sources and expense categories", () => {
    const accounts = [
      "Assets:Checking:SBI",
      "Assets:Investments:Zerodha",
      "Liabilities:CreditCard:HDFC",
      "Expenses:Food:Dining",
      "Expenses:Transport",
      "Income:Salary"
    ];
    const { sources, expenses } = pickQuickCaptureAccounts(accounts);
    expect(sources).toEqual(["Assets:Checking:SBI", "Liabilities:CreditCard:HDFC"]);
    expect(expenses).toEqual(["Expenses:Food:Dining", "Expenses:Transport"]);
    expect(shortAccountLabel("Assets:Checking:SBI")).toBe("SBI");
  });
});

describe("capture outbox", () => {
  test("enqueues and removes queued capture items", () => {
    saveCaptureOutbox([]);
    const afterEnqueue = enqueueCaptureItem({
      date: "2026-12-08",
      payee: "Coffee",
      narration: "",
      from_account: "Assets:Checking:SBI",
      to_account: "Expenses:Food",
      amount: "150",
      commodity: "INR"
    });
    expect(afterEnqueue.length).toBe(1);
    expect(loadCaptureOutbox().length).toBe(1);

    const afterRemove = removeCaptureItem(afterEnqueue[0].id);
    expect(afterRemove.length).toBe(0);
    expect(loadCaptureOutbox().length).toBe(0);
  });

  test("identifies fetch TypeError as offline network error", () => {
    expect(isOfflineNetworkError(new TypeError("Failed to fetch"))).toBe(true);
    expect(isOfflineNetworkError(new Error("400 Bad Request"))).toBe(false);
  });
});
