import dayjs from "dayjs";
import { base } from "$app/paths";
import { writable } from "svelte/store";
import { connectGetConfig, connectUpdateConfig } from "./connect";
import type { FeaturesConfig } from "./features";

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

export interface Posting {
  id?: number;
  date: string;
  account: string;
  amount: number;
  quantity?: number;
  commodity?: string;
  payee?: string;
  narration?: string;
  status?: string;
  tags?: string[];
  links?: string[];
  metadata?: Record<string, string>;
  note?: string;
}

export interface Transaction {
  id: number;
  date: string;
  payee: string;
  narration: string;
  status?: string;
  tags?: string[];
  links?: string[];
  metadata?: Record<string, string>;
  fileName?: string;
  beginLine?: number;
  endLine?: number;
  postings: Posting[];
}

export interface AssetBreakdown {
  group: string;
  marketAmount: number;
  investmentAmount?: number;
  withdrawalAmount?: number;
  balanceUnits?: number;
  gainAmount?: number;
  xirr?: number;
  absoluteReturn?: number;
  inactive?: boolean;
  originalBalances?: Array<{ amount: number; currency: string }>;
}

export interface DashboardResponse {
  networth?: {
    xirr?: number;
    networth?: {
      balanceAmount: number;
      netInvestmentAmount: number;
      gainAmount: number;
    };
  };
  checkingBalances?: {
    asset_breakdowns?: Record<string, AssetBreakdown>;
  };
  investmentIncome?: {
    ttm_dividend?: number;
    ttm_interest?: number;
  };
  cashFlows?: Array<{
    date: string;
    income: number;
    expenses: number;
    investment: number;
    balance: number;
  }>;
  budget?: {
    budgetsByMonth?: Record<
      string,
      {
        accounts: Array<{
          account: string;
          forecast: number;
          actual: number;
          available: number;
        }>;
      }
    >;
  };
  goalSummaries?: Array<{
    id: string;
    name: string;
    type: string;
    current: number;
    target: number;
    targetDate: string;
  }>;
  transactionSequences?: Array<{
    name?: string;
    payee?: string;
    narration?: string;
    account?: string;
    frequency?: string;
    next_date?: string;
  }>;
  expenses?: Record<string, Posting[]>;
  transactions?: Transaction[];
}

export interface RuntimeState {
  defaultCurrency: string;
  locale: string;
  ledgerCli: string;
  readonly: boolean;
  accounts: string[];
  closedAccounts: string[];
  commodities: string[];
  lastPriceUpdate: string;
  now: string | null;
  obscure: boolean;
  loaded: boolean;
  features: FeaturesConfig;
}

export const featuresStore = writable<FeaturesConfig>({});

