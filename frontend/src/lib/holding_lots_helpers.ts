export interface RawHoldingLot {
  commodity?: string;
  purchase_date?: string;
  holding_days?: number;
  term?: string;
  units?: number | string;
  purchase_unit_price?: number | string;
  cost_basis?: number | string;
  current_unit_price?: number | string;
  market_value?: number | string;
  asset_purchase_unit_price?: number | string;
  asset_cost_basis?: number | string;
  asset_current_unit_price?: number | string;
  asset_market_value?: number | string;
  tax_category?: string;
  tax?: {
    gain?: number | string;
    taxable?: number | string;
    slab?: number | string;
    long_term?: number | string;
    short_term?: number | string;
  };
}

export interface NormalizedHoldingLot {
  commodity: string;
  purchaseDate: string;
  holdingDays: number;
  term: string;
  units: number;
  purchaseUnitPrice: number;
  costBasis: number;
  currentUnitPrice: number;
  marketValue: number;
  unrealizedGain: number;
  taxableGain: number;
  longTermGain: number;
  shortTermGain: number;
  slabGain: number;
  taxCategory: string;
}

export interface FifoSellSimulation {
  requestedAmount: number;
  soldAmount: number;
  soldUnits: number;
  costBasis: number;
  realizedGain: number;
  taxableGain: number;
  longTermGain: number;
  shortTermGain: number;
  slabGain: number;
  lotsUsed: Array<{
    purchaseDate: string;
    term: string;
    unitsSold: number;
    proceeds: number;
    realizedGain: number;
  }>;
}

function toNum(v: number | string | undefined | null): number {
  if (typeof v === "number") return Number.isFinite(v) ? v : 0;
  if (typeof v === "string" && v.trim() !== "") {
    const n = Number(v);
    return Number.isFinite(n) ? n : 0;
  }
  return 0;
}

export function normalizeHoldingLots(
  rawLots: RawHoldingLot[] | undefined | null,
  currencyMode: "default" | "asset" = "default"
): NormalizedHoldingLot[] {
  if (!Array.isArray(rawLots)) return [];
  return rawLots
    .map((lot) => {
      const useAsset = currencyMode === "asset" && lot.asset_market_value !== undefined;
      const costBasis = toNum(useAsset ? lot.asset_cost_basis : lot.cost_basis);
      const marketValue = toNum(useAsset ? lot.asset_market_value : lot.market_value);
      const gainFromTax = toNum(lot.tax?.gain);
      const unrealizedGain =
        !useAsset && lot.tax?.gain !== undefined ? gainFromTax : marketValue - costBasis;
      return {
        commodity: lot.commodity || "",
        purchaseDate: (lot.purchase_date || "").slice(0, 10),
        holdingDays: Number(lot.holding_days) || 0,
        term: lot.term || "—",
        units: toNum(lot.units),
        purchaseUnitPrice: toNum(
          useAsset ? lot.asset_purchase_unit_price : lot.purchase_unit_price
        ),
        costBasis,
        currentUnitPrice: toNum(useAsset ? lot.asset_current_unit_price : lot.current_unit_price),
        marketValue,
        unrealizedGain,
        taxableGain: toNum(lot.tax?.taxable),
        longTermGain: toNum(lot.tax?.long_term),
        shortTermGain: toNum(lot.tax?.short_term),
        slabGain: toNum(lot.tax?.slab),
        taxCategory: lot.tax_category || ""
      };
    })
    .sort((a, b) => a.purchaseDate.localeCompare(b.purchaseDate));
}

/**
 * Simulates selling `sellAmount` (in market value currency) across FIFO-ordered lots.
 */
export function simulateFifoSell(
  lots: NormalizedHoldingLot[],
  sellAmount: number
): FifoSellSimulation {
  const requested = Math.max(0, Number(sellAmount) || 0);
  if (requested <= 0 || lots.length === 0) {
    return {
      requestedAmount: requested,
      soldAmount: 0,
      soldUnits: 0,
      costBasis: 0,
      realizedGain: 0,
      taxableGain: 0,
      longTermGain: 0,
      shortTermGain: 0,
      slabGain: 0,
      lotsUsed: []
    };
  }

  let remaining = requested;
  let soldAmount = 0;
  let soldUnits = 0;
  let costBasis = 0;
  let realizedGain = 0;
  let taxableGain = 0;
  let longTermGain = 0;
  let shortTermGain = 0;
  let slabGain = 0;
  const lotsUsed: FifoSellSimulation["lotsUsed"] = [];

  for (const lot of lots) {
    if (remaining <= 0.005) break;
    if (lot.marketValue <= 0 || lot.units <= 0) continue;

    const fraction = Math.min(1, remaining / lot.marketValue);
    const proceeds = lot.marketValue * fraction;
    const units = lot.units * fraction;
    const lotCost = lot.costBasis * fraction;
    const lotGain = lot.unrealizedGain * fraction;

    soldAmount += proceeds;
    soldUnits += units;
    costBasis += lotCost;
    realizedGain += lotGain;
    taxableGain += lot.taxableGain * fraction;
    longTermGain += lot.longTermGain * fraction;
    shortTermGain += lot.shortTermGain * fraction;
    slabGain += lot.slabGain * fraction;
    remaining -= proceeds;

    lotsUsed.push({
      purchaseDate: lot.purchaseDate,
      term: lot.term,
      unitsSold: units,
      proceeds,
      realizedGain: lotGain
    });
  }

  return {
    requestedAmount: requested,
    soldAmount,
    soldUnits,
    costBasis,
    realizedGain,
    taxableGain,
    longTermGain,
    shortTermGain,
    slabGain,
    lotsUsed
  };
}
