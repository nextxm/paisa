export interface QueuedCaptureItem {
  id: string;
  createdAt: string;
  payload: {
    date: string;
    payee: string;
    narration: string;
    from_account: string;
    to_account: string;
    amount: string;
    commodity: string;
  };
}

const OUTBOX_STORAGE_KEY = "paisa-capture-outbox-v1";

/**
 * Selects top quick-tap source (checking/bank/card/cash) and expense accounts
 * from the runtime account list.
 */
export function pickQuickCaptureAccounts(accounts: string[]): {
  sources: string[];
  expenses: string[];
} {
  const unique = Array.from(new Set(accounts.filter(Boolean)));
  const sources: string[] = [];
  const expenses: string[] = [];

  for (const acc of unique) {
    const lower = acc.toLowerCase();
    if (
      lower.startsWith("assets:checking") ||
      lower.startsWith("assets:bank") ||
      lower.startsWith("assets:cash") ||
      lower.startsWith("assets:wallet") ||
      lower.startsWith("liabilities:credit") ||
      lower.startsWith("liabilities:card")
    ) {
      if (sources.length < 6) sources.push(acc);
    } else if (lower.startsWith("expenses:")) {
      if (expenses.length < 6) expenses.push(acc);
    }
  }

  if (sources.length === 0) {
    for (const acc of unique) {
      const lower = acc.toLowerCase();
      if (lower.startsWith("assets:") || lower.startsWith("liabilities:")) {
        sources.push(acc);
        if (sources.length >= 6) break;
      }
    }
  }

  return { sources, expenses };
}

export function shortAccountLabel(account: string): string {
  const parts = account.split(":");
  if (parts.length <= 1) return account;
  return parts[parts.length - 1] || account;
}

export function loadCaptureOutbox(): QueuedCaptureItem[] {
  if (typeof localStorage === "undefined") return [];
  try {
    const raw = localStorage.getItem(OUTBOX_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as QueuedCaptureItem[]) : [];
  } catch {
    return [];
  }
}

export function saveCaptureOutbox(items: QueuedCaptureItem[]): void {
  if (typeof localStorage === "undefined") return;
  try {
    localStorage.setItem(OUTBOX_STORAGE_KEY, JSON.stringify(items));
  } catch {
    // Ignore storage quota errors
  }
}

export function enqueueCaptureItem(payload: QueuedCaptureItem["payload"]): QueuedCaptureItem[] {
  const next: QueuedCaptureItem[] = [
    ...loadCaptureOutbox(),
    {
      id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      createdAt: new Date().toISOString(),
      payload
    }
  ];
  saveCaptureOutbox(next);
  return next;
}

export function removeCaptureItem(id: string): QueuedCaptureItem[] {
  const next = loadCaptureOutbox().filter((item) => item.id !== id);
  saveCaptureOutbox(next);
  return next;
}

export function isOfflineNetworkError(err: unknown): boolean {
  if (typeof navigator !== "undefined" && navigator.onLine === false) {
    return true;
  }
  return err instanceof TypeError;
}
