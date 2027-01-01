package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "embed"
	_ "time/tzdata"

	log "github.com/sirupsen/logrus"

	"dario.cat/mergo"
	"github.com/santhosh-tekuri/jsonschema/v5"

	"gopkg.in/yaml.v3"
)

type TaxCategoryType string

const (
	Debt           TaxCategoryType = "debt"
	ListedDebt     TaxCategoryType = "listed_debt"
	Equity         TaxCategoryType = "equity"
	Equity65       TaxCategoryType = "equity65"
	Equity35       TaxCategoryType = "equity35"
	UnlistedEquity TaxCategoryType = "unlisted_equity"
)

type CommodityType string

const (
	MutualFund CommodityType = "mutualfund"
	SIF        CommodityType = "sif"
	NPS        CommodityType = "nps"
	Stock      CommodityType = "stock"
	Metal      CommodityType = "metal"
	Unknown    CommodityType = "unknown"
)

type BoolType string

const (
	Yes BoolType = "yes"
	No  BoolType = "no"
)

type ImportTemplate struct {
	Name    string `json:"name" yaml:"name"`
	Content string `json:"content" yaml:"content"`
}

type Price struct {
	Provider         string `json:"provider" yaml:"provider"`
	Code             string `json:"code" yaml:"code"`
	FallbackProvider string `json:"fallback_provider,omitempty" yaml:"fallback_provider,omitempty"`
	FallbackCode     string `json:"fallback_code,omitempty" yaml:"fallback_code,omitempty"`
}

type Commodity struct {
	Name         string          `json:"name" yaml:"name"`
	Type         CommodityType   `json:"type" yaml:"type"`
	Price        Price           `json:"price" yaml:"price"`
	Harvest      int             `json:"harvest" yaml:"harvest"`
	TaxCategory  TaxCategoryType `json:"tax_category" yaml:"tax_category"`
	ExpenseRatio float64         `json:"expense_ratio,omitempty" yaml:"expense_ratio,omitempty"`
	MaturityDate string          `json:"maturity_date,omitempty" yaml:"maturity_date,omitempty"`
	LockInUntil  string          `json:"lock_in_until,omitempty" yaml:"lock_in_until,omitempty"`
	InterestRate float64         `json:"interest_rate,omitempty" yaml:"interest_rate,omitempty"`
}

type Account struct {
	Name         string  `json:"name" yaml:"name"`
	Icon         string  `json:"icon" yaml:"icon"`
	Inactive     bool    `json:"inactive" yaml:"inactive"`
	TaxWrapper   string  `json:"tax_wrapper,omitempty" yaml:"tax_wrapper,omitempty"`
	Liquidity    string  `json:"liquidity,omitempty" yaml:"liquidity,omitempty"`
	ExpenseClass string  `json:"expense_class,omitempty" yaml:"expense_class,omitempty"`
	MaturityDate string  `json:"maturity_date,omitempty" yaml:"maturity_date,omitempty"`
	LockInUntil  string  `json:"lock_in_until,omitempty" yaml:"lock_in_until,omitempty"`
	InterestRate float64 `json:"interest_rate,omitempty" yaml:"interest_rate,omitempty"`
	MinPayment   float64 `json:"min_payment,omitempty" yaml:"min_payment,omitempty"`
}

type UserAccount struct {
	Username string `json:"username" yaml:"username"`
	Password string `json:"password" yaml:"password"`
}

type OIDCConfig struct {
	Enabled       bool     `json:"enabled" yaml:"enabled"`
	ProviderName  string   `json:"provider_name,omitempty" yaml:"provider_name,omitempty"`
	IssuerURL     string   `json:"issuer_url,omitempty" yaml:"issuer_url,omitempty"`
	ClientID      string   `json:"client_id,omitempty" yaml:"client_id,omitempty"`
	ClientSecret  string   `json:"client_secret,omitempty" yaml:"client_secret,omitempty"`
	RedirectURL   string   `json:"redirect_url,omitempty" yaml:"redirect_url,omitempty"`
	Scopes        []string `json:"scopes,omitempty" yaml:"scopes,omitempty"`
	AllowedUsers  []string `json:"allowed_users,omitempty" yaml:"allowed_users,omitempty"`
	AllowedEmails []string `json:"allowed_emails,omitempty" yaml:"allowed_emails,omitempty"`
}

type Goals struct {
	Retirement []RetirementGoal `json:"retirement" yaml:"retirement"`
	Savings    []SavingsGoal    `json:"savings" yaml:"savings"`
	Life       []LifeGoal       `json:"life" yaml:"life"`
}

type RetirementGoal struct {
	Name           string   `json:"name" yaml:"name"`
	Icon           string   `json:"icon" yaml:"icon"`
	SWR            float64  `json:"swr" yaml:"swr"`
	Expenses       []string `json:"expenses" yaml:"expenses"`
	Savings        []string `json:"savings" yaml:"savings"`
	YearlyExpenses float64  `json:"yearly_expenses" yaml:"yearly_expenses"`
	Priority       int      `json:"priority" yaml:"priority"`
}

