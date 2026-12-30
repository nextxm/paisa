package server

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"os"

	"github.com/ananthakumaran/paisa/internal/config"
	dbutil "github.com/ananthakumaran/paisa/internal/db"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type LedgerFile struct {
	Name      string   `json:"name"`
	Content   string   `json:"content"`
	Versions  []string `json:"versions"`
	Operation string   `json:"operation"`
}

func GetFiles(db *gorm.DB) gin.H {
	sqlRows, _ := dbutil.Queries(db).ListAllPostingsOrdered(context.Background())
	orderedPostings := make([]posting.Posting, len(sqlRows))
	for i, r := range sqlRows {
		orderedPostings[i] = posting.FromSQLCRow(r)
	}
	accounts, payees, commodities := collectEditorMetadata(orderedPostings)

	path := config.GetJournalPath()
	files := []*LedgerFile{}
	if strings.TrimSpace(path) == "" {
		return gin.H{"files": files, "accounts": accounts, "payees": payees, "commodities": commodities}
	}
	dir := filepath.Dir(path)
	paths, _ := doublestar.FilepathGlob(dir + "/**/*" + filepath.Ext(path))

	for _, path = range paths {
		file, err := readLedgerFileWithVersions(dir, path)
		if err != nil {
			log.Warn(err)
			continue
		}
		files = append(files, file)
	}
	sortEditorFileResponse(files)

	return gin.H{"files": files, "accounts": accounts, "payees": payees, "commodities": commodities}
}

func collectEditorMetadata(postings []posting.Posting) ([]string, []string, []string) {
	accounts := []string{}
	payees := []string{}
	commodities := []string{}

	accountSeen := map[string]bool{}
	payeeSeen := map[string]bool{}
	commoditySeen := map[string]bool{}

	for _, p := range postings {
		if !accountSeen[p.Account] {
			accounts = append(accounts, p.Account)
			accountSeen[p.Account] = true
		}
		if !payeeSeen[p.Payee] {
			payees = append(payees, p.Payee)
			payeeSeen[p.Payee] = true
		}
		if !commoditySeen[p.Commodity] {
			commodities = append(commodities, p.Commodity)
			commoditySeen[p.Commodity] = true
		}
	}

	return accounts, payees, commodities
}

func sortEditorFileResponse(files []*LedgerFile) {
	sort.Slice(files, func(i, j int) bool {
		return files[i].Name < files[j].Name
	})
}

var errInvalidFileName = errors.New("Invalid file name")

func GetFile(file LedgerFile) (gin.H, error) {
	path := config.GetJournalPath()
	dir := filepath.Dir(path)
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil || filePath == filepath.Clean(dir) {
		return nil, errInvalidFileName
	}
	ledgerFile, err := readLedgerFile(dir, filePath)
	if err != nil {
		return nil, err
	}
	return gin.H{"file": ledgerFile}, nil
}

func DeleteBackups(file LedgerFile) (gin.H, error) {
	path := config.GetJournalPath()
	dir := filepath.Dir(path)
	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil || filePath == filepath.Clean(dir) {
		return nil, errInvalidFileName
	}

	if !config.GetConfig().Readonly {
		versions := utils.Glob(filePath, ".backup.*")
		for _, version := range versions {
			err := os.Remove(version)
			if err != nil {
				return nil, fmt.Errorf("failed to remove backup %s: %w", version, err)
			}
		}
	}

	ledgerFile, err := readLedgerFileWithVersions(dir, filePath)
	if err != nil {
		return nil, err
	}
	return gin.H{"file": ledgerFile}, nil
}

