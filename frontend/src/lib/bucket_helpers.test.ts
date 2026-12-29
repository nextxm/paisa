import { describe, expect, test } from "bun:test";
import {
  formatCompactBucketMoney,
  groupHoldingsByAccount,
  simulateBucketsLocal,
  type BucketHolding
} from "./bucket_helpers";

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

describe("simulateBucketsLocal", () => {
  test("recomputes bucket totals and crash protection instantly with overrides", () => {
    const res = simulateBucketsLocal(sampleHoldings, {
      annualExpenses: 1200000,
      inflationRate: 6,
      b1TargetYears: 2,
      b2TargetYears: 5,
      refillRule: "opportunistic",
      scenario: "crash",
      overrides: {
        "Assets:Brokerage:Zerodha::LIQUIDBEES": "b2"
      }
    });

    expect(res.simulation.b1_current).toBe(1200000);
    expect(res.simulation.b2_current).toBe(600000);
    expect(res.simulation.b3_current).toBe(8500000);
    expect(res.simulation.schedule.length).toBe(30);
    expect(res.simulation.schedule[0].refill_action).toBe("B2→B1, B3 Protected");
  });

  test("computes cascading balance-aware setup transfers and ignores phantom transfers", () => {
    const res = simulateBucketsLocal(
      [
        {
          id: "h1",
          account: "Assets:Bank:HDFC",
          commodity: "INR",
          value: 1500000,
          auto_bucket: "b1",
          bucket: "b1",
          hint: ""
        },
        {
          id: "h2",
          account: "Assets:Debt:FD",
          commodity: "INR",
          value: 4000000,
          auto_bucket: "b2",
          bucket: "b2",
          hint: ""
        },
        {
          id: "h3",
          account: "Assets:Equity:Nifty",
          commodity: "NIFTY",
          value: 15000000,
          auto_bucket: "b3",
          bucket: "b3",
          hint: ""
        }
      ],
      {
        annualExpenses: 1200000,
        inflationRate: 6,
        b1TargetYears: 2,
        b2TargetYears: 5,
        refillRule: "opportunistic",
        scenario: "normal",
        overrides: {}
      }
    );
    expect(res.simulation.setup_transfers).toEqual([
      { from: "b2", to: "b1", amount: 900000 },
      { from: "b3", to: "b2", amount: 2900000 }
    ]);

    const emptyRes = simulateBucketsLocal([], {
      annualExpenses: 1200000,
      inflationRate: 6,
      b1TargetYears: 2,
      b2TargetYears: 5,
      refillRule: "opportunistic",
      scenario: "normal",
      overrides: {}
    });
    expect(emptyRes.simulation.setup_transfers).toEqual([]);
    expect(emptyRes.simulation.survived_years).toBe(0);
  });

  test("diverges annual vs opportunistic in crash and labels forced B3 drawdown", () => {
    const fundedHoldings: BucketHolding[] = [
      {
        id: "h1",
        account: "Assets:Bank",
        commodity: "INR",
        value: 2400000,
        auto_bucket: "b1",
        bucket: "b1",
        hint: ""
      },
      {
        id: "h2",
        account: "Assets:Debt",
        commodity: "INR",
        value: 6000000,
        auto_bucket: "b2",
        bucket: "b2",
        hint: ""
      },
      {
        id: "h3",
        account: "Assets:Equity",
        commodity: "NIFTY",
        value: 30000000,
        auto_bucket: "b3",
        bucket: "b3",
        hint: ""
      }
    ];
    const opp = simulateBucketsLocal(fundedHoldings, {
      annualExpenses: 1200000,
      inflationRate: 6,
      b1TargetYears: 2,
      b2TargetYears: 5,
      refillRule: "opportunistic",
      scenario: "crash",
      overrides: {}
    });
    const ann = simulateBucketsLocal(fundedHoldings, {
      annualExpenses: 1200000,
      inflationRate: 6,
      b1TargetYears: 2,
      b2TargetYears: 5,
      refillRule: "annual",
      scenario: "crash",
      overrides: {}
    });
    expect(opp.simulation.schedule[0].refill_action).toBe("B2→B1, B3 Protected");
    expect(ann.simulation.schedule[0].refill_action).toBe("B2→B1, B3→B2");
    expect(opp.simulation.end_corpus).toBeGreaterThan(ann.simulation.end_corpus);

    const zeroSafety = simulateBucketsLocal(
      [
        {
          id: "h3",
          account: "Assets:Equity",
          commodity: "NIFTY",
          value: 10000000,
          auto_bucket: "b3",
          bucket: "b3",
          hint: ""
        }
      ],
      {
        annualExpenses: 1200000,
        inflationRate: 6,
        horizonYears: 0,
        b1TargetYears: 2,
        b2TargetYears: 5,
        refillRule: "opportunistic",
        scenario: "crash",
        overrides: { h3: "invalid" as unknown as "b3" }
      }
    );
    expect(zeroSafety.simulation.schedule.length).toBe(30);
    expect(zeroSafety.simulation.schedule[0].refill_action).toBe("B3 Drawdown");
    expect(zeroSafety.simulation.schedule[0].b3_end).toBe(6300000);
  });

  test("uses non-INR fallback annual expense when annualExpenses is 0", () => {
    const res = simulateBucketsLocal(sampleHoldings, {
      annualExpenses: 0,
      inflationRate: 6,
      b1TargetYears: 2,
      b2TargetYears: 5,
      refillRule: "opportunistic",
      scenario: "normal",
      overrides: {},
      defaultCurrency: "USD"
    });
    expect(res.simulation.annual_expenses).toBe(60000);
  });
});

describe("formatCompactBucketMoney", () => {
  test("formats INR with Cr/L/K suffixes and respects obscure mode", () => {
    expect(formatCompactBucketMoney(38400000, "INR")).toBe("₹3.8Cr");
    expect(formatCompactBucketMoney(2400000, "INR")).toBe("₹24L");
    expect(formatCompactBucketMoney(650000, "INR")).toBe("₹6.5L");
    expect(formatCompactBucketMoney(50000, "INR")).toBe("₹50K");
    expect(formatCompactBucketMoney(38400000, "INR", "en-IN", true)).toBe("••••");
  });

  test("formats USD compactly via Intl.NumberFormat", () => {
    expect(formatCompactBucketMoney(1250000, "USD", "en-US")).toBe("$1.3M");
  });
});
