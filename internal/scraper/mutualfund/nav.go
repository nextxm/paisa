package mutualfund

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/scraper/httpclient"
)

func GetNav(schemeCode string, commodityName string) ([]*price.Price, error) {
	url := fmt.Sprintf("https://api.mfapi.in/mf/%s", schemeCode)
	return getNavFromURL(url, schemeCode, commodityName)
}

func getNavFromURL(url string, schemeCode string, commodityName string) ([]*price.Price, error) {
	log.Info("Fetching Mutual Fund nav from mfapi.in")
	resp, err := httpclient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code %d fetching mutual fund nav", resp.StatusCode)
	}

	type Data struct {
		Date string
		Nav  string
	}
	type Result struct {
		Data []Data
	}

	var result Result
	err = json.Unmarshal(respBytes, &result)
	if err != nil {
		return nil, err
	}

	var prices []*price.Price
	for _, data := range result.Data {
		date, err := time.ParseInLocation("02-01-2006", data.Date, config.TimeZone())
		if err != nil {
			return nil, err
		}
		value, err := decimal.NewFromString(data.Nav)
		if err != nil {
			return nil, err
		}

		price := price.Price{Date: date, CommodityType: config.MutualFund, CommodityID: schemeCode, CommodityName: commodityName, Value: value, QuoteCommodity: "INR"}
		prices = append(prices, &price)
	}
	return prices, nil
}
