package config

// ModuleFeatureConfig configures whether a feature module is enabled and
// allows toggling individual sub-features/tabs within that module.
// Omitted (nil/missing) values default to enabled (true).
type ModuleFeatureConfig struct {
	Enabled *bool           `json:"enabled,omitempty" yaml:"enabled,omitempty"`
	Tabs    map[string]bool `json:"tabs,omitempty" yaml:"tabs,omitempty"`
}

// FeaturesConfig holds two-level feature toggles (module -> tabs) for optional
// capabilities. Core modules (Dashboard, Transactions, Reports, Settings) and
// core tabs (Cash Flow -> cashflow, Wealth -> overview & liabilities) are
// always enabled and cannot be disabled.
type FeaturesConfig struct {
	CashFlow          ModuleFeatureConfig `json:"cash_flow,omitzero" yaml:"cash_flow,omitempty"`
	Wealth            ModuleFeatureConfig `json:"wealth,omitzero" yaml:"wealth,omitempty"`
	Planning          ModuleFeatureConfig `json:"planning,omitzero" yaml:"planning,omitempty"`
	Tax               ModuleFeatureConfig `json:"tax,omitzero" yaml:"tax,omitempty"`
	Ledger            ModuleFeatureConfig `json:"ledger,omitzero" yaml:"ledger,omitempty"`
	MarketData        ModuleFeatureConfig `json:"market_data,omitzero" yaml:"market_data,omitempty"`
	TransactionsTools ModuleFeatureConfig `json:"transactions_tools,omitzero" yaml:"transactions_tools,omitempty"`
	GlobalUI          ModuleFeatureConfig `json:"global_ui,omitzero" yaml:"global_ui,omitempty"`
}

const (
	FeatureModuleCashFlow          = "cash_flow"
	FeatureModuleWealth            = "wealth"
	FeatureModulePlanning          = "planning"
	FeatureModuleTax               = "tax"
	FeatureModuleLedger            = "ledger"
	FeatureModuleMarketData        = "market_data"
	FeatureModuleTransactionsTools = "transactions_tools"
	FeatureModuleGlobalUI          = "global_ui"
)

// IsCoreModule returns true if the module itself cannot be disabled.
func IsCoreModule(module string) bool {
	switch module {
	case FeatureModuleCashFlow, FeatureModuleWealth, FeatureModuleTransactionsTools, FeatureModuleGlobalUI:
		return true
	default:
		return false
	}
}

// IsCoreTab returns true if a specific tab within a module cannot be disabled.
func IsCoreTab(module, tab string) bool {
	switch module {
	case FeatureModuleCashFlow:
		return tab == "cashflow"
	case FeatureModuleWealth:
		return tab == "overview" || tab == "liabilities"
	default:
		return false
	}
}

// IsDefaultDisabledTab returns true for optional tabs that default to disabled
// unless explicitly enabled in configuration.
func IsDefaultDisabledTab(module, tab string) bool {
	return module == FeatureModuleTax && (tab == "tax_planner" || tab == "schedule_al")
}

func (f FeaturesConfig) moduleConfig(module string) (ModuleFeatureConfig, bool) {
	switch module {
	case FeatureModuleCashFlow:
		return f.CashFlow, true
	case FeatureModuleWealth:
		return f.Wealth, true
	case FeatureModulePlanning:
		return f.Planning, true
	case FeatureModuleTax:
		return f.Tax, true
	case FeatureModuleLedger:
		return f.Ledger, true
	case FeatureModuleMarketData:
		return f.MarketData, true
	case FeatureModuleTransactionsTools:
		return f.TransactionsTools, true
	case FeatureModuleGlobalUI:
		return f.GlobalUI, true
	default:
		return ModuleFeatureConfig{}, false
	}
}

// IsModuleEnabled reports whether the given module is enabled in f.
func (f FeaturesConfig) IsModuleEnabled(module string) bool {
	if IsCoreModule(module) {
		return true
	}
	mc, ok := f.moduleConfig(module)
	if !ok {
		return true
	}
	if mc.Enabled != nil && !*mc.Enabled {
		return false
	}
	return true
}

