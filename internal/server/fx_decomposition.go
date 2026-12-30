package server

import (
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type FXCostBasisBreakdown struct {
	BaseCurrency          string          `json:"base_currency"`
	SourceCurrency        string          `json:"source_currency"`
	IsMultiCurrency       bool            `json:"is_multi_currency"`
	BuyFXRate             decimal.Decimal `json:"buy_fx_rate"`
	SellFXRate            decimal.Decimal `json:"sell_fx_rate"`
	SourceCostBasis       decimal.Decimal `json:"source_cost_basis"`
	SourceProceedsOrValue decimal.Decimal `json:"source_proceeds_or_value"`
	SourceGain            decimal.Decimal `json:"source_gain"`
	AssetGainBase         decimal.Decimal `json:"asset_gain_base"`
	FXGainBase            decimal.Decimal `json:"fx_gain_base"`
}

// decomposeMultiCurrencyGain splits a base-currency capital gain into
// source-currency asset price return (valued at exit FX rate) and realized/unrealized
// FX gain/loss on the original cost basis:
//
//	TotalGainBase = (SourceProceeds - SourceCost) * SellFX + SourceCost * (SellFX - BuyFX)
func decomposeMultiCurrencyGain(
	db *gorm.DB,
	commodityName string,
	purchaseDate time.Time,
	exitDate time.Time,
	baseCostBasis decimal.Decimal,
	baseProceeds decimal.Decimal,
) FXCostBasisBreakdown {
	baseCurrency := config.DefaultCurrency()
	if baseCurrency == "" {
		baseCurrency = "INR"
	}
	totalGain := baseProceeds.Sub(baseCostBasis)

	_, srcCurrBuy, okBuyNative := service.GetNativeUnitPrice(db, commodityName, purchaseDate)
	_, srcCurrSell, okSellNative := service.GetNativeUnitPrice(db, commodityName, exitDate)

	sourceCurrency := ""
	if okSellNative && srcCurrSell != "" {
		sourceCurrency = srcCurrSell
	} else if okBuyNative && srcCurrBuy != "" {
		sourceCurrency = srcCurrBuy
	}

	if service.IsForeignCurrency(commodityName) && commodityName != baseCurrency {
		sourceCurrency = commodityName
	}

	if sourceCurrency == "" || sourceCurrency == baseCurrency {
		return FXCostBasisBreakdown{
			BaseCurrency:          baseCurrency,
			SourceCurrency:        baseCurrency,
			IsMultiCurrency:       false,
			BuyFXRate:             decimal.NewFromInt(1),
			SellFXRate:            decimal.NewFromInt(1),
			SourceCostBasis:       baseCostBasis,
			SourceProceedsOrValue: baseProceeds,
			SourceGain:            totalGain,
			AssetGainBase:         totalGain,
			FXGainBase:            decimal.Zero,
		}
	}

	buyFX, okBuyFX := service.GetRate(db, sourceCurrency, baseCurrency, purchaseDate)
	sellFX, okSellFX := service.GetRate(db, sourceCurrency, baseCurrency, exitDate)
	if !okBuyFX || !okSellFX || buyFX.LessThanOrEqual(decimal.Zero) || sellFX.LessThanOrEqual(decimal.Zero) {
		return FXCostBasisBreakdown{
			BaseCurrency:          baseCurrency,
			SourceCurrency:        baseCurrency,
			IsMultiCurrency:       false,
			BuyFXRate:             decimal.NewFromInt(1),
			SellFXRate:            decimal.NewFromInt(1),
			SourceCostBasis:       baseCostBasis,
			SourceProceedsOrValue: baseProceeds,
			SourceGain:            totalGain,
			AssetGainBase:         totalGain,
			FXGainBase:            decimal.Zero,
		}
	}

	sourceCost := baseCostBasis.Div(buyFX)
	sourceProceeds := baseProceeds.Div(sellFX)
	sourceGain := sourceProceeds.Sub(sourceCost)
	assetGainBase := sourceGain.Mul(sellFX)
	fxGainBase := sourceCost.Mul(sellFX.Sub(buyFX))

	return FXCostBasisBreakdown{
		BaseCurrency:          baseCurrency,
		SourceCurrency:        sourceCurrency,
		IsMultiCurrency:       true,
		BuyFXRate:             buyFX,
		SellFXRate:            sellFX,
		SourceCostBasis:       sourceCost,
		SourceProceedsOrValue: sourceProceeds,
		SourceGain:            sourceGain,
		AssetGainBase:         assetGainBase,
		FXGainBase:            fxGainBase,
	}
}
