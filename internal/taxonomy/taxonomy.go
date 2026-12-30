package taxonomy

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/ananthakumaran/paisa/internal/config"
)

var (
	// ErrTaxonomyNotFound is returned when a taxonomy ID does not exist.
	ErrTaxonomyNotFound = errors.New("taxonomy not found")
	// ErrCategoryNotFound is returned when a category ID does not exist.
	ErrCategoryNotFound = errors.New("category not found")

	hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// CategoryPatch describes optional updates to an existing taxonomy category.
type CategoryPatch struct {
	Name        *string
	Color       *string
	Target      *float64
	ClearTarget bool
	ParentID    *string // "" moves to root; non-empty moves under that category
}

// CategorySplit assigns a percentage weight (0-100) for a target into a category.
type CategorySplit struct {
	CategoryID string  `json:"category_id"`
	Weight     float64 `json:"weight"`
}

// ValidateTaxonomies validates a slice of taxonomies for unique IDs, names, and valid trees.
func ValidateTaxonomies(list []config.TaxonomyConfig) error {
	seenIDs := make(map[string]struct{}, len(list))
	seenNames := make(map[string]struct{}, len(list))
	for _, t := range list {
		if err := ValidateTaxonomy(t); err != nil {
			return err
		}
		if _, dup := seenIDs[t.ID]; dup {
			return fmt.Errorf("duplicate taxonomy id %q", t.ID)
		}
		seenIDs[t.ID] = struct{}{}

		key := strings.ToLower(strings.TrimSpace(t.Name))
		if _, dup := seenNames[key]; dup {
			return fmt.Errorf("duplicate taxonomy name %q", t.Name)
		}
		seenNames[key] = struct{}{}
	}
	return nil
}

// ValidateTaxonomy validates a single taxonomy's metadata, category tree, and assignments.
func ValidateTaxonomy(t config.TaxonomyConfig) error {
	if strings.TrimSpace(t.ID) == "" {
		return errors.New("taxonomy id is required")
	}
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("taxonomy name is required")
	}
	seenCats := make(map[string]struct{})
	for _, c := range t.Categories {
		if err := validateCategory(c, seenCats); err != nil {
			return err
		}
	}
	return nil
}

func validateCategory(c config.TaxonomyCategoryConfig, seen map[string]struct{}) error {
	if strings.TrimSpace(c.ID) == "" {
		return errors.New("category id is required")
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("category %q name is required", c.ID)
	}
	if _, dup := seen[c.ID]; dup {
		return fmt.Errorf("duplicate category id %q", c.ID)
	}
	seen[c.ID] = struct{}{}

	if c.Color != "" && !hexColorRe.MatchString(c.Color) {
		return fmt.Errorf("category %q has invalid hex color %q", c.ID, c.Color)
	}
	if c.Target != nil && (*c.Target < 0 || *c.Target > 100) {
		return fmt.Errorf("category %q target %.2f must be between 0 and 100", c.ID, *c.Target)
	}
	for _, a := range c.Assignments {
		if strings.TrimSpace(a.Account) == "" && strings.TrimSpace(a.Commodity) == "" {
			return fmt.Errorf("category %q has assignment with neither account nor commodity", c.ID)
		}
		if a.Weight < 0 || a.Weight > 100 {
			return fmt.Errorf("category %q assignment weight %.2f must be between 0 and 100", c.ID, a.Weight)
		}
	}
	for _, child := range c.Children {
		if err := validateCategory(child, seen); err != nil {
			return err
		}
	}
	return nil
}

// FindCategory returns a pointer to the category with catID inside t, if present.
func FindCategory(t *config.TaxonomyConfig, catID string) (*config.TaxonomyCategoryConfig, bool) {
	return findCategoryInSlice(t.Categories, catID)
}

func findCategoryInSlice(cats []config.TaxonomyCategoryConfig, catID string) (*config.TaxonomyCategoryConfig, bool) {
	for i := range cats {
		if cats[i].ID == catID {
			return &cats[i], true
		}
		if found, ok := findCategoryInSlice(cats[i].Children, catID); ok {
			return found, true
		}
	}
	return nil, false
}

// AddCategory inserts a new category under parentID (or at root when parentID == "").
func AddCategory(t *config.TaxonomyConfig, parentID string, cat config.TaxonomyCategoryConfig) error {
	if _, exists := FindCategory(t, cat.ID); exists {
		return fmt.Errorf("duplicate category id %q", cat.ID)
	}
	if strings.TrimSpace(parentID) == "" {
		t.Categories = append(t.Categories, cat)
		return ValidateTaxonomy(*t)
	}
	parent, ok := FindCategory(t, parentID)
	if !ok {
		return ErrCategoryNotFound
	}
	parent.Children = append(parent.Children, cat)
	return ValidateTaxonomy(*t)
}

