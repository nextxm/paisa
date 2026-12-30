import dayjs from "dayjs";
import { base } from "$app/paths";
import { writable } from "svelte/store";
import type { components } from "./api.gen";
import { getActiveCollection, type CollectionConfig } from "./collection";
import type { FeaturesConfig } from "./features";

export type ApiConfigResponse = components["schemas"]["ConfigResponse"] & {
  closed_account_dates?: Record<string, string>;
  config: components["schemas"]["RuntimeConfigPayload"] & {
    currencies?: string[];
    collections?: CollectionConfig[];
  };
};
export type ApiAccountTreeResponse = components["schemas"]["AccountTreeResponse"];
export type ApiSetupCheckResponse = components["schemas"]["SetupCheckResponse"];
export type ApiAlertsResponse = components["schemas"]["AlertsResponse"];
export type ApiJob = components["schemas"]["Job"];
export type ApiSyncRequest = components["schemas"]["SyncRequest"];
export type ApiSyncResponse = components["schemas"]["SyncResponse"];
export type ApiTransactionsResponse = components["schemas"]["TransactionsResponse"];

export type Posting = components["schemas"]["Posting"];
export type Transaction = components["schemas"]["Transaction"];
export type AssetBreakdown = components["schemas"]["AssetBreakdown"];
export type DashboardResponse = components["schemas"]["DashboardResponse"];

let activeLoadingRequests = 0;
export const isDataLoading = writable(false);

function beginDataLoad() {
  activeLoadingRequests += 1;
  if (activeLoadingRequests === 1) {
    isDataLoading.set(true);
  }
}

function endDataLoad() {
  activeLoadingRequests = Math.max(0, activeLoadingRequests - 1);
  if (activeLoadingRequests === 0) {
    isDataLoading.set(false);
  }
}

export function appPath(path: string): string {
  return `${base}${path}`;
}

export interface JournalWatcherStatus {
  enabled: boolean;
  active: boolean;
  last_error?: string;
  watched_dirs?: string[];
}

export interface RuntimeState {
  defaultCurrency: string;
  currencies: string[];
  locale: string;
  ledgerCli: string;
  readonly: boolean;
  accounts: string[];
  closedAccounts: string[];
  closedAccountDates: Record<string, string>;
  commodities: string[];
  lastPriceUpdate: string;
  lastJournalSync: string;
  isJournalDirty: boolean;
  journalWatcher: JournalWatcherStatus;
  now: string | null;
  obscure: boolean;
  loaded: boolean;
  features: FeaturesConfig;
  collections: CollectionConfig[];
}

export const featuresStore = writable<FeaturesConfig>({});

export const runtime: RuntimeState = {
  defaultCurrency: "INR",
  currencies: ["INR"],
  locale: "en-IN",
  ledgerCli: "ledger",
  readonly: false,
  accounts: [],
  closedAccounts: [],
  closedAccountDates: {},
  commodities: [],
  lastPriceUpdate: "",
  lastJournalSync: "",
  isJournalDirty: false,
  journalWatcher: { enabled: true, active: false },
  now: null,
  obscure: false,
  loaded: false,
  features: {},
  collections: []
};

export function initObscureFromStorage(): boolean {
  try {
    runtime.obscure = localStorage.getItem("paisa-v2-obscure") === "true";
  } catch {
    runtime.obscure = false;
  }
  return runtime.obscure;
}

export function toggleObscure(): boolean {
  runtime.obscure = !runtime.obscure;
  try {
    localStorage.setItem("paisa-v2-obscure", String(runtime.obscure));
  } catch {}
  return runtime.obscure;
}

