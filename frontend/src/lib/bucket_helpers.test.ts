import { describe, expect, test } from "bun:test";
import { groupHoldingsByAccount, type BucketHolding } from "./bucket_helpers";

const sampleHoldings: BucketHolding[] = [
  {
    id: "Assets:Brokerage:Zerodha::LIQUIDBEES",
    account: "Assets:Brokerage:Zerodha",
    commodity: "LIQUIDBEES",
    value: 600000,
    auto_bucket: "b3",
    bucket: "b1",
    hint: "TaxCategory: debt"
  },
  {
    id: "Assets:Brokerage:Zerodha::NIFTYBEES",
    account: "Assets:Brokerage:Zerodha",
    commodity: "NIFTYBEES",
    value: 8500000,
    auto_bucket: "b3",
    bucket: "b3",
    hint: "TaxCategory: equity"
  },
  {
    id: "Assets:Bank:HDFC::INR",
    account: "Assets:Bank:HDFC",
    commodity: "INR",
    value: 1200000,
    auto_bucket: "b1",
    bucket: "b1",
    hint: "Liquidity: liquid"
  }
];

describe("groupHoldingsByAccount", () => {
  test("groups mixed brokerage holdings and sorts by total value", () => {
    const groups = groupHoldingsByAccount(sampleHoldings);
    expect(groups.length).toBe(2);
    expect(groups[0].account).toBe("Assets:Brokerage:Zerodha");
    expect(groups[0].uniformBucket).toBe("mixed");
    expect(groups[0].items.length).toBe(2);
    expect(groups[1].account).toBe("Assets:Bank:HDFC");
    expect(groups[1].uniformBucket).toBe("b1");
  });

  test("filters by overrides (custom) and search query", () => {
    const customOnly = groupHoldingsByAccount(sampleHoldings, "", "custom");
    expect(customOnly.length).toBe(1);
    expect(customOnly[0].items.length).toBe(1);
    expect(customOnly[0].items[0].commodity).toBe("LIQUIDBEES");

    const searchRes = groupHoldingsByAccount(sampleHoldings, "hdfc", "all");
    expect(searchRes.length).toBe(1);
    expect(searchRes[0].account).toBe("Assets:Bank:HDFC");
  });
});
