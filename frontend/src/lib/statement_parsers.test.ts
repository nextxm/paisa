import { describe, expect, test } from "bun:test";
import * as XLSX from "xlsx";
import { normalizeTableGrid, parseSpreadsheetBuffer } from "./statement_parsers";

describe("statement_parsers", () => {
  test("normalizeTableGrid drops blank rows, coerces values, and pads to max width", () => {
    const grid = normalizeTableGrid([
      ["Date", "Narration", "Amount"],
      ["", "   ", null],
      ["2026-01-01", 12345],
      [undefined, "Fee", 50, "INR"]
    ]);

    expect(grid).toEqual([
      ["Date", "Narration", "Amount", ""],
      ["2026-01-01", "12345", "", ""],
      ["", "Fee", "50", "INR"]
    ]);
  });

  test("parseSpreadsheetBuffer reads first worksheet into normalized string grid", async () => {
    const wb = XLSX.utils.book_new();
    const ws = XLSX.utils.aoa_to_sheet([
      ["Date", "Payee", "Debit"],
      ["2026-02-01", "Blue Tokai", 250],
      ["2026-02-02", "Metro"]
    ]);
    XLSX.utils.book_append_sheet(wb, ws, "Statement");
    const out = XLSX.write(wb, { type: "array", bookType: "xlsx" }) as ArrayBuffer;

    const rows = await parseSpreadsheetBuffer(out);
    expect(rows).toEqual([
      ["Date", "Payee", "Debit"],
      ["2026-02-01", "Blue Tokai", "250"],
      ["2026-02-02", "Metro", ""]
    ]);
  });
});