export async function loadRuntimeConfig(): Promise<RuntimeState> {
  initObscureFromStorage();
  try {
    const activeCol = getActiveCollection();
    const res = await fetch(appPath("/api/config"), {
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        ...authHeaders(),
        ...(activeCol ? { "X-Collection": activeCol } : {})
      }
    });
    if (
      res.status === 401 &&
      typeof window !== "undefined" &&
      !window.location.pathname.endsWith("/login")
    ) {
      try {
        localStorage.removeItem("token");
        localStorage.removeItem("paisa_authenticated");
      } catch {}
      window.location.href = appPath("/login");
      return runtime;
    }
    if (res.ok) {
      const data = (await res.json()) as ApiConfigResponse & {
        last_journal_sync?: string;
        is_journal_dirty?: boolean;
        journal_watcher?: JournalWatcherStatus;
      };
      if (data.config?.default_currency) {
        runtime.defaultCurrency = data.config.default_currency;
      }
      const cfgCurrencies = Array.isArray(data.config?.currencies) ? data.config.currencies : [];
      runtime.currencies = Array.from(
        new Set([runtime.defaultCurrency, ...cfgCurrencies].filter(Boolean))
      );
      if (data.config?.locale) {
        runtime.locale = data.config.locale;
      }
      if (typeof data.config?.ledger_cli === "string" && data.config.ledger_cli) {
        runtime.ledgerCli = data.config.ledger_cli;
      }
      runtime.readonly = Boolean(data.config?.readonly);
      runtime.features = (data.config?.features as FeaturesConfig) || {};
      featuresStore.set(runtime.features);
      runtime.collections = Array.isArray(data.config?.collections) ? data.config.collections : [];
      runtime.accounts = data.accounts || [];
      runtime.closedAccounts = data.closed_accounts || [];
      runtime.closedAccountDates = data.closed_account_dates || {};
      runtime.commodities = Array.isArray(data.commodities) ? data.commodities : [];
      runtime.lastPriceUpdate = data.last_price_update ?? "";
      runtime.lastJournalSync = data.last_journal_sync ?? "";
      runtime.isJournalDirty = Boolean(data.is_journal_dirty);
      runtime.journalWatcher = data.journal_watcher ?? { enabled: true, active: false };
      runtime.now = data.now ?? null;
      runtime.loaded = true;
    }
  } catch {
    // Keep defaults if backend config endpoint is unavailable
  }
  return runtime;
}

export function authHeaders(): Record<string, string> {
  try {
    const token = localStorage.getItem("token");
    return token ? { "X-Auth": token } : {};
  } catch {
    return {};
  }
}

export async function logout(): Promise<void> {
  try {
    const headers = authHeaders();
    await fetch(appPath("/api/auth/logout"), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...headers }
    }).catch(() => {});
    localStorage.removeItem("token");
    localStorage.removeItem("paisa_authenticated");
  } catch {}
  if (typeof window !== "undefined" && !window.location.pathname.endsWith("/login")) {
    window.location.href = appPath("/login");
  }
}

export interface ApiRequestOptions extends Omit<RequestInit, "body"> {
  body?: unknown;
  background?: boolean;
  skipAuthRedirect?: boolean;
}

async function extractErrorMessage(res: Response): Promise<string> {
  const fallback = `${res.status} ${res.statusText}`.trim();
  const text = await res.text().catch(() => "");
  if (!text) return fallback;
  try {
    const parsed = JSON.parse(text) as {
      error?: string | { message?: string };
      message?: string;
    };
    if (typeof parsed.error === "string" && parsed.error) return parsed.error;
    if (parsed.error && typeof parsed.error === "object" && parsed.error.message) {
      return parsed.error.message;
    }
    if (typeof parsed.message === "string" && parsed.message) return parsed.message;
  } catch {
    // Plain text response; use it directly below.
  }
  return text || fallback;
}

export async function apiRequest<T>(path: string, options: ApiRequestOptions = {}): Promise<T> {
  const { background = false, skipAuthRedirect = false, body, headers, ...rest } = options;
  if (!background) {
    beginDataLoad();
  }
  try {
    const isFormData = typeof FormData !== "undefined" && body instanceof FormData;
    const serializedBody =
      body === undefined
        ? undefined
        : isFormData || typeof body === "string"
          ? (body as BodyInit)
          : JSON.stringify(body);

    const activeCol = getActiveCollection();
    const mergedHeaders: Record<string, string> = {
      Accept: "application/json",
      ...authHeaders(),
      ...(activeCol ? { "X-Collection": activeCol } : {}),
      ...(headers as Record<string, string> | undefined)
    };
    if (serializedBody !== undefined && !isFormData && !mergedHeaders["Content-Type"]) {
      mergedHeaders["Content-Type"] = "application/json";
    }

    const targetPath = path.startsWith("/") ? appPath(path) : path;
    const res = await fetch(targetPath, {
      credentials: "same-origin",
      ...rest,
      headers: mergedHeaders,
      body: serializedBody
    });
    if (
      !skipAuthRedirect &&
      res.status === 401 &&
      typeof window !== "undefined" &&
      !window.location.pathname.endsWith("/login")
    ) {
      try {
        localStorage.removeItem("token");
        localStorage.removeItem("paisa_authenticated");
      } catch {}
      window.location.href = appPath("/login");
      throw new Error("Unauthorized");
    }
    if (!res.ok) {
      throw new Error(await extractErrorMessage(res));
    }
    if (res.status === 204) {
      return undefined as T;
    }
    const text = await res.text();
    return (text ? JSON.parse(text) : {}) as T;
  } finally {
    if (!background) {
      endDataLoad();
    }
  }
}

