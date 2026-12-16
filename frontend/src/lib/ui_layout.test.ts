import { describe, expect, test } from "bun:test";
import { isPillarNavActive } from "./ui_layout";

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
});
