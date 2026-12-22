import { writable } from "svelte/store";

export type UiLayoutMode = "classic" | "pillars";
export type NavPosition = "top" | "left";
export type PillarId = "today" | "spend" | "wealth" | "plan" | "data";

export const UI_LAYOUT_STORAGE_KEY = "paisa-ui-layout";
export const NAV_POSITION_STORAGE_KEY = "paisa-nav-position";
export const SIDEBAR_COLLAPSED_STORAGE_KEY = "paisa-sidebar-collapsed";

function readInitialLayout(): UiLayoutMode {
  if (typeof window === "undefined") return "pillars";
  try {
    const saved = localStorage.getItem(UI_LAYOUT_STORAGE_KEY);
    return saved === "classic" ? "classic" : "pillars";
  } catch {
    return "pillars";
  }
}

function readInitialNavPosition(): NavPosition {
  if (typeof window === "undefined") return "top";
  try {
    const saved = localStorage.getItem(NAV_POSITION_STORAGE_KEY);
    return saved === "left" ? "left" : "top";
  } catch {
    return "top";
  }
}

function readInitialSidebarCollapsed(): boolean {
  if (typeof window === "undefined") return false;
  try {
    return localStorage.getItem(SIDEBAR_COLLAPSED_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

export const uiLayout = writable<UiLayoutMode>(readInitialLayout());
export const navPosition = writable<NavPosition>(readInitialNavPosition());
export const sidebarCollapsed = writable<boolean>(readInitialSidebarCollapsed());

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

export function setNavPosition(pos: NavPosition): void {
  navPosition.set(pos);
  if (typeof window !== "undefined") {
    try {
      localStorage.setItem(NAV_POSITION_STORAGE_KEY, pos);
    } catch {
      // ignore storage errors
    }
  }
}

export function toggleNavPosition(current: NavPosition): NavPosition {
  const next: NavPosition = current === "top" ? "left" : "top";
  setNavPosition(next);
  return next;
}

export function setSidebarCollapsed(collapsed: boolean): void {
  sidebarCollapsed.set(collapsed);
  if (typeof window !== "undefined") {
    try {
      localStorage.setItem(SIDEBAR_COLLAPSED_STORAGE_KEY, collapsed ? "1" : "0");
    } catch {
      // ignore storage errors
    }
  }
}

export function toggleSidebarCollapsed(current: boolean): boolean {
  const next = !current;
  setSidebarCollapsed(next);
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

export function resolveLayoutHref(href: string, mode: UiLayoutMode): string {
  if (mode === "classic") return href;
  const [pathPart, queryPart = ""] = href.split("?");
  const params = new URLSearchParams(queryPart);
  const tab = params.get("tab") || "";

  if (pathPart === "/transactions") return "/spend?tab=activity";
  if (pathPart === "/cash-flow") {
    if (tab === "expenses" || tab === "budget" || tab === "recurring") {
      return `/spend?tab=${tab}`;
    }
    if (tab === "statement" || tab === "sankey" || tab === "income") {
      return `/spend?tab=cashflow&view=${tab}`;
    }
    return "/spend?tab=cashflow";
  }
  if (pathPart === "/planning") {
    if (tab === "goals" || tab === "whatif" || tab === "drawdown") {
      return `/plan?tab=fire&view=${tab}`;
    }
    return "/plan?tab=fire";
  }
  if (pathPart === "/reports") return "/plan?tab=review";
  if (pathPart === "/tax") {
    if (tab === "tax_planner") return "/plan?tab=tax_schedules";
    if (tab === "schedule_al") return "/plan?tab=tax_schedules&view=schedule_al";
    if (tab === "harvest" || tab === "capital_gains" || tab === "schedule_fa") {
      return `/plan?tab=tax_lots&view=${tab}`;
    }
    return "/plan?tab=tax_lots";
  }
  if (pathPart === "/ledger") {
    if (tab === "editor" || tab === "health") {
      return `/data?tab=${tab}`;
    }
    if (tab === "sheets") {
      return "/data?tab=import&view=sheets";
    }
    return "/data?tab=import";
  }
  if (pathPart === "/market-data") {
    if (tab === "fx") return "/data?tab=prices&view=fx";
    return "/data?tab=prices";
  }
  if (pathPart === "/wealth") {
    if (tab === "assets") return "/wealth?tab=overview&view=assets";
    if (tab === "portfolio") return "/wealth?tab=allocation&view=portfolio";
    if (tab === "inv_timeline") return "/spend?tab=cashflow&view=inv_timeline";
  }
  return href;
}
