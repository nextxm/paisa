package server

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	projectionbuckets "github.com/ananthakumaran/paisa/internal/projection/buckets"
	"github.com/ananthakumaran/paisa/internal/projection/dna"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"gorm.io/gorm"
)

func collectBucketHoldings(db *gorm.DB) []projectionbuckets.Holding {
	asOfDate := utils.ToDate(utils.Now())
	var postings []posting.Posting
	if err := db.Where("account LIKE ? AND date <= ?", "Assets:%", asOfDate).Order("date ASC, id ASC").Find(&postings).Error; err != nil {
		return nil
	}

	closedSet := make(map[string]bool)
	for _, acc := range collectClosedAccounts(accounting.AllAccounts(db)) {
		closedSet[acc] = true
	}

	type accComm struct {
		account   string
		commodity string
	}
	grouped := make(map[accComm][]posting.Posting)
	for _, pos := range postings {
		acc := pos.Account
		if service.IsCapitalGains(pos) {
			acc = service.CapitalGainsSourceAccount(pos.Account)
		}
		if !strings.HasPrefix(acc, "Assets:") || closedSet[acc] {
			continue
		}
		key := accComm{account: acc, commodity: pos.Commodity}
		grouped[key] = append(grouped[key], pos)
	}

	cfg := config.GetConfig()
	holdings := make([]projectionbuckets.Holding, 0, len(grouped))
	for key, ps := range grouped {
		bd := assets.ComputeBreakdownAt(db, ps, true, key.account, asOfDate)
		if bd.Inactive || !bd.MarketAmount.IsPositive() {
			continue
		}
		isInactive := false
		for _, a := range cfg.Accounts {
			if (a.Name == key.account || strings.HasPrefix(key.account, a.Name+":")) && a.Inactive {
				isInactive = true
				break
			}
		}
		if isInactive {
			continue
		}

		autoBucket, hint := projectionbuckets.ClassifyHolding(key.account, key.commodity, asOfDate)
		val, _ := bd.MarketAmount.Float64()
		holdings = append(holdings, projectionbuckets.Holding{
			ID:         fmt.Sprintf("%s::%s", key.account, key.commodity),
			Account:    key.account,
			Commodity:  key.commodity,
			Value:      val,
			AutoBucket: autoBucket,
			Bucket:     autoBucket,
			Hint:       hint,
		})
	}

	sort.Slice(holdings, func(i, j int) bool {
		if holdings[i].Account != holdings[j].Account {
			return holdings[i].Account < holdings[j].Account
		}
		return holdings[i].Value > holdings[j].Value
	})
	return holdings
}

// GetProjectionBuckets classifies active holdings into 3 buckets and runs the multi-year withdrawal simulation.
func GetProjectionBuckets(db *gorm.DB, req projectionbuckets.SimulationRequest) map[string]any {
	profile := dna.ExtractProfile(db)
	if req.AnnualExpenses <= 0 && profile.AnnualExpenses.IsPositive() {
		req.AnnualExpenses = profile.AnnualExpenses.InexactFloat64()
	}
	if req.InflationRate <= 0 && profile.ExpenseGrowthRate.IsPositive() {
		req.InflationRate = profile.ExpenseGrowthRate.InexactFloat64()
	}

	holdings := collectBucketHoldings(db)
	resolved := projectionbuckets.ApplyOverrides(holdings, req.Overrides)
	result := projectionbuckets.Simulate(holdings, req)

	return map[string]any{
		"profile":    profile,
		"holdings":   resolved,
		"simulation": result,
	}
}
