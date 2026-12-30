package simulator

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// SimulationConfig holds all parameters for a Monte Carlo simulation run.
type SimulationConfig struct {
	Iterations             int             `json:"iterations"`
	MonthsToProject        int             `json:"months_to_project"`
	StartDate              time.Time       `json:"start_date"`
	CurrentNetworth        decimal.Decimal `json:"current_networth"`
	MonthlyContrib         decimal.Decimal `json:"monthly_contribution"`
	ContribGrowthPct       decimal.Decimal `json:"contribution_growth_rate"` // annual %, e.g. 5.0
	ExpectedReturn         decimal.Decimal `json:"expected_return"`          // annual %, e.g. 12.0
	ReturnVolatility       decimal.Decimal `json:"return_volatility"`        // annual %, e.g. 18.0
	InflationRate          decimal.Decimal `json:"inflation_rate"`           // annual %, e.g. 6.0
	SWR                    decimal.Decimal `json:"swr"`                      // %, e.g. 4.0
	AnnualExpenses         decimal.Decimal `json:"annual_expenses"`          // current annual expenses
	RealTerms              bool            `json:"real_terms,omitempty"`
	WithdrawalTaxDragPct   decimal.Decimal `json:"withdrawal_tax_drag_pct,omitempty"`
	PostFIREMonthlyIncome  decimal.Decimal `json:"post_fire_monthly_income,omitempty"`
	GlidePathReturnPct     decimal.Decimal `json:"glide_path_return_pct,omitempty"`
	GlidePathVolatilityPct decimal.Decimal `json:"glide_path_volatility_pct,omitempty"`
	Goals                  []GoalCashflow  `json:"goals"`
}

// StressTestResult holds the outcome of a deterministic historical sequence-of-returns stress test.
type StressTestResult struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	FinalBalance decimal.Decimal `json:"final_balance"`
	MinBalance   decimal.Decimal `json:"min_balance"`
	Survived     bool            `json:"survived"`
	FIREYear     int             `json:"fire_year"`
}

// GoalCashflow represents a scheduled outflow for a goal at a specific month.
type GoalCashflow struct {
	GoalID           string          `json:"goal_id"`
	Name             string          `json:"name"`
	Month            int             `json:"month"`
	Amount           decimal.Decimal `json:"amount"`
	InflationRate    decimal.Decimal `json:"inflation_rate"` // per-goal override; zero = use global unless HasInflationRate is true
	HasInflationRate bool            `json:"has_inflation_rate,omitempty"`
	Priority         int             `json:"priority"`
}

// MonthlyPoint represents a single month's projected balance.
type MonthlyPoint struct {
	Date          time.Time       `json:"date"`
	BalanceAmount decimal.Decimal `json:"balance_amount"`
}

// GoalProbability holds the probability of meeting a specific goal.
type GoalProbability struct {
	GoalID      string  `json:"goal_id"`
	Name        string  `json:"name"`
	Month       int     `json:"month"`
	Probability float64 `json:"probability"`
}

// SimulationResult holds the aggregated results of a Monte Carlo simulation.
type SimulationResult struct {
	Bands             map[string][]MonthlyPoint `json:"bands"`
	FIREProbability   float64                   `json:"fire_probability"`
	FIREYearP50       int                       `json:"fire_year_p50"`
	FIREYearP25       int                       `json:"fire_year_p25"`
	FIREYearP75       int                       `json:"fire_year_p75"`
	TargetCorpus      decimal.Decimal           `json:"target_corpus"`
	RealTerms         bool                      `json:"real_terms"`
	GoalProbabilities []GoalProbability         `json:"goal_probabilities"`
	StressTests       []StressTestResult        `json:"stress_tests,omitempty"`
	Iterations        int                       `json:"iterations"`
	MonthsProjected   int                       `json:"months_projected"`
}

var (
	simulationCacheMu sync.RWMutex
	simulationCache   = map[string]SimulationResult{}
)

// ClearCache resets cached simulation results. Called by global cache.Clear().
func ClearCache() {
	simulationCacheMu.Lock()
	defer simulationCacheMu.Unlock()
	simulationCache = map[string]SimulationResult{}
}

