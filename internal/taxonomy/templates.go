package taxonomy

import (
	"fmt"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
)

// TemplateMeta describes a built-in taxonomy template.
type TemplateMeta struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

var builtinTemplates = []TemplateMeta{
	{
		Key:         "asset_classes",
		Name:        "Asset Classes",
		Description: "Equities (Domestic & International), Debt & Fixed Income, Cash & Liquid, Real Estate, and Commodities.",
	},
	{
		Key:         "regions",
		Name:        "Regions (Geography)",
		Description: "Geographic exposure across India, North America, Europe, Emerging Markets, and Rest of World.",
	},
	{
		Key:         "gics_sectors",
		Name:        "GICS Sectors",
		Description: "Standard 11 GICS equity sectors plus Fixed Income / Cash.",
	},
	{
		Key:         "risk_profile",
		Name:        "Risk Profile",
		Description: "Risk-Free (Cash & Sovereign Debt) vs. Risk-Based (Equities & Alternatives).",
	},
	{
		Key:         "currency",
		Name:        "Currency Exposure",
		Description: "Dynamic categories and auto-assignments for each currency detected in your portfolio.",
	},
	{
		Key:         "blank",
		Name:        "Blank Custom Taxonomy",
		Description: "Start with an empty category tree.",
	},
}

// ListTemplates returns metadata for all built-in taxonomy templates.
func ListTemplates() []TemplateMeta {
	out := make([]TemplateMeta, len(builtinTemplates))
	copy(out, builtinTemplates)
	return out
}

func floatPtr(v float64) *float64 {
	return &v
}

// NewFromTemplate constructs a TaxonomyConfig from a built-in template key.
func NewFromTemplate(templateKey, id, name string) (config.TaxonomyConfig, error) {
	key := strings.TrimSpace(templateKey)
	if key == "" {
		key = "blank"
	}

	var defaultName, desc string
	var cats []config.TaxonomyCategoryConfig

	switch key {
	case "asset_classes":
		defaultName = "Asset Classes"
		desc = "Portfolio breakdown by asset class"
		cats = []config.TaxonomyCategoryConfig{
			{
				ID:     "equities",
				Name:   "Equities",
				Color:  "#3b82f6",
				Target: floatPtr(60),
				Children: []config.TaxonomyCategoryConfig{
					{ID: "eq_domestic", Name: "Domestic Equities", Color: "#60a5fa", Target: floatPtr(45)},
					{ID: "eq_international", Name: "International Equities", Color: "#2563eb", Target: floatPtr(15)},
				},
			},
			{ID: "debt", Name: "Debt & Fixed Income", Color: "#10b981", Target: floatPtr(25)},
			{ID: "cash", Name: "Cash & Liquid", Color: "#f59e0b", Target: floatPtr(10)},
			{ID: "commodities", Name: "Commodities & Gold", Color: "#eab308", Target: floatPtr(5)},
			{ID: "real_estate", Name: "Real Estate", Color: "#8b5cf6", Target: floatPtr(0)},
		}
	case "regions":
		defaultName = "Regions (Geography)"
		desc = "Geographic market exposure"
		cats = []config.TaxonomyCategoryConfig{
			{ID: "india", Name: "India", Color: "#f97316", Target: floatPtr(70)},
			{ID: "north_america", Name: "North America", Color: "#6366f1", Target: floatPtr(20)},
			{ID: "europe", Name: "Europe", Color: "#0ea5e9", Target: floatPtr(5)},
			{ID: "emerging_markets", Name: "Emerging Markets", Color: "#14b8a6", Target: floatPtr(5)},
			{ID: "rest_of_world", Name: "Rest of World", Color: "#64748b", Target: floatPtr(0)},
		}
	case "gics_sectors":
		defaultName = "GICS Sectors"
		desc = "Global Industry Classification Standard sectors"
		cats = []config.TaxonomyCategoryConfig{
			{ID: "financials", Name: "Financials", Color: "#0ea5e9"},
			{ID: "information_technology", Name: "Information Technology", Color: "#8b5cf6"},
			{ID: "healthcare", Name: "Healthcare", Color: "#10b981"},
			{ID: "consumer_discretionary", Name: "Consumer Discretionary", Color: "#ec4899"},
			{ID: "consumer_staples", Name: "Consumer Staples", Color: "#f59e0b"},
			{ID: "industrials", Name: "Industrials", Color: "#6366f1"},
			{ID: "energy", Name: "Energy", Color: "#ef4444"},
			{ID: "materials", Name: "Materials", Color: "#84cc16"},
			{ID: "utilities", Name: "Utilities", Color: "#14b8a6"},
			{ID: "real_estate", Name: "Real Estate", Color: "#a855f7"},
			{ID: "communication_services", Name: "Communication Services", Color: "#f97316"},
			{ID: "fixed_income_cash", Name: "Fixed Income / Cash", Color: "#64748b"},
		}
	case "risk_profile":
		defaultName = "Risk Profile"
		desc = "Risk-free vs. risk-based asset allocation"
		cats = []config.TaxonomyCategoryConfig{
			{ID: "risk_free", Name: "Risk-Free (Cash & Sovereign Debt)", Color: "#10b981", Target: floatPtr(30)},
			{ID: "risk_based", Name: "Risk-Based (Equities & Alternatives)", Color: "#3b82f6", Target: floatPtr(70)},
		}
	case "currency":
		return NewCurrencyTemplate(id, name, nil), nil
	case "blank":
		defaultName = "Custom Taxonomy"
		desc = ""
		cats = []config.TaxonomyCategoryConfig{}
	default:
		return config.TaxonomyConfig{}, fmt.Errorf("unknown taxonomy template %q", templateKey)
	}

	if strings.TrimSpace(name) == "" {
		name = defaultName
	}
	if strings.TrimSpace(id) == "" {
		id = key
	}

	return config.TaxonomyConfig{
		ID:          strings.TrimSpace(id),
		Name:        strings.TrimSpace(name),
		Description: desc,
		TemplateKey: key,
		Categories:  cats,
	}, nil
}

