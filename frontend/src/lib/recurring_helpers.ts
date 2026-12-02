import dayjs from "dayjs";
import type { Posting, Transaction } from "./api";

export interface RawTransactionSequence {
  key?: string;
  period?: string;
  interval?: number;
  transactions?: Transaction[];
  // Legacy flat fields
  name?: string;
  account?: string;
  payee?: string;
  narration?: string;
  amount?: number;
  next_date?: string;
  frequency?: string;
}

export interface NormalizedRecurringItem {
  key: string;
  title: string;
  payee: string;
  narration: string;
  frequency: string;
  lastDate: string;
  nextDate: string;
  isDue: boolean;
  amount: number;
  commodity: string;
  postings: Array<{ account: string; amount: string; commodity: string }>;
}

function computeNextDate(lastDate: string, period: string, intervalDays: number): string {
  if (!lastDate) return "";
  const d = dayjs(lastDate);
  if (!d.isValid()) return "";

  const p = (period || "").trim().toLowerCase();
  if (p === "daily") return d.add(1, "day").format("YYYY-MM-DD");
  if (p === "weekly") return d.add(1, "week").format("YYYY-MM-DD");
  if (p === "biweekly") return d.add(2, "week").format("YYYY-MM-DD");
  if (p === "monthly") return d.add(1, "month").format("YYYY-MM-DD");
  if (p === "quarterly") return d.add(3, "month").format("YYYY-MM-DD");
  if (p === "yearly" || p === "annual" || p === "annually") {
    return d.add(1, "year").format("YYYY-MM-DD");
  }
  if (intervalDays > 0) {
    return d.add(intervalDays, "day").format("YYYY-MM-DD");
  }
  return d.add(1, "month").format("YYYY-MM-DD");
}

function formatFrequency(period: string, intervalDays: number): string {
  const p = (period || "").trim();
  if (p) {
    return p.charAt(0).toUpperCase() + p.slice(1).toLowerCase();
  }
  if (intervalDays > 0) {
    if (intervalDays >= 28 && intervalDays <= 31) return "Monthly";
    if (intervalDays === 7) return "Weekly";
    if (intervalDays === 14) return "Biweekly";
    if (intervalDays >= 360 && intervalDays <= 366) return "Yearly";
    return `Every ${intervalDays}d`;
  }
  return "Recurring";
}

function pickPrimaryPosting(postings: Posting[]): Posting | undefined {
  return (
    postings.find(
      (p) =>
        p.account.startsWith("Expenses:") ||
        p.account.startsWith("Income:") ||
        p.account.startsWith("Liabilities:")
    ) || postings[0]
  );
}

export function normalizeRecurringItems(
  rawItems: RawTransactionSequence[] | undefined | null,
  defaultCurrency = "INR",
  todayStr = dayjs().format("YYYY-MM-DD")
): NormalizedRecurringItem[] {
  if (!Array.isArray(rawItems)) return [];

  return rawItems.map((seq, idx) => {
    const latestTx = seq.transactions && seq.transactions.length > 0 ? seq.transactions[0] : null;
    if (!latestTx) {
      const nextDate = seq.next_date || "";
      return {
        key: seq.key || seq.name || `recurring-${idx}`,
        title: seq.name || seq.payee || seq.account || "Recurring item",
        payee: seq.payee || seq.name || "",
        narration: seq.narration || "",
        frequency: seq.frequency || "Recurring",
        lastDate: "",
        nextDate,
        isDue: Boolean(nextDate && nextDate <= todayStr),
        amount: Number(seq.amount) || 0,
        commodity: defaultCurrency,
        postings: []
      };
    }

    const lastDate = (latestTx.date || "").slice(0, 10);
    const period = seq.period || "";
    const interval = Number(seq.interval) || 0;
    const nextDate = seq.next_date || computeNextDate(lastDate, period, interval);
    const primary = pickPrimaryPosting(latestTx.postings || []);
    const postings = (latestTx.postings || []).map((p) => ({
      account: p.account,
      amount: String(p.quantity !== undefined && p.commodity ? p.quantity : p.amount),
      commodity: p.commodity || defaultCurrency
    }));

    return {
      key: seq.key || latestTx.payee || `recurring-${idx}`,
      title: latestTx.payee || seq.key || latestTx.narration || "Recurring item",
      payee: latestTx.payee || seq.key || "",
      narration: latestTx.narration || "",
      frequency: seq.frequency || formatFrequency(period, interval),
      lastDate,
      nextDate,
      isDue: Boolean(nextDate && nextDate <= todayStr),
      amount: primary ? Math.abs(Number(primary.amount) || 0) : 0,
      commodity: primary?.commodity || defaultCurrency,
      postings
    };
  });
}
