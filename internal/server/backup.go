package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"gopkg.in/yaml.v3"
)

// GenerateBackupZip creates a zip archive containing the journal files,
// configuration file (paisa.yaml), and sheet files.
// It excludes the database cache file and sanitizes password hashes unless includeSecrets is true.
func GenerateBackupZip(includeSecrets bool) ([]byte, string, error) {
	buf := new(bytes.Buffer)
	zipWriter := zip.NewWriter(buf)

	configDir := config.GetConfigDir()
	journalPath := config.GetJournalPath()
	journalDir := filepath.Dir(journalPath)

	// Helper to safely write a file into the zip archive.
	addFileToZip := func(zipPath string, content []byte, modTime time.Time) error {
		header := &zip.FileHeader{
			Name:     zipPath,
			Method:   zip.Deflate,
			Modified: modTime,
		}
		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = writer.Write(content)
		return err
	}

	// Helper to check if a target file is within an allowed root directory.
	isWithinDir := func(targetClean, rootClean string) bool {
		if targetClean == rootClean {
			return true
		}
		sep := string(filepath.Separator)
		if !strings.HasSuffix(rootClean, sep) {
			rootClean += sep
		}
		return strings.HasPrefix(targetClean, rootClean)
	}
	isPathSafe := func(target string) bool {
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return false
		}
		configAbs, _ := filepath.Abs(configDir)
		journalAbs, _ := filepath.Abs(journalDir)

		if resolved, err := filepath.EvalSymlinks(targetAbs); err == nil {
			targetAbs = resolved
		}
		if resolved, err := filepath.EvalSymlinks(configAbs); err == nil {
			configAbs = resolved
		}
		if resolved, err := filepath.EvalSymlinks(journalAbs); err == nil {
			journalAbs = resolved
		}

		targetClean := filepath.Clean(targetAbs)
		configClean := filepath.Clean(configAbs)
		journalClean := filepath.Clean(journalAbs)
		if runtime.GOOS == "windows" {
			targetClean = strings.ToLower(targetClean)
			configClean = strings.ToLower(configClean)
			journalClean = strings.ToLower(journalClean)
		}

		return isWithinDir(targetClean, configClean) || isWithinDir(targetClean, journalClean)
	}

	// 1. Add Journal Files
	journalFiles, err := ledger.Cli().Files(journalPath)
	if err != nil || len(journalFiles) == 0 {
		journalFiles = []string{journalPath}
	}

	// Include AddJournalPath if configured
	if addJournal := config.GetAddJournalPath(); addJournal != "" {
		journalFiles = append(journalFiles, addJournal)
	}

	addedFiles := make(map[string]bool)
	for _, file := range journalFiles {
		if file == "" || addedFiles[file] {
			continue
		}
		addedFiles[file] = true

		if !isPathSafe(file) {
			log.WithField("path", file).Warn("Skipping file outside allowed directory during backup")
			continue
		}

		info, err := os.Stat(file)
		if err != nil {
			continue
		}

		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}

		relPath, err := filepath.Rel(journalDir, file)
		if err != nil || strings.HasPrefix(relPath, "..") {
			relPath = filepath.Base(file)
		}
		zipRelPath := filepath.ToSlash(relPath)
		err = addFileToZip("journals/"+zipRelPath, content, info.ModTime())
		if err != nil {
			return nil, "", fmt.Errorf("failed to add journal file %s: %w", file, err)
		}
	}

	// 2. Add Configuration File (paisa.yaml)
	configPath := config.GetConfigPath()
	if configPath != "" && isPathSafe(configPath) {
		if content, err := os.ReadFile(configPath); err == nil {
			info, _ := os.Stat(configPath)
			modTime := time.Now()
			if info != nil {
				modTime = info.ModTime()
			}

			finalConfigContent := content
			if !includeSecrets {
				// Sanitize password hashes
				var cfg config.Config
				if err := yaml.Unmarshal(content, &cfg); err != nil {
					return nil, "", fmt.Errorf("failed to sanitize config for backup: %w", err)
				}
				for i := range cfg.UserAccounts {
					cfg.UserAccounts[i].Password = config.RedactedSecret
				}
				if cfg.OIDC.ClientSecret != "" {
					cfg.OIDC.ClientSecret = config.RedactedSecret
				}
				sanitizedYAML, err := yaml.Marshal(cfg)
				if err != nil {
					return nil, "", fmt.Errorf("failed to marshal sanitized config for backup: %w", err)
				}
				finalConfigContent = sanitizedYAML
			}

			_ = addFileToZip("config/paisa.yaml", finalConfigContent, modTime)
		}
	}

	// 3. Add Sheet Files (recursively including .paisa sheets)
	sheetDir := config.GetSheetDir()
	if sheetDir != "" && isPathSafe(sheetDir) {
		_ = filepath.WalkDir(sheetDir, func(fullPath string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if !isPathSafe(fullPath) {
				return nil
			}
			name := d.Name()
			if strings.HasSuffix(name, ".paisa") || strings.HasSuffix(name, ".sheet") || strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".csv") {
				content, err := os.ReadFile(fullPath)
				if err != nil {
					return nil
				}
				info, _ := d.Info()
				modTime := time.Now()
				if info != nil {
					modTime = info.ModTime()
				}
				relPath, err := filepath.Rel(sheetDir, fullPath)
				if err != nil || strings.HasPrefix(relPath, "..") {
					relPath = name
				}
				_ = addFileToZip("sheets/"+filepath.ToSlash(relPath), content, modTime)
			}
			return nil
		})
	}

	if err := zipWriter.Close(); err != nil {
		return nil, "", fmt.Errorf("failed to finalize backup zip: %w", err)
	}

	filename := fmt.Sprintf("paisa-backup-%s.zip", time.Now().Format("2006-01-02"))
	return buf.Bytes(), filename, nil
}