// IsEnabled reports whether the given module/tab pair is enabled in f.
// If tab is empty, it checks only the module level.
func (f FeaturesConfig) IsEnabled(module, tab string) bool {
	if IsCoreTab(module, tab) {
		return true
	}
	if !f.IsModuleEnabled(module) {
		return false
	}
	if tab == "" {
		return true
	}
	mc, ok := f.moduleConfig(module)
	if !ok {
		return true
	}
	if val, exists := mc.Tabs[tab]; exists {
		return val
	}
	// Backwards compatibility: honor legacy tax tab toggles stored under features.planning.tabs
	if module == FeatureModuleTax {
		if val, exists := f.Planning.Tabs[tab]; exists {
			return val
		}
	}
	if IsDefaultDisabledTab(module, tab) {
		return false
	}
	return true
}

// IsModuleEnabled reports whether the given module is enabled in the active config.
func IsModuleEnabled(module string) bool {
	configMu.RLock()
	defer configMu.RUnlock()
	return config.Features.IsModuleEnabled(module)
}

// IsFeatureEnabled reports whether the given module and tab/sub-feature are enabled.
func IsFeatureEnabled(module, tab string) bool {
	configMu.RLock()
	defer configMu.RUnlock()
	return config.Features.IsEnabled(module, tab)
}

// normalizeFeatures ensures core modules and core tabs cannot be persisted as disabled.
func normalizeFeatures(f *FeaturesConfig) {
	if f == nil {
		return
	}
	// Core modules cannot be disabled at the parent level.
	f.CashFlow.Enabled = nil
	f.Wealth.Enabled = nil
	f.TransactionsTools.Enabled = nil
	f.GlobalUI.Enabled = nil

	// Core tabs cannot be disabled.
	delete(f.CashFlow.Tabs, "cashflow")
	delete(f.Wealth.Tabs, "overview")
	delete(f.Wealth.Tabs, "liabilities")
}

// NewlyEnabledSyncFlags describes which precomputations should be triggered
// when features transition from disabled to enabled.
type NewlyEnabledSyncFlags struct {
	Prices            bool
	Portfolios        bool
	WarmXIRR          bool
	RefreshNetworth   bool
	RefreshGain       bool
	RefreshAllocation bool
	RefreshInvIncome  bool
	RefreshProjection bool
	RefreshDashboard  bool
}

// HasWork returns true if any precomputation flag is set.
func (n NewlyEnabledSyncFlags) HasWork() bool {
	return n.Prices || n.Portfolios || n.WarmXIRR ||
		n.RefreshNetworth || n.RefreshGain || n.RefreshAllocation ||
		n.RefreshInvIncome || n.RefreshProjection || n.RefreshDashboard
}

// DiffNewlyEnabledFeatures compares prev and next feature configs and returns
// which precomputations are needed for features that were just enabled.
func DiffNewlyEnabledFeatures(prev, next FeaturesConfig) NewlyEnabledSyncFlags {
	becameEnabled := func(module, tab string) bool {
		return !prev.IsEnabled(module, tab) && next.IsEnabled(module, tab)
	}

	var flags NewlyEnabledSyncFlags
	if becameEnabled(FeatureModuleMarketData, "prices") {
		flags.Prices = true
		flags.WarmXIRR = true
		flags.RefreshNetworth = true
		flags.RefreshGain = true
		flags.RefreshAllocation = true
		flags.RefreshDashboard = true
	}
	if becameEnabled(FeatureModuleWealth, "portfolio") {
		flags.Portfolios = true
	}
	if becameEnabled(FeatureModuleWealth, "investments") {
		flags.WarmXIRR = true
		flags.RefreshGain = true
	}
	if becameEnabled(FeatureModuleWealth, "allocation") {
		flags.RefreshAllocation = true
	}
	if becameEnabled(FeatureModuleWealth, "income") {
		flags.RefreshInvIncome = true
		flags.RefreshDashboard = true
	}
	if becameEnabled(FeatureModulePlanning, "projection") ||
		becameEnabled(FeatureModulePlanning, "whatif") ||
		becameEnabled(FeatureModulePlanning, "drawdown") {
		flags.RefreshProjection = true
	}
	if becameEnabled(FeatureModuleCashFlow, "budget") ||
		becameEnabled(FeatureModuleCashFlow, "recurring") ||
		becameEnabled(FeatureModulePlanning, "goals") {
		flags.RefreshDashboard = true
	}
	return flags
}
