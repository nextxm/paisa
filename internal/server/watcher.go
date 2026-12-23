package server

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/service/worker"
	"github.com/fsnotify/fsnotify"
	log "github.com/sirupsen/logrus"
)

const defaultJournalWatchDebounce = 1500 * time.Millisecond

// JournalWatcherStatus describes the runtime state of the fsnotify journal watcher.
type JournalWatcherStatus struct {
	Enabled     bool     `json:"enabled"`
	Active      bool     `json:"active"`
	LastError   string   `json:"last_error,omitempty"`
	WatchedDirs []string `json:"watched_dirs,omitempty"`
}

var journalWatcherState struct {
	sync.Mutex
	parentCtx context.Context
	registry  *worker.Registry
	cancel    context.CancelFunc
	status    JournalWatcherStatus
}

// GetJournalWatcherStatus returns a snapshot of the current watcher state.
func GetJournalWatcherStatus() JournalWatcherStatus {
	journalWatcherState.Lock()
	defer journalWatcherState.Unlock()
	status := journalWatcherState.status
	if len(status.WatchedDirs) > 0 {
		dirs := make([]string, len(status.WatchedDirs))
		copy(dirs, status.WatchedDirs)
		status.WatchedDirs = dirs
	}
	return status
}

// StartJournalWatcher watches journal_path (and resolved include directories)
// and submits debounced journal sync jobs when files change on disk.
func StartJournalWatcher(ctx context.Context, registry *worker.Registry) {
	journalWatcherState.Lock()
	if journalWatcherState.cancel != nil {
		journalWatcherState.cancel()
		journalWatcherState.cancel = nil
	}
	journalWatcherState.parentCtx = ctx
	journalWatcherState.registry = registry
	journalWatcherState.Unlock()

	startJournalWatcherLocked(ctx, registry)
}

// RestartJournalWatcher stops any running watcher and restarts it with the
// latest config.GetConfig() settings (e.g. after POST /api/config).
func RestartJournalWatcher() {
	journalWatcherState.Lock()
	ctx := journalWatcherState.parentCtx
	registry := journalWatcherState.registry
	if journalWatcherState.cancel != nil {
		journalWatcherState.cancel()
		journalWatcherState.cancel = nil
	}
	journalWatcherState.Unlock()

	if ctx != nil && registry != nil {
		startJournalWatcherLocked(ctx, registry)
	}
}

func startJournalWatcherLocked(parentCtx context.Context, registry *worker.Registry) {
	cfg := config.GetConfig()
	enabled := !cfg.Readonly && cfg.IsAutoSyncOnChangeEnabled()
	if registry == nil || !enabled {
		journalWatcherState.Lock()
		journalWatcherState.status = JournalWatcherStatus{Enabled: enabled, Active: false}
		journalWatcherState.Unlock()
		return
	}

	journalPath := config.GetJournalPath()
	if strings.TrimSpace(journalPath) == "" {
		journalWatcherState.Lock()
		journalWatcherState.status = JournalWatcherStatus{Enabled: true, Active: false}
		journalWatcherState.Unlock()
		return
	}

	dirs := resolveJournalWatchDirs(journalPath)
	if len(dirs) == 0 {
		journalWatcherState.Lock()
		journalWatcherState.status = JournalWatcherStatus{
			Enabled:   true,
			Active:    false,
			LastError: "no existing journal directory to watch",
		}
		journalWatcherState.Unlock()
		return
	}

	ctx, cancel := context.WithCancel(parentCtx)
	w, err := newJournalWatcher(ctx, dirs, defaultJournalWatchDebounce, func() {
		invalidateJournalDirtyCache()
		if _, active := registry.FindActiveByType("sync"); active {
			return
		}
		if _, submitErr := registry.SubmitRecoverable(ctx, "sync", SyncRequest{Journal: true}, map[string]any{
			"journal": true,
			"watched": true,
		}); submitErr != nil {
			log.WithError(submitErr).Warn("auto-sync watcher submission failed")
		}
	})
	if err != nil {
		cancel()
		log.WithError(err).Warn("journal file watcher unavailable; falling back to manual/scheduled sync")
		journalWatcherState.Lock()
		journalWatcherState.status = JournalWatcherStatus{
			Enabled:   true,
			Active:    false,
			LastError: err.Error(),
		}
		journalWatcherState.Unlock()
		return
	}

	journalWatcherState.Lock()
	if journalWatcherState.cancel != nil {
		journalWatcherState.cancel()
	}
	journalWatcherState.cancel = cancel
	journalWatcherState.status = JournalWatcherStatus{
		Enabled:     true,
		Active:      true,
		WatchedDirs: w.watchedDirs,
	}
	journalWatcherState.Unlock()

	log.WithField("dirs", w.watchedDirs).Info("Journal file watcher enabled")
}

