package goal

import (
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildGoalSummaries_IncludesMilestonesAndUnallocated(t *testing.T) {
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: INR\n"), "")
	})

	yamlCfg := []byte(`
journal_path: main.ledger
db_path: paisa.db
default_currency: INR
goals:
  retirement:
    - name: Retirement
      icon: mdi:beach
      swr: 4
      yearly_expenses: 400000
      savings:
        - "Assets:Retirement:*"
  savings:
    - name: Emergency Fund
      icon: mdi:shield
      target: 300000
      accounts:
        - "Assets:Emergency"
  life:
    - name: House Down Payment
      icon: mdi:home
      type: milestone
      target_amount: 500000
      target_date: "2028-01"
      funded_by:
        - "Assets:Equity:VTI"
`)
	require.NoError(t, config.LoadConfig(yamlCfg, ""))

	postings := []posting.Posting{
		{ID: 1, Account: "Assets:Retirement:EPF", Commodity: "INR", Quantity: decimal.NewFromInt(200000), Amount: decimal.NewFromInt(200000), MarketAmount: decimal.NewFromInt(200000)},
		{ID: 2, Account: "Assets:Emergency", Commodity: "INR", Quantity: decimal.NewFromInt(150000), Amount: decimal.NewFromInt(150000), MarketAmount: decimal.NewFromInt(150000)},
		{ID: 3, Account: "Assets:Equity:VTI", Commodity: "INR", Quantity: decimal.NewFromInt(100000), Amount: decimal.NewFromInt(100000), MarketAmount: decimal.NewFromInt(100000)},
		{ID: 4, Account: "Assets:Cash:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(50000), Amount: decimal.NewFromInt(50000), MarketAmount: decimal.NewFromInt(50000)},
	}

	summaries := buildGoalSummaries(nil, postings)
	require.Len(t, summaries, 4)

	byID := make(map[string]GoalSummary, len(summaries))
	for _, s := range summaries {
		byID[s.Id] = s
	}

	assert.True(t, byID["retirement-Retirement"].Current.Equal(decimal.NewFromInt(200000)))
	assert.True(t, byID["savings-Emergency Fund"].Current.Equal(decimal.NewFromInt(150000)))

	milestone := byID["life-House Down Payment"]
	assert.Equal(t, "milestone", milestone.Type)
	assert.True(t, milestone.Current.Equal(decimal.NewFromInt(100000)))
	assert.True(t, milestone.Target.Equal(decimal.NewFromInt(500000)))

	unallocated := byID["unallocated"]
	assert.Equal(t, "unallocated", unallocated.Type)
	assert.Equal(t, "Unallocated", unallocated.Name)
	assert.True(t, unallocated.Current.Equal(decimal.NewFromInt(50000)))
	assert.True(t, unallocated.Target.Equal(decimal.NewFromInt(500000)))
}

func TestBuildGoalSummaries_EmptyWhenNoGoalsConfigured(t *testing.T) {
	require.NoError(t, config.LoadConfig([]byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: INR\n"), ""))

	postings := []posting.Posting{
		{ID: 1, Account: "Assets:Cash:Checking", Commodity: "INR", Quantity: decimal.NewFromInt(50000), Amount: decimal.NewFromInt(50000), MarketAmount: decimal.NewFromInt(50000)},
	}

	summaries := buildGoalSummaries(nil, postings)
	assert.Empty(t, summaries)
}