type SavingsGoal struct {
	Name             string   `json:"name" yaml:"name"`
	Icon             string   `json:"icon" yaml:"icon"`
	Target           float64  `json:"target" yaml:"target"`
	TargetDate       string   `json:"target_date" yaml:"target_date"`
	Rate             float64  `json:"rate" yaml:"rate"`
	PaymentPerPeriod float64  `json:"payment_per_period" yaml:"payment_per_period"`
	Accounts         []string `json:"accounts" yaml:"accounts"`
	Priority         int      `json:"priority" yaml:"priority"`
}

type LifeGoal struct {
	Name          string   `json:"name" yaml:"name"`
	Icon          string   `json:"icon" yaml:"icon"`
	Type          string   `json:"type" yaml:"type"`
	TargetAmount  float64  `json:"target_amount" yaml:"target_amount"`
	TargetDate    string   `json:"target_date,omitempty" yaml:"target_date,omitempty"`
	StartDate     string   `json:"start_date,omitempty" yaml:"start_date,omitempty"`
	EndDate       string   `json:"end_date,omitempty" yaml:"end_date,omitempty"`
	Frequency     string   `json:"frequency,omitempty" yaml:"frequency,omitempty"`
	InflationRate *float64 `json:"inflation_rate,omitempty" yaml:"inflation_rate,omitempty"`
	Priority      int      `json:"priority" yaml:"priority"`
	FundedBy      []string `json:"funded_by,omitempty" yaml:"funded_by,omitempty"`
	MonthlyAlloc  float64  `json:"monthly_allocation" yaml:"monthly_allocation"`
}

type ScheduleAL struct {
	Code     string   `json:"code" yaml:"code"`
	Accounts []string `json:"accounts" yaml:"accounts"`
}

type TaxCarryForwardLoss struct {
	FY   string  `json:"fy" yaml:"fy"`
	STCL float64 `json:"stcl,omitempty" yaml:"stcl,omitempty"`
	LTCL float64 `json:"ltcl,omitempty" yaml:"ltcl,omitempty"`
}