var importPalette = []string{
	"#3b82f6", "#10b981", "#f59e0b", "#8b5cf6", "#ec4899",
	"#0ea5e9", "#14b8a6", "#f97316", "#6366f1", "#84cc16",
}

// ImportFromAllocationTargets converts flat AllocationTarget entries into a TaxonomyConfig.
func ImportFromAllocationTargets(id, name string, targets []config.AllocationTarget) config.TaxonomyConfig {
	if strings.TrimSpace(id) == "" {
		id = "allocation_targets"
	}
	if strings.TrimSpace(name) == "" {
		name = "Imported Allocation Targets"
	}

	cats := make([]config.TaxonomyCategoryConfig, 0, len(targets))
	usedIDs := make(map[string]int)
	for i, tgt := range targets {
		catID := slugify(tgt.Name)
		if catID == "" {
			catID = fmt.Sprintf("target_%d", i+1)
		}
		usedIDs[catID]++
		if usedIDs[catID] > 1 {
			catID = fmt.Sprintf("%s_%d", catID, usedIDs[catID])
		}

		var assignments []config.TaxonomyAssignmentConfig
		if len(tgt.Commodities) > 0 {
			for _, comm := range tgt.Commodities {
				if len(tgt.Accounts) > 0 {
					for _, acc := range tgt.Accounts {
						assignments = append(assignments, config.TaxonomyAssignmentConfig{
							Account:   acc,
							Commodity: comm,
							Weight:    100,
						})
					}
				} else {
					assignments = append(assignments, config.TaxonomyAssignmentConfig{
						Commodity: comm,
						Weight:    100,
					})
				}
			}
		} else {
			for _, acc := range tgt.Accounts {
				assignments = append(assignments, config.TaxonomyAssignmentConfig{
					Account: acc,
					Weight:  100,
				})
			}
		}

		targetVal := tgt.Target
		cats = append(cats, config.TaxonomyCategoryConfig{
			ID:          catID,
			Name:        tgt.Name,
			Color:       importPalette[i%len(importPalette)],
			Target:      &targetVal,
			Assignments: assignments,
		})
	}

	return config.TaxonomyConfig{
		ID:          strings.TrimSpace(id),
		Name:        strings.TrimSpace(name),
		Description: "Imported from allocation_targets",
		TemplateKey: "import_allocation_targets",
		Categories:  cats,
	}
}

// NewCurrencyTemplate builds a dynamic Currency Exposure taxonomy from detected currencies
// and their denominated commodities.
func NewCurrencyTemplate(id, name string, currencyCommodities map[string][]string) config.TaxonomyConfig {
	if strings.TrimSpace(id) == "" {
		id = "currency"
	}
	if strings.TrimSpace(name) == "" {
		name = "Currency Exposure"
	}

	seen := make(map[string]bool)
	var currencies []string
	addCurr := func(c string) {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		currencies = append(currencies, c)
	}

	defCurr := config.DefaultCurrency()
	if defCurr != "" {
		addCurr(defCurr)
	}
	for _, c := range config.GetConfig().Currencies {
		addCurr(c)
	}
	for c := range currencyCommodities {
		addCurr(c)
	}
	if len(currencies) == 0 {
		addCurr("USD")
		addCurr("EUR")
	}

	cats := make([]config.TaxonomyCategoryConfig, 0, len(currencies))
	for i, curr := range currencies {
		comms := currencyCommodities[curr]
		assignments := make([]config.TaxonomyAssignmentConfig, 0, len(comms))
		for _, comm := range comms {
			assignments = append(assignments, config.TaxonomyAssignmentConfig{
				Commodity: comm,
				Weight:    100,
			})
		}
		cats = append(cats, config.TaxonomyCategoryConfig{
			ID:          "curr_" + slugify(curr),
			Name:        curr,
			Color:       importPalette[i%len(importPalette)],
			Assignments: assignments,
		})
	}

	return config.TaxonomyConfig{
		ID:          strings.TrimSpace(id),
		Name:        strings.TrimSpace(name),
		Description: "Portfolio breakdown by currency exposure",
		TemplateKey: "currency",
		Categories:  cats,
	}
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevUnderscore := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
