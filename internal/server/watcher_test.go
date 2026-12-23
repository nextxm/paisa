package server

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldIgnoreWatchEvent(t *testing.T) {
	ignored := []string{
		"/tmp/main.journal.backup.20261223",
		"/tmp/.main.journal.swp",
		"/tmp/main.journal.swo",
		"/tmp/main.journal.tmp",
		"/tmp/main.journal.part",
		"/tmp/main.journal.bak",
		"/tmp/main.journal~",
		"/tmp/.#main.journal",
		"/tmp/#main.journal#",
		"/tmp/.DS_Store",
		"/tmp/Thumbs.db",
	}
	for _, p := range ignored {
		assert.True(t, shouldIgnoreWatchEvent(p), "expected ignored: %s", p)
	}

	allowed := []string{
		"/tmp/main.journal",
		"/tmp/2026.ledger",
		"/tmp/accounts.beancount",
		"/tmp/finances.hledger",
	}
	for _, p := range allowed {
		assert.False(t, shouldIgnoreWatchEvent(p), "expected allowed: %s", p)
	}
}

func TestConfigIsAutoSyncOnChangeEnabled(t *testing.T) {
	assert.True(t, (config.Config{}).IsAutoSyncOnChangeEnabled())

	enabled := true
	assert.True(t, (config.Config{AutoSyncOnChange: &enabled}).IsAutoSyncOnChangeEnabled())

	disabled := false
	assert.False(t, (config.Config{AutoSyncOnChange: &disabled}).IsAutoSyncOnChangeEnabled())
}

func TestNewJournalWatcher_DebouncesAndIgnoresTempFiles(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var triggers atomic.Int32
	w, err := newJournalWatcher(ctx, []string{dir}, 80*time.Millisecond, func() {
		triggers.Add(1)
	})
	require.NoError(t, err)
	require.Equal(t, []string{dir}, w.watchedDirs)

	// Backup and temp files must not trigger a sync.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.journal.backup.123"), []byte("bak"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.journal.tmp"), []byte("tmp"), 0o600))
	time.Sleep(160 * time.Millisecond)
	assert.Equal(t, int32(0), triggers.Load())

	// Rapid burst of real journal edits should coalesce into a single trigger.
	journalFile := filepath.Join(dir, "main.journal")
	for i := 0; i < 4; i++ {
		require.NoError(t, os.WriteFile(journalFile, []byte("2026-12-23 * Test\n"), 0o600))
		time.Sleep(15 * time.Millisecond)
	}

	require.Eventually(t, func() bool {
		return triggers.Load() == 1
	}, 2*time.Second, 20*time.Millisecond)

	// Cancel context before another debounce fires; no further triggers should run.
	cancel()
	require.NoError(t, os.WriteFile(journalFile, []byte("2026-12-23 * After cancel\n"), 0o600))
	time.Sleep(160 * time.Millisecond)
	assert.Equal(t, int32(1), triggers.Load())
}