export function apiGet<T>(
  path: string,
  options?: { background?: boolean; signal?: AbortSignal }
): Promise<T> {
  return apiRequest<T>(path, {
    method: "GET",
    background: options?.background,
    signal: options?.signal
  });
}

export function apiPost<T>(
  path: string,
  body?: unknown,
  options?: Omit<ApiRequestOptions, "method" | "body">
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: "POST", body });
}

export function apiPut<T>(
  path: string,
  body?: unknown,
  options?: Omit<ApiRequestOptions, "method" | "body">
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: "PUT", body });
}

export function apiPatch<T>(
  path: string,
  body?: unknown,
  options?: Omit<ApiRequestOptions, "method" | "body">
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: "PATCH", body });
}

export function apiDelete<T>(
  path: string,
  body?: unknown,
  options?: Omit<ApiRequestOptions, "method" | "body">
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: "DELETE", body });
}

export async function getFullConfig(options?: {
  background?: boolean;
}): Promise<Record<string, unknown>> {
  const background = options?.background === true;
  if (!background) {
    beginDataLoad();
  }
  try {
    const res = await fetch(appPath("/api/config"), {
      credentials: "same-origin",
      headers: { Accept: "application/json", ...authHeaders() }
    });
    if (!res.ok) {
      throw new Error(`${res.status} ${res.statusText}`);
    }
    const data = (await res.json()) as { config?: Record<string, unknown> };
    return data.config || (data as Record<string, unknown>);
  } finally {
    if (!background) {
      endDataLoad();
    }
  }
}

export async function updateConfig(
  config: Record<string, unknown>
): Promise<{ success: boolean; error?: string }> {
  beginDataLoad();
  const applyFeatures = () => {
    const nextFeatures = (config.features as FeaturesConfig) || {};
    runtime.features = nextFeatures;
    featuresStore.set(nextFeatures);
  };
  try {
    const data = await apiPost<components["schemas"]["SuccessResponse"]>("/api/config", config, {
      background: true
    });
    if (data.success) applyFeatures();
    return { success: Boolean(data.success) };
  } catch (e) {
    const msg = e instanceof Error ? e.message : "Save failed";
    return { success: false, error: msg };
  } finally {
    endDataLoad();
  }
}

export async function triggerSync(opts: ApiSyncRequest = { journal: true }): Promise<boolean> {
  try {
    const payload: ApiSyncRequest = {
      ...opts,
      force_prices: opts.force_prices ?? Boolean(opts.prices)
    };
    const res = await fetch(appPath("/api/sync"), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify(payload)
    });
    if (!res.ok) return false;
    const data = (await res.json().catch(() => ({}))) as ApiSyncResponse;
    if (!data.job_id) return true;

    // /api/sync returns 202 Accepted with a job_id; wait until the job reaches a terminal state.
    const deadline = Date.now() + 5 * 60 * 1000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 400));
      const jobRes = await fetch(appPath(`/api/jobs/${encodeURIComponent(data.job_id)}`), {
        credentials: "same-origin",
        headers: { Accept: "application/json", ...authHeaders() }
      });
      if (!jobRes.ok) return false;
      const job = (await jobRes.json().catch(() => ({}))) as Partial<ApiJob>;
      if (job.status === "completed") return true;
      if (job.status === "failed") return false;
    }
    return false;
  } catch {
    return false;
  }
}

export function formatMoney(amount: number, currency?: string): string {
  if (runtime.obscure) {
    return "••••••";
  }
  const safeAmount = Number.isFinite(amount) ? amount : 0;
  const curr = currency || runtime.defaultCurrency || "INR";
  const locale = runtime.locale || (curr.toUpperCase() === "INR" ? "en-IN" : "en-US");
  try {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency: curr,
      maximumFractionDigits: 0
    }).format(safeAmount);
  } catch {
    return `${Math.round(safeAmount).toLocaleString()} ${curr}`;
  }
}

export function formatShortDate(iso: string): string {
  const datePart = /^(\d{4}-\d{2}-\d{2})/.exec(iso || "");
  const d = datePart ? dayjs(datePart[1]) : dayjs(iso);
  return d.isValid() ? d.format("DD MMM YYYY") : iso;
}

export function getTheme(): "light" | "dark" {
  if (typeof document === "undefined") return "light";
  return document.documentElement.dataset.theme === "dark" ? "dark" : "light";
}

export function toggleTheme(): "light" | "dark" {
  const next = getTheme() === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = next;
  document.documentElement.style.colorScheme = next;
  try {
    localStorage.setItem("paisa-v2-theme", next);
  } catch {}
  return next;
}