// DefaultConfig returns a SimulationConfig with sensible defaults.
func DefaultConfig() SimulationConfig {
	return SimulationConfig{
		Iterations:       1000,
		MonthsToProject:  360,
		StartDate:        time.Now(),
		SWR:              decimal.NewFromFloat(4.0),
		InflationRate:    decimal.NewFromFloat(6.0),
		ExpectedReturn:   decimal.NewFromFloat(12.0),
		ReturnVolatility: decimal.NewFromFloat(18.0),
	}
}

// Run executes a Monte Carlo simulation and returns aggregated results with
// percentile bands (P10/P25/P50/P75/P90) and FIRE probability.
func Run(cfg SimulationConfig) SimulationResult {
	if cfg.Iterations <= 0 {
		cfg.Iterations = 1000
	}
	if cfg.MonthsToProject <= 0 {
		cfg.MonthsToProject = 360
	}

	cacheKey := simulationCacheKey(cfg)
	if cached, ok := getCachedResult(cacheKey); ok {
		return cached
	}

	// Pre-compute monthly parameters from annual rates
	annualReturn, _ := cfg.ExpectedReturn.Div(decimal.NewFromInt(100)).Float64()
	annualVol, _ := cfg.ReturnVolatility.Div(decimal.NewFromInt(100)).Float64()

	// Log-normal monthly parameters:
	//   μ_monthly = ln(1 + r_annual) / 12
	//   σ_monthly = σ_annual / sqrt(12)
	if annualReturn <= -1.0 {
		annualReturn = -0.9999
	}
	monthlyMu := math.Log(1+annualReturn) / 12.0
	monthlySigma := math.Max(0, annualVol) / math.Sqrt(12.0)

	monthlyContrib, _ := cfg.MonthlyContrib.Float64()
	contribGrowthAnnual, _ := cfg.ContribGrowthPct.Div(decimal.NewFromInt(100)).Float64()
	if contribGrowthAnnual <= -1.0 {
		contribGrowthAnnual = -0.9999
	}
	monthlyContribGrowth := math.Pow(1+contribGrowthAnnual, 1.0/12.0) - 1.0

	globalInflationAnnual, _ := cfg.InflationRate.Div(decimal.NewFromInt(100)).Float64()
	if globalInflationAnnual <= -1.0 {
		globalInflationAnnual = -0.99
	}
	currentNW, _ := cfg.CurrentNetworth.Float64()
	annualExpenses, _ := cfg.AnnualExpenses.Float64()
	swrPct, _ := cfg.SWR.Div(decimal.NewFromInt(100)).Float64()
	taxDragPct, _ := cfg.WithdrawalTaxDragPct.Div(decimal.NewFromInt(100)).Float64()
	if taxDragPct < 0 {
		taxDragPct = 0
	}
	if taxDragPct > 0.5 {
		taxDragPct = 0.5
	}
	postFIREAnnualIncome := cfg.PostFIREMonthlyIncome.InexactFloat64() * 12.0
	if postFIREAnnualIncome < 0 {
		postFIREAnnualIncome = 0
	}

	glideReturnAnnual := annualReturn
	glideVolAnnual := annualVol
	if cfg.GlidePathReturnPct.GreaterThan(decimal.Zero) {
		glideReturnAnnual, _ = cfg.GlidePathReturnPct.Div(decimal.NewFromInt(100)).Float64()
	}
	if cfg.GlidePathVolatilityPct.GreaterThan(decimal.Zero) {
		glideVolAnnual, _ = cfg.GlidePathVolatilityPct.Div(decimal.NewFromInt(100)).Float64()
	}
	if glideReturnAnnual <= -1.0 {
		glideReturnAnnual = -0.9999
	}
	glideMonthlyMu := math.Log(1+glideReturnAnnual) / 12.0
	glideMonthlySigma := math.Max(0, glideVolAnnual) / math.Sqrt(12.0)

	netAnnualGap := math.Max(0, annualExpenses-postFIREAnnualIncome)
	grossAnnualWithdrawal := netAnnualGap
	if taxDragPct > 0 && taxDragPct < 1 {
		grossAnnualWithdrawal = netAnnualGap / (1.0 - taxDragPct)
	}
	var targetCorpus float64
	if swrPct > 0 && grossAnnualWithdrawal > 0 {
		targetCorpus = grossAnnualWithdrawal / swrPct
	}

	// Pre-index goal outflows by month for fast lookup
	type goalEntry struct {
		goalID        string
		name          string
		amount        float64
		inflationRate float64
		priority      int
	}
	goalsByMonth := make(map[int][]goalEntry)
	goalNames := make(map[string]string)
	goalLastMonth := make(map[string]int)
	goalAllOutOfHorizon := make(map[string]bool)
	for _, g := range cfg.Goals {
		ir, _ := g.InflationRate.Float64()
		if !g.HasInflationRate && ir == 0 {
			ir = globalInflationAnnual
		} else {
			ir = ir / 100.0
		}
		if ir <= -1.0 {
			ir = -0.99
		}
		goalsByMonth[g.Month] = append(goalsByMonth[g.Month], goalEntry{
			goalID:        g.GoalID,
			name:          g.Name,
			amount:        g.Amount.InexactFloat64(),
			inflationRate: ir,
			priority:      g.Priority,
		})
		if _, seen := goalNames[g.GoalID]; !seen {
			goalNames[g.GoalID] = g.Name
			goalAllOutOfHorizon[g.GoalID] = g.Month >= cfg.MonthsToProject
		} else if g.Month < cfg.MonthsToProject {
			goalAllOutOfHorizon[g.GoalID] = false
		}
		if g.Month > goalLastMonth[g.GoalID] {
			goalLastMonth[g.GoalID] = g.Month
		}
	}
	for month := range goalsByMonth {
		sort.Slice(goalsByMonth[month], func(i, j int) bool {
			if goalsByMonth[month][i].priority != goalsByMonth[month][j].priority {
				return goalsByMonth[month][i].priority > goalsByMonth[month][j].priority
			}
			return goalsByMonth[month][i].goalID < goalsByMonth[month][j].goalID
		})
	}

	// Allocate storage: allBalances[iteration][month]
	allBalances := make([][]float64, cfg.Iterations)
	fireMonths := make([]int, cfg.Iterations)
	goalSuccessCount := make(map[string]int)

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := 0; i < cfg.Iterations; i++ {
		balances := make([]float64, cfg.MonthsToProject)
		balance := currentNW
		contrib := monthlyContrib
		fireMonth := -1
		goalFailed := make(map[string]bool)

		for m := 0; m < cfg.MonthsToProject; m++ {
			// Sample monthly return from log-normal distribution (use glide-path after FIRE)
			z := rng.NormFloat64()
			mu, sigma := monthlyMu, monthlySigma
			if fireMonth != -1 {
				mu, sigma = glideMonthlyMu, glideMonthlySigma
			}
			monthlyReturn := math.Exp(mu-0.5*sigma*sigma+sigma*z) - 1.0

			// Apply return
			balance = balance * (1.0 + monthlyReturn)

			if fireMonth == -1 {
				// Pre-FIRE: add growing monthly contribution
				balance += contrib
				contrib *= (1.0 + monthlyContribGrowth)
			} else if grossAnnualWithdrawal > 0 {
				// Post-FIRE: stop contributions and deduct inflation-adjusted living expenses
				yearsFromStart := float64(m) / 12.0
				balance -= (grossAnnualWithdrawal / 12.0) * math.Pow(1+globalInflationAnnual, yearsFromStart)
			}

			// Subtract goal outflows
			if goals, ok := goalsByMonth[m]; ok {
				for _, g := range goals {
					yearsFromStart := float64(m) / 12.0
					inflatedAmount := g.amount * math.Pow(1+g.inflationRate, yearsFromStart)
					if balance >= inflatedAmount {
						balance -= inflatedAmount
					} else {
						balance = 0
						goalFailed[g.goalID] = true
					}
				}
			}

			balances[m] = balance

			// Check FIRE: balance >= target corpus (inflated)
			if fireMonth == -1 && targetCorpus > 0 {
				yearsFromStart := float64(m) / 12.0
				inflatedTarget := targetCorpus * math.Pow(1+globalInflationAnnual, yearsFromStart)
				if balance >= inflatedTarget {
					fireMonth = m
				}
			}
		}

		allBalances[i] = balances
		fireMonths[i] = fireMonth
		for goalID := range goalNames {
			if !goalAllOutOfHorizon[goalID] && !goalFailed[goalID] {
				goalSuccessCount[goalID]++
			}
		}
	}

	// --- Aggregation ---
	result := SimulationResult{
		Bands:           make(map[string][]MonthlyPoint),
		Iterations:      cfg.Iterations,
		MonthsProjected: cfg.MonthsToProject,
		TargetCorpus:    decimal.NewFromFloat(targetCorpus).Round(0),
		RealTerms:       cfg.RealTerms,
	}

	percentiles := []struct {
		label string
		pct   float64
	}{
		{"p10", 0.10},
		{"p25", 0.25},
		{"p50", 0.50},
		{"p75", 0.75},
		{"p90", 0.90},
	}

	// For each month, collect all iteration values, sort, and pick percentiles
	monthBalances := make([]float64, cfg.Iterations)
	for _, p := range percentiles {
		points := make([]MonthlyPoint, cfg.MonthsToProject)
		for m := 0; m < cfg.MonthsToProject; m++ {
			for i := 0; i < cfg.Iterations; i++ {
				monthBalances[i] = allBalances[i][m]
			}
			sort.Float64s(monthBalances)
			idx := int(math.Round(p.pct * float64(cfg.Iterations-1)))
			if idx >= cfg.Iterations {
				idx = cfg.Iterations - 1
			}
			val := monthBalances[idx]
			if cfg.RealTerms && globalInflationAnnual != 0 {
				deflator := math.Pow(1+globalInflationAnnual, float64(m+1)/12.0)
				if deflator > 0 {
					val = val / deflator
				}
			}
			if math.IsNaN(val) || math.IsInf(val, 0) {
				val = 0
			}
			points[m] = MonthlyPoint{
				Date:          cfg.StartDate.AddDate(0, m+1, 0),
				BalanceAmount: decimal.NewFromFloat(val).Round(0),
			}
		}
		result.Bands[p.label] = points
	}

	result.StressTests = runHistoricalStressTests(
		currentNW,
		monthlyContrib,
		monthlyContribGrowth,
		annualReturn,
		globalInflationAnnual,
		targetCorpus,
		grossAnnualWithdrawal,
		cfg.MonthsToProject,
		cfg.RealTerms,
	)

	// FIRE probability and year percentiles
	fireCount := 0
	var fireMonthValues []int
	for _, fm := range fireMonths {
		if fm >= 0 {
			fireCount++
			fireMonthValues = append(fireMonthValues, fm)
		}
	}
	result.FIREProbability = math.Round(float64(fireCount)/float64(cfg.Iterations)*1000) / 1000

	if len(fireMonthValues) > 0 {
		sort.Ints(fireMonthValues)
		n := len(fireMonthValues)
		result.FIREYearP25 = (fireMonthValues[n*25/100] + 6) / 12
		result.FIREYearP50 = (fireMonthValues[n*50/100] + 6) / 12
		result.FIREYearP75 = (fireMonthValues[n*75/100] + 6) / 12
	}

	// Goal probabilities
	for goalID, name := range goalNames {
		result.GoalProbabilities = append(result.GoalProbabilities, GoalProbability{
			GoalID:      goalID,
			Name:        name,
			Month:       goalLastMonth[goalID],
			Probability: math.Round(float64(goalSuccessCount[goalID])/float64(cfg.Iterations)*1000) / 1000,
		})
	}
	// Sort for deterministic output
	sort.Slice(result.GoalProbabilities, func(i, j int) bool {
		return result.GoalProbabilities[i].GoalID < result.GoalProbabilities[j].GoalID
	})

	setCachedResult(cacheKey, result)
	return result
}