type TaxBucket struct {
	Name        string   `json:"name" yaml:"name"`
	Code        string   `json:"code,omitempty" yaml:"code,omitempty"`
	AnnualLimit float64  `json:"annual_limit" yaml:"annual_limit"`
	Accounts    []string `json:"accounts,omitempty" yaml:"accounts,omitempty"`
	Tags        []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

type TaxConfig struct {
	Jurisdiction        string                `json:"jurisdiction,omitempty" yaml:"jurisdiction,omitempty"`
	AnnualLTCGExemption *float64              `json:"annual_ltcg_exemption,omitempty" yaml:"annual_ltcg_exemption,omitempty"`
	WashSaleWindowDays  *int                  `json:"wash_sale_window_days,omitempty" yaml:"wash_sale_window_days,omitempty"`
	CarryForwardLosses  []TaxCarryForwardLoss `json:"carry_forward_losses,omitempty" yaml:"carry_forward_losses,omitempty"`
	Buckets             []TaxBucket           `json:"buckets,omitempty" yaml:"buckets,omitempty"`
	TaxPaidAccounts     []string              `json:"tax_paid_accounts,omitempty" yaml:"tax_paid_accounts,omitempty"`
}

type BudgetTarget struct {
	Account     string  `json:"account" yaml:"account"`
	Amount      float64 `json:"amount" yaml:"amount"`
	Cadence     string  `json:"cadence,omitempty" yaml:"cadence,omitempty"`
	SinkingFund bool    `json:"sinking_fund,omitempty" yaml:"sinking_fund,omitempty"`
}

type Budget struct {
	Rollover BoolType       `json:"rollover" yaml:"rollover"`
	Targets  []BudgetTarget `json:"targets,omitempty" yaml:"targets,omitempty"`
}

type DoctorRuleConfig struct {
	Enabled BoolType `json:"enabled" yaml:"enabled"`
	Pattern []string `json:"pattern" yaml:"pattern"`
}

type DoctorConfig struct {
	NegativeBalance        DoctorRuleConfig `json:"negative_balance" yaml:"negative_balance"`
	NonCreditAccount       DoctorRuleConfig `json:"non_credit_account" yaml:"non_credit_account"`
	NonDebitAccount        DoctorRuleConfig `json:"non_debit_account" yaml:"non_debit_account"`
	ExchangePriceMissing   DoctorRuleConfig `json:"exchange_price_missing" yaml:"exchange_price_missing"`
	UnitPriceMismatch      DoctorRuleConfig `json:"unit_price_mismatch" yaml:"unit_price_mismatch"`
	AssetAllocationMissing DoctorRuleConfig `json:"asset_allocation_missing" yaml:"asset_allocation_missing"`
}

type AllocationTarget struct {
	Name        string   `json:"name" yaml:"name"`
	Target      float64  `json:"target" yaml:"target"`
	Drift       float64  `json:"drift,omitempty" yaml:"drift,omitempty"`
	Accounts    []string `json:"accounts" yaml:"accounts"`
	Commodities []string `json:"commodities,omitempty" yaml:"commodities,omitempty"`
}

type TaxonomyAssignmentConfig struct {
	Account   string  `json:"account,omitempty" yaml:"account,omitempty"`
	Commodity string  `json:"commodity,omitempty" yaml:"commodity,omitempty"`
	Weight    float64 `json:"weight" yaml:"weight"`
}

type TaxonomyCategoryConfig struct {
	ID          string                     `json:"id" yaml:"id"`
	Name        string                     `json:"name" yaml:"name"`
	Color       string                     `json:"color,omitempty" yaml:"color,omitempty"`
	Target      *float64                   `json:"target,omitempty" yaml:"target,omitempty"`
	Children    []TaxonomyCategoryConfig   `json:"children,omitempty" yaml:"children,omitempty"`
	Assignments []TaxonomyAssignmentConfig `json:"assignments,omitempty" yaml:"assignments,omitempty"`
}

type TaxonomyConfig struct {
	ID          string                   `json:"id" yaml:"id"`
	Name        string                   `json:"name" yaml:"name"`
	Description string                   `json:"description,omitempty" yaml:"description,omitempty"`
	TemplateKey string                   `json:"template_key,omitempty" yaml:"template_key,omitempty"`
	Categories  []TaxonomyCategoryConfig `json:"categories,omitempty" yaml:"categories,omitempty"`
}

type CreditCard struct {
	Account         string `json:"account" yaml:"account"`
	CreditLimit     int    `json:"credit_limit" yaml:"credit_limit"`
	StatementEndDay int    `json:"statement_end_day" yaml:"statement_end_day"`
	DueDay          int    `json:"due_day" yaml:"due_day"`
	Network         string `json:"network" yaml:"network"`
	Number          string `json:"number" yaml:"number"`
	ExpirationDate  string `json:"expiration_date" yaml:"expiration_date"`
}

type CollectionConfig struct {
	ID              string   `json:"id" yaml:"id"`
	Name            string   `json:"name" yaml:"name"`
	Accounts        []string `json:"accounts" yaml:"accounts"`
	ExcludeAccounts []string `json:"exclude_accounts,omitempty" yaml:"exclude_accounts,omitempty"`
}

type NotificationsConfig struct {
	Maturity  *bool `json:"maturity,omitempty" yaml:"maturity,omitempty"`
	Prices    *bool `json:"prices,omitempty" yaml:"prices,omitempty"`
	Health    *bool `json:"health,omitempty" yaml:"health,omitempty"`
	Setup     *bool `json:"setup,omitempty" yaml:"setup,omitempty"`
	Budget    *bool `json:"budget,omitempty" yaml:"budget,omitempty"`
	Recurring *bool `json:"recurring,omitempty" yaml:"recurring,omitempty"`
	Credit    *bool `json:"credit,omitempty" yaml:"credit,omitempty"`
	Pending   *bool `json:"pending,omitempty" yaml:"pending,omitempty"`
	Liquidity *bool `json:"liquidity,omitempty" yaml:"liquidity,omitempty"`
}

type Labs struct {
}

type BucketStrategyConfig struct {
	AnnualExpenses float64           `json:"annual_expenses,omitempty" yaml:"annual_expenses,omitempty"`
	InflationRate  float64           `json:"inflation_rate,omitempty" yaml:"inflation_rate,omitempty"`
	B1TargetYears  float64           `json:"b1_target_years,omitempty" yaml:"b1_target_years,omitempty"`
	B2TargetYears  float64           `json:"b2_target_years,omitempty" yaml:"b2_target_years,omitempty"`
	RefillRule     string            `json:"refill_rule,omitempty" yaml:"refill_rule,omitempty"`
	Scenario       string            `json:"scenario,omitempty" yaml:"scenario,omitempty"`
	Overrides      map[string]string `json:"overrides,omitempty" yaml:"overrides,omitempty"`
}

type Config struct {
	JournalPath                string       `json:"journal_path" yaml:"journal_path"`
	AddJournalPath             string       `json:"add_journal_path" yaml:"add_journal_path"`
	DBPath                     string       `json:"db_path" yaml:"db_path"`
	SheetsDirectory            string       `json:"sheets_directory" yaml:"sheets_directory"`
	Readonly                   bool         `json:"readonly" yaml:"readonly"`
	AutoSyncOnChange           *bool        `json:"auto_sync_on_change,omitempty" yaml:"auto_sync_on_change,omitempty"`
	SyncInterval               string       `json:"sync_interval" yaml:"sync_interval"`
	PriceSyncInterval          string       `json:"price_sync_interval" yaml:"price_sync_interval"`
	LedgerCli                  string       `json:"ledger_cli" yaml:"ledger_cli"`
	DefaultCurrency            string       `json:"default_currency" yaml:"default_currency"`
	Currencies                 []string     `json:"currencies" yaml:"currencies"`
	DisplayPrecision           int          `json:"display_precision" yaml:"display_precision"`
	AmountAlignmentColumn      int          `json:"amount_alignment_column" yaml:"amount_alignment_column"`
	Locale                     string       `json:"locale" yaml:"locale"`
	TimeZone                   string       `json:"time_zone" yaml:"time_zone"`
	FinancialYearStartingMonth time.Month   `json:"financial_year_starting_month" yaml:"financial_year_starting_month"`
	WeekStartingDay            time.Weekday `json:"week_starting_day" yaml:"week_starting_day"`
	Strict                     BoolType     `json:"strict" yaml:"strict"`

	Budget Budget `json:"budget" yaml:"budget"`

	Doctor DoctorConfig `json:"doctor" yaml:"doctor"`

	ScheduleALs []ScheduleAL `json:"schedule_al" yaml:"schedule_al"`

	Tax TaxConfig `json:"tax,omitzero" yaml:"tax,omitempty"`

	AllocationTargets []AllocationTarget `json:"allocation_targets" yaml:"allocation_targets"`

	Taxonomies []TaxonomyConfig `json:"taxonomies,omitempty" yaml:"taxonomies,omitempty"`

	Commodities []Commodity `json:"commodities" yaml:"commodities"`

	ImportTemplates []ImportTemplate `json:"import_templates" yaml:"import_templates"`

	Accounts []Account `json:"accounts" yaml:"accounts"`

	Goals Goals `json:"goals" yaml:"goals"`

	BucketStrategy BucketStrategyConfig `json:"bucket_strategy,omitzero" yaml:"bucket_strategy,omitempty"`

	UserAccounts []UserAccount `json:"user_accounts" yaml:"user_accounts"`

	OIDC OIDCConfig `json:"oidc,omitzero" yaml:"oidc,omitempty"`

	// AllowLegacyAuth enables the legacy username:password authentication path
	// in the X-Auth header (format "username:password").  Disable this once all
	// clients have migrated to session tokens issued by POST /api/auth/login.
	AllowLegacyAuth bool `json:"allow_legacy_auth" yaml:"allow_legacy_auth"`

	// DisableMultiCurrencyPrices is a rollback flag that disables the
	// pair-aware cross-rate resolution and report_currency conversion
	// introduced in the multi-currency pricing rollout.  When false (the
	// default) all multi-currency features are active.  Set to true in
	// paisa.yaml to revert to pre-rollout behaviour if unexpected valuation
	// regressions are observed after upgrading.
	DisableMultiCurrencyPrices bool `json:"disable_multi_currency_prices" yaml:"disable_multi_currency_prices"`

	// ProviderDebugHTTP enables request/response logging for outbound HTTP calls
	// to price and reference-data providers. The flag is read at request time so
	// updates applied via the config API take effect for subsequent requests.
	ProviderDebugHTTP bool `json:"provider_debug_http" yaml:"provider_debug_http"`

	// DisableMissingPriceLogging suppresses warnings when a commodity price is
	// not found in the database.
	DisableMissingPriceLogging bool `json:"disable_missing_price_logging" yaml:"disable_missing_price_logging"`

	CreditCards []CreditCard `json:"credit_cards" yaml:"credit_cards"`

	Labs Labs `json:"labs" yaml:"labs"`

	Features FeaturesConfig `json:"features,omitzero" yaml:"features,omitempty"`

	Notifications NotificationsConfig `json:"notifications,omitzero" yaml:"notifications,omitempty"`

	CheckingAccounts []string           `json:"checking_accounts" yaml:"checking_accounts"`
	InactiveAccounts []string           `json:"inactive_accounts" yaml:"inactive_accounts"`
	Collections      []CollectionConfig `json:"collections,omitempty" yaml:"collections,omitempty"`
}

// IsAutoSyncOnChangeEnabled reports whether filesystem watching should
// automatically trigger journal syncs when journal files change on disk.
// Defaults to true when omitted from config.
func (c Config) IsAutoSyncOnChangeEnabled() bool {
	if c.AutoSyncOnChange == nil {
		return true
	}
	return *c.AutoSyncOnChange
}

// ClassifyAccountLiquidity returns "liquid", "investable", "illiquid", or "primary_residence"
// for an Assets account, honoring explicit accounts[].liquidity config with smart auto-inference.
func ClassifyAccountLiquidity(account string) string {
	configMu.RLock()
	accounts := config.Accounts
	checking := config.CheckingAccounts
	configMu.RUnlock()

	for _, a := range accounts {
		if a.Liquidity == "" {
			continue
		}
		if a.Name == account || strings.HasPrefix(account, a.Name+":") {
			return a.Liquidity
		}
	}
	lower := strings.ToLower(account)
	if strings.Contains(lower, "primaryresidence") || strings.Contains(lower, "primary_residence") || strings.Contains(lower, ":home") {
		return "primary_residence"
	}
	if strings.Contains(lower, "realestate") || strings.Contains(lower, "real_estate") || strings.Contains(lower, "property") ||
		strings.Contains(lower, "vehicle") || strings.Contains(lower, ":car") || strings.Contains(lower, "jewel") {
		return "illiquid"
	}
	if strings.Contains(lower, "checking") || strings.Contains(lower, "savings") || strings.Contains(lower, ":cash") ||
		strings.Contains(lower, "liquid") || strings.Contains(lower, "moneymarket") {
		return "liquid"
	}
	for _, pat := range checking {
		p := strings.TrimSuffix(strings.ToLower(pat), "*")
		if p != "" && strings.HasPrefix(lower, p) {
			return "liquid"
		}
	}
	return "investable"
}

// ClassifyExpenseAccount returns "essential" or "discretionary" for an Expenses account,
// honoring explicit accounts[].expense_class config with smart auto-inference.
func ClassifyExpenseAccount(account string) string {
	configMu.RLock()
	accounts := config.Accounts
	configMu.RUnlock()

	for _, a := range accounts {
		if a.ExpenseClass == "" {
			continue
		}
		if a.Name == account || strings.HasPrefix(account, a.Name+":") {
			return a.ExpenseClass
		}
	}
	lower := strings.ToLower(account)
	essentialKeywords := []string{
		"rent", "housing", "mortgage", "grocer", "supermarket", "utilit", "electric",
		"water", "gas", "internet", "broadband", "phone", "mobile", "health", "medical",
		"pharmacy", "doctor", "hospital", "insurance", "education", "school", "tuition",
		"childcare", "daycare", "fuel", "petrol", "commute", "transport", "emi", "maintenance",
	}
	for _, kw := range essentialKeywords {
		if strings.Contains(lower, kw) {
			return "essential"
		}
	}
	return "discretionary"
}

var (
	configMu             sync.RWMutex
	config               Config
	configPath           string
	location             *time.Location
	deprecatedConfigKeys []string
)

var defaultConfig = Config{
	Readonly:              false,
	LedgerCli:             "ledger",
	DefaultCurrency:       "INR",
	Currencies:            []string{},
	DisplayPrecision:      0,
	AmountAlignmentColumn: 52,
	Locale:                "en-IN",
	TimeZone:              "",
	Budget:                Budget{Rollover: Yes},
	Doctor: DoctorConfig{
		NegativeBalance:        DoctorRuleConfig{Enabled: Yes, Pattern: []string{"Assets:%"}},
		NonCreditAccount:       DoctorRuleConfig{Enabled: Yes, Pattern: []string{"Income:%"}},
		NonDebitAccount:        DoctorRuleConfig{Enabled: Yes, Pattern: []string{"Expenses:%"}},
		ExchangePriceMissing:   DoctorRuleConfig{Enabled: Yes},
		UnitPriceMismatch:      DoctorRuleConfig{Enabled: Yes},
		AssetAllocationMissing: DoctorRuleConfig{Enabled: Yes, Pattern: []string{"Assets:%"}},
	},
	FinancialYearStartingMonth: 4,
	Strict:                     No,
	WeekStartingDay:            0,
	ScheduleALs:                []ScheduleAL{},
	AllocationTargets:          []AllocationTarget{},
	Commodities:                []Commodity{},
	ImportTemplates:            []ImportTemplate{},
	Accounts:                   []Account{},
	Goals:                      Goals{Retirement: []RetirementGoal{}, Savings: []SavingsGoal{}, Life: []LifeGoal{}},
	UserAccounts:               []UserAccount{},
	CreditCards:                []CreditCard{},
	Labs:                       Labs{},
	CheckingAccounts:           []string{"Assets:Checking"},
	InactiveAccounts:           []string{},
	DisableMissingPriceLogging: false,
}

var itemsUniquePropertiesMeta = jsonschema.MustCompileString("itemsUniqueProperties.json", `{
  "properties": {
    "itemsUniqueProperties": {
      "type": "array",
      "items": {
        "type": "string"
      },
      "minItems": 1
    }
  }
}`)

type itemsUniquePropertiesSchema []string
type itemsUniquePropertiessCompiler struct{}

func (itemsUniquePropertiessCompiler) Compile(ctx jsonschema.CompilerContext, m map[string]interface{}) (jsonschema.ExtSchema, error) {

	if items, ok := m["itemsUniqueProperties"]; ok {
		itemsInterface := items.([]interface{})
		itemsString := make([]string, len(itemsInterface))
		for i, v := range itemsInterface {
			itemsString[i] = v.(string)
		}
		return itemsUniquePropertiesSchema(itemsString), nil
	}

	return nil, nil
}

func (s itemsUniquePropertiesSchema) Validate(ctx jsonschema.ValidationContext, v interface{}) error {
	items, ok := v.([]interface{})
	if !ok {
		return nil
	}
	for _, uniqueProperty := range s {
		seen := make(map[string]bool)
		for _, item := range items {
			itemMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if rawVal, exists := itemMap[uniqueProperty]; exists {
				value, ok := rawVal.(string)
				if !ok {
					continue
				}
				if seen[value] {
					return ctx.Error("itemsUniqueProperty", "duplicate %s %s", uniqueProperty, value)
				}
				seen[value] = true
			}
		}
	}
	return nil
}

//go:embed schema.json
var SchemaJson string
var schema *jsonschema.Schema

func init() {
	c := jsonschema.NewCompiler()
	c.AssertFormat = true
	c.Draft = jsonschema.Draft2020
	c.RegisterExtension("itemsUniqueProperties", itemsUniquePropertiesMeta, itemsUniquePropertiessCompiler{})
	err := c.AddResource("schema.json", strings.NewReader(SchemaJson))
	if err != nil {
		log.Fatal(err)
	}

	schema = c.MustCompile("schema.json")
}

func SaveConfigObject(config Config) error {
	content, err := yaml.Marshal(config)
	if err != nil {
		return err
	}
	return SaveConfig(content)
}

var updateConfigMu sync.Mutex

// UpdateConfig atomically reads the current config, applies fn, validates, and saves it.
func UpdateConfig(fn func(*Config) error) error {
	updateConfigMu.Lock()
	defer updateConfigMu.Unlock()

	cfg := GetConfig()
	if err := fn(&cfg); err != nil {
		return err
	}
	return SaveConfigObject(cfg)
}

func parseAndValidateConfig(content []byte) (Config, *time.Location, []string, error) {
	var configJson interface{}
	if err := yaml.Unmarshal(content, &configJson); err != nil {
		return Config{}, nil, nil, err
	}

	foundDeprecated := normalizeConfig(configJson)

	if err := schema.Validate(configJson); err != nil {
		return Config{}, nil, nil, fmt.Errorf("Invalid configuration\n%#v", err)
	}

	var newCfg Config
	if err := yaml.Unmarshal(content, &newCfg); err != nil {
		return Config{}, nil, nil, err
	}

	for i := range newCfg.Commodities {
		newCfg.Commodities[i].Price.Provider = normalizePriceProvider(newCfg.Commodities[i].Price.Provider)
	}

	explicitEmptyChecking := newCfg.CheckingAccounts != nil && len(newCfg.CheckingAccounts) == 0
	explicitEmptyNegBal := newCfg.Doctor.NegativeBalance.Pattern != nil && len(newCfg.Doctor.NegativeBalance.Pattern) == 0
	explicitEmptyNonCred := newCfg.Doctor.NonCreditAccount.Pattern != nil && len(newCfg.Doctor.NonCreditAccount.Pattern) == 0
	explicitEmptyNonDeb := newCfg.Doctor.NonDebitAccount.Pattern != nil && len(newCfg.Doctor.NonDebitAccount.Pattern) == 0
	explicitEmptyAssetAlloc := newCfg.Doctor.AssetAllocationMissing.Pattern != nil && len(newCfg.Doctor.AssetAllocationMissing.Pattern) == 0

	if err := mergo.Merge(&newCfg, defaultConfig, mergo.WithOverrideEmptySlice); err != nil {
		return Config{}, nil, nil, err
	}

	if explicitEmptyChecking {
		newCfg.CheckingAccounts = []string{}
	}
	if explicitEmptyNegBal {
		newCfg.Doctor.NegativeBalance.Pattern = []string{}
	}
	if explicitEmptyNonCred {
		newCfg.Doctor.NonCreditAccount.Pattern = []string{}
	}
	if explicitEmptyNonDeb {
		newCfg.Doctor.NonDebitAccount.Pattern = []string{}
	}
	if explicitEmptyAssetAlloc {
		newCfg.Doctor.AssetAllocationMissing.Pattern = []string{}
	}

	normalizeFeatures(&newCfg.Features)

	loc := time.Local
	if newCfg.TimeZone != "" {
		loadedLoc, err := time.LoadLocation(newCfg.TimeZone)
		if err != nil {
			return Config{}, nil, nil, fmt.Errorf("Invalid time zone: %s\n%#v", newCfg.TimeZone, err)
		}
		loc = loadedLoc
	}

	return newCfg, loc, foundDeprecated, nil
}

const RedactedSecret = "[REDACTED]"

// SanitizeForAPI returns a shallow copy of cfg with sensitive credentials
// (user account passwords and OIDC client secret) redacted for API responses.
func SanitizeForAPI(cfg Config) Config {
	if len(cfg.UserAccounts) > 0 {
		accounts := make([]UserAccount, len(cfg.UserAccounts))
		copy(accounts, cfg.UserAccounts)
		for i := range accounts {
			if accounts[i].Password != "" {
				accounts[i].Password = RedactedSecret
			}
		}
		cfg.UserAccounts = accounts
	}
	if cfg.OIDC.ClientSecret != "" {
		cfg.OIDC.ClientSecret = RedactedSecret
	}
	return cfg
}

// GetEffectiveOIDC returns the active OIDC configuration with environment
// overrides (PAISA_OIDC_ENABLED, PAISA_OIDC_CLIENT_SECRET) applied.
func GetEffectiveOIDC() OIDCConfig {
	cfg := GetConfig().OIDC
	if v := strings.TrimSpace(os.Getenv("PAISA_OIDC_ENABLED")); v != "" {
		if strings.EqualFold(v, "true") || v == "1" {
			cfg.Enabled = true
		} else if strings.EqualFold(v, "false") || v == "0" {
			cfg.Enabled = false
		}
	}
	if secret := os.Getenv("PAISA_OIDC_CLIENT_SECRET"); secret != "" {
		cfg.ClientSecret = secret
	}
	return cfg
}

// IsAuthEnabled reports whether web authentication (local user_accounts or OIDC)
// is currently enabled.
func IsAuthEnabled() bool {
	return len(GetConfig().UserAccounts) > 0 || GetEffectiveOIDC().Enabled
}

// GetSanitizedConfig returns the current configuration with sensitive secrets redacted.
func GetSanitizedConfig() Config {
	return SanitizeForAPI(GetConfig())
}

func SaveConfig(content []byte) error {
	newCfg, loc, _, err := parseAndValidateConfig(content)
	if err != nil {
		return err
	}

	configMu.Lock()
	defer configMu.Unlock()

	// Preserve existing secrets when callers echo back redacted placeholders.
	if len(newCfg.UserAccounts) > 0 && len(config.UserAccounts) > 0 {
		existingByUser := make(map[string]string, len(config.UserAccounts))
		for _, ua := range config.UserAccounts {
			existingByUser[ua.Username] = ua.Password
		}
		for i := range newCfg.UserAccounts {
			if newCfg.UserAccounts[i].Password == RedactedSecret {
				if prev, ok := existingByUser[newCfg.UserAccounts[i].Username]; ok {
					newCfg.UserAccounts[i].Password = prev
				}
			}
		}
	}
	if newCfg.OIDC.ClientSecret == RedactedSecret && config.OIDC.ClientSecret != "" {
		newCfg.OIDC.ClientSecret = config.OIDC.ClientSecret
	}

	yamlContent, err := yaml.Marshal(newCfg)
	if err != nil {
		return err
	}

	if err := os.WriteFile(configPath, yamlContent, 0600); err != nil {
		return err
	}

	config = newCfg
	location = loc
	deprecatedConfigKeys = nil
	return nil
}

func LoadConfigFile(path string) {
	path, err := filepath.Abs(path)
	if err != nil {
		log.Fatal(err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		log.Warn("Failed to read config file: ", path)
		log.Fatal(err)
	}

	err = LoadConfig(content, path)
	if err != nil {
		log.Fatal(err)
	}

	log.Info("Using config file: ", path)
}

func normalizePriceProvider(provider string) string {
	switch provider {
	case "com-purifiedbytes-nps":
		return "com-finbodhi-nps"
	case "com-purifiedbytes-metal":
		return "com-finbodhi-metal"
	}
	return provider
}

func stripDeprecatedKeys(root map[string]interface{}) []string {
	var found []string
	if _, ok := root["firefly"]; ok {
		log.Warn("Ignoring removed configuration key: firefly")
		delete(root, "firefly")
		found = append(found, "firefly")
	}
	if labs, ok := root["labs"].(map[string]interface{}); ok {
		if _, ok := labs["firefly_reconcile"]; ok {
			log.Warn("Ignoring removed configuration key: labs.firefly_reconcile")
			delete(labs, "firefly_reconcile")
			found = append(found, "labs.firefly_reconcile")
		}
	}
	return found
}

func GetDeprecatedConfigKeys() []string {
	configMu.RLock()
	defer configMu.RUnlock()
	out := make([]string, len(deprecatedConfigKeys))
	copy(out, deprecatedConfigKeys)
	return out
}

func normalizeConfig(value interface{}) []string {
	root, _ := value.(map[string]interface{})
	if root == nil {
		return nil
	}
	commodities, _ := root["commodities"].([]interface{})
	for _, value := range commodities {
		commodity, _ := value.(map[string]interface{})
		price, _ := commodity["price"].(map[string]interface{})
		if provider, ok := price["provider"].(string); ok {
			price["provider"] = normalizePriceProvider(provider)
		}
	}
	return stripDeprecatedKeys(root)
}

func LoadConfig(content []byte, cp string) error {
	newCfg, loc, foundDeprecated, err := parseAndValidateConfig(content)
	if err != nil {
		return err
	}

	configMu.Lock()
	defer configMu.Unlock()

	if cp != "" {
		deprecatedConfigKeys = foundDeprecated
		configPath = cp
	}
	config = newCfg
	location = loc
	return nil
}

func GetConfig() Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return config
}

func GetJournalPath() string {
	configMu.RLock()
	jp := config.JournalPath
	cp := configPath
	configMu.RUnlock()
	if !filepath.IsAbs(jp) {
		return filepath.Join(filepath.Dir(cp), jp)
	}
	return jp
}

func GetAddJournalPath() string {
	configMu.RLock()
	ajp := config.AddJournalPath
	cp := configPath
	configMu.RUnlock()
	if ajp == "" {
		return ""
	}
	if !filepath.IsAbs(ajp) {
		return filepath.Join(filepath.Dir(cp), ajp)
	}
	return ajp
}

func GetSheetDir() string {
	configMu.RLock()
	sd := config.SheetsDirectory
	cp := configPath
	configMu.RUnlock()
	if sd == "" {
		return filepath.Dir(GetJournalPath())
	}

	dir := sd
	if !filepath.IsAbs(sd) {
		dir = filepath.Join(filepath.Dir(cp), sd)
	}

	err := os.MkdirAll(dir, 0750)
	if err != nil {
		log.Fatal("Failed to create sheets directory", err)
	}

	return dir
}

func GetDBPath() string {
	configMu.RLock()
	dbp := config.DBPath
	cp := configPath
	configMu.RUnlock()
	if !filepath.IsAbs(dbp) {
		return filepath.Join(filepath.Dir(cp), dbp)
	}
	return dbp
}

func GetConfigDir() string {
	configMu.RLock()
	cp := configPath
	configMu.RUnlock()
	return filepath.Dir(cp)
}

func GetConfigPath() string {
	configMu.RLock()
	defer configMu.RUnlock()
	return configPath
}

func GetSchema() any {
	var schemaObject any
	err := json.Unmarshal([]byte(SchemaJson), &schemaObject)
	if err != nil {
		log.Fatal(err)
	}
	return schemaObject
}

func EnsureLogFilePath() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	path := filepath.Join(cacheDir, "paisa", "paisa.log")

	err = os.MkdirAll(filepath.Dir(path), 0750)
	if err != nil {
		return "", err
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		return "", err
	}

	err = file.Close()
	if err != nil {
		return "", err
	}

	return path, err
}

