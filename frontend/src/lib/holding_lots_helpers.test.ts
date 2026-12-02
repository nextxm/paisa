import { describe, expect, test } from "bun:test";
import { normalizeHoldingLots, simulateFifoSell } from "./holding_lots_helpers";

describe("holding_lots_helpers", () => {
  test("normalizes lots and simulates partial FIFO sell", () => {
    const lots = normalizeHoldingLots([
      {
        commodity: "NIFTY",
        purchase_date: "2026-09-01T00:00:00Z",
        holding_days: 92,
        term: "STCG",
        units: "10",
        purchase_unit_price: "120",
        cost_basis: "1200",
        current_unit_price: "150",
        market_value: "1500",
        tax: { gain: "300", taxable: "300", short_term: "300", long_term: "0", slab: "0" }
      },
      {
        commodity: "NIFTY",
        purchase_date: "2024-06-01T00:00:00Z",
        holding_days: 914,
        term: "LTCG",
        units: "10",
        purchase_unit_price: "100",
        cost_basis: "1000",
        current_unit_price: "150",
        market_value: "1500",
        tax: { gain: "500", taxable: "500", short_term: "0", long_term: "500", slab: "0" }
      }
    ]);

    expect(lots.length).toBe(2);
    expect(lots[0].purchaseDate).toBe("2024-06-01");
    expect(lots[0].term).toBe("LTCG");

    // Sell 2250: consumes all 1500 of LTCG lot + 50% (750) of STCG lot
    const sim = simulateFifoSell(lots, 2250);
    expect(sim.soldAmount).toBe(2250);
    expect(sim.soldUnits).toBe(15);
    expect(sim.longTermGain).toBe(500);
    expect(sim.shortTermGain).toBe(150);
    expect(sim.realizedGain).toBe(650);
    expect(sim.lotsUsed.length).toBe(2);
  });
});
