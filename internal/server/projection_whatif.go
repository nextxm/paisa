package server

import (
	projectionwhatif "github.com/ananthakumaran/paisa/internal/projection/whatif"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type WhatIfScenarioRequest struct {
	Name      string          `json:"name"`
	Overrides SimulateRequest `json:"overrides"`
}

type WhatIfRequest struct {
	Baseline  SimulateRequest         `json:"baseline"`
	Scenarios []WhatIfScenarioRequest `json:"scenarios"`
}

type projectionWhatIfScenario struct {
	Name       string               `json:"name"`
	Simulation any                  `json:"simulation"`
	Goals      []projectionLifeGoal `json:"goals"`
}

func GetProjectionWhatIf(db *gorm.DB, req WhatIfRequest) map[string]any {
	profile, baseCfg, lifeGoalMetadata := buildProjectionSimulationConfig(db, req.Baseline)
	scenarios := make([]projectionwhatif.Scenario, 0, len(req.Scenarios))

	for _, scenario := range req.Scenarios {
		scenarios = append(scenarios, projectionwhatif.Scenario{
			Name:      scenario.Name,
			Overrides: scenarioOverridesToMap(scenario.Overrides),
		})
	}

	comparison := projectionwhatif.Compare(baseCfg, scenarios)
	responseScenarios := make([]projectionWhatIfScenario, 0, len(comparison.Scenarios))
	for _, scenario := range comparison.Scenarios {
		responseScenarios = append(responseScenarios, projectionWhatIfScenario{
			Name:       scenario.Name,
			Simulation: scenario.Result,
			Goals:      buildLifeGoalResponse(lifeGoalMetadata, scenario.Result.GoalProbabilities),
		})
	}

	return map[string]any{
		"profile": profile,
		"baseline": map[string]any{
			"simulation": comparison.Baseline,
			"goals":      buildLifeGoalResponse(lifeGoalMetadata, comparison.Baseline.GoalProbabilities),
		},
		"scenarios": responseScenarios,
	}
}

func scenarioOverridesToMap(req SimulateRequest) map[string]decimal.Decimal {
	overrides := map[string]decimal.Decimal{}
	if req.Iterations > 0 {
		overrides["iterations"] = decimal.NewFromInt(int64(req.Iterations))
	}
	if req.MonthsToProject > 0 {
		overrides["months_to_project"] = decimal.NewFromInt(int64(req.MonthsToProject))
	}
	if req.MonthlyContrib != nil {
		overrides["monthly_contribution"] = decimal.NewFromFloat(*req.MonthlyContrib)
	}
	if req.ContribGrowthPct != nil {
		overrides["contribution_growth_rate"] = decimal.NewFromFloat(*req.ContribGrowthPct)
	}
	if req.ExpectedReturn != nil {
		overrides["expected_return"] = decimal.NewFromFloat(*req.ExpectedReturn)
	}
	if req.ReturnVolatility != nil {
		overrides["return_volatility"] = decimal.NewFromFloat(*req.ReturnVolatility)
	}
	if req.InflationRate != nil {
		overrides["inflation_rate"] = decimal.NewFromFloat(*req.InflationRate)
	}
	if req.SWR != nil {
		overrides["swr"] = decimal.NewFromFloat(*req.SWR)
	}
	if req.AnnualExpenses != nil {
		overrides["annual_expenses"] = decimal.NewFromFloat(*req.AnnualExpenses)
	}
	if req.RealTerms {
		overrides["real_terms"] = decimal.NewFromInt(1)
	}
	if req.WithdrawalTaxDragPct > 0 {
		overrides["withdrawal_tax_drag_pct"] = decimal.NewFromFloat(req.WithdrawalTaxDragPct)
	}
	if req.PostFIREMonthlyIncome > 0 {
		overrides["post_fire_monthly_income"] = decimal.NewFromFloat(req.PostFIREMonthlyIncome)
	}
	if req.GlidePathReturnPct > 0 {
		overrides["glide_path_return_pct"] = decimal.NewFromFloat(req.GlidePathReturnPct)
	}
	if req.GlidePathVolatilityPct > 0 {
		overrides["glide_path_volatility_pct"] = decimal.NewFromFloat(req.GlidePathVolatilityPct)
	}
	return overrides
}
