import { describe, expect, test } from "bun:test";
import {
  activeCollection,
  appendCollectionParam,
  getActiveCollection,
  setActiveCollection
} from "./collection";
import { get } from "svelte/store";

describe("collection", () => {
  test("setActiveCollection updates store and getActiveCollection", () => {
    setActiveCollection("daily");
    expect(get(activeCollection)).toBe("daily");
    expect(getActiveCollection()).toBe("daily");

    setActiveCollection("  ");
    expect(get(activeCollection)).toBe("");
    expect(getActiveCollection()).toBe("");
  });

  test("appendCollectionParam appends query parameter when non-empty", () => {
    expect(appendCollectionParam("/api/dashboard", "")).toBe("/api/dashboard");
    expect(appendCollectionParam("/api/dashboard", "daily")).toBe(
      "/api/dashboard?collection=daily"
    );
    expect(appendCollectionParam("/api/dashboard?as_of_date=2026-12-01", "daily")).toBe(
      "/api/dashboard?as_of_date=2026-12-01&collection=daily"
    );
  });
});
