package taxonomy

import (
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFromTemplateAndValidation(t *testing.T) {
	templates := ListTemplates()
	assert.GreaterOrEqual(t, len(templates), 4)

	tax, err := NewFromTemplate("asset_classes", "", "")
	require.NoError(t, err)
	assert.Equal(t, "asset_classes", tax.ID)
	assert.Equal(t, "Asset Classes", tax.Name)
	require.NoError(t, ValidateTaxonomies([]config.TaxonomyConfig{tax}))

	_, err = NewFromTemplate("nonexistent", "x", "X")
	assert.Error(t, err)
}

func TestCategoryCRUDAndCycleRejection(t *testing.T) {
	tax, err := NewFromTemplate("blank", "custom", "Custom")
	require.NoError(t, err)

	target50 := 50.0
	require.NoError(t, AddCategory(&tax, "", config.TaxonomyCategoryConfig{
		ID:     "root_a",
		Name:   "Root A",
		Color:  "#3b82f6",
		Target: &target50,
	}))
	require.NoError(t, AddCategory(&tax, "root_a", config.TaxonomyCategoryConfig{
		ID:    "child_1",
		Name:  "Child 1",
		Color: "#60a5fa",
	}))
	require.NoError(t, AddCategory(&tax, "child_1", config.TaxonomyCategoryConfig{
		ID:    "grandchild_1",
		Name:  "Grandchild 1",
		Color: "#93c5fd",
	}))

	// Duplicate ID rejected
	err = AddCategory(&tax, "", config.TaxonomyCategoryConfig{ID: "child_1", Name: "Dup"})
	assert.Error(t, err)

	// Moving root_a under its own descendant must be rejected
	descendant := "grandchild_1"
	err = UpdateCategory(&tax, "root_a", CategoryPatch{ParentID: &descendant})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "descendant")

	// Moving root_a under itself must be rejected
	self := "root_a"
	err = UpdateCategory(&tax, "root_a", CategoryPatch{ParentID: &self})
	assert.Error(t, err)

	// Valid reparent: move grandchild_1 to root
	empty := ""
	newName := "Promoted"
	require.NoError(t, UpdateCategory(&tax, "grandchild_1", CategoryPatch{
		Name:        &newName,
		ParentID:    &empty,
		ClearTarget: true,
	}))
	promoted, ok := FindCategory(&tax, "grandchild_1")
	require.True(t, ok)
	assert.Equal(t, "Promoted", promoted.Name)
	assert.Len(t, tax.Categories, 2)

	// Delete category
	require.NoError(t, DeleteCategory(&tax, "grandchild_1"))
	_, ok = FindCategory(&tax, "grandchild_1")
	assert.False(t, ok)
	assert.Equal(t, ErrCategoryNotFound, DeleteCategory(&tax, "missing"))
}

func TestSetTargetAssignments(t *testing.T) {
	tax, err := NewFromTemplate("asset_classes", "ac", "Asset Classes")
	require.NoError(t, err)

	// Valid 65/35 split across categories
	err = SetTargetAssignments(&tax, "Assets:MF:Kuvera", "HDFC_HYBRID", []CategorySplit{
		{CategoryID: "eq_domestic", Weight: 65},
		{CategoryID: "debt", Weight: 35},
	})
	require.NoError(t, err)

	eqDom, _ := FindCategory(&tax, "eq_domestic")
	debt, _ := FindCategory(&tax, "debt")
	require.Len(t, eqDom.Assignments, 1)
	assert.Equal(t, 65.0, eqDom.Assignments[0].Weight)
	require.Len(t, debt.Assignments, 1)
	assert.Equal(t, 35.0, debt.Assignments[0].Weight)

	// Replacing with 100% debt removes eq_domestic assignment atomically
	err = SetTargetAssignments(&tax, "Assets:MF:Kuvera", "HDFC_HYBRID", []CategorySplit{
		{CategoryID: "debt", Weight: 100},
	})
	require.NoError(t, err)
	eqDom, _ = FindCategory(&tax, "eq_domestic")
	debt, _ = FindCategory(&tax, "debt")
	assert.Empty(t, eqDom.Assignments)
	require.Len(t, debt.Assignments, 1)
	assert.Equal(t, 100.0, debt.Assignments[0].Weight)

	// Total > 100% rejected
	err = SetTargetAssignments(&tax, "Assets:MF:Kuvera", "HDFC_HYBRID", []CategorySplit{
		{CategoryID: "eq_domestic", Weight: 60},
		{CategoryID: "debt", Weight: 50},
	})
	assert.Error(t, err)

	// Unknown category rejected
	err = SetTargetAssignments(&tax, "Assets:MF:Kuvera", "HDFC_HYBRID", []CategorySplit{
		{CategoryID: "does_not_exist", Weight: 50},
	})
	assert.ErrorIs(t, err, ErrCategoryNotFound)
}

func TestImportFromAllocationTargets(t *testing.T) {
	targets := []config.AllocationTarget{
		{Name: "Core Equity", Target: 70, Accounts: []string{"Assets:Brokerage:*"}, Commodities: []string{"NIFTYBEES"}},
		{Name: "Fixed Income", Target: 30, Accounts: []string{"Assets:Retirement:PPF"}},
	}
	tax := ImportFromAllocationTargets("imported", "My Targets", targets)
	require.NoError(t, ValidateTaxonomy(tax))
	require.Len(t, tax.Categories, 2)
	assert.Equal(t, "core_equity", tax.Categories[0].ID)
	require.Len(t, tax.Categories[0].Assignments, 1)
	assert.Equal(t, "NIFTYBEES", tax.Categories[0].Assignments[0].Commodity)
	assert.Equal(t, 100.0, tax.Categories[0].Assignments[0].Weight)
}

func TestNewCurrencyTemplate(t *testing.T) {
	tax := NewCurrencyTemplate("currency", "Currency Exposure", map[string][]string{
		"USD": {"VTI", "AAPL"},
		"EUR": {"EUR"},
	})
	require.NoError(t, ValidateTaxonomy(tax))
	assert.Equal(t, "currency", tax.TemplateKey)
	assert.GreaterOrEqual(t, len(tax.Categories), 2)

	usdCat, ok := FindCategory(&tax, "curr_usd")
	require.True(t, ok)
	assert.Equal(t, "USD", usdCat.Name)
	require.Len(t, usdCat.Assignments, 2)
}
