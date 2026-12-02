import type { Transaction } from "./api";

export interface AccountRegisterRow {
  tx: Transaction;
  amount: number;
  runningBalance: number;
  status: string; // "*", "!", or ""
  isPending: boolean;
  commodity: string;
}

export interface AccountRegisterSummary {
  rows: AccountRegisterRow[];
  totalBalance: number;
  clearedBalance: number;
  pendingCount: number;
  primaryCommodity: string;
}

/**
 * Builds chronological running balances for a single account's transactions,
 * returning rows in newest-first order for display.
 */
export function buildAccountRegister(
  transactions: Transaction[],
  accountName: string
): AccountRegisterSummary {
  if (!accountName || transactions.length === 0) {
    return {
      rows: [],
      totalBalance: 0,
      clearedBalance: 0,
      pendingCount: 0,
      primaryCommodity: ""
    };
  }

  // Sort oldest-first to accumulate running balance accurately
  const asc = transactions.slice().sort((a, b) => {
    const da = a.date || "";
    const db = b.date || "";
    if (da !== db) return da < db ? -1 : 1;
    return Number(a.id || 0) - Number(b.id || 0);
  });

  let running = 0;
  let cleared = 0;
  let pendingCount = 0;
  let primaryCommodity = "";
  const rowsAsc: AccountRegisterRow[] = [];

  for (const tx of asc) {
    const matching = (tx.postings || []).filter((p) => p.account === accountName);
    if (matching.length === 0) continue;

    let txAmount = 0;
    let status = (tx.status || "").trim();
    for (const p of matching) {
      txAmount += Number(p.amount) || 0;
      if (!primaryCommodity && p.commodity) {
        primaryCommodity = p.commodity;
      }
      if (!status && p.status) {
        status = p.status.trim();
      }
    }

    running += txAmount;
    const isPending = status === "!";
    if (isPending) {
      pendingCount += 1;
    } else {
      cleared += txAmount;
    }

    rowsAsc.push({
      tx,
      amount: txAmount,
      runningBalance: running,
      status,
      isPending,
      commodity: matching[0]?.commodity || primaryCommodity
    });
  }

  return {
    rows: rowsAsc.reverse(),
    totalBalance: running,
    clearedBalance: cleared,
    pendingCount,
    primaryCommodity
  };
}