func SaveFile(db *gorm.DB, file LedgerFile) gin.H {
	path := config.GetJournalPath()
	if extension := filepath.Ext(path); extension != "" && filepath.Ext(file.Name) != extension {
		return gin.H{"errors": []ledger.LedgerFileError{}, "saved": false, "message": "File name must end with " + extension}
	}
	errors, _, err := validateFile(file)
	if err != nil || len(errors) > 0 {
		return gin.H{"errors": errors, "saved": false, "message": "Validation failed"}
	}

	dir := filepath.Dir(path)

	filePath, err := utils.BuildSubPath(dir, file.Name)
	if err != nil || filePath == filepath.Clean(dir) {
		log.Warn(err)
		return gin.H{"errors": errors, "saved": false, "message": "Invalid file name"}
	}

	journalFileMu.Lock()
	defer journalFileMu.Unlock()

	err = os.MkdirAll(filepath.Dir(filePath), 0700)
	if err != nil {
		log.Warn(err)
		return gin.H{"errors": errors, "saved": false, "message": "Failed to create directory"}
	}

	fileStat, err := os.Stat(filePath)
	if err != nil && file.Operation != "overwrite" && file.Operation != "create" {
		log.Warn(err)
		return gin.H{"errors": errors, "saved": false, "message": "File does not exist"}
	}

	var perm os.FileMode = 0644
	if err == nil {
		if file.Operation == "create" {
			return gin.H{"errors": errors, "saved": false, "message": "File already exists"}
		}

		perm = fileStat.Mode().Perm()
		existingContent, err := os.ReadFile(filePath)
		if err != nil {
			log.Warn(err)
			return gin.H{"errors": errors, "saved": false, "message": "Failed to read file"}
		}

		if _, err = createBackupSnapshot(filePath, existingContent, perm); err != nil {
			log.Warn(err)
			return gin.H{"errors": errors, "saved": false, "message": "Failed to create backup"}
		}
	}

	err = os.WriteFile(filePath, []byte(file.Content), perm)
	invalidateJournalDirtyCache()
	if err != nil {
		log.Warn(err)
		return gin.H{"errors": errors, "saved": false, "message": "Failed to write file"}
	}

	savedFile, err := readLedgerFileWithVersions(dir, filePath)
	if err != nil {
		log.Warn(err)
		return gin.H{"errors": errors, "saved": true, "message": "Failed to read saved file"}
	}
	return gin.H{"errors": errors, "saved": true, "file": savedFile}
}

func ValidateFile(file LedgerFile) (gin.H, error) {
	errors, output, err := validateFile(file)
	if err != nil {
		return nil, err
	}
	return gin.H{"errors": errors, "output": output}, nil
}

func validateFile(file LedgerFile) ([]ledger.LedgerFileError, string, error) {
	path := config.GetJournalPath()
	if file.Name != "" {
		filePath, err := utils.BuildSubPath(filepath.Dir(path), file.Name)
		if err != nil || filePath == filepath.Clean(filepath.Dir(path)) {
			return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: "Invalid file name"}}, "", os.ErrInvalid
		}
		path = filePath
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	tmpfile, err := os.CreateTemp(filepath.Dir(path), "paisa-tmp-")
	if err != nil {
		return []ledger.LedgerFileError{{LineFrom: 1, LineTo: 1, Message: err.Error()}}, "", err
	}

	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(file.Content)); err != nil {
		return nil, "", fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := tmpfile.Close(); err != nil {
		return nil, "", fmt.Errorf("failed to close temp file: %w", err)
	}

	errs, output, valErr := ledger.Cli().ValidateFile(tmpfile.Name())
	if valErr == nil && len(errs) > 0 && file.Name != "" && config.GetConfig().LedgerCli == "beancount" {
		mainJournal := config.GetJournalPath()
		if mainJournal == "" || filepath.Clean(path) != filepath.Clean(mainJournal) {
			var blocking []ledger.LedgerFileError
			for _, e := range errs {
				if strings.Contains(e.Message, "Invalid reference to unknown account") {
					continue
				}
				blocking = append(blocking, e)
			}
			errs = blocking
		}
	}
	return errs, output, valErr
}

func readLedgerFile(dir string, path string) (*LedgerFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", path, err)
	}

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, fmt.Errorf("failed to compute relative path for %s: %w", path, err)
	}

	return &LedgerFile{
		Name:    name,
		Content: string(content),
	}, nil
}

func readLedgerFileWithVersions(dir string, path string) (*LedgerFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", path, err)
	}

	versions := utils.Glob(path, ".backup.*")
	versionPaths := lo.FilterMap(versions, func(vPath string, _ int) (string, bool) {
		name, err := filepath.Rel(dir, vPath)
		if err != nil {
			log.Warn(fmt.Errorf("failed to compute relative path for %s: %w", vPath, err))
			return "", false
		}
		return name, true
	})
	sort.Sort(sort.Reverse(sort.StringSlice(versionPaths)))

	name, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, fmt.Errorf("failed to compute relative path for %s: %w", path, err)
	}

	return &LedgerFile{
		Name:     name,
		Content:  string(content),
		Versions: versionPaths,
	}, nil
}
