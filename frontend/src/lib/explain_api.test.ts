import { afterEach, describe, expect, test } from "bun:test";
import { fetchExplain } from "./explain_api";

describe("explain_api", () => {
  const originalFetch = globalThis.fetch;

  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  test("fetchExplain requests /api/explain with encoded query params", async () => {
    const requestedUrls: string[] = [];
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      const url = String(input);
      requestedUrls.push(url);
      expect(url).toContain("/api/explain?");
      expect(url).toContain("metric=networth");
      expect(url).toContain("as_of_date=2026-12-01");
      return new Response(
        JSON.stringify({
          metric: "networth",
          title: "Net Worth",
          formula: "Assets - Liabilities",
          value: 1000,
          steps: []
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }) as unknown as typeof fetch;

    const data = await fetchExplain({ metric: "networth", asOfDate: "2026-12-01" });
    expect(data.metric).toBe("networth");
    expect(data.title).toBe("Net Worth");
    expect(requestedUrls.length).toBe(1);
  });
});
