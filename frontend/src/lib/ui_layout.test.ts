import { describe, expect, test } from "bun:test";
import { get } from "svelte/store";
import {
  isPillarNavActive,
  navPosition,
  resolveLayoutHref,
  setNavPosition,
  setSidebarCollapsed,
  sidebarCollapsed,
  toggleNavPosition,
  toggleSidebarCollapsed
} from "./ui_layout";

describe("ui_layout", () => {
  test("isPillarNavActive maps classic and pillar routes to the 5 pillars", () => {
    expect(isPillarNavActive("today", "/")).toBe(true);
    expect(isPillarNavActive("today", "/wealth")).toBe(false);

    expect(isPillarNavActive("spend", "/transactions")).toBe(true);
    expect(isPillarNavActive("spend", "/cash-flow")).toBe(true);
    expect(isPillarNavActive("spend", "/accounts/Assets:Bank")).toBe(true);

    expect(isPillarNavActive("wealth", "/wealth")).toBe(true);

    expect(isPillarNavActive("plan", "/planning")).toBe(true);
    expect(isPillarNavActive("plan", "/tax")).toBe(true);
    expect(isPillarNavActive("plan", "/reports")).toBe(true);

    expect(isPillarNavActive("data", "/ledger")).toBe(true);
    expect(isPillarNavActive("data", "/market-data")).toBe(true);
  });

  test("isPillarNavActive strips basePath when configured", () => {
    expect(isPillarNavActive("today", "/paisa/", "/paisa")).toBe(true);
    expect(isPillarNavActive("plan", "/paisa/tax", "/paisa")).toBe(true);
  });

  test("resolveLayoutHref maps classic routes in pillars mode and preserves classic mode", () => {
    expect(resolveLayoutHref("/cash-flow?tab=budget", "classic")).toBe("/cash-flow?tab=budget");
    expect(resolveLayoutHref("/cash-flow?tab=budget", "pillars")).toBe("/spend?tab=budget");
    expect(resolveLayoutHref("/cash-flow?tab=sankey", "pillars")).toBe(
      "/spend?tab=cashflow&view=sankey"
    );
    expect(resolveLayoutHref("/transactions", "pillars")).toBe("/spend?tab=activity");
    expect(resolveLayoutHref("/tax?tab=schedule_fa", "pillars")).toBe(
      "/plan?tab=tax_lots&view=schedule_fa"
    );
    expect(resolveLayoutHref("/tax?tab=lot_explorer", "pillars")).toBe("/plan?tab=tax_lots");
    expect(resolveLayoutHref("/tax?tab=tax_planner", "pillars")).toBe("/plan?tab=tax_schedules");
    expect(resolveLayoutHref("/tax?tab=schedule_al", "pillars")).toBe(
      "/plan?tab=tax_schedules&view=schedule_al"
    );
    expect(resolveLayoutHref("/market-data", "pillars")).toBe("/data?tab=prices");
    expect(resolveLayoutHref("/market-data?tab=fx", "pillars")).toBe("/data?tab=prices&view=fx");
    expect(resolveLayoutHref("/ledger?tab=sheets", "pillars")).toBe("/data?tab=import&view=sheets");
    expect(resolveLayoutHref("/wealth?tab=portfolio", "pillars")).toBe(
      "/wealth?tab=allocation&view=portfolio"
    );
    expect(resolveLayoutHref("/wealth?tab=inv_timeline", "pillars")).toBe(
      "/spend?tab=cashflow&view=inv_timeline"
    );
  });

  test("navPosition and sidebarCollapsed toggle and persist state", () => {
    setNavPosition("top");
    expect(get(navPosition)).toBe("top");
    expect(toggleNavPosition("top")).toBe("left");
    expect(get(navPosition)).toBe("left");

    setSidebarCollapsed(false);
    expect(get(sidebarCollapsed)).toBe(false);
    expect(toggleSidebarCollapsed(false)).toBe(true);
    expect(get(sidebarCollapsed)).toBe(true);
  });
});
