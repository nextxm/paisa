import type { Transaction } from "./api";

export function formatAccountMoney(
  amount: number,
  currency?: string,
  opts?: {
    defaultCurrency?: string;
    currencies?: ReadonlyArray<string>;
    locale?: string;
    obscure?: boolean;
  }
): string {
  if (opts?.obscure) {
    return "••••••";
  }
  const defaultCurr = (opts?.defaultCurrency || "INR").trim();
  const curr = (currency || defaultCurr).trim();
  const upper = curr.toUpperCase();
  const locale = opts?.locale || (upper === "INR" ? "en-IN" : "en-US");
  const val = Number.isFinite(amount) ? amount : 0;

  const isConfiguredCurrency =
    upper === defaultCurr.toUpperCase() ||
    (opts?.currencies?.some((c) => c.trim().toUpperCase() === upper) ?? false);

  if (isConfiguredCurrency) {
    try {
      return new Intl.NumberFormat(locale, {
        style: "currency",
        currency: upper,
        minimumFractionDigits: 2,
        maximumFractionDigits: 2
      }).format(val);
    } catch {
      return `${new Intl.NumberFormat(locale, {
        minimumFractionDigits: 2,
        maximumFractionDigits: 2
      }).format(val)} ${curr}`;
    }
  }

  return `${new Intl.NumberFormat(locale, {
    minimumFractionDigits: 0,
    maximumFractionDigits: 4
  }).format(val)} ${curr}`;
}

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

  const postingActualAmount = (p: NonNullable<Transaction["postings"]>[number]): number => {
    const qty = Number(p.quantity);
    if (p.quantity !== undefined && p.quantity !== null && Number.isFinite(qty) && qty !== 0) {
      return qty;
    }
    return Number(p.amount) || 0;
  };

  const txAccountAmount = (tx: Transaction): number => {
    let sum = 0;
    for (const p of tx.postings || []) {
      if (p.account === accountName) {
        sum += postingActualAmount(p);
      }
    }
    return sum;
  };

  // Sort oldest-first to accumulate running balance accurately;
  // on the same date, order credits (> 0) before debits (<= 0).
  const asc = transactions.slice().sort((a, b) => {
    const da = a.date || "";
    const db = b.date || "";
    if (da !== db) return da < db ? -1 : 1;
    const aCredit = txAccountAmount(a) > 0;
    const bCredit = txAccountAmount(b) > 0;
    if (aCredit !== bCredit) return aCredit ? -1 : 1;
    const na = Number(a.id);
    const nb = Number(b.id);
    if (Number.isFinite(na) && Number.isFinite(nb)) {
      return na - nb;
    }
    return String(a.id ?? "").localeCompare(String(b.id ?? ""));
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
      if (!primaryCommodity && p.commodity) {
        primaryCommodity = p.commodity;
      }
      if (!p.commodity || !primaryCommodity || p.commodity === primaryCommodity) {
        txAmount += postingActualAmount(p);
      }
      if (!status && p.status) {
        status = p.status.trim();
      }
    }

    running += txAmount;
    const normalizedStatus = status.toLowerCase();
    const isPending = normalizedStatus === "!" || normalizedStatus === "pending";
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
