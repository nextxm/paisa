import dayjs from "dayjs";
import { evaluateBudgetPace, getMonthProgress, proratedMonthlyAmount } from "./budget_helpers";

export type ExplainMetric = "networth" | "xirr" | "asset_xirr" | "twr" | "alpha" | "budget_pace";

export interface ExplainRate {
  base: string;
  quote: string;
  rate: number | string;
  date: string;
  derived: boolean;
}

export interface ExplainStep {
  label: string;
  value: string;
  detail?: string;
}

export interface ExplainCashflow {
  date: string;
  amount: number | string;
  kind: "inflow" | "outflow" | "terminal" | string;
  note?: string;
}

export interface ExplainData {
  metric: ExplainMetric | string;
  title: string;
  formatted_value: string;
  formula: string;
  formula_notes?: string;
  window_start?: string | null;
  window_end: string;
  currency: string;
  steps: ExplainStep[];
  fx_rates?: ExplainRate[];
  cashflows?: ExplainCashflow[];
}

export interface FetchExplainParams {
  metric: "networth" | "xirr" | "asset_xirr" | "twr" | "alpha";
  scope?: "networth" | "portfolio" | "account";
  account?: string;
  asOfDate?: string;
  reportCurrency?: string;
  benchmark?: string;
}

export function buildExplainUrl(params: FetchExplainParams): string {
  const qs = new URLSearchParams();
  qs.set("metric", params.metric);
  if (params.scope) qs.set("scope", params.scope);
  if (params.account) qs.set("account", params.account);
  if (params.asOfDate) qs.set("as_of_date", params.asOfDate);
  if (params.reportCurrency) qs.set("report_currency", params.reportCurrency);
  if (params.benchmark) qs.set("benchmark", params.benchmark);
  return `/api/explain?${qs.toString()}`;
}

function formatAmount(amount: number, currency: string): string {
  try {
    return new Intl.NumberFormat(undefined, {
      style: "currency",
      currency,
      maximumFractionDigits: 2
    }).format(amount);
  } catch {
    return `${amount.toFixed(2)} ${currency}`;
  }
}

export function buildBudgetPaceExplain(opts: {
  account: string;
  forecast: number;
  actual: number;
  available: number;
  rollover?: number;
  cadence?: string;
  sinkingFund?: boolean;
  selectedMonth: string;
  currency?: string;
  now?: Date;
}): ExplainData {
  const currency = opts.currency || "INR";
  const progress = getMonthProgress(opts.selectedMonth, opts.now);
  const pace = evaluateBudgetPace(
    {
      forecast: opts.forecast,
      actual: opts.actual,
      available: opts.available,
      rollover: opts.rollover,
      cadence: opts.cadence,
      sinking_fund: opts.sinkingFund
    },
    progress
  );

  const monthStart = dayjs(`${opts.selectedMonth}-01`);
  const windowStart = monthStart.isValid() ? monthStart.format("YYYY-MM-DD") : opts.selectedMonth;
  const windowEnd = monthStart.isValid()
    ? progress.isCurrentMonth
      ? dayjs(opts.now ?? new Date()).format("YYYY-MM-DD")
      : monthStart.endOf("month").format("YYYY-MM-DD")
    : opts.selectedMonth;

  const rollover = Math.max(0, Number(opts.rollover) || 0);
  const effectiveBudget = opts.sinkingFund ? opts.forecast + rollover : opts.forecast;
  const isNonMonthly = opts.cadence === "quarterly" || opts.cadence === "annual";

  const formula = opts.sinkingFund
    ? "Spent % = Actual / (Target + Rollover Reserve) × 100"
    : isNonMonthly
      ? "Spent % = Actual / Target × 100  (non-monthly cadence exempt from mid-month pace alerts)"
      : "Spent % = Actual / Target × 100;  Variance = Spent % - Elapsed %;  Projected = (Actual / Days Elapsed) × Total Days";

  const formulaNotes = opts.sinkingFund
    ? "Sinking funds carry forward unspent reserves across months and only flag Over Budget when available balance drops below zero."
    : "Monthly budgets flag Ahead of Pace when Spent % exceeds Month Elapsed % by more than 10 percentage points, and Over Budget when Actual exceeds Target.";

  const steps: ExplainStep[] = [
    { label: "Status", value: pace.label },
    { label: "Budget Target", value: formatAmount(opts.forecast, currency) }
  ];

  if (isNonMonthly && opts.cadence) {
    steps.push({
      label: `Prorated Monthly (${opts.cadence})`,
      value: formatAmount(proratedMonthlyAmount(opts.forecast, opts.cadence), currency)
    });
  }
  if (rollover > 0) {
    steps.push({
      label: "Carried-Forward Reserve",
      value: formatAmount(rollover, currency),
      detail: `Effective budget: ${formatAmount(effectiveBudget, currency)}`
    });
  }

  steps.push(
    {
      label: "Actual Spent",
      value: `${formatAmount(opts.actual, currency)} (${pace.spentPct.toFixed(1)}%)`
    },
    {
      label: opts.available >= 0 ? "Remaining" : "Over by",
      value: formatAmount(Math.abs(opts.available), currency)
    },
    {
      label: "Month Progress",
      value: `${progress.daysElapsed} / ${progress.totalDays} days (${progress.elapsedPct.toFixed(1)}%)`
    }
  );

  if (!opts.sinkingFund && !isNonMonthly) {
    const sign = pace.variancePct >= 0 ? "+" : "";
    steps.push({
      label: "Pace Variance",
      value: `${sign}${pace.variancePct.toFixed(1)} pp`,
      detail: "Spent % minus Month Elapsed %"
    });
    if (progress.isCurrentMonth && progress.daysElapsed > 0) {
      steps.push({
        label: "Projected Month-End Spend",
        value: formatAmount(pace.projectedSpend, currency)
      });
    }
  }

  return {
    metric: "budget_pace",
    title: `Budget Pace (${opts.account.replace(/^Expenses:/, "")})`,
    formatted_value: `${pace.label} · ${pace.spentPct.toFixed(0)}%`,
    formula,
    formula_notes: formulaNotes,
    window_start: windowStart,
    window_end: windowEnd,
    currency,
    steps
  };
}
