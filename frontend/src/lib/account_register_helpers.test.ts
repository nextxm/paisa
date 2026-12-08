import { describe, expect, test } from "bun:test";
import type { Transaction } from "./api";
import { buildAccountRegister } from "./account_register_helpers";

describe("buildAccountRegister", () => {
  test("computes chronological running balance, cleared balance, and pending count", () => {
    const txs: Transaction[] = [
      {
        id: 2,
        date: "2026-12-02",
        payee: "Coffee",
        narration: "",
        postings: [{ date: "2026-12-02", account: "Assets:Checking", amount: -120, status: "!" }]
      },
      {
        id: 1,
        date: "2026-12-01",
        payee: "Salary",
        narration: "",
        postings: [
          {
            date: "2026-12-01",
            account: "Assets:Checking",
            amount: 5000,
            commodity: "INR",
            status: "*"
          }
        ]
      }
    ];

    const summary = buildAccountRegister(txs, "Assets:Checking");
    expect(summary.totalBalance).toBe(4880);
    expect(summary.clearedBalance).toBe(5000);
    expect(summary.pendingCount).toBe(1);
    expect(summary.primaryCommodity).toBe("INR");
    expect(summary.rows.length).toBe(2);
    // Newest first
    expect(summary.rows[0].tx.id).toBe(2);
    expect(summary.rows[0].runningBalance).toBe(4880);
    expect(summary.rows[0].isPending).toBe(true);
    expect(summary.rows[1].tx.id).toBe(1);
    expect(summary.rows[1].runningBalance).toBe(5000);
    expect(summary.rows[1].isPending).toBe(false);
  });

  test("orders same-date credits before debits chronologically", () => {
    const txs: Transaction[] = [
      {
        id: 1,
        date: "2026-12-05",
        payee: "Rent",
        narration: "",
        postings: [{ date: "2026-12-05", account: "Assets:Checking", amount: -3000, status: "*" }]
      },
      {
        id: 2,
        date: "2026-12-05",
        payee: "Salary",
        narration: "",
        postings: [{ date: "2026-12-05", account: "Assets:Checking", amount: 5000, status: "*" }]
      }
    ];

    const summary = buildAccountRegister(txs, "Assets:Checking");
    // Newest-first: debit (id 1) on top with 2000, credit (id 2) below with 5000
    expect(summary.rows[0].tx.id).toBe(1);
    expect(summary.rows[0].runningBalance).toBe(2000);
    expect(summary.rows[1].tx.id).toBe(2);
    expect(summary.rows[1].runningBalance).toBe(5000);
  });
});
