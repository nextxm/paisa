import { describe, expect, test } from "bun:test";
import {
  FEATURE_MODULES,
  getPillarFeatureGroups,
  isFeatureEnabled,
  normalizeFeaturesForSave,
  type FeaturesConfig
} from "./features";

describe("features", () => {
  test("tax_planner and schedule_al default to disabled when omitted", () => {
    const empty: FeaturesConfig = {};
    expect(isFeatureEnabled(empty, "tax", "harvest")).toBe(true);
    expect(isFeatureEnabled(empty, "tax", "lot_explorer")).toBe(true);
    expect(isFeatureEnabled(empty, "tax", "tax_planner")).toBe(false);
    expect(isFeatureEnabled(empty, "tax", "schedule_al")).toBe(false);
  });

  test("explicitly enabling default-disabled tax tabs turns them on", () => {
    const cfg: FeaturesConfig = {
      tax: {
        tabs: {
          tax_planner: true,
          schedule_al: true
        }
      }
    };
    expect(isFeatureEnabled(cfg, "tax", "tax_planner")).toBe(true);
    expect(isFeatureEnabled(cfg, "tax", "schedule_al")).toBe(true);
  });

  test("normalizeFeaturesForSave preserves true for default-disabled tabs and omits false", () => {
    const normalized = normalizeFeaturesForSave({
      tax: {
        tabs: {
          harvest: true,
          capital_gains: false,
          tax_planner: true,
          schedule_al: false
        }
      }
    });

    expect(normalized).toEqual({
      tax: {
        tabs: {
          capital_gains: false,
          tax_planner: true
        }
      }
    });
  });

  test("getPillarFeatureGroups covers every tab in FEATURE_MODULES", () => {
    const expected = new Set(FEATURE_MODULES.flatMap((m) => m.tabs.map((t) => `${m.id}.${t.id}`)));
    const actual = new Set(
      getPillarFeatureGroups().flatMap((g) => g.items.map((i) => `${i.moduleId}.${i.tab.id}`))
    );
    expect(actual).toEqual(expected);
  });
});
