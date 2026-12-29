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
  test("isPillarNavActive maps pillar routes to the 5 pillars", () => {
    expect(isPillarNavActive("today", "/")).toBe(true);
    expect(isPillarNavActive("today", "/wealth")).toBe(false);

    expect(isPillarNavActive("spend", "/spend")).toBe(true);
    expect(isPillarNavActive("spend", "/accounts/Assets:Bank")).toBe(true);

    expect(isPillarNavActive("wealth", "/wealth")).toBe(true);

    expect(isPillarNavActive("plan", "/plan")).toBe(true);

    expect(isPillarNavActive("data", "/data")).toBe(true);
  });

  test("isPillarNavActive strips basePath when configured", () => {
    expect(isPillarNavActive("today", "/paisa/", "/paisa")).toBe(true);
    expect(isPillarNavActive("plan", "/paisa/plan", "/paisa")).toBe(true);
  });

  test("resolveLayoutHref maps legacy/classic routes to 5-pillar routes", () => {
    expect(resolveLayoutHref("/cash-flow?tab=budget")).toBe("/spend?tab=budget");
    expect(resolveLayoutHref("/cash-flow?tab=income")).toBe("/spend?tab=income");
    expect(resolveLayoutHref("/cash-flow?tab=sankey")).toBe("/spend?tab=cashflow&view=sankey");
    expect(resolveLayoutHref("/transactions")).toBe("/spend?tab=activity");
    expect(resolveLayoutHref("/planning?tab=goals")).toBe("/plan?tab=goals");
    expect(resolveLayoutHref("/planning?tab=whatif")).toBe("/plan?tab=projection&view=whatif");
    expect(resolveLayoutHref("/planning?tab=buckets")).toBe("/plan?tab=projection&view=buckets");
    expect(resolveLayoutHref("/tax?tab=schedule_fa")).toBe("/plan?tab=tax_lots&view=schedule_fa");
    expect(resolveLayoutHref("/tax?tab=lot_explorer")).toBe("/plan?tab=tax_lots");
    expect(resolveLayoutHref("/tax?tab=tax_planner")).toBe("/plan?tab=tax_schedules");
    expect(resolveLayoutHref("/tax?tab=schedule_al")).toBe(
      "/plan?tab=tax_schedules&view=schedule_al"
    );
    expect(resolveLayoutHref("/market-data")).toBe("/data?tab=prices");
    expect(resolveLayoutHref("/market-data?tab=fx")).toBe("/data?tab=prices&view=fx");
    expect(resolveLayoutHref("/ledger?tab=sheets")).toBe("/data?tab=sheets");
    expect(resolveLayoutHref("/wealth?tab=assets")).toBe("/wealth?tab=assets");
    expect(resolveLayoutHref("/wealth?tab=portfolio")).toBe(
      "/wealth?tab=allocation&view=portfolio"
    );
    expect(resolveLayoutHref("/wealth?tab=inv_timeline")).toBe("/wealth?tab=inv_timeline");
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
