package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/taxonomy"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type createTaxonomyRequest struct {
	ID                      string                          `json:"id"`
	Name                    string                          `json:"name"`
	Description             string                          `json:"description"`
	TemplateKey             string                          `json:"template_key"`
	ImportAllocationTargets bool                            `json:"import_allocation_targets"`
	Categories              []config.TaxonomyCategoryConfig `json:"categories"`
}

type updateTaxonomyRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type addTaxonomyCategoryRequest struct {
	ParentID string   `json:"parent_id"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Color    string   `json:"color"`
	Target   *float64 `json:"target"`
}

type updateTaxonomyCategoryRequest struct {
	Name        *string  `json:"name"`
	Color       *string  `json:"color"`
	Target      *float64 `json:"target"`
	ClearTarget bool     `json:"clear_target"`
	ParentID    *string  `json:"parent_id"`
}

type setTaxonomyAssignmentsRequest struct {
	Account   string                   `json:"account"`
	Commodity string                   `json:"commodity"`
	Splits    []taxonomy.CategorySplit `json:"splits"`
}

func respondTaxonomyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, taxonomy.ErrTaxonomyNotFound), errors.Is(err, taxonomy.ErrCategoryNotFound):
		RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, err.Error())
	default:
		RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
	}
}

// GetTaxonomies returns all configured taxonomies from paisa.yaml.
func GetTaxonomies() gin.HandlerFunc {
	return func(c *gin.Context) {
		taxonomies := config.GetConfig().Taxonomies
		if taxonomies == nil {
			taxonomies = []config.TaxonomyConfig{}
		}
		c.JSON(http.StatusOK, gin.H{"taxonomies": taxonomies})
	}
}

// GetTaxonomyTemplates returns built-in taxonomy templates.
func GetTaxonomyTemplates() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"templates": taxonomy.ListTemplates()})
	}
}

// CreateTaxonomy creates a new taxonomy from a template, allocation_targets, or custom categories.
func CreateTaxonomy() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body createTaxonomyRequest
		if !BindJSONOrError(c, &body) {
			return
		}

		var created config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			var t config.TaxonomyConfig
			var err error
			switch {
			case body.ImportAllocationTargets:
				t = taxonomy.ImportFromAllocationTargets(body.ID, body.Name, cfg.AllocationTargets)
			case len(body.Categories) > 0:
				id := strings.TrimSpace(body.ID)
				if id == "" {
					id = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(body.Name), " ", "_"))
				}
				t = config.TaxonomyConfig{
					ID:          id,
					Name:        strings.TrimSpace(body.Name),
					Description: strings.TrimSpace(body.Description),
					TemplateKey: strings.TrimSpace(body.TemplateKey),
					Categories:  body.Categories,
				}
			default:
				t, err = taxonomy.NewFromTemplate(body.TemplateKey, body.ID, body.Name)
				if err != nil {
					return err
				}
				if strings.TrimSpace(body.Description) != "" {
					t.Description = strings.TrimSpace(body.Description)
				}
			}

			next := append(append([]config.TaxonomyConfig{}, cfg.Taxonomies...), t)
			if err := taxonomy.ValidateTaxonomies(next); err != nil {
				return err
			}
			cfg.Taxonomies = next
			created = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusCreated, gin.H{"taxonomy": created})
	}
}

// UpdateTaxonomy renames or updates the description of an existing taxonomy.
func UpdateTaxonomy() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body updateTaxonomyRequest
		if !BindJSONOrError(c, &body) {
			return
		}

		var updated config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			t := cfg.Taxonomies[idx]
			if body.Name != nil {
				t.Name = strings.TrimSpace(*body.Name)
			}
			if body.Description != nil {
				t.Description = strings.TrimSpace(*body.Description)
			}
			next := append([]config.TaxonomyConfig{}, cfg.Taxonomies...)
			next[idx] = t
			if err := taxonomy.ValidateTaxonomies(next); err != nil {
				return err
			}
			cfg.Taxonomies = next
			updated = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"taxonomy": updated})
	}
}

// DeleteTaxonomy removes a taxonomy by ID.
func DeleteTaxonomy() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			next := make([]config.TaxonomyConfig, 0, len(cfg.Taxonomies)-1)
			next = append(next, cfg.Taxonomies[:idx]...)
			next = append(next, cfg.Taxonomies[idx+1:]...)
			cfg.Taxonomies = next
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true})
	}
}

// AddTaxonomyCategory adds a category (at root or under parent_id) to a taxonomy.
func AddTaxonomyCategory() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body addTaxonomyCategoryRequest
		if !BindJSONOrError(c, &body) {
			return
		}

		var updated config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			t := cloneTaxonomy(cfg.Taxonomies[idx])
			cat := config.TaxonomyCategoryConfig{
				ID:     strings.TrimSpace(body.ID),
				Name:   strings.TrimSpace(body.Name),
				Color:  strings.TrimSpace(body.Color),
				Target: body.Target,
			}
			if err := taxonomy.AddCategory(&t, body.ParentID, cat); err != nil {
				return err
			}
			cfg.Taxonomies[idx] = t
			updated = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"taxonomy": updated})
	}
}

// UpdateTaxonomyCategory updates a category's name, color, target, or parent.
func UpdateTaxonomyCategory() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		catID := c.Param("catId")
		var body updateTaxonomyCategoryRequest
		if !BindJSONOrError(c, &body) {
			return
		}

		var updated config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			t := cloneTaxonomy(cfg.Taxonomies[idx])
			patch := taxonomy.CategoryPatch{
				Name:        body.Name,
				Color:       body.Color,
				Target:      body.Target,
				ClearTarget: body.ClearTarget,
				ParentID:    body.ParentID,
			}
			if err := taxonomy.UpdateCategory(&t, catID, patch); err != nil {
				return err
			}
			cfg.Taxonomies[idx] = t
			updated = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"taxonomy": updated})
	}
}

// DeleteTaxonomyCategory removes a category and its subtree from a taxonomy.
func DeleteTaxonomyCategory() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		catID := c.Param("catId")

		var updated config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			t := cloneTaxonomy(cfg.Taxonomies[idx])
			if err := taxonomy.DeleteCategory(&t, catID); err != nil {
				return err
			}
			cfg.Taxonomies[idx] = t
			updated = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"taxonomy": updated})
	}
}

// SetTaxonomyAssignments replaces all split-weight assignments for an account/commodity in a taxonomy.
func SetTaxonomyAssignments() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var body setTaxonomyAssignmentsRequest
		if !BindJSONOrError(c, &body) {
			return
		}

		var updated config.TaxonomyConfig
		err := config.UpdateConfig(func(cfg *config.Config) error {
			idx := findTaxonomyIndex(cfg.Taxonomies, id)
			if idx < 0 {
				return taxonomy.ErrTaxonomyNotFound
			}
			t := cloneTaxonomy(cfg.Taxonomies[idx])
			if err := taxonomy.SetTargetAssignments(&t, body.Account, body.Commodity, body.Splits); err != nil {
				return err
			}
			cfg.Taxonomies[idx] = t
			updated = t
			return nil
		})
		if err != nil {
			respondTaxonomyError(c, err)
			return
		}

		c.JSON(http.StatusOK, gin.H{"taxonomy": updated})
	}
}

func findTaxonomyIndex(list []config.TaxonomyConfig, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

func cloneTaxonomy(t config.TaxonomyConfig) config.TaxonomyConfig {
	out := t
	out.Categories = cloneCategories(t.Categories)
	return out
}

func cloneCategories(cats []config.TaxonomyCategoryConfig) []config.TaxonomyCategoryConfig {
	if cats == nil {
		return nil
	}
	out := make([]config.TaxonomyCategoryConfig, len(cats))
	for i, c := range cats {
		out[i] = c
		if c.Target != nil {
			v := *c.Target
			out[i].Target = &v
		}
		if c.Assignments != nil {
			out[i].Assignments = append([]config.TaxonomyAssignmentConfig{}, c.Assignments...)
		}
		out[i].Children = cloneCategories(c.Children)
	}
	return out
}

// EvaluateTaxonomyHandler evaluates a taxonomy's tree, unclassified holdings, and timeline.
func EvaluateTaxonomyHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		id := c.Param("id")
		taxonomies := config.GetConfig().Taxonomies
		idx := findTaxonomyIndex(taxonomies, id)
		if idx < 0 {
			respondTaxonomyError(c, taxonomy.ErrTaxonomyNotFound)
			return
		}
		includeClosed := c.Query("include_closed") == "true"
		requestDB := resolveCollectionDB(c, db)
		eval := service.EvaluateTaxonomy(requestDB, taxonomies[idx], asOfDate, includeClosed)
		c.JSON(http.StatusOK, eval)
	}
}

// RebalanceTaxonomyHandler computes a tax-aware rebalance plan for a taxonomy's leaf targets.
func RebalanceTaxonomyHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		id := c.Param("id")
		taxonomies := config.GetConfig().Taxonomies
		idx := findTaxonomyIndex(taxonomies, id)
		if idx < 0 {
			respondTaxonomyError(c, taxonomy.ErrTaxonomyNotFound)
			return
		}

		var body RebalanceRequest
		if !BindJSONOrError(c, &body) {
			return
		}
		includeClosed := c.Query("include_closed") == "true"
		requestDB := resolveCollectionDB(c, db)

		eval := service.EvaluateTaxonomy(requestDB, taxonomies[idx], asOfDate, includeClosed)
		targets := flattenTaxonomyTargets(eval.Categories)
		plan := ComputeRebalancePlan(targets, decimal.NewFromFloat(body.Cash), body.Mode)

		endOfAsOf := utils.EndOfDay(asOfDate)
		postings := query.Init(requestDB).UntilDate(asOfDate).Like("Assets:%").All()
		for i := range postings {
			postings[i].MarketAmount = service.GetMarketPrice(requestDB, postings[i], endOfAsOf)
		}
		enriched := EnrichRebalancePlanWithTax(requestDB, plan, targets, postings, endOfAsOf)
		c.JSON(http.StatusOK, enriched)
	}
}

func flattenTaxonomyTargets(cats []service.EvaluatedCategory) []AllocationTarget {
	var out []AllocationTarget
	for _, c := range cats {
		if len(c.Children) > 0 {
			out = append(out, flattenTaxonomyTargets(c.Children)...)
			continue
		}
		if c.TargetPct == nil && c.EffectiveTargetPct <= 0 {
			continue
		}
		accSeen := make(map[string]bool)
		commSeen := make(map[string]bool)
		var accounts, commodities []string
		for _, h := range c.AssignedHoldings {
			if h.Account != "" && !accSeen[h.Account] {
				accSeen[h.Account] = true
				accounts = append(accounts, h.Account)
			}
			if h.Commodity != "" && !commSeen[h.Commodity] {
				commSeen[h.Commodity] = true
				commodities = append(commodities, h.Commodity)
			}
		}
		out = append(out, AllocationTarget{
			Name:         c.Name,
			Target:       decimal.NewFromFloat(c.EffectiveTargetPct),
			Current:      decimal.NewFromFloat(c.ActualPctTotal),
			MarketAmount: c.TotalAmount,
			Accounts:     accounts,
			Commodities:  commodities,
		})
	}
	return out
}

// EvaluateTaxonomyHandler evaluates a taxonomy's tree, unclassified holdings, and timeline.
func EvaluateTaxonomyHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		id := c.Param("id")
		taxonomies := config.GetConfig().Taxonomies
		idx := findTaxonomyIndex(taxonomies, id)
		if idx < 0 {
			respondTaxonomyError(c, taxonomy.ErrTaxonomyNotFound)
			return
		}
		includeClosed := c.Query("include_closed") == "true"
		requestDB := resolveCollectionDB(c, db)
		eval := service.EvaluateTaxonomy(requestDB, taxonomies[idx], asOfDate, includeClosed)
		c.JSON(http.StatusOK, eval)
	}
}

// RebalanceTaxonomyHandler computes a tax-aware rebalance plan for a taxonomy's leaf targets.
func RebalanceTaxonomyHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		id := c.Param("id")
		taxonomies := config.GetConfig().Taxonomies
		idx := findTaxonomyIndex(taxonomies, id)
		if idx < 0 {
			respondTaxonomyError(c, taxonomy.ErrTaxonomyNotFound)
			return
		}

		var body RebalanceRequest
		if !BindJSONOrError(c, &body) {
			return
		}
		includeClosed := c.Query("include_closed") == "true"
		requestDB := resolveCollectionDB(c, db)

		eval := service.EvaluateTaxonomy(requestDB, taxonomies[idx], asOfDate, includeClosed)
		targets := flattenTaxonomyTargets(eval.Categories)
		plan := ComputeRebalancePlan(targets, decimal.NewFromFloat(body.Cash), body.Mode)

		endOfAsOf := utils.EndOfDay(asOfDate)
		postings := query.Init(requestDB).UntilDate(asOfDate).Like("Assets:%").All()
		for i := range postings {
			postings[i].MarketAmount = service.GetMarketPrice(requestDB, postings[i], endOfAsOf)
		}
		enriched := EnrichRebalancePlanWithTax(requestDB, plan, targets, postings, endOfAsOf)
		c.JSON(http.StatusOK, enriched)
	}
}

func flattenTaxonomyTargets(cats []service.EvaluatedCategory) []AllocationTarget {
	var out []AllocationTarget
	for _, c := range cats {
		if len(c.Children) > 0 {
			out = append(out, flattenTaxonomyTargets(c.Children)...)
			continue
		}
		if c.TargetPct == nil && c.EffectiveTargetPct <= 0 {
			continue
		}
		accSeen := make(map[string]bool)
		commSeen := make(map[string]bool)
		var accounts, commodities []string
		for _, h := range c.AssignedHoldings {
			if h.Account != "" && !accSeen[h.Account] {
				accSeen[h.Account] = true
				accounts = append(accounts, h.Account)
			}
			if h.Commodity != "" && !commSeen[h.Commodity] {
				commSeen[h.Commodity] = true
				commodities = append(commodities, h.Commodity)
			}
		}
		out = append(out, AllocationTarget{
			Name:         c.Name,
			Target:       decimal.NewFromFloat(c.EffectiveTargetPct),
			Current:      decimal.NewFromFloat(c.ActualPctTotal),
			MarketAmount: c.TotalAmount,
			Accounts:     accounts,
			Commodities:  commodities,
		})
	}
	return out
}

