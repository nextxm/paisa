import { describe, expect, test } from "bun:test";
import {
  buildCustomColumnSpec,
  buildStatementHorizonsParam,
  flattenStatementRows,
  sortStatementRows,
  STATEMENT_PRESETS,
  type StatementRow
} from "./assets_statement_helpers";

describe("assets_statement_helpers", () => {
  test("buildStatementHorizonsParam deduplicates horizons from visible and custom columns", () => {
    const param = buildStatementHorizonsParam(
      ["symbol", "market_value", "chg_1d_abs", "chg_1d_pct", "irr_ytd", "val_2m"],
      [{ id: "since:2025-10-06", label: "Since 2025-10-06", kind: "since" }]
    );
    expect(param.split(",").sort()).toEqual(["1d", "2m", "since:2025-10-06", "ytd"]);
  });

  test("buildCustomColumnSpec validates date formats and builds specs", () => {
    expect(buildCustomColumnSpec("val", "bad-date")).toBe(null);
    expect(buildCustomColumnSpec("val", "2025-10-06")).toEqual({
      id: "val:2025-10-06",
      label: "Val 2025-10-06",
      kind: "val"
    });
    expect(buildCustomColumnSpec("since", "2025-10-06")).toEqual({
      id: "since:2025-10-06",
      label: "Since 2025-10-06",
      kind: "since"
    });
    expect(buildCustomColumnSpec("irr", "2026-01-01", "2025-01-01")).toBe(null);
    expect(buildCustomColumnSpec("irr", "2024-01-01", "2026-01-01")).toEqual({
      id: "irr:2024-01-01..2026-01-01",
      label: "IRR 2024-01-01..2026-01-01",
      kind: "irr"
    });
  });

  test("presets include market_value", () => {
    expect(STATEMENT_PRESETS.standard).toContain("market_value");
    expect(STATEMENT_PRESETS.performance).toContain("irr_3y");
    expect(STATEMENT_PRESETS.historical).toContain("val_3y");
  });

  test("flattenStatementRows respects expandedIds and depth", () => {
    const rows: StatementRow[] = [
      {
        id: "tax:eq",
        name: "Equities",
        kind: "group",
        shares: 0,
        native_quote: 0,
        quote: 0,
        purchase_price: 0,
        purchase_value: 100,
        market_value: 150,
        share_pct: 100,
        children: [
          {
            id: "a|NIFTY",
            name: "a",
            kind: "holding",
            commodity: "NIFTY",
            shares: 10,
            native_quote: 15,
            quote: 15,
            purchase_price: 10,
            purchase_value: 100,
            market_value: 150,
            share_pct: 100
          }
        ]
      }
    ];
    expect(flattenStatementRows(rows, new Set()).length).toBe(1);
    const expanded = flattenStatementRows(rows, new Set(["tax:eq"]));
    expect(expanded.length).toBe(2);
    expect(expanded[1].depth).toBe(1);
  });

  test("sortStatementRows sorts recursively and places missing values last", () => {
    const rows: StatementRow[] = [
      {
        id: "g1",
        name: "Alpha",
        kind: "group",
        shares: 0,
        native_quote: 0,
        quote: 0,
        purchase_price: 0,
        purchase_value: 100,
        market_value: 100,
        share_pct: 50,
        horizons: {
          "3y": { start_date: "", end_date: "", past_value: 50, abs_perf: 50, xirr: null }
        },
        children: [
          {
            id: "c1",
            name: "Low",
            kind: "holding",
            shares: 1,
            native_quote: 10,
            quote: 10,
            purchase_price: 10,
            purchase_value: 10,
            market_value: 20,
            share_pct: 10
          },
          {
            id: "c2",
            name: "High",
            kind: "holding",
            shares: 1,
            native_quote: 80,
            quote: 80,
            purchase_price: 80,
            purchase_value: 80,
            market_value: 80,
            share_pct: 40
          }
        ]
      },
      {
        id: "g2",
        name: "Beta",
        kind: "group",
        shares: 0,
        native_quote: 0,
        quote: 0,
        purchase_price: 0,
        purchase_value: 100,
        market_value: 200,
        share_pct: 50,
        horizons: {
          "3y": { start_date: "", end_date: "", past_value: 100, abs_perf: 100, xirr: 15.2 }
        }
      }
    ];

    const byMktDesc = sortStatementRows(rows, "market_value", false);
    expect(byMktDesc.map((r) => r.id)).toEqual(["g2", "g1"]);
    expect(byMktDesc[1].children?.map((c) => c.id)).toEqual(["c2", "c1"]);

    const byIrrAsc = sortStatementRows(rows, "irr_3y", true);
    expect(byIrrAsc.map((r) => r.id)).toEqual(["g2", "g1"]); // null xirr stays last
  });
});