func runHistoricalStressTests(
	startNW, monthlyContrib, monthlyContribGrowth, baseAnnualReturn, baseInflation, targetCorpus, grossAnnualWithdrawal float64,
	months int,
	realTerms bool,
) []StressTestResult {
	scenarios := []struct {
		name         string
		description  string
		annualShocks []float64
		extraInfl    float64
	}{
		{
			name:         "2000 Dot-Com Crash",
			description:  "3-year bear market (-9%, -12%, -22%) followed by baseline returns",
			annualShocks: []float64{-0.09, -0.12, -0.22},
		},
		{
			name:         "2008 Global Financial Crisis",
			description:  "Sharp -37% drawdown in Year 1 followed by recovery (+26%, +15%)",
			annualShocks: []float64{-0.37, 0.26, 0.15},
		},
		{
			name:         "Stagflation Shock",
			description:  "2 down years (-15%, -10%) paired with +3% higher inflation for 3 years",
			annualShocks: []float64{-0.15, -0.10, 0.04},
			extraInfl:    0.03,
		},
	}

	results := make([]StressTestResult, 0, len(scenarios))
	for _, sc := range scenarios {
		bal := startNW
		contrib := monthlyContrib
		minBal := bal
		minRealBal := bal
		fireYear := 0
		cumInfl := 1.0

		for m := 0; m < months; m++ {
			yrIdx := m / 12
			annRet := baseAnnualReturn
			if yrIdx < len(sc.annualShocks) {
				annRet = sc.annualShocks[yrIdx]
			}
			if annRet <= -1.0 {
				annRet = -0.9999
			}
			annInfl := baseInflation
			if yrIdx < len(sc.annualShocks) {
				annInfl += sc.extraInfl
			}
			if annInfl <= -1.0 {
				annInfl = -0.9999
			}
			mRet := math.Pow(1+annRet, 1.0/12.0) - 1.0
			mInfl := math.Pow(1+annInfl, 1.0/12.0) - 1.0
			cumInfl *= (1.0 + mInfl)

			bal = bal * (1.0 + mRet)
			if fireYear == 0 {
				bal += contrib
				contrib *= (1.0 + monthlyContribGrowth)
			} else if grossAnnualWithdrawal > 0 {
				bal -= (grossAnnualWithdrawal / 12.0) * cumInfl
			}

			if bal < minBal {
				minBal = bal
			}
			if cumInfl > 0 {
				realBal := bal / cumInfl
				if realBal < minRealBal {
					minRealBal = realBal
				}
			}
			if fireYear == 0 && targetCorpus > 0 && bal >= targetCorpus*cumInfl {
				fireYear = (m + 6) / 12
				if fireYear == 0 {
					fireYear = 1
				}
			}
		}

		finalOut := bal
		minOut := minBal
		if realTerms && cumInfl > 0 {
			finalOut = bal / cumInfl
			minOut = minRealBal
		}
		if math.IsNaN(finalOut) || math.IsInf(finalOut, 0) {
			finalOut = 0
		}
		if math.IsNaN(minOut) || math.IsInf(minOut, 0) {
			minOut = 0
		}

		results = append(results, StressTestResult{
			Name:         sc.name,
			Description:  sc.description,
			FinalBalance: decimal.NewFromFloat(finalOut).Round(0),
			MinBalance:   decimal.NewFromFloat(minOut).Round(0),
			Survived:     minBal > 0,
			FIREYear:     fireYear,
		})
	}
	return results
}

