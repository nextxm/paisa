import { writable } from "svelte/store";

export type UiLayoutMode = "classic" | "pillars";
export type PillarId = "today" | "spend" | "wealth" | "plan" | "data";

export const UI_LAYOUT_STORAGE_KEY = "paisa-ui-layout";

function readInitialLayout(): UiLayoutMode {
  if (typeof window === "undefined") return "classic";
  try {
    const saved = localStorage.getItem(UI_LAYOUT_STORAGE_KEY);
    return saved === "pillars" ? "pillars" : "classic";
  } catch {
    return "classic";
  }
}

export const uiLayout = writable<UiLayoutMode>(readInitialLayout());

export function setUiLayout(mode: UiLayoutMode): void {
  uiLayout.set(mode);
  if (typeof window !== "undefined") {
    try {
      localStorage.setItem(UI_LAYOUT_STORAGE_KEY, mode);
    } catch {
      // ignore storage errors
    }
  }
}

export function toggleUiLayout(current: UiLayoutMode): UiLayoutMode {
  const next: UiLayoutMode = current === "classic" ? "pillars" : "classic";
  setUiLayout(next);
  return next;
}

const PILLAR_ROUTE_PREFIXES: Record<PillarId, readonly string[]> = {
  today: ["/"],
  spend: ["/spend", "/transactions", "/cash-flow", "/accounts"],
  wealth: ["/wealth"],
  plan: ["/plan", "/planning", "/tax", "/reports"],
  data: ["/data", "/ledger", "/market-data"]
};

export function isPillarNavActive(pillarId: PillarId, pathname: string, basePath = ""): boolean {
  const normalized =
    basePath && pathname.startsWith(basePath) ? pathname.slice(basePath.length) || "/" : pathname;
  if (pillarId === "today") {
    return normalized === "/" || normalized === "";
  }
  return PILLAR_ROUTE_PREFIXES[pillarId].some((prefix) => normalized.startsWith(prefix));
}
