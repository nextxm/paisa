package scraper

import (
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/scraper/generic"
	"github.com/ananthakumaran/paisa/internal/scraper/local"
	"github.com/ananthakumaran/paisa/internal/scraper/metal"
	"github.com/ananthakumaran/paisa/internal/scraper/mutualfund"
	"github.com/ananthakumaran/paisa/internal/scraper/nps"
	"github.com/ananthakumaran/paisa/internal/scraper/sif"
	"github.com/ananthakumaran/paisa/internal/scraper/stock"
	log "github.com/sirupsen/logrus"
)

func GetAllProviders() []price.PriceProvider {
	return []price.PriceProvider{
		&stock.YahooPriceProvider{},
		&stock.FinBodhiPriceProvider{},
		&mutualfund.PriceProvider{},
		&mutualfund.FinBodhiPriceProvider{},
		&stock.AlphaVantagePriceProvider{},
		&nps.PriceProvider{},
		&sif.PriceProvider{},
		&metal.PriceProvider{},
		&local.PriceProvider{},
		&generic.JSONURLPriceProvider{},
		&generic.HTMLTablePriceProvider{},
	}

}

func GetProviderByCode(code string) price.PriceProvider {
	switch code {
	case "in-mfapi":
		return &mutualfund.PriceProvider{}
	case "com-finbodhi-mutualfund":
		return &mutualfund.FinBodhiPriceProvider{}
	case "com-finbodhi-nps", "com-purifiedbytes-nps":
		return &nps.PriceProvider{}
	case "com-finbodhi-sif":
		return &sif.PriceProvider{}
	case "com-finbodhi-metal", "com-purifiedbytes-metal":
		return &metal.PriceProvider{}
	case "com-yahoo":
		return &stock.YahooPriceProvider{}
	case "com-finbodhi-stock":
		return &stock.FinBodhiPriceProvider{}
	case "co-alphavantage":
		return &stock.AlphaVantagePriceProvider{}
	case "local-json":
		return &local.PriceProvider{}
	case "json-url":
		return &generic.JSONURLPriceProvider{}
	case "html-table":
		return &generic.HTMLTablePriceProvider{}
	}
	log.Errorf("Unknown price provider: %s", code)
	return nil
}