func simulationCacheKey(cfg SimulationConfig) string {
	normalized := cfg
	if normalized.StartDate.IsZero() {
		normalized.StartDate = time.Now().UTC()
	}
	normalized.StartDate = time.Date(
		normalized.StartDate.Year(),
		normalized.StartDate.Month(),
		normalized.StartDate.Day(),
		0,
		0,
		0,
		0,
		time.UTC,
	)

	payload, err := json.Marshal(normalized)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

func getCachedResult(key string) (SimulationResult, bool) {
	if key == "" {
		return SimulationResult{}, false
	}
	simulationCacheMu.RLock()
	defer simulationCacheMu.RUnlock()
	result, ok := simulationCache[key]
	if !ok {
		return SimulationResult{}, false
	}
	return cloneSimulationResult(result), true
}

func setCachedResult(key string, result SimulationResult) {
	if key == "" {
		return
	}
	simulationCacheMu.Lock()
	defer simulationCacheMu.Unlock()
	simulationCache[key] = cloneSimulationResult(result)
}

func cloneSimulationResult(result SimulationResult) SimulationResult {
	clone := result
	clone.GoalProbabilities = append([]GoalProbability(nil), result.GoalProbabilities...)
	clone.Bands = make(map[string][]MonthlyPoint, len(result.Bands))
	for label, points := range result.Bands {
		clone.Bands[label] = append([]MonthlyPoint(nil), points...)
	}
	return clone
}
