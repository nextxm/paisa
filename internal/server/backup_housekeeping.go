package server

import (
	"os"
	"sort"
	"time"

	"github.com/ananthakumaran/paisa/internal/utils"
	log "github.com/sirupsen/logrus"
)

const maxBackupsPerFile = 5

// createBackupSnapshot writes a timestamped .backup.* snapshot alongside filePath
// and prunes older snapshots so at most maxBackupsPerFile remain.
func createBackupSnapshot(filePath string, content []byte, perm os.FileMode) (string, error) {
	backupPath := filePath + ".backup." + time.Now().Format("2006-01-02-15-04-05.000")
	if err := os.WriteFile(backupPath, content, perm); err != nil {
		return "", err
	}
	pruneOldBackups(filePath, maxBackupsPerFile)
	return backupPath, nil
}

func pruneOldBackups(filePath string, keep int) {
	if keep <= 0 {
		return
	}
	versions := utils.Glob(filePath, ".backup.*")
	if len(versions) <= keep {
		return
	}
	// Timestamp format YYYY-MM-DD-HH-MM-SS.000 sorts lexicographically oldest -> newest.
	sort.Strings(versions)
	excess := len(versions) - keep
	for _, oldPath := range versions[:excess] {
		if err := os.Remove(oldPath); err != nil {
			log.WithError(err).WithField("backup", oldPath).Warn("failed to prune old backup file")
		}
	}
}