export const runtime: RuntimeState = {
  defaultCurrency: "INR",
  locale: "en-IN",
  ledgerCli: "ledger",
  readonly: false,
  accounts: [],
  closedAccounts: [],
  commodities: [],
  lastPriceUpdate: "",
  now: null,
  obscure: false,
  loaded: false,
  features: {}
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
    const data = await connectGetConfig();
    if (data.config?.default_currency) {
      runtime.defaultCurrency = data.config.default_currency;
    }
    if (data.config?.locale) {
      runtime.locale = data.config.locale;
    }
    if (typeof data.config?.ledger_cli === "string" && data.config.ledger_cli) {
      runtime.ledgerCli = data.config.ledger_cli;
    }
    runtime.readonly = Boolean(data.config?.readonly);
    runtime.features = (data.config?.features as FeaturesConfig) || {};
    featuresStore.set(runtime.features);
    runtime.accounts = data.accounts || [];
    runtime.lastPriceUpdate = data.lastPriceUpdate ?? data.last_price_update ?? "";
    if (Array.isArray(data.commodities)) {
      runtime.commodities = data.commodities;
    } else if (Array.isArray(data.config?.commodities)) {
      runtime.commodities = (data.config.commodities as Array<{ name?: string }>)
        .map((c) => c?.name || "")
        .filter(Boolean);
    } else {
      runtime.commodities = [];
    }
    runtime.now = data.now ?? null;
    try {
      const closedRes = await fetch(appPath("/api/account/closed"), {
        credentials: "same-origin",
        headers: { Accept: "application/json", ...authHeaders() }
      });
      if (closedRes.ok) {
        const closedData = (await closedRes.json()) as { closed_accounts?: string[] };
        runtime.closedAccounts = closedData.closed_accounts || [];
      }
    } catch {
      runtime.closedAccounts = [];
    }
    runtime.loaded = true;
    return runtime;
  } catch {
    // Fall back to REST /api/config below.
  }
  try {
    const fallback = await fetch(appPath("/api/config"), {
      credentials: "same-origin",
      headers: { Accept: "application/json", ...authHeaders() }
    });
    if (fallback.ok) {
      const data = (await fallback.json()) as {
        config?: {
          default_currency?: string;
          locale?: string;
          ledger_cli?: string;
          readonly?: boolean;
          features?: FeaturesConfig;
        };
        accounts?: string[];
        closed_accounts?: string[];
        commodities?: string[];
        last_price_update?: string;
        now?: string | null;
      };
      if (data.config?.default_currency) {
        runtime.defaultCurrency = data.config.default_currency;
      }
      if (data.config?.locale) {
        runtime.locale = data.config.locale;
      }
      if (data.config?.ledger_cli) {
        runtime.ledgerCli = data.config.ledger_cli;
      }
      runtime.readonly = Boolean(data.config?.readonly);
      runtime.features = data.config?.features || {};
      featuresStore.set(runtime.features);
      runtime.accounts = data.accounts || [];
      runtime.closedAccounts = data.closed_accounts || [];
      runtime.commodities = data.commodities || [];
      runtime.lastPriceUpdate = data.last_price_update || "";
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

    const mergedHeaders: Record<string, string> = {
      Accept: "application/json",
      ...authHeaders(),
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

export function apiGet<T>(path: string, options?: { background?: boolean }): Promise<T> {
  return apiRequest<T>(path, { method: "GET", background: options?.background });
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
    const data = await connectUpdateConfig(config);
    if (data.success) applyFeatures();
    return { success: Boolean(data.success) };
  } catch (connectErr) {
    try {
      const data = await apiPost<{ success?: boolean }>("/api/config", config, {
        background: true
      });
      if (data.success) applyFeatures();
      return { success: Boolean(data.success) };
    } catch (e) {
      const msg =
        e instanceof Error
          ? e.message
          : connectErr instanceof Error
            ? connectErr.message
            : "Save failed";
      return { success: false, error: msg };
    }
  } finally {
    endDataLoad();
  }
}

export async function triggerSync(
  opts: {
    journal?: boolean;
    prices?: boolean;
    force_prices?: boolean;
    force_journal?: boolean;
    portfolios?: boolean;
  } = { journal: true }
): Promise<boolean> {
  try {
    const payload = {
      ...opts,
      force_prices: opts.force_prices ?? Boolean(opts.prices)
    };
    const res = await fetch(appPath("/api/sync"), {
      method: "POST",
      headers: { "Content-Type": "application/json", ...authHeaders() },
      body: JSON.stringify(payload)
    });
    if (!res.ok) return false;
    const data = (await res.json().catch(() => ({}))) as { job_id?: string };
    if (!data.job_id) return true;

    // /api/sync returns 202 Accepted with a job_id; wait until the job reaches a terminal state.
    const deadline = Date.now() + 5 * 60 * 1000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 400));
      const jobRes = await fetch(appPath(`/api/jobs/${encodeURIComponent(data.job_id)}`), {
        headers: { Accept: "application/json", ...authHeaders() }
      });
      if (!jobRes.ok) return false;
      const job = (await jobRes.json().catch(() => ({}))) as { status?: string };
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
  const curr = currency || runtime.defaultCurrency || "INR";
  const locale = runtime.locale || (curr === "INR" ? "en-IN" : "en-US");
  try {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency: curr,
      maximumFractionDigits: 0
    }).format(amount || 0);
  } catch {
    return `${Math.round(amount || 0).toLocaleString()} ${curr}`;
  }
}

export function formatShortDate(iso: string): string {
  const d = dayjs(iso);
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