// UpdateCategory applies patch to catID, including safe reparenting with cycle detection.
func UpdateCategory(t *config.TaxonomyConfig, catID string, patch CategoryPatch) error {
	cat, ok := FindCategory(t, catID)
	if !ok {
		return ErrCategoryNotFound
	}
	if patch.Name != nil {
		cat.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Color != nil {
		cat.Color = strings.TrimSpace(*patch.Color)
	}
	if patch.ClearTarget {
		cat.Target = nil
	} else if patch.Target != nil {
		v := *patch.Target
		cat.Target = &v
	}

	if patch.ParentID != nil {
		newParent := strings.TrimSpace(*patch.ParentID)
		if newParent == catID {
			return errors.New("cannot move category under itself")
		}
		if newParent != "" {
			if _, exists := FindCategory(t, newParent); !exists {
				return ErrCategoryNotFound
			}
			// Prevent cycles: newParent cannot be a descendant of catID.
			if _, isDescendant := findCategoryInSlice(cat.Children, newParent); isDescendant {
				return errors.New("cannot move category under its own descendant")
			}
		}
		detached, removed := removeCategoryFromSlice(&t.Categories, catID)
		if !removed {
			return ErrCategoryNotFound
		}
		if newParent == "" {
			t.Categories = append(t.Categories, detached)
		} else {
			p, _ := FindCategory(t, newParent)
			p.Children = append(p.Children, detached)
		}
	}

	return ValidateTaxonomy(*t)
}

// DeleteCategory removes catID (and its subtree) from t.
func DeleteCategory(t *config.TaxonomyConfig, catID string) error {
	_, removed := removeCategoryFromSlice(&t.Categories, catID)
	if !removed {
		return ErrCategoryNotFound
	}
	return nil
}

func removeCategoryFromSlice(cats *[]config.TaxonomyCategoryConfig, catID string) (config.TaxonomyCategoryConfig, bool) {
	s := *cats
	for i := range s {
		if s[i].ID == catID {
			removed := s[i]
			*cats = append(s[:i], s[i+1:]...)
			return removed, true
		}
		if removed, ok := removeCategoryFromSlice(&s[i].Children, catID); ok {
			return removed, true
		}
	}
	return config.TaxonomyCategoryConfig{}, false
}

// SetTargetAssignments atomically replaces all assignments for (account, commodity) in t.
func SetTargetAssignments(t *config.TaxonomyConfig, account, commodity string, splits []CategorySplit) error {
	account = strings.TrimSpace(account)
	commodity = strings.TrimSpace(commodity)
	if account == "" && commodity == "" {
		return errors.New("account or commodity is required")
	}

	var totalWeight float64
	splitByCat := make(map[string]float64, len(splits))
	for _, s := range splits {
		if s.Weight < 0 || s.Weight > 100 {
			return fmt.Errorf("weight %.2f must be between 0 and 100", s.Weight)
		}
		if s.Weight == 0 {
			continue
		}
		if _, ok := FindCategory(t, s.CategoryID); !ok {
			return fmt.Errorf("%w: %s", ErrCategoryNotFound, s.CategoryID)
		}
		splitByCat[s.CategoryID] += s.Weight
		totalWeight += s.Weight
	}
	if totalWeight > 100.0001 {
		return fmt.Errorf("total assigned weight %.2f%% exceeds 100%%", totalWeight)
	}

	applyAssignmentsRecursive(t.Categories, account, commodity, splitByCat)
	return ValidateTaxonomy(*t)
}

func applyAssignmentsRecursive(cats []config.TaxonomyCategoryConfig, account, commodity string, splitByCat map[string]float64) {
	for i := range cats {
		filtered := make([]config.TaxonomyAssignmentConfig, 0, len(cats[i].Assignments))
		for _, a := range cats[i].Assignments {
			if a.Account == account && a.Commodity == commodity {
				continue
			}
			filtered = append(filtered, a)
		}
		if w, ok := splitByCat[cats[i].ID]; ok && w > 0 {
			filtered = append(filtered, config.TaxonomyAssignmentConfig{
				Account:   account,
				Commodity: commodity,
				Weight:    w,
			})
		}
		cats[i].Assignments = filtered
		applyAssignmentsRecursive(cats[i].Children, account, commodity, splitByCat)
	}
}
