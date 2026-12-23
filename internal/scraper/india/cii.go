package india

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/ananthakumaran/paisa/internal/model/cii"
	"github.com/ananthakumaran/paisa/internal/scraper/httpclient"
	log "github.com/sirupsen/logrus"
)

func GetCostInflationIndex() ([]*cii.CII, error) {
	return getCostInflationIndexFromURL("https://india.finbodhi.com/api/cii/v2.json")
}

func getCostInflationIndexFromURL(url string) ([]*cii.CII, error) {
	log.Info("Fetching Cost Inflation Index from Purified Bytes")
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
		return nil, fmt.Errorf("unexpected status code %d fetching CII", resp.StatusCode)
	}

	type CII struct {
		FinancialYear      string `json:"financial_year"`
		CostInflationIndex uint   `json:"cost_inflation_index"`
	}
	type Result struct {
		Data []CII
	}

	var result Result
	err = json.Unmarshal(respBytes, &result)
	if err != nil {
		return nil, err
	}

	var ciis []*cii.CII
	for _, s := range result.Data {
		c := cii.CII{FinancialYear: s.FinancialYear, CostInflationIndex: s.CostInflationIndex}
		ciis = append(ciis, &c)

	}
	return ciis, nil
}
