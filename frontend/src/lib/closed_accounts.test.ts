import { describe, expect, test } from "bun:test";
import {
  filterClosedAccountNames,
  filterClosedItems,
  getClosedAccountDate,
  isAccountClosed
} from "./closed_accounts";

describe("closed_accounts helpers", () => {
  test("matches exact and child accounts against closed list", () => {
    const closed = ["Assets:Bank:Old", "Liabilities:Card:Closed"];
    expect(isAccountClosed("Assets:Bank:Old", closed)).toBe(true);
    expect(isAccountClosed("Assets:Bank:Old:Sub", closed)).toBe(true);
    expect(isAccountClosed("assets:bank:old", closed)).toBe(true);
    expect(isAccountClosed("Assets:Bank:Active", closed)).toBe(false);
  });

  test("filters closed account names and objects by default and includes when toggled", () => {
    const closed = ["Assets:Bank:Old"];
    const names = ["Assets:Bank:Active", "Assets:Bank:Old"];
    expect(filterClosedAccountNames(names, closed, false)).toEqual(["Assets:Bank:Active"]);
    expect(filterClosedAccountNames(names, closed, true)).toEqual(names);

    const rows = [
      { account: "Assets:Bank:Active", balance: 100 },
      { account: "Assets:Bank:Old", balance: 0 }
    ];
    expect(filterClosedItems(rows, (r) => r.account, closed, false)).toEqual([
      { account: "Assets:Bank:Active", balance: 100 }
    ]);
    expect(filterClosedItems(rows, (r) => r.account, closed, true)).toEqual(rows);
  });

  test("resolves closed account date for exact and child accounts", () => {
    const dates = {
      "Assets:Bank:Old": "2026-12-02",
      "Assets:Bank": "2025-01-15"
    };
    expect(getClosedAccountDate("Assets:Bank:Old", dates)).toBe("2026-12-02");
    expect(getClosedAccountDate("assets:bank:old:sub", dates)).toBe("2026-12-02");
    expect(getClosedAccountDate("Assets:Bank:Other", dates)).toBe("2025-01-15");
    expect(getClosedAccountDate("Assets:Active", dates)).toBe(null);
  });
});
