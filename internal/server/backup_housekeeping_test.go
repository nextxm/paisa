package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateBackupSnapshot_PrunesToMaxFive(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "main.journal")
	require.NoError(t, os.WriteFile(target, []byte("current"), 0o600))

	// Seed 6 pre-existing backups with deterministic timestamps.
	timestamps := []string{
		"2026-01-01-10-00-00.000",
		"2026-01-02-10-00-00.000",
		"2026-01-03-10-00-00.000",
		"2026-01-04-10-00-00.000",
		"2026-01-05-10-00-00.000",
		"2026-01-06-10-00-00.000",
	}
	for _, ts := range timestamps {
		require.NoError(t, os.WriteFile(target+".backup."+ts, []byte(ts), 0o600))
	}

	// Creating one more snapshot should prune the oldest 2, leaving 5 total.
	newest, err := createBackupSnapshot(target, []byte("latest"), 0o600)
	require.NoError(t, err)

	remaining := utils.Glob(target, ".backup.*")
	require.Len(t, remaining, maxBackupsPerFile)
	assert.Contains(t, remaining, newest)
	assert.NotContains(t, remaining, target+".backup.2026-01-01-10-00-00.000")
	assert.NotContains(t, remaining, target+".backup.2026-01-02-10-00-00.000")
}
