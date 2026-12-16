package server

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSetupCheckWith_MissingAndReady(t *testing.T) {
	db := openTestDB(t)

	// Missing journal and missing CLI -> errors
	conf := config.Config{
		JournalPath:     "missing.ledger",
		LedgerCli:       "beancount",
		DefaultCurrency: "",
	}
	res := getSetupCheckWith(db, conf, filepath.Join(t.TempDir(), "missing.ledger"), func(string) (string, error) {
		return "", errors.New("not found")
	})
	assert.False(t, res.AllOK)
	assert.True(t, res.HasErrors)
	assert.Equal(t, "beancount", res.Dialect)

	// Create journal file + valid CLI + posting -> all OK (including relative JournalPath resolved against config dir)
	tmpDir := t.TempDir()
	journalFile := filepath.Join(tmpDir, "main.beancount")
	require.NoError(t, os.WriteFile(journalFile, []byte(""), 0644))
	require.NoError(t, db.Create(&posting.Posting{
		TransactionID: "tx-1",
		Account:       "Assets:Checking",
		Commodity:     "INR",
	}).Error)

	conf.JournalPath = "main.beancount"
	conf.DefaultCurrency = "INR"
	okRes := getSetupCheckWith(db, conf, journalFile, func(string) (string, error) {
		return "/usr/bin/bean-query", nil
	})
	assert.True(t, okRes.AllOK)
	assert.False(t, okRes.HasErrors)
}
