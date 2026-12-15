package binary

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	log "github.com/sirupsen/logrus"
)

var DEFAULT_PATH = []string{
	"/bin",
	"/usr/bin",
	"/usr/local/bin",
	"/sbin",
	"/usr/sbin",
	"/opt/homebrew/bin",
}

var binaryMu sync.Mutex
var cachedLedgerBinaryPath string
var cachedBeancountBinaryPaths = map[string]string{}

func LookPath(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		// macOS doesn't set $PATH correctly for GUI apps
		if runtime.GOOS == "darwin" {
			for _, p := range DEFAULT_PATH {
				path = filepath.Join(p, name)
				_, err := os.Stat(path)
				if err == nil {
					return path, nil
				}
			}
		}

		return "", err
	}

	return path, nil
}

func BeancountBinaryPath(name string) (string, error) {
	binaryMu.Lock()
	defer binaryMu.Unlock()

	if path, ok := cachedBeancountBinaryPaths[name]; ok {
		return path, nil
	}

	path, err := LookPath(name)
	if err == nil {
		cachedBeancountBinaryPaths[name] = path
		return path, nil
	}

	var embeddedBinary []byte
	switch name {
	case "bean-check":
		embeddedBinary = beancheckBinary
	case "bean-report":
		embeddedBinary = beanreportBinary
	case "bean-query":
		embeddedBinary = beanqueryBinary
	default:
		return "", fmt.Errorf("unknown beancount binary: %s", name)
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		log.Error(err)
		return "", err
	}

	binDir := filepath.Join(cacheDir, "paisa")
	binaryPath := name
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}

	path = filepath.Join(binDir, binaryPath)
	err = stage(path, embeddedBinary, 0750)
	if err != nil {
		log.Error(err)
		return "", err
	}

	cachedBeancountBinaryPaths[name] = path
	return path, nil
}

func LedgerBinaryPath() (string, error) {
	binaryMu.Lock()
	defer binaryMu.Unlock()

	if cachedLedgerBinaryPath != "" {
		return cachedLedgerBinaryPath, nil
	}

	path, err := LookPath("ledger")
	if err == nil {
		cachedLedgerBinaryPath = path
		return path, nil
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		log.Error(err)
		return "", err
	}

	binDir := filepath.Join(cacheDir, "paisa")
	binaryPath := "ledger"
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}

	path = filepath.Join(binDir, binaryPath)
	err = stage(path, ledgerBinary, 0750)
	if err != nil {
		log.Error(err)
		return "", err
	}

	cachedLedgerBinaryPath = path
	return path, nil
}

//go:embed ledger
var ledgerBinary []byte

//go:embed bean-check
var beancheckBinary []byte

//go:embed bean-report
var beanreportBinary []byte

//go:embed bean-query
var beanqueryBinary []byte

// EmbeddedBinaryNeedsUpdate returns true if the provided embedded binary file should
// be updated. This determination is based on the modification times and file sizes of both
// the provided executable and the embedded executable. It is expected that the embedded binary
// modification times should match the main `paisa` executable.
func embeddedBinaryNeedsUpdate(exinfo os.FileInfo, embeddedBinaryPath string, size int64) bool {
	if pathinfo, err := os.Stat(embeddedBinaryPath); err == nil {
		return !exinfo.ModTime().Equal(pathinfo.ModTime()) || pathinfo.Size() != size
	}

	// If the stat fails, the file is either missing or permissions are missing
	// to read this -- let above know that an update should be attempted.

	return true
}

// Stage ...
func stage(p string, binData []byte, filemode os.FileMode) error {
	log.Debugf("Staging '%s'", p)

	err := os.MkdirAll(filepath.Dir(p), filemode)
	if err != nil {
		return fmt.Errorf("failed to create dir '%s': %w", filepath.Dir(p), err)
	}

	selfexe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to determine current executable: %w", err)
	}

	exinfo, err := os.Stat(selfexe)
	if err != nil {
		return fmt.Errorf("unable to stat '%s': %w", selfexe, err)
	}

	if !embeddedBinaryNeedsUpdate(exinfo, p, int64(len(binData))) {
		log.Debug("Re-use existing file:", p)
		return nil
	}

	infile, err := os.Open(selfexe)
	if err != nil {
		return fmt.Errorf("unable to open executable '%s': %w", selfexe, err)
	}
	defer infile.Close()

	log.Debugf("Writing static file: '%s'", p)

	_ = os.Chmod(p, 0755)
	_ = os.Remove(p)
	err = os.WriteFile(p, binData, 0755)
	if err != nil {
		return fmt.Errorf("unable to copy to '%s': %w", p, err)
	}

	// In order to properly determine if an update of an embedded binary file is needed,
	// the staged embedded binary needs to have the same modification time as the `paisa`
	// executable.
	if err := os.Chtimes(p, exinfo.ModTime(), exinfo.ModTime()); err != nil {
		return fmt.Errorf("failed to set file modification times of '%s': %w", p, err)
	}
	return nil
}
