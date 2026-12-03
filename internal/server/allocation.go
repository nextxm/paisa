package server

import (
	"sort"
	"strings"
	"time"

	"github.com/samber/lo"
	"github.com/shopspring/decimal"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Aggregate struct {
	Date         time.Time       `json:"date"`
	Account      string          `json:"account"`
	MarketAmount decimal.Decimal `json:"market_amount"`
}

type AllocationTargetConfig struct {
	Name     string
	Target   decimal.Decimal
	Accounts []string
}

type AllocationTarget struct {
	Name           string               `json:"name"`
	Target         decimal.Decimal      `json:"target"`
	Current        decimal.Decimal      `json:"current"`
	Aggregates     map[string]Aggregate `json:"aggregates"`
	MarketAmount   decimal.Decimal      `json:"market_amount"`
	TargetAmount   decimal.Decimal      `json:"target_amount"`
	Drift          decimal.Decimal      `json:"drift"`
	DriftTolerance decimal.Decimal      `json:"drift_tolerance"`
	Status         string               `json:"status"` // "in_band", "overweight", "underweight"
	Accounts       []string             `json:"accounts"`
	Commodities    []string             `json:"commodities"`
}

type UnallocatedAccount struct {
	Account      string          `json:"account"`
	MarketAmount decimal.Decimal `json:"market_amount"`
	Current      decimal.Decimal `json:"current"`
}

type UnallocatedAllocation struct {
	MarketAmount decimal.Decimal      `json:"market_amount"`
	Current      decimal.Decimal      `json:"current"`
	Accounts     []UnallocatedAccount `json:"accounts"`
}

type RebalanceItem struct {
	Name         string          `json:"name"`
	Target       decimal.Decimal `json:"target"`
	Current      decimal.Decimal `json:"current"`
	MarketAmount decimal.Decimal `json:"market_amount"`
	TargetAmount decimal.Decimal `json:"target_amount"`
	Action       string          `json:"action"` // "BUY", "SELL", "HOLD"
	Amount       decimal.Decimal `json:"amount"` // absolute amount
	NewPercent   decimal.Decimal `json:"new_percent"`
}

type RebalancePlan struct {
	Mode        string          `json:"mode"` // "cash_injection" or "full_rebalance"
	CashAmount  decimal.Decimal `json:"cash_amount"`
	TotalBefore decimal.Decimal `json:"total_before"`
	TotalAfter  decimal.Decimal `json:"total_after"`
	Items       []RebalanceItem `json:"items"`
}

type RebalanceRequest struct {
	Cash float64 `json:"cash"`
	Mode string  `json:"mode"`
}

func GetAllocation(db *gorm.DB) gin.H {
	return GetAllocationAsOf(db, utils.ToDate(utils.Now()))
}

func GetAllocationAsOf(db *gorm.DB, asOfDate time.Time) gin.H {
	postings := query.Init(db).UntilDate(asOfDate).Like("Assets:%").All()

	endOfAsOf := utils.EndOfDay(asOfDate)
	postings = lo.Map(postings, func(p posting.Posting, _ int) posting.Posting {
		p.MarketAmount = service.GetMarketPrice(db, p, endOfAsOf)
		return p
	})
	aggregates := computeAggregate(postings, endOfAsOf)
	aggregates_timeline := computeAggregateTimelineAsOf(db, postings, asOfDate)
	allocation_targets := computeAllocationTargets(db, postings)
	res := gin.H{"aggregates": aggregates, "aggregates_timeline": aggregates_timeline, "allocation_targets": allocation_targets}
	if len(allocation_targets) > 0 {
		res["rebalance"] = ComputeRebalancePlan(allocation_targets, decimal.Zero, "full_rebalance")
		res["unallocated"] = computeUnallocated(postings, config.GetConfig().AllocationTargets)
	}
	return res
}

func computeAggregateTimeline(db *gorm.DB, postings []posting.Posting) []map[string]Aggregate {
	return computeAggregateTimelineAsOf(db, postings, utils.ToDate(utils.Now()))
}

func computeAggregateTimelineAsOf(db *gorm.DB, postings []posting.Posting, asOfDate time.Time) []map[string]Aggregate {
	var timeline []map[string]Aggregate

	var p posting.Posting

	type RunningSum struct {
		units decimal.Decimal
		cost  decimal.Decimal
	}

	accumulator := make(map[string]map[string]RunningSum)

	if len(postings) == 0 {
		return timeline
	}

	end := utils.EndOfDay(asOfDate)
	for start := utils.ToDate(postings[0].Date); start.Before(end); start = start.AddDate(0, 0, 1) {
		for len(postings) > 0 && (utils.ToDate(postings[0].Date).Before(start) || utils.ToDate(postings[0].Date).Equal(start)) {
			p, postings = postings[0], postings[1:]
			rsByAccount := accumulator[p.Account]
			if rsByAccount == nil {
				rsByAccount = make(map[string]RunningSum)
			}

			rs := rsByAccount[p.Commodity]
			rs.units = rs.units.Add(p.Quantity)
			rs.cost = rs.cost.Add(p.Amount)

			rsByAccount[p.Commodity] = rs
			accumulator[p.Account] = rsByAccount

		}

		dayPrices := make(map[string]price.Price)
		result := make(map[string]Aggregate, len(accumulator))

		for account, rsByAccount := range accumulator {
			marketAmount := decimal.Zero

			for commodity, rs := range rsByAccount {
				if utils.IsCurrency(commodity) {
					marketAmount = marketAmount.Add(rs.cost)
				} else {
					unitPrice, ok := dayPrices[commodity]
					if !ok {
						unitPrice = service.GetUnitPrice(db, commodity, start)
						dayPrices[commodity] = unitPrice
					}
					if !unitPrice.Value.Equal(decimal.Zero) {
						marketAmount = marketAmount.Add(rs.units.Mul(unitPrice.Value))
					} else {
						marketAmount = marketAmount.Add(rs.cost)
					}
				}
			}

			result[account] = Aggregate{Date: start, Account: account, MarketAmount: marketAmount}

		}

		timeline = append(timeline, result)

	}
	return timeline
}

func computeAllocationTargets(db *gorm.DB, postings []posting.Posting) []AllocationTarget {
	var targetAllocations []AllocationTarget
	allocationTargetConfigs := config.GetConfig().AllocationTargets

	if len(postings) == 0 || len(allocationTargetConfigs) == 0 {
		return targetAllocations
	}

	totalMarketAmount := accounting.CurrentBalance(postings)

	for _, allocationTargetConfig := range allocationTargetConfigs {
		targetAllocations = append(targetAllocations, computeAllocationTarget(db, postings, allocationTargetConfig, totalMarketAmount))
	}

	return targetAllocations
}

func filterAllocationPostings(postings []posting.Posting, cfg config.AllocationTarget) []posting.Posting {
	filtered := postings
	if len(cfg.Accounts) > 0 && len(cfg.Commodities) > 0 {
		filtered = accounting.FilterByGlob(filtered, cfg.Accounts)
		filtered = lo.Filter(filtered, func(p posting.Posting, _ int) bool {
			return lo.Contains(cfg.Commodities, p.Commodity)
		})
	} else if len(cfg.Accounts) > 0 {
		filtered = accounting.FilterByGlob(filtered, cfg.Accounts)
	} else if len(cfg.Commodities) > 0 {
		filtered = lo.Filter(filtered, func(p posting.Posting, _ int) bool {
			return lo.Contains(cfg.Commodities, p.Commodity)
		})
	}
	return filtered
}

func computeUnallocated(postings []posting.Posting, allocationTargetConfigs []config.AllocationTarget) UnallocatedAllocation {
	if len(postings) == 0 || len(allocationTargetConfigs) == 0 {
		return UnallocatedAllocation{Accounts: []UnallocatedAccount{}}
	}

	totalMarketAmount := accounting.CurrentBalance(postings)
	unallocatedPostings := lo.Filter(postings, func(p posting.Posting, _ int) bool {
		single := []posting.Posting{p}
		for _, cfg := range allocationTargetConfigs {
			if len(filterAllocationPostings(single, cfg)) > 0 {
				return false
			}
		}
		return true
	})

	byAccount := lo.GroupBy(unallocatedPostings, func(p posting.Posting) string { return p.Account })
	accounts := make([]UnallocatedAccount, 0, len(byAccount))
	unallocatedTotal := decimal.Zero
	minThreshold := decimal.NewFromFloat(0.01)

	for account, ps := range byAccount {
		amt := accounting.CurrentBalance(ps)
		if amt.Abs().LessThan(minThreshold) {
			continue
		}
		unallocatedTotal = unallocatedTotal.Add(amt)
		pct := decimal.Zero
		if !totalMarketAmount.IsZero() {
			pct = amt.Div(totalMarketAmount).Mul(decimal.NewFromInt(100)).Round(2)
		}
		accounts = append(accounts, UnallocatedAccount{
			Account:      account,
			MarketAmount: amt,
			Current:      pct,
		})
	}

	sort.Slice(accounts, func(i, j int) bool {
		if !accounts[i].MarketAmount.Equal(accounts[j].MarketAmount) {
			return accounts[i].MarketAmount.GreaterThan(accounts[j].MarketAmount)
		}
		return accounts[i].Account < accounts[j].Account
	})

	current := decimal.Zero
	if !totalMarketAmount.IsZero() {
		current = unallocatedTotal.Div(totalMarketAmount).Mul(decimal.NewFromInt(100)).Round(2)
	}

	return UnallocatedAllocation{
		MarketAmount: unallocatedTotal,
		Current:      current,
		Accounts:     accounts,
	}
}

func computeAllocationTarget(db *gorm.DB, postings []posting.Posting, allocationTargetConfig config.AllocationTarget, total decimal.Decimal) AllocationTarget {
	date := utils.EndOfToday()
	filteredPostings := filterAllocationPostings(postings, allocationTargetConfig)

	aggregates := computeAggregate(filteredPostings, date)
	currentTotal := accounting.CurrentBalance(filteredPostings)
	current := decimal.Zero
	if !total.IsZero() {
		current = (currentTotal.Div(total)).Mul(decimal.NewFromInt(100)).Round(2)
	}
	target := decimal.NewFromFloat(allocationTargetConfig.Target)
	targetAmount := total.Mul(target).Div(decimal.NewFromInt(100)).Round(2)
	drift := current.Sub(target)
	driftTolerance := decimal.NewFromFloat(5.0)
	if allocationTargetConfig.Drift > 0 {
		driftTolerance = decimal.NewFromFloat(allocationTargetConfig.Drift)
	}
	status := "in_band"
	if drift.GreaterThan(driftTolerance) {
		status = "overweight"
	} else if drift.LessThan(driftTolerance.Neg()) {
		status = "underweight"
	}

	return AllocationTarget{
		Name:           allocationTargetConfig.Name,
		Target:         target,
		Current:        current,
		Aggregates:     aggregates,
		MarketAmount:   currentTotal,
		TargetAmount:   targetAmount,
		Drift:          drift,
		DriftTolerance: driftTolerance,
		Status:         status,
		Accounts:       allocationTargetConfig.Accounts,
		Commodities:    allocationTargetConfig.Commodities,
	}
}

func computeAggregate(postings []posting.Posting, date time.Time) map[string]Aggregate {
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	result := make(map[string]Aggregate)
	for account, ps := range byAccount {
		var parts []string
		for _, part := range strings.Split(account, ":") {
			parts = append(parts, part)
			parent := strings.Join(parts, ":")
			result[parent] = Aggregate{Account: parent}
		}

		marketAmount := accounting.CurrentBalance(ps)
		result[account] = Aggregate{Date: date, Account: account, MarketAmount: marketAmount}

	}
	return result
}

func ComputeRebalancePlan(targets []AllocationTarget, cash decimal.Decimal, mode string) RebalancePlan {
	if mode == "" {
		if cash.GreaterThan(decimal.Zero) {
			mode = "cash_injection"
		} else {
			mode = "full_rebalance"
		}
	}

	totalBefore := decimal.Zero
	for _, t := range targets {
		totalBefore = totalBefore.Add(t.MarketAmount)
	}

	if cash.LessThan(decimal.Zero) {
		cash = decimal.Zero
	}

	totalAfter := totalBefore.Add(cash)
	items := make([]RebalanceItem, 0, len(targets))

	if totalAfter.IsZero() {
		for _, t := range targets {
			items = append(items, RebalanceItem{
				Name:         t.Name,
				Target:       t.Target,
				Current:      t.Current,
				MarketAmount: t.MarketAmount,
				TargetAmount: decimal.Zero,
				Action:       "HOLD",
				Amount:       decimal.Zero,
				NewPercent:   decimal.Zero,
			})
		}
		return RebalancePlan{
			Mode:        mode,
			CashAmount:  cash,
			TotalBefore: totalBefore,
			TotalAfter:  totalAfter,
			Items:       items,
		}
	}

	if mode == "full_rebalance" || cash.IsZero() {
		for _, t := range targets {
			idealTargetAmount := totalAfter.Mul(t.Target).Div(decimal.NewFromInt(100)).Round(2)
			delta := idealTargetAmount.Sub(t.MarketAmount)
			action := "HOLD"
			amount := decimal.Zero

			if delta.GreaterThan(decimal.NewFromFloat(0.01)) {
				action = "BUY"
				amount = delta.Round(2)
			} else if delta.LessThan(decimal.NewFromFloat(-0.01)) {
				action = "SELL"
				amount = delta.Abs().Round(2)
			}

			newPercent := t.Target
			items = append(items, RebalanceItem{
				Name:         t.Name,
				Target:       t.Target,
				Current:      t.Current,
				MarketAmount: t.MarketAmount,
				TargetAmount: idealTargetAmount,
				Action:       action,
				Amount:       amount,
				NewPercent:   newPercent,
			})
		}
	} else {
		// Cash injection mode (Buy only, no selling)
		type bucketDeficit struct {
			index   int
			deficit decimal.Decimal
			target  decimal.Decimal
		}
		deficits := make([]bucketDeficit, len(targets))
		totalDeficit := decimal.Zero
		totalTarget := decimal.Zero

		for i, t := range targets {
			ideal := totalAfter.Mul(t.Target).Div(decimal.NewFromInt(100)).Round(2)
			def := ideal.Sub(t.MarketAmount)
			if def.LessThan(decimal.Zero) {
				def = decimal.Zero
			}
			deficits[i] = bucketDeficit{index: i, deficit: def, target: t.Target}
			totalDeficit = totalDeficit.Add(def)
			totalTarget = totalTarget.Add(t.Target)
		}

		allocations := make([]decimal.Decimal, len(targets))
		if totalDeficit.GreaterThan(decimal.Zero) {
			if cash.LessThanOrEqual(totalDeficit) {
				for i, d := range deficits {
					if totalDeficit.GreaterThan(decimal.Zero) {
						allocations[i] = cash.Mul(d.deficit).Div(totalDeficit).Round(2)
					}
				}
			} else {
				remaining := cash.Sub(totalDeficit)
				for i, d := range deficits {
					alloc := d.deficit
					if totalTarget.GreaterThan(decimal.Zero) {
						surplus := remaining.Mul(d.target).Div(totalTarget).Round(2)
						alloc = alloc.Add(surplus)
					}
					allocations[i] = alloc
				}
			}
		} else {
			// All buckets already at or above ideal; distribute proportionally by target
			for i, t := range targets {
				if totalTarget.GreaterThan(decimal.Zero) {
					allocations[i] = cash.Mul(t.Target).Div(totalTarget).Round(2)
				}
			}
		}

		for i, t := range targets {
			alloc := allocations[i]
			action := "HOLD"
			if alloc.GreaterThan(decimal.NewFromFloat(0.01)) {
				action = "BUY"
			} else {
				alloc = decimal.Zero
			}

			newAmount := t.MarketAmount.Add(alloc)
			newPercent := decimal.Zero
			if totalAfter.GreaterThan(decimal.Zero) {
				newPercent = newAmount.Div(totalAfter).Mul(decimal.NewFromInt(100)).Round(2)
			}
			targetAmount := totalAfter.Mul(t.Target).Div(decimal.NewFromInt(100)).Round(2)

			items = append(items, RebalanceItem{
				Name:         t.Name,
				Target:       t.Target,
				Current:      t.Current,
				MarketAmount: t.MarketAmount,
				TargetAmount: targetAmount,
				Action:       action,
				Amount:       alloc,
				NewPercent:   newPercent,
			})
		}
	}

	return RebalancePlan{
		Mode:        mode,
		CashAmount:  cash,
		TotalBefore: totalBefore,
		TotalAfter:  totalAfter,
		Items:       items,
	}
}

func RebalanceHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req RebalanceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "invalid request body"})
			return
		}

		postings := query.Init(db).Like("Assets:%").All()
		now := utils.EndOfToday()
		postings = lo.Map(postings, func(p posting.Posting, _ int) posting.Posting {
			p.MarketAmount = service.GetMarketPrice(db, p, now)
			return p
		})
		targets := computeAllocationTargets(db, postings)
		plan := ComputeRebalancePlan(targets, decimal.NewFromFloat(req.Cash), req.Mode)
		c.JSON(200, plan)
	}
}

func SaveAllocationTargetsHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var targets []config.AllocationTarget
		if err := c.ShouldBindJSON(&targets); err != nil {
			c.JSON(400, gin.H{"error": "invalid target data: " + err.Error()})
			return
		}

		for _, t := range targets {
			if strings.TrimSpace(t.Name) == "" {
				c.JSON(400, gin.H{"error": "target name cannot be empty"})
				return
			}
			if t.Target < 0 || t.Target > 100 {
				c.JSON(400, gin.H{"error": "target percentage must be between 0 and 100"})
				return
			}
		}

		cfg := config.GetConfig()
		cfg.AllocationTargets = targets
		if err := config.SaveConfigObject(cfg); err != nil {
			c.JSON(500, gin.H{"error": "failed to save configuration: " + err.Error()})
			return
		}
		if db != nil {
			_ = setSnapshotDirty(db, snapshotKindAllocation, true)
		}

		c.JSON(200, gin.H{"success": true})
	}
}
