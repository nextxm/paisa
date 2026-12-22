package goal

import (
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type GoalSummary struct {
	Type       string          `json:"type"`
	Name       string          `json:"name"`
	Id         string          `json:"id"`
	Icon       string          `json:"icon"`
	Current    decimal.Decimal `json:"current"`
	Target     decimal.Decimal `json:"target"`
	TargetDate string          `json:"targetDate"`
	Priority   int             `json:"priority"`
}

func GetGoalSummaries(db *gorm.DB) []GoalSummary {
	assetPostings := query.Init(db).Like("Assets:%").All()
	assetPostings = service.PopulateMarketPrice(db, assetPostings)
	return buildGoalSummaries(db, assetPostings)
}

func GetGoalSummariesAsOf(db *gorm.DB, asOfDate time.Time) []GoalSummary {
	assetPostings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()
	assetPostings = service.PopulateMarketPriceAt(db, assetPostings, asOfDate)
	return buildGoalSummaries(db, assetPostings)
}

func buildGoalSummaries(db *gorm.DB, assetPostings []posting.Posting) []GoalSummary {
	cfg := config.GetConfig()
	summaries := make([]GoalSummary, 0, len(cfg.Goals.Retirement)+len(cfg.Goals.Savings)+len(cfg.Goals.Life)+1)
	goalAccountLists := make([][]string, 0, len(cfg.Goals.Retirement)+len(cfg.Goals.Savings)+len(cfg.Goals.Life))

	for _, g := range cfg.Goals.Retirement {
		summaries = append(summaries, getRetirementSummary(db, assetPostings, g))
		if len(g.Savings) > 0 {
			goalAccountLists = append(goalAccountLists, g.Savings)
		}
	}

	for _, g := range cfg.Goals.Savings {
		summaries = append(summaries, getSavingsSummary(db, assetPostings, g))
		if len(g.Accounts) > 0 {
			goalAccountLists = append(goalAccountLists, g.Accounts)
		}
	}

	for _, lg := range cfg.Goals.Life {
		summaries = append(summaries, getLifeGoalSummary(assetPostings, lg))
		if len(lg.FundedBy) > 0 {
			goalAccountLists = append(goalAccountLists, lg.FundedBy)
		}
	}

	if len(summaries) > 0 || len(assetPostings) > 0 {
		unallocatedTotal, totalAssets := computeUnallocatedAssets(assetPostings, goalAccountLists)
		summaries = append(summaries, GoalSummary{
			Type:     "unallocated",
			Id:       "unallocated",
			Name:     "Unallocated",
			Icon:     "mdi:wallet-outline",
			Current:  unallocatedTotal,
			Target:   totalAssets,
			Priority: -1,
		})
	}

	return summaries
}

func getLifeGoalSummary(ps []posting.Posting, conf config.LifeGoal) GoalSummary {
	current := decimal.Zero
	if len(conf.FundedBy) > 0 {
		funded := accounting.FilterByGlob(ps, conf.FundedBy)
		current = accounting.CurrentBalance(funded)
	}

	goalType := conf.Type
	if goalType == "" {
		goalType = "milestone"
	}
	target := decimal.NewFromFloat(conf.TargetAmount)
	targetDate := conf.TargetDate
	if goalType == "recurring" {
		if target.IsZero() && conf.MonthlyAlloc > 0 {
			target = decimal.NewFromFloat(conf.MonthlyAlloc)
		}
		if targetDate == "" {
			targetDate = conf.EndDate
		}
	}

	return GoalSummary{
		Type:       goalType,
		Id:         "life-" + conf.Name,
		Name:       conf.Name,
		Icon:       conf.Icon,
		Current:    current,
		Target:     target,
		TargetDate: targetDate,
		Priority:   conf.Priority,
	}
}

func computeUnallocatedAssets(assetPostings []posting.Posting, goalAccountLists [][]string) (decimal.Decimal, decimal.Decimal) {
	totalAssets := accounting.CurrentBalance(assetPostings)
	if len(goalAccountLists) == 0 {
		return totalAssets, totalAssets
	}

	allocatedByAccount := make(map[string]bool)
	unallocated := make([]posting.Posting, 0, len(assetPostings))
	for _, p := range assetPostings {
		allocated, seen := allocatedByAccount[p.Account]
		if !seen {
			probe := []posting.Posting{{Account: p.Account}}
			for _, accounts := range goalAccountLists {
				if len(accounting.FilterByGlob(probe, accounts)) > 0 {
					allocated = true
					break
				}
			}
			allocatedByAccount[p.Account] = allocated
		}
		if !allocated {
			unallocated = append(unallocated, p)
		}
	}

	return accounting.CurrentBalance(unallocated), totalAssets
}

func GetGoalDetails(db *gorm.DB, goalType string, name string) gin.H {
	switch goalType {
	case "retirement":
		conf, _ := lo.Find(config.GetConfig().Goals.Retirement, func(conf config.RetirementGoal) bool { return conf.Name == name })
		return getRetirementDetail(db, conf)
	case "savings":
		conf, _ := lo.Find(config.GetConfig().Goals.Savings, func(conf config.SavingsGoal) bool { return conf.Name == name })
		return getSavingsDetail(db, conf)
	}
	return gin.H{}
}
