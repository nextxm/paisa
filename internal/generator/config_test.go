package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMinimalConfig_CreatesLoadableConfigAndJournal(t *testing.T) {
	dir := t.TempDir()
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	MinimalConfig(dir)

	cfgPath := filepath.Join(dir, "paisa.yaml")
	journalPath := filepath.Join(dir, "main.ledger")
	assert.FileExists(t, cfgPath)
	assert.FileExists(t, journalPath)

	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	require.NoError(t, config.LoadConfig(raw, cfgPath))
	assert.Equal(t, "main.ledger", config.GetConfig().JournalPath)
	assert.Equal(t, "paisa.db", config.GetConfig().DBPath)
}

func TestGenerateConfigAndSheetFiles_CreatesValidConfigAndSheet(t *testing.T) {
	dir := t.TempDir()
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig([]byte("journal_path: "+orig.JournalPath+"\ndb_path: "+orig.DBPath), "")
	})

	generateConfigFile(dir)
	generateSheetFile(dir)

	cfgPath := filepath.Join(dir, "paisa.yaml")
	sheetPath := filepath.Join(dir, "Schedule AL.paisa")
	assert.FileExists(t, cfgPath)
	assert.FileExists(t, sheetPath)

	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	require.NoError(t, config.LoadConfig(raw, cfgPath))
	assert.Equal(t, "INR", config.GetConfig().DefaultCurrency)
	assert.NotEmpty(t, config.GetConfig().AllocationTargets)
	assert.NotEmpty(t, config.GetConfig().CreditCards)
}
