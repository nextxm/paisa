import { describe, expect, test } from "bun:test";
import {
  ALL_SECTIONS,
  CONFIG_GROUPS,
  DEFAULT_SECTION_ID,
  filterConfigGroups
} from "./config_sections";

describe("config_sections", () => {
  test("DEFAULT_SECTION_ID exists in ALL_SECTIONS", () => {
    expect(ALL_SECTIONS.some((s) => s.id === DEFAULT_SECTION_ID)).toBe(true);
  });

  test("all section ids and schemaKeys are unique", () => {
    const ids = ALL_SECTIONS.map((s) => s.id);
    expect(new Set(ids).size).toBe(ids.length);

    const allKeys = ALL_SECTIONS.flatMap((s) => s.schemaKeys);
    expect(new Set(allKeys).size).toBe(allKeys.length);
    expect(allKeys).toContain("auto_sync_on_change");
    expect(allKeys).toContain("sync_interval");
    expect(allKeys).toContain("tax");
  });

  test("CONFIG_GROUPS flatten to ALL_SECTIONS and lead with Essentials", () => {
    expect(CONFIG_GROUPS.length).toBe(3);
    expect(CONFIG_GROUPS[0].label).toBe("Essentials");
    expect(ALL_SECTIONS.length).toBe(
      CONFIG_GROUPS.reduce((sum, group) => sum + group.sections.length, 0)
    );
  });

  test("advancedSchemaKeys are subsets of schemaKeys", () => {
    for (const sec of ALL_SECTIONS) {
      for (const advKey of sec.advancedSchemaKeys || []) {
        expect(sec.schemaKeys).toContain(advKey);
      }
    }
  });

  test("filterConfigGroups filters by label, description, or schemaKey", () => {
    expect(filterConfigGroups(CONFIG_GROUPS, "")).toEqual(CONFIG_GROUPS);

    const byKey = filterConfigGroups(CONFIG_GROUPS, "db_path");
    expect(byKey.length).toBe(1);
    expect(byKey[0].sections.map((s) => s.id)).toEqual(["core-setup"]);

    const byLabel = filterConfigGroups(CONFIG_GROUPS, "tax");
    expect(byLabel.some((g) => g.sections.some((s) => s.id === "tax"))).toBe(true);

    expect(filterConfigGroups(CONFIG_GROUPS, "nonexistent-setting-xyz")).toEqual([]);
  });
});
