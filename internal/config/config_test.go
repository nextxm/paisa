package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestItemsUniquePropertiesSchema_MalformedTypesDoNotPanic(t *testing.T) {
	s := itemsUniquePropertiesSchema{"name"}
	ctx := jsonschema.ValidationContext{}

	assert.NotPanics(t, func() {
		assert.NoError(t, s.Validate(ctx, "not-an-array"))
		assert.NoError(t, s.Validate(ctx, []interface{}{"not-an-object", map[string]interface{}{"name": 123}}))
	})
}

func TestSaveConfig_FailurePreservesExistingInMemoryConfig(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "paisa.yaml")
	initialYAML := []byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: EUR\n")
	require.NoError(t, os.WriteFile(cfgPath, initialYAML, 0644))

	// Reset configPath for this test
	configMu.Lock()
	oldPath := configPath
	configPath = ""
	configMu.Unlock()
	t.Cleanup(func() {
		configMu.Lock()
		configPath = oldPath
		configMu.Unlock()
	})

	require.NoError(t, LoadConfig(initialYAML, cfgPath))
	assert.Equal(t, "EUR", DefaultCurrency())

	// Attempt SaveConfig with an invalid timezone -> should fail without mutating in-memory config
	badYAML := []byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: USD\ntime_zone: Invalid/NoSuchZone\n")
	err := SaveConfig(badYAML)
	require.Error(t, err)
	assert.Equal(t, "EUR", DefaultCurrency())
}

func TestSanitizeForAPI_AndSaveConfigPreservesRedactedSecrets(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "paisa.yaml")
	validSHA := "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	initialYAML := []byte("journal_path: main.ledger\ndb_path: paisa.db\nuser_accounts:\n  - username: alice\n    password: " + validSHA + "\n")
	require.NoError(t, os.WriteFile(cfgPath, initialYAML, 0600))

	configMu.Lock()
	oldPath := configPath
	configPath = ""
	configMu.Unlock()
	t.Cleanup(func() {
		configMu.Lock()
		configPath = oldPath
		configMu.Unlock()
	})

	require.NoError(t, LoadConfig(initialYAML, cfgPath))

	sanitized := GetSanitizedConfig()
	require.Len(t, sanitized.UserAccounts, 1)
	assert.Equal(t, RedactedSecret, sanitized.UserAccounts[0].Password)

	// Saving a config that echoes back [REDACTED] must preserve original password hash.
	updatedYAML := []byte("journal_path: main.ledger\ndb_path: paisa.db\ndefault_currency: USD\nuser_accounts:\n  - username: alice\n    password: \"[REDACTED]\"\n")
	require.NoError(t, SaveConfig(updatedYAML))
	assert.Equal(t, "USD", DefaultCurrency())
	assert.Equal(t, validSHA, GetConfig().UserAccounts[0].Password)
}
