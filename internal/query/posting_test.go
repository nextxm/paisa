package query

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestParseDecimal_InvalidDoesNotFatal(t *testing.T) {
	assert.True(t, parseDecimal("").Equal(decimal.Zero))
	assert.True(t, parseDecimal("not-a-number").Equal(decimal.Zero))
	assert.True(t, parseDecimal("123.45").Equal(decimal.RequireFromString("123.45")))
}

func TestQuery_ErrorMethodsReturnErrorOnClosedDB(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = Init(db).AllE()
	assert.Error(t, err)

	_, err = Init(db).GroupSumE()
	assert.Error(t, err)

	_, err = Init(db).FirstE()
	assert.Error(t, err)

	// Non-E convenience methods must not panic or os.Exit on DB errors.
	assert.Nil(t, Init(db).All())
	assert.Nil(t, Init(db).GroupSum())
	assert.Nil(t, Init(db).First())
}
