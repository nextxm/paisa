import { describe, expect, test } from "bun:test";
import { get } from "svelte/store";
import { appendAsOfParam, globalAsOfDate, setGlobalAsOfDate, todayISODate } from "./as_of_date";

describe("as_of_date helpers", () => {
  test("appendAsOfParam appends query parameter when valid YYYY-MM-DD", () => {
    expect(appendAsOfParam("/api/dashboard", "2025-01-31")).toBe(
      "/api/dashboard?as_of_date=2025-01-31"
    );
    expect(appendAsOfParam("/api/networth?report_currency=USD", "2025-01-31")).toBe(
      "/api/networth?report_currency=USD&as_of_date=2025-01-31"
    );
  });

  test("appendAsOfParam ignores empty or malformed dates", () => {
    expect(appendAsOfParam("/api/dashboard", "")).toBe("/api/dashboard");
    expect(appendAsOfParam("/api/dashboard", "2025-1-1")).toBe("/api/dashboard");
  });

  test("setGlobalAsOfDate updates store and normalizes today or invalid dates to empty", () => {
    setGlobalAsOfDate("2025-03-15");
    expect(get(globalAsOfDate)).toBe("2025-03-15");
    setGlobalAsOfDate(todayISODate());
    expect(get(globalAsOfDate)).toBe("");
    setGlobalAsOfDate("");
    expect(get(globalAsOfDate)).toBe("");
  });
});
