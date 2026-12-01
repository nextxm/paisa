package scraper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetProviderByCode_UnknownReturnsNil(t *testing.T) {
	assert.Nil(t, GetProviderByCode("non-existent-provider"))
	assert.NotNil(t, GetProviderByCode("local-json"))
}
