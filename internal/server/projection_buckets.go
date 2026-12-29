package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	projectionbuckets "github.com/ananthakumaran/paisa/internal/projection/buckets"
	"github.com/ananthakumaran/paisa/internal/projection/dna"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func isInactiveBucketAccount(cfg config.Config, account string) bool {
	if utils.IsInactiveAccount(account) {
		return true
	}
	for _, a := range cfg.Accounts {
		if (a.Name == account || strings.HasPrefix(account, a.Name+":")) && a.Inactive {
			return true
		}
	}
	return false
}

func collectBucketHoldings(db *gorm.DB) []projectionbuckets.Holding {
	asOfDate := utils.ToDate(utils.Now())
	postings := query.Init(db).UntilDate(asOfDate).AccountPrefix("Assets").All()
	postings = service.PopulateMarketPriceAt(db, postings, asOfDate)

	closedSet := make(map[string]bool)
	for _, acc := range collectClosedAccounts(accounting.AllAccounts(db)) {
		closedSet[acc] = true
	}

	cfg := config.GetConfig()
	type accComm struct {
		account   string
		commodity string
	}
	grouped := make(map[accComm][]posting.Posting)
	for _, pos := range postings {
		acc := pos.Account
		if !strings.HasPrefix(acc, "Assets:") || closedSet[acc] || isInactiveBucketAccount(cfg, acc) {
			continue
		}
		key := accComm{account: acc, commodity: pos.Commodity}
		grouped[key] = append(grouped[key], pos)
	}

	holdings := make([]projectionbuckets.Holding, 0, len(grouped))
	for key, ps := range grouped {
		marketAmount := accounting.CurrentBalance(ps)
		if !marketAmount.IsPositive() {
			continue
		}

		autoBucket, hint := projectionbuckets.ClassifyHolding(key.account, key.commodity, asOfDate)
		val, _ := marketAmount.Float64()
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
	saved := config.GetConfig().BucketStrategy
	if req.AnnualExpenses <= 0 && saved.AnnualExpenses > 0 {
		req.AnnualExpenses = saved.AnnualExpenses
	}
	if req.InflationRate <= 0 && saved.InflationRate > 0 {
		req.InflationRate = saved.InflationRate
	}
	if req.B1TargetYears <= 0 && saved.B1TargetYears > 0 {
		req.B1TargetYears = saved.B1TargetYears
	}
	if req.B2TargetYears <= 0 && saved.B2TargetYears > 0 {
		req.B2TargetYears = saved.B2TargetYears
	}
	if req.RefillRule == "" && saved.RefillRule != "" {
		req.RefillRule = projectionbuckets.RefillRule(saved.RefillRule)
	}
	if req.Scenario == "" && saved.Scenario != "" {
		req.Scenario = projectionbuckets.Scenario(saved.Scenario)
	}
	if req.Overrides == nil && len(saved.Overrides) > 0 {
		req.Overrides = make(map[string]projectionbuckets.BucketKey, len(saved.Overrides))
		for k, v := range saved.Overrides {
			req.Overrides[k] = projectionbuckets.BucketKey(v)
		}
	}

	profile := dna.ExtractProfile(db)
	if req.AnnualExpenses <= 0 && profile.AnnualExpenses.IsPositive() {
		req.AnnualExpenses = profile.AnnualExpenses.InexactFloat64()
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

// UpdateBucketStrategyConfig atomically persists only the bucket_strategy section of paisa.yaml.
func UpdateBucketStrategyConfig() gin.HandlerFunc {
	return func(c *gin.Context) {
		var bs config.BucketStrategyConfig
		if !BindJSONOrError(c, &bs) {
			return
		}
		if len(bs.Overrides) == 0 {
			bs.Overrides = nil
		}
		if err := config.UpdateConfig(func(cfg *config.Config) error {
			cfg.BucketStrategy = bs
			return nil
		}); err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "bucket_strategy": bs})
	}
}

// DeleteBucketStrategyConfig clears the persisted bucket_strategy section of paisa.yaml.
func DeleteBucketStrategyConfig() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := config.UpdateConfig(func(cfg *config.Config) error {
			cfg.BucketStrategy = config.BucketStrategyConfig{}
			return nil
		}); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	}
}