func resolveJournalWatchDirs(journalPath string) []string {
	files, err := ledger.Cli().Files(journalPath)
	if err != nil || len(files) == 0 {
		files = []string{journalPath}
	}
	seen := make(map[string]struct{})
	dirs := make([]string, 0, len(files))
	addDir := func(p string) {
		dir := filepath.Clean(filepath.Dir(p))
		if dir == "" || dir == "." {
			dir = "."
		}
		if _, exists := seen[dir]; exists {
			return
		}
		info, statErr := os.Stat(dir)
		if statErr != nil || !info.IsDir() {
			return
		}
		seen[dir] = struct{}{}
		dirs = append(dirs, dir)
	}
	addDir(journalPath)
	for _, f := range files {
		addDir(f)
	}
	sort.Strings(dirs)
	return dirs
}

func shouldIgnoreWatchEvent(path string) bool {
	base := filepath.Base(path)
	if base == "" || base == "." {
		return true
	}
	lower := strings.ToLower(base)
	if strings.Contains(lower, ".backup.") {
		return true
	}
	if lower == ".ds_store" || lower == "thumbs.db" {
		return true
	}
	if strings.HasPrefix(base, ".#") || strings.HasPrefix(base, "#") {
		return true
	}
	for _, suffix := range []string{".swp", ".swo", ".swx", ".tmp", ".part", ".bak", "~"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

type journalWatcher struct {
	watcher     *fsnotify.Watcher
	watchedDirs []string
}

func newJournalWatcher(ctx context.Context, dirs []string, debounce time.Duration, onTrigger func()) (*journalWatcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	watched := make([]string, 0, len(dirs))
	var firstErr error
	for _, dir := range dirs {
		if addErr := fw.Add(dir); addErr != nil {
			if firstErr == nil {
				firstErr = addErr
			}
			log.WithError(addErr).WithField("dir", dir).Warn("failed to watch journal directory")
			continue
		}
		watched = append(watched, dir)
	}
	if len(watched) == 0 {
		_ = fw.Close()
		if firstErr == nil {
			firstErr = os.ErrNotExist
		}
		return nil, firstErr
	}

	if debounce <= 0 {
		debounce = defaultJournalWatchDebounce
	}

	go func() {
		defer fw.Close()
		var (
			mu    sync.Mutex
			timer *time.Timer
		)
		stopTimer := func() {
			mu.Lock()
			if timer != nil {
				timer.Stop()
				timer = nil
			}
			mu.Unlock()
		}
		schedule := func() {
			mu.Lock()
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(debounce, func() {
				select {
				case <-ctx.Done():
					return
				default:
					if onTrigger != nil {
						onTrigger()
					}
				}
			})
			mu.Unlock()
		}
		defer stopTimer()

		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-fw.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
					continue
				}
				if shouldIgnoreWatchEvent(ev.Name) {
					continue
				}
				schedule()
			case watchErr, ok := <-fw.Errors:
				if !ok {
					return
				}
				log.WithError(watchErr).Warn("journal file watcher error")
			}
		}
	}()

	return &journalWatcher{watcher: fw, watchedDirs: watched}, nil
}
