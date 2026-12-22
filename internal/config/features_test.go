package config

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeaturesDefaultsAndTwoLevelToggle(t *testing.T) {
	var f FeaturesConfig
	assert.True(t, f.IsModuleEnabled(FeatureModulePlanning))
	assert.True(t, f.IsEnabled(FeatureModulePlanning, "projection"))
	assert.True(t, f.IsEnabled(FeatureModulePlanning, "schedule_al"))

	// Disable single tab
	f.Planning.Tabs = map[string]bool{"schedule_al": false}
	assert.True(t, f.IsModuleEnabled(FeatureModulePlanning))
	assert.True(t, f.IsEnabled(FeatureModulePlanning, "projection"))
	assert.False(t, f.IsEnabled(FeatureModulePlanning, "schedule_al"))

	// Disable whole module -> disables all child tabs
	disabled := false
	f.Planning.Enabled = &disabled
	assert.False(t, f.IsModuleEnabled(FeatureModulePlanning))
	assert.False(t, f.IsEnabled(FeatureModulePlanning, "projection"))
	assert.False(t, f.IsEnabled(FeatureModulePlanning, "goals"))

	// Tax module defaults to enabled, except opt-in schedule tabs which default to disabled
	assert.True(t, f.IsModuleEnabled(FeatureModuleTax))
	assert.True(t, f.IsEnabled(FeatureModuleTax, "harvest"))
	assert.False(t, f.IsEnabled(FeatureModuleTax, "tax_planner"))
	assert.False(t, f.IsEnabled(FeatureModuleTax, "schedule_al"))

	// Explicitly enabling default-disabled tax tabs turns them on
	f.Tax.Tabs = map[string]bool{"tax_planner": true, "schedule_al": true}
	assert.True(t, f.IsEnabled(FeatureModuleTax, "tax_planner"))
	assert.True(t, f.IsEnabled(FeatureModuleTax, "schedule_al"))
	f.Tax.Tabs = nil

	// Disabling tax module disables all tax tabs
	f.Tax.Enabled = &disabled
	assert.False(t, f.IsModuleEnabled(FeatureModuleTax))
	assert.False(t, f.IsEnabled(FeatureModuleTax, "harvest"))
}

func TestFeaturesCoreProtectionAndNormalization(t *testing.T) {
	disabled := false
	f := FeaturesConfig{
		CashFlow: ModuleFeatureConfig{
			Enabled: &disabled,
			Tabs:    map[string]bool{"cashflow": false, "sankey": false},
		},
		Wealth: ModuleFeatureConfig{
			Enabled: &disabled,
			Tabs:    map[string]bool{"overview": false, "liabilities": false, "allocation": false},
		},
		TransactionsTools: ModuleFeatureConfig{
			Enabled: &disabled,
			Tabs:    map[string]bool{"bulk_triage": false},
		},
		GlobalUI: ModuleFeatureConfig{
			Enabled: &disabled,
			Tabs:    map[string]bool{"quick_add": false},
		},
	}

	normalizeFeatures(&f)

	assert.Nil(t, f.CashFlow.Enabled)
	assert.Nil(t, f.Wealth.Enabled)
	assert.Nil(t, f.TransactionsTools.Enabled)
	assert.Nil(t, f.GlobalUI.Enabled)

	assert.True(t, f.IsModuleEnabled(FeatureModuleCashFlow))
	assert.True(t, f.IsEnabled(FeatureModuleCashFlow, "cashflow"))
	assert.False(t, f.IsEnabled(FeatureModuleCashFlow, "sankey"))

	assert.True(t, f.IsModuleEnabled(FeatureModuleWealth))
	assert.True(t, f.IsEnabled(FeatureModuleWealth, "overview"))
	assert.True(t, f.IsEnabled(FeatureModuleWealth, "liabilities"))
	assert.False(t, f.IsEnabled(FeatureModuleWealth, "allocation"))

	assert.False(t, f.IsEnabled(FeatureModuleTransactionsTools, "bulk_triage"))
	assert.False(t, f.IsEnabled(FeatureModuleGlobalUI, "quick_add"))
}

func TestDiffNewlyEnabledFeatures(t *testing.T) {
	disabled := false
	prev := FeaturesConfig{
		MarketData: ModuleFeatureConfig{Enabled: &disabled},
		Wealth: ModuleFeatureConfig{
			Tabs: map[string]bool{"portfolio": false, "investments": false},
		},
	}
	next := FeaturesConfig{}

	flags := DiffNewlyEnabledFeatures(prev, next)
	assert.True(t, flags.Prices)
	assert.True(t, flags.Portfolios)
	assert.True(t, flags.WarmXIRR)
	assert.True(t, flags.RefreshNetworth)
	assert.True(t, flags.RefreshGain)
	assert.True(t, flags.RefreshAllocation)
	assert.True(t, flags.RefreshDashboard)
	assert.True(t, flags.HasWork())

	noChange := DiffNewlyEnabledFeatures(next, next)
	assert.False(t, noChange.HasWork())
}

func TestLoadConfigWithFeaturesSchema(t *testing.T) {
	yamlCfg := `
journal_path: main.ledger
db_path: paisa.db
features:
  planning:
    enabled: false
  cash_flow:
    tabs:
      cashflow: false
      sankey: false
`
	err := LoadConfig([]byte(yamlCfg), "")
	require.NoError(t, err)
	assert.False(t, IsModuleEnabled(FeatureModulePlanning))
	assert.False(t, IsFeatureEnabled(FeatureModulePlanning, "projection"))
	// Core tab remains enabled despite false in YAML
	assert.True(t, IsFeatureEnabled(FeatureModuleCashFlow, "cashflow"))
	assert.False(t, IsFeatureEnabled(FeatureModuleCashFlow, "sankey"))

	// Unknown feature module should be rejected by schema
	badCfg := `
journal_path: main.ledger
db_path: paisa.db
features:
  unknown_module:
    enabled: false
`
	err = LoadConfig([]byte(badCfg), "")
	assert.Error(t, err)
}

func TestFeaturesOmittedFromJSONWhenDefault(t *testing.T) {
	err := LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\n"), "")
	require.NoError(t, err)

	b, err := json.Marshal(GetConfig())
	require.NoError(t, err)
	assert.NotContains(t, string(b), `"features"`)
}
