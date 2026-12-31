package assets

import (
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseHorizonSpecs_PresetsAndCustom(t *testing.T) {
	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	specs := parseHorizonSpecs("1d,2m,ytd,3y,val:2025-10-06,since:2025-10-06,irr:2024-01-01..2026-06-15,invalid", asOf)
	require.Len(t, specs, 7)

	assert.Equal(t, "1d", specs[0].Key)
	assert.Equal(t, "2026-06-14", specs[0].StartDate.Format("2006-01-02"))
	assert.False(t, specs[0].NeedXIRR)

	assert.Equal(t, "2m", specs[1].Key)
	assert.Equal(t, "2026-04-15", specs[1].StartDate.Format("2006-01-02"))

	assert.Equal(t, "ytd", specs[2].Key)
	assert.Equal(t, "2025-12-31", specs[2].StartDate.Format("2006-01-02"))
	assert.True(t, specs[2].NeedXIRR)

	assert.Equal(t, "3y", specs[3].Key)
	assert.Equal(t, "2023-06-15", specs[3].StartDate.Format("2006-01-02"))

	assert.Equal(t, "val:2025-10-06", specs[4].Key)
	assert.False(t, specs[4].NeedXIRR)

	assert.Equal(t, "since:2025-10-06", specs[5].Key)
	assert.True(t, specs[5].NeedXIRR)

	assert.Equal(t, "irr:2024-01-01..2026-06-15", specs[6].Key)
	assert.Equal(t, "2024-01-01", specs[6].StartDate.Format("2006-01-02"))
	assert.Equal(t, "2026-06-15", specs[6].EndDate.Format("2006-01-02"))
	assert.True(t, specs[6].NeedXIRR)
}

func TestBuildStatementFromPostings_FlatAndTree(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
`), ""))

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	postings := []posting.Posting{
		{
			ID:           1,
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "NIFTY",
			Quantity:     decimal.NewFromInt(10),
			Amount:       decimal.NewFromInt(1000),
			MarketAmount: decimal.NewFromInt(1500),
		},
		{
			ID:           2,
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "HDFC",
			Quantity:     decimal.NewFromInt(5),
			Amount:       decimal.NewFromInt(500),
			MarketAmount: decimal.NewFromInt(500),
		},
	}

	flat := buildStatementFromPostings(nil, postings, "INR", "flat", nil, false, asOf)
	assert.Equal(t, "1500", flat.TotalPurchase.String())
	assert.Equal(t, "2000", flat.TotalMarket.String())
	require.Len(t, flat.Rows, 2)
	assert.Equal(t, "NIFTY", flat.Rows[0].Commodity)
	assert.InDelta(t, 75.0, flat.Rows[0].SharePct, 0.01)
	assert.InDelta(t, 25.0, flat.Rows[1].SharePct, 0.01)

	tree := buildStatementFromPostings(nil, postings, "INR", "tree", nil, false, asOf)
	require.Len(t, tree.Rows, 1)
	assert.Equal(t, "account", tree.Rows[0].Kind)
	assert.Equal(t, "Assets:Brokerage", tree.Rows[0].Name)
	assert.Equal(t, "2000", tree.Rows[0].MarketValue.String())
	require.Len(t, tree.Rows[0].Children, 2)
}

func TestBuildStatementFromPostings_TaxonomyGrouping(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte(`
journal_path: main.ledger
db_path: paisa.db
time_zone: UTC
default_currency: INR
taxonomies:
  - id: asset_classes
    name: Asset Classes
    categories:
      - id: eq
        name: Equities
        color: "#3b82f6"
        assignments:
          - commodity: NIFTY
            weight: 60
      - id: debt
        name: Debt
        color: "#10b981"
        assignments:
          - commodity: NIFTY
            weight: 40
`), ""))

	asOf := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	postings := []posting.Posting{
		{
			ID:           1,
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Brokerage",
			Commodity:    "NIFTY",
			Quantity:     decimal.NewFromInt(10),
			Amount:       decimal.NewFromInt(1000),
			MarketAmount: decimal.NewFromInt(1500),
		},
		{
			ID:           2,
			Date:         time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Account:      "Assets:Bank",
			Commodity:    "INR",
			Quantity:     decimal.NewFromInt(500),
			Amount:       decimal.NewFromInt(500),
			MarketAmount: decimal.NewFromInt(500),
		},
	}

	taxStmt := buildStatementFromPostings(nil, postings, "INR", "taxonomy:asset_classes", nil, false, asOf)
	require.Len(t, taxStmt.Rows, 3) // Equities (900), Debt (600), Without Classification (500)
	assert.Equal(t, "Equities", taxStmt.Rows[0].Name)
	assert.Equal(t, "900", taxStmt.Rows[0].MarketValue.String())
	assert.Equal(t, "Debt", taxStmt.Rows[1].Name)
	assert.Equal(t, "600", taxStmt.Rows[1].MarketValue.String())
	assert.Equal(t, "Without Classification", taxStmt.Rows[2].Name)
	assert.Equal(t, "500", taxStmt.Rows[2].MarketValue.String())
}
