package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetLogsFromPath_ParsesValidJSONLinesInReverseOrder(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "paisa.log")

	content := "{\"level\":\"info\",\"msg\":\"first\"}\nnot-json\n{\"level\":\"warn\",\"msg\":\"second\"}\n"
	require.NoError(t, os.WriteFile(logPath, []byte(content), 0644))

	res := getLogsFromPath(logPath)
	logs, ok := res["logs"].([]interface{})
	require.True(t, ok)
	require.Len(t, logs, 2)

	firstEntry := logs[0].(map[string]interface{})
	secondEntry := logs[1].(map[string]interface{})
	assert.Equal(t, "second", firstEntry["msg"])
	assert.Equal(t, "first", secondEntry["msg"])
}

func TestGetLogsFromPath_MissingFileReturnsEmpty(t *testing.T) {
	res := getLogsFromPath(filepath.Join(t.TempDir(), "missing.log"))
	logs, ok := res["logs"].([]interface{})
	require.True(t, ok)
	assert.Empty(t, logs)
}