func DefaultCurrency() string {
	configMu.RLock()
	defer configMu.RUnlock()
	return config.DefaultCurrency
}

// GetCurrencies returns the list of commodities that should be treated as
// currencies (rather than securities). It always includes the default currency
// and any additional currencies configured by the user.
func GetCurrencies() []string {
	configMu.RLock()
	dc := config.DefaultCurrency
	currs := append([]string(nil), config.Currencies...)
	configMu.RUnlock()
	seen := make(map[string]bool)
	result := []string{dc}
	seen[dc] = true
	for _, c := range currs {
		if !seen[c] {
			result = append(result, c)
			seen[c] = true
		}
	}
	return result
}

// IsMultiCurrencyPricesEnabled returns true (the default) when the
// disable_multi_currency_prices flag is not set.  Set the flag to true in
// paisa.yaml to disable cross-rate resolution and report_currency conversion
// as a rollback mechanism.
func IsMultiCurrencyPricesEnabled() bool {
	configMu.RLock()
	defer configMu.RUnlock()
	return !config.DisableMultiCurrencyPrices
}

func IsProviderHTTPDebugEnabled() bool {
	configMu.RLock()
	defer configMu.RUnlock()
	return config.ProviderDebugHTTP
}

func IsMissingPriceLoggingDisabled() bool {
	configMu.RLock()
	defer configMu.RUnlock()
	return config.DisableMissingPriceLogging
}

// IsNotificationEnabled reports whether a notification source is enabled in config
// (all sources default to true when omitted).
func IsNotificationEnabled(source string) bool {
	configMu.RLock()
	n := config.Notifications
	configMu.RUnlock()

	boolOrTrue := func(b *bool) bool {
		return b == nil || *b
	}

	switch strings.ToLower(strings.TrimSpace(source)) {
	case "maturity":
		return boolOrTrue(n.Maturity)
	case "prices":
		return boolOrTrue(n.Prices)
	case "health":
		return boolOrTrue(n.Health)
	case "setup":
		return boolOrTrue(n.Setup)
	case "budget":
		return boolOrTrue(n.Budget)
	case "recurring":
		return boolOrTrue(n.Recurring)
	case "credit":
		return boolOrTrue(n.Credit)
	case "pending":
		return boolOrTrue(n.Pending)
	case "liquidity":
		return boolOrTrue(n.Liquidity)
	default:
		return true
	}
}

func TimeZone() *time.Location {
	configMu.RLock()
	loc := location
	configMu.RUnlock()
	if loc != nil {
		return loc
	}

	return time.Local
}
