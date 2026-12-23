import { beforeEach, describe, expect, mock, test } from "bun:test";

const gotoCalls: string[] = [];

mock.module("$app/navigation", () => ({
  goto: async (url: string) => {
    gotoCalls.push(url);
  }
}));

const { readTabParam, setTabParam, setViewParam } = await import("./tab_url");

describe("tab_url helpers", () => {
  beforeEach(() => {
    gotoCalls.length = 0;
  });

  test("readTabParam returns valid tab or falls back", () => {
    const valid = ["overview", "assets", "debt"] as const;
    expect(readTabParam(new URL("http://localhost/wealth?tab=assets"), valid, "overview")).toBe(
      "assets"
    );
    expect(readTabParam(new URL("http://localhost/wealth?tab=invalid"), valid, "overview")).toBe(
      "overview"
    );
    expect(readTabParam(new URL("http://localhost/wealth"), valid, "overview")).toBe("overview");
  });

  test("setTabParam updates query param, clears view, and omits default tab", () => {
    setTabParam(new URL("http://localhost/wealth?view=chart"), "assets", "overview");
    expect(gotoCalls).toEqual(["/wealth?tab=assets"]);

    gotoCalls.length = 0;
    setTabParam(new URL("http://localhost/wealth?tab=assets&view=table"), "overview", "overview");
    expect(gotoCalls).toEqual(["/wealth"]);

    gotoCalls.length = 0;
    setTabParam(new URL("http://localhost/wealth?tab=assets"), "assets", "overview");
    expect(gotoCalls).toEqual([]);
  });

  test("setViewParam updates view param and omits default view", () => {
    setViewParam(new URL("http://localhost/spend?tab=budget"), "table", "chart");
    expect(gotoCalls).toEqual(["/spend?tab=budget&view=table"]);

    gotoCalls.length = 0;
    setViewParam(new URL("http://localhost/spend?tab=budget&view=table"), "chart", "chart");
    expect(gotoCalls).toEqual(["/spend?tab=budget"]);
  });
});
