import { describe, expect, test } from "bun:test";
import type { Transaction } from "./api";
import { buildAccountRegister, formatAccountMoney } from "./account_register_helpers";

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

  test("uses actual posting quantity and commodity instead of default-currency amount", () => {
    const txs: Transaction[] = [
      {
        id: 1,
        date: "2026-12-01",
        payee: "USD Deposit",
        narration: "",
        postings: [
          {
            date: "2026-12-01",
            account: "Assets:USD:Bank",
            quantity: 100,
            amount: 8400,
            commodity: "USD",
            status: "*"
          }
        ]
      },
      {
        id: 2,
        date: "2026-12-02",
        payee: "USD Spend",
        narration: "",
        postings: [
          {
            date: "2026-12-02",
            account: "Assets:USD:Bank",
            quantity: -25,
            amount: -2100,
            commodity: "USD",
            status: "!"
          }
        ]
      }
    ];

    const summary = buildAccountRegister(txs, "Assets:USD:Bank");
    expect(summary.primaryCommodity).toBe("USD");
    expect(summary.totalBalance).toBe(75);
    expect(summary.clearedBalance).toBe(100);
    expect(summary.rows[0].amount).toBe(-25);
    expect(summary.rows[0].runningBalance).toBe(75);
    expect(summary.rows[0].commodity).toBe("USD");
    expect(summary.rows[1].amount).toBe(100);
    expect(summary.rows[1].runningBalance).toBe(100);
  });

  test("treats backend 'pending' status (and '!') as reconcilable pending", () => {
    const txs: Transaction[] = [
      {
        id: 2,
        date: "2026-12-03",
        payee: "Pending Wire",
        narration: "",
        status: "pending",
        postings: [
          {
            date: "2026-12-03",
            account: "Assets:Checking",
            amount: -400,
            commodity: "INR",
            status: "pending"
          }
        ]
      },
      {
        id: 1,
        date: "2026-12-01",
        payee: "Opening",
        narration: "",
        status: "cleared",
        postings: [
          {
            date: "2026-12-01",
            account: "Assets:Checking",
            amount: 1000,
            commodity: "INR",
            status: "cleared"
          }
        ]
      }
    ];

    const summary = buildAccountRegister(txs, "Assets:Checking");
    expect(summary.pendingCount).toBe(1);
    expect(summary.clearedBalance).toBe(1000);
    expect(summary.totalBalance).toBe(600);
    expect(summary.rows[0].isPending).toBe(true);
    expect(summary.rows[1].isPending).toBe(false);
  });

  test("formatAccountMoney keeps 2 decimals for currency and up to 4 decimals for investment units", () => {
    expect(formatAccountMoney(1234.5, "INR", { locale: "en-IN" })).toContain("1,234.50");
    expect(formatAccountMoney(99.1, "USD", { currencies: ["INR", "USD"], locale: "en-US" })).toBe(
      "$99.10"
    );
    expect(
      formatAccountMoney(101.2345, "ABSJPEI", { currencies: ["INR", "USD"], locale: "en-US" })
    ).toBe("101.2345 ABSJPEI");
    expect(formatAccountMoney(441.5, "ABSJPEI", { locale: "en-US" })).toBe("441.5 ABSJPEI");
    expect(formatAccountMoney(0, "ABSJPEI", { locale: "en-US" })).toBe("0 ABSJPEI");
    expect(formatAccountMoney(123, "USD", { obscure: true })).toBe("••••••");
  });
});
