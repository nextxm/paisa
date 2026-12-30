import { describe, expect, test } from "bun:test";
import {
  buildBenchmarkChartPaths,
  buildWaterfallBars,
  computePeriodStartDate,
  filterNormalizedGains,
  filterPortfolioTrades,
  getHeatmapCellStyle,
  hasNonZeroAssetBalance,
  normalizeGainRow,
  resolveGainDisplay,
  sortNormalizedGains
} from "./gain_helpers";

describe("gain_helpers", () => {
  test("normalizeGainRow extracts nested networth, TWR, FX attribution, and benchmark fields", () => {
    const row = normalizeGainRow({
      account: "Assets:US:VTI",
      networth: {
        investmentAmount: "10000",
        marketAmount: "13000",
        gainAmount: "3000",
        balanceUnits: "42.5",
        investment_return: "2400",
        fx_impact: "600"
      },
      xirr: "18.5",
      asset_xirr: "14.2",
      asset_currency: "USD",
      twr: "16.2",
      price_appreciation: "3000",
      asset_return: "2400",
      fx_return: "600",
      income_received: "200",
      total_return: "3200",
      ttm_yield: "1.5",
      benchmark: {
        benchmark: "SPY",
        benchmark_xirr: "14.0",
        alpha: "4.5",
        benchmark_value: "12200"
      }
    });

    expect(row.balanceUnits).toBe(42.5);
    expect(row.investmentAmount).toBe(10000);
    expect(row.marketAmount).toBe(13000);
    expect(row.xirr).toBe(18.5);
    expect(row.assetXirr).toBe(14.2);
    expect(row.assetCurrency).toBe("USD");
    expect(row.twr).toBe(16.2);
    expect(row.assetReturn).toBe(2400);

    const withBalanceAmount = normalizeGainRow({
      account: "Assets:Equity:NIFTY",
      networth: {
        investmentAmount: 80000,
        balanceAmount: 80218.4,
        gainAmount: 218.4
      }
    });
    expect(withBalanceAmount.marketAmount).toBe(80218.4);
    expect(row.fxReturn).toBe(600);
    expect(row.totalReturn).toBe(3200);
    expect(row.benchmark?.benchmark).toBe("SPY");
    expect(row.benchmark?.alpha).toBe(4.5);
  });

  test("buildBenchmarkChartPaths generates SVG paths for portfolio and benchmark series", () => {
    const res = buildBenchmarkChartPaths([
      { date: "2024-01-01", portfolio_value: 1000, benchmark_value: 1000 },
      { date: "2024-06-01", portfolio_value: 1200, benchmark_value: 1100 },
      { date: "2025-01-01", portfolio_value: 1350, benchmark_value: 1150 }
    ]);
    expect(res.portfolioPath.startsWith("M")).toBe(true);
    expect(res.benchmarkPath.startsWith("M")).toBe(true);
    expect(res.minVal).toBe(1000);
    expect(res.maxVal).toBe(1350);
  });

  test("filterNormalizedGains filters by search query and zero market value", () => {
    const rows = [
      normalizeGainRow({ account: "Assets:Equity:AAPL", networth: { marketAmount: 5000 } }),
      normalizeGainRow({ account: "Assets:Equity:NIFTY", networth: { marketAmount: 0 } }),
      normalizeGainRow({ account: "Assets:Debt:PPF", networth: { marketAmount: 1200 } })
    ];
    expect(filterNormalizedGains(rows, "equity", false).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL",
      "Assets:Equity:NIFTY"
    ]);
    expect(filterNormalizedGains(rows, "equity", true).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL"
    ]);
    expect(filterNormalizedGains(rows, "", true).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL",
      "Assets:Debt:PPF"
    ]);
  });

  test("hasNonZeroAssetBalance and filterNormalizedGains retain non-zero units or asset-currency value when default marketAmount is 0", () => {
    expect(
      hasNonZeroAssetBalance({
        group: "Assets:US:Unpriced",
        balanceUnits: 10,
        marketAmount: 0
      })
    ).toBe(true);
    expect(
      hasNonZeroAssetBalance({
        group: "Assets:US:Cash",
        balanceUnits: 0,
        marketAmount: 0,
        originalBalances: [{ currency: "USD", amount: 50 }]
      })
    ).toBe(true);
    expect(
      hasNonZeroAssetBalance({
        group: "Assets:Closed:Zero",
        balanceUnits: 0,
        marketAmount: 0,
        originalBalances: [{ currency: "USD", amount: 0 }]
      })
    ).toBe(false);
    expect(
      hasNonZeroAssetBalance({
        group: "Assets:MF:ESINEAS",
        balanceUnits: 0,
        marketAmount: -16446,
        originalBalances: []
      })
    ).toBe(false);

    const rows = [
      normalizeGainRow({
        account: "Assets:US:Unpriced",
        balanceUnits: 5,
        networth: { marketAmount: 0 }
      }),
      normalizeGainRow({
        account: "Assets:US:AssetMV",
        balanceUnits: 0,
        networth: { marketAmount: 0 },
        asset_values: { marketAmount: 100 }
      }),
      normalizeGainRow({
        account: "Assets:Zero",
        balanceUnits: 0,
        networth: { marketAmount: 0 }
      })
    ];
    expect(filterNormalizedGains(rows, "", true).map((r) => r.account)).toEqual([
      "Assets:US:Unpriced",
      "Assets:US:AssetMV"
    ]);
  });

  test("sortNormalizedGains sorts by account, numeric metrics, and benchmark alpha", () => {
    const rows = [
      normalizeGainRow({
        account: "Assets:Equity:NIFTY",
        networth: { investmentAmount: 1000, balanceAmount: 1200 },
        xirr: 12,
        benchmark: { benchmark: "SPY", benchmark_xirr: 10, alpha: 2, benchmark_value: 1100 }
      }),
      normalizeGainRow({
        account: "Assets:Equity:AAPL",
        networth: { investmentAmount: 500, balanceAmount: 900 },
        xirr: 25
      })
    ];
    expect(sortNormalizedGains(rows, "account", true).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL",
      "Assets:Equity:NIFTY"
    ]);
    expect(sortNormalizedGains(rows, "marketAmount", false).map((r) => r.account)).toEqual([
      "Assets:Equity:NIFTY",
      "Assets:Equity:AAPL"
    ]);
    expect(sortNormalizedGains(rows, "xirr", false).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL",
      "Assets:Equity:NIFTY"
    ]);
    expect(sortNormalizedGains(rows, "alpha", false).map((r) => r.account)).toEqual([
      "Assets:Equity:NIFTY",
      "Assets:Equity:AAPL"
    ]);
  });

  test("sortNormalizedGains sorts by balanceUnits and assetXirr", () => {
    const rows = [
      normalizeGainRow({
        account: "Assets:Equity:NIFTY",
        networth: { balanceUnits: 100 },
        xirr: 12,
        asset_xirr: 12,
        asset_currency: "INR"
      }),
      normalizeGainRow({
        account: "Assets:Equity:AAPL",
        networth: { balanceUnits: 15.5 },
        xirr: 25,
        asset_xirr: 19,
        asset_currency: "USD"
      })
    ];
    expect(sortNormalizedGains(rows, "balanceUnits", false).map((r) => r.account)).toEqual([
      "Assets:Equity:NIFTY",
      "Assets:Equity:AAPL"
    ]);
    expect(sortNormalizedGains(rows, "assetXirr", false).map((r) => r.account)).toEqual([
      "Assets:Equity:AAPL",
      "Assets:Equity:NIFTY"
    ]);
  });

  test("resolveGainDisplay switches between default and asset currency values", () => {
    const row = normalizeGainRow({
      account: "Assets:US:VTI",
      networth: {
        investmentAmount: 80000,
        balanceAmount: 102000,
        investment_return: 16000,
        fx_impact: 6000
      },
      xirr: 27.4,
      asset_xirr: 19.9,
      asset_currency: "USD",
      twr: 27.5,
      income_received: 850,
      total_return: 22850,
      ttm_yield: 0.83,
      asset_values: {
        investmentAmount: 1000,
        marketAmount: 1200,
        asset_return: 200,
        income_received: 10,
        total_return: 210,
        ttm_yield: 0.83,
        twr: 20
      }
    });

    const def = resolveGainDisplay(row, "default");
    expect(def.currency).toBe(undefined);
    expect(def.investmentAmount).toBe(80000);
    expect(def.marketAmount).toBe(102000);
    expect(def.fxReturn).toBe(6000);
    expect(def.xirr).toBe(27.4);
    expect(def.secondaryXirr).toBe(19.9);

    const asset = resolveGainDisplay(row, "asset");
    expect(asset.currency).toBe("USD");
    expect(asset.investmentAmount).toBe(1000);
    expect(asset.marketAmount).toBe(1200);
    expect(asset.assetReturn).toBe(200);
    expect(asset.fxReturn).toBe(0);
    expect(asset.incomeReceived).toBe(10);
    expect(asset.totalReturn).toBe(210);
    expect(asset.twr).toBe(20);
    expect(asset.xirr).toBe(19.9);
    expect(asset.secondaryXirr).toBe(27.4);
  });

  test("getHeatmapCellStyle maps positive, negative, flat, and missing returns", () => {
    expect(getHeatmapCellStyle(null)).toEqual({
      bg: "transparent",
      textClass: "text-[var(--muted)]/60",
      label: "—"
    });

    const pos = getHeatmapCellStyle(5, 10);
    expect(pos.label).toBe("+5.0%");
    expect(pos.bg).toBe("rgba(16, 185, 129, 0.28)");

    const neg = getHeatmapCellStyle(-10, 10);
    expect(neg.label).toBe("-10.0%");
    expect(neg.bg).toBe("rgba(239, 68, 68, 0.45)");

    const flat = getHeatmapCellStyle(0);
    expect(flat.label).toBe("0.0%");
  });

  test("buildWaterfallBars builds bridge with FX split when FX is non-zero", () => {
    const bars = buildWaterfallBars({
      period: "YTD",
      start_date: "2025-12-31",
      end_date: "2026-02-15",
      starting_value: 1250,
      contributions: 500,
      withdrawals: 100,
      net_flows: 400,
      market_gain: 100,
      fx_gain: 20,
      price_gain: 120,
      income: 20,
      total_return: 140,
      ending_value: 1770
    });
    expect(bars.map((b) => [b.id, b.from, b.to, b.kind])).toEqual([
      ["start", 0, 1250, "total"],
      ["flows", 1250, 1650, "positive"],
      ["market", 1650, 1750, "positive"],
      ["fx", 1750, 1770, "positive"],
      ["end", 0, 1770, "total"]
    ]);
  });

  test("filterPortfolioTrades filters by status and search query", () => {
    const trades = [
      {
        account: "Assets:Brokerage:Zerodha",
        commodity: "NIFTYBEES",
        status: "closed" as const,
        entry_date: "2025-01-01",
        exit_date: "2026-01-01",
        holding_days: 365,
        units: 10,
        entry_price: 100,
        exit_price: 150,
        cost_basis: 1000,
        proceeds: 1500,
        net_pnl: 500,
        return_pct: 50
      },
      {
        account: "Assets:US:VTI",
        commodity: "VTI",
        status: "open" as const,
        entry_date: "2025-06-01",
        holding_days: 200,
        units: 5,
        entry_price: 200,
        exit_price: 220,
        cost_basis: 1000,
        proceeds: 1100,
        net_pnl: 100,
        return_pct: 10
      }
    ];
    expect(filterPortfolioTrades(trades, "all", "").length).toBe(2);
    expect(filterPortfolioTrades(trades, "closed", "").length).toBe(1);
    expect(filterPortfolioTrades(trades, "open", "").length).toBe(1);
    expect(filterPortfolioTrades(trades, "all", "zerodha").length).toBe(1);
    expect(filterPortfolioTrades(trades, "all", "vti").length).toBe(1);
  });

  test("computePeriodStartDate resolves preset lookbacks", () => {
    expect(computePeriodStartDate("ALL", "2026-06-15")).toBe("");
    expect(computePeriodStartDate("CUSTOM", "2026-06-15")).toBe("");
    expect(computePeriodStartDate("1M", "2026-06-15")).toBe("2026-05-15");
    expect(computePeriodStartDate("YTD", "2026-06-15")).toBe("2026-01-01");
    expect(computePeriodStartDate("1Y", "2026-06-15")).toBe("2025-06-15");
  });
});
