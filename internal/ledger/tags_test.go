package ledger

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractAnnotations(t *testing.T) {
	res := ExtractAnnotations(
		[]string{
			"; #japan-2026 ^inv-42 :food:travel:",
			"; receipt: receipts/hotel.pdf\n; project: Tokyo",
		},
		[][]string{
			{"Recurring", "monthly"},
			{"vacation", ""},
			{"_generated-transaction", "true"},
		},
		"{'beancount-tag', 'Trip'}",
		"['link-a']",
	)

	assert.Equal(t, []string{"beancount-tag", "food", "japan-2026", "travel", "trip", "vacation"}, res.Tags)
	assert.Equal(t, []string{"inv-42", "link-a"}, res.Links)
	assert.Equal(t, "receipts/hotel.pdf", res.Metadata["receipt"])
	assert.Equal(t, "Tokyo", res.Metadata["project"])
	assert.Equal(t, "monthly", res.Metadata["Recurring"])
	_, hasInternal := res.Metadata["_generated-transaction"]
	assert.False(t, hasInternal)

	emptyBean := ExtractAnnotations(nil, nil, "frozenset()", "frozenset()")
	assert.Empty(t, emptyBean.Tags)
	assert.Empty(t, emptyBean.Links)

	nonEmptyBean := ExtractAnnotations(nil, nil, "frozenset({'Trip', 'work'})", "frozenset({'inv-1'})")
	assert.Equal(t, []string{"trip", "work"}, nonEmptyBean.Tags)
	assert.Equal(t, []string{"inv-1"}, nonEmptyBean.Links)
}