// HandleExportBackup handles the GET /api/backup/export endpoint.
func HandleExportBackup(c *gin.Context) {
	includeSecrets := c.Query("include_secrets") == "true"
	if includeSecrets && config.IsAuthEnabled() && c.GetString(ctxAuthMethodKey) == authMethodApiToken {
		AbortWithError(c, 403, ErrCodeForbidden, "API tokens cannot export backups with secrets; use an interactive session")
		return
	}

	log.WithFields(log.Fields{
		"event":           "backup_export",
		"include_secrets": includeSecrets,
		"ip":              c.ClientIP(),
	}).Info("Exporting system backup archive")

	zipData, filename, err := GenerateBackupZip(includeSecrets)
	if err != nil {
		RespondError(c, 500, ErrCodeInternalError, err.Error())
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(200, "application/zip", zipData)
}

// BackupPreviewEntry describes a single file included in a backup archive.
type BackupPreviewEntry struct {
	Name     string `json:"name"`
	Size     uint64 `json:"size"`
	Modified string `json:"modified"`
}

// InspectBackup builds the backup archive in memory and returns its file manifest.
func InspectBackup(includeSecrets bool) ([]BackupPreviewEntry, string, uint64, error) {
	zipData, filename, err := GenerateBackupZip(includeSecrets)
	if err != nil {
		return nil, "", 0, err
	}
	reader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, "", 0, fmt.Errorf("failed to inspect backup zip: %w", err)
	}
	entries := make([]BackupPreviewEntry, 0, len(reader.File))
	var totalBytes uint64
	for _, f := range reader.File {
		entries = append(entries, BackupPreviewEntry{
			Name:     f.Name,
			Size:     f.UncompressedSize64,
			Modified: f.Modified.Format(time.RFC3339),
		})
		totalBytes += f.UncompressedSize64
	}
	return entries, filename, totalBytes, nil
}

// HandlePreviewBackup handles GET /api/backup/preview.
func HandlePreviewBackup(c *gin.Context) {
	includeSecrets := c.Query("include_secrets") == "true"
	entries, filename, totalBytes, err := InspectBackup(includeSecrets)
	if err != nil {
		RespondError(c, 500, ErrCodeInternalError, err.Error())
		return
	}
	c.JSON(200, gin.H{
		"filename":    filename,
		"file_count":  len(entries),
		"total_bytes": totalBytes,
		"files":       entries,
	})
}
