import { writable } from "svelte/store";

const STORAGE_KEY = "paisa-include-closed-accounts";

function readInitialIncludeClosed(): boolean {
  if (typeof localStorage === "undefined") return false;
  try {
    return localStorage.getItem(STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

export const includeClosedAccounts = writable<boolean>(readInitialIncludeClosed());

export function setIncludeClosedAccounts(next: boolean): void {
  includeClosedAccounts.set(next);
  if (typeof localStorage !== "undefined") {
    try {
      localStorage.setItem(STORAGE_KEY, next ? "true" : "false");
    } catch {
      // Ignore storage errors
    }
  }
}

/**
 * Returns true if the account (or its parent prefix) is marked closed/inactive.
 */
export function isAccountClosed(account: string, closedAccounts: ReadonlyArray<string>): boolean {
  const acc = (account || "").trim().toLowerCase();
  if (!acc || closedAccounts.length === 0) return false;
  return closedAccounts.some((closed) => {
    const c = (closed || "").trim().toLowerCase();
    return c !== "" && (acc === c || acc.startsWith(`${c}:`));
  });
}

/**
 * Returns the close date (YYYY-MM-DD) for the account or its nearest closed parent prefix.
 */
export function getClosedAccountDate(
  account: string,
  closedAccountDates: Record<string, string> | undefined | null
): string | null {
  const acc = (account || "").trim().toLowerCase();
  if (!acc || !closedAccountDates) return null;
  let bestLen = -1;
  let bestDate: string | null = null;
  for (const [closedAcc, date] of Object.entries(closedAccountDates)) {
    const c = (closedAcc || "").trim().toLowerCase();
    if (!c || !date) continue;
    if ((acc === c || acc.startsWith(`${c}:`)) && c.length > bestLen) {
      bestLen = c.length;
      bestDate = date;
    }
  }
  return bestDate;
}

export function filterClosedAccountNames(
  accounts: ReadonlyArray<string>,
  closedAccounts: ReadonlyArray<string>,
  includeClosed: boolean
): string[] {
  if (includeClosed || closedAccounts.length === 0) {
    return [...accounts];
  }
  return accounts.filter((acc) => !isAccountClosed(acc, closedAccounts));
}

export function filterClosedItems<T>(
  items: ReadonlyArray<T>,
  getAccount: (item: T) => string,
  closedAccounts: ReadonlyArray<string>,
  includeClosed: boolean
): T[] {
  if (includeClosed || closedAccounts.length === 0) {
    return [...items];
  }
  return items.filter((item) => !isAccountClosed(getAccount(item), closedAccounts));
}
