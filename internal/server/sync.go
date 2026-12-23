package server

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/service/worker"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

const minScheduledSyncInterval = time.Minute

func parseSyncInterval(raw string) (time.Duration, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d < minScheduledSyncInterval {
		return 0, false
	}
	return d, true
}

var scheduledSyncMu struct {
	sync.Mutex
	parentCtx context.Context
	registry  *worker.Registry
	cancel    context.CancelFunc
}

// StartScheduledSync runs a background ticker when sync_interval is configured
// in paisa.yaml, submitting deduplicated journal + price sync jobs until ctx
// is cancelled. It can be reloaded live via RestartScheduledSync.
func StartScheduledSync(ctx context.Context, registry *worker.Registry) {
	scheduledSyncMu.Lock()
	if scheduledSyncMu.cancel != nil {
		scheduledSyncMu.cancel()
		scheduledSyncMu.cancel = nil
	}
	scheduledSyncMu.parentCtx = ctx
	scheduledSyncMu.registry = registry
	scheduledSyncMu.Unlock()

	startScheduledSyncLocked(ctx, registry)
}

// RestartScheduledSync cancels any existing scheduled sync ticker and starts
// a new one using the latest config.GetConfig().SyncInterval.
func RestartScheduledSync() {
	scheduledSyncMu.Lock()
	ctx := scheduledSyncMu.parentCtx
	registry := scheduledSyncMu.registry
	if scheduledSyncMu.cancel != nil {
		scheduledSyncMu.cancel()
		scheduledSyncMu.cancel = nil
	}
	scheduledSyncMu.Unlock()

	if ctx != nil && registry != nil {
		startScheduledSyncLocked(ctx, registry)
	}
}

func startScheduledSyncLocked(parentCtx context.Context, registry *worker.Registry) {
	if registry == nil || config.GetConfig().Readonly {
		return
	}
	cfg := config.GetConfig()
	journalInterval, journalOK := parseSyncInterval(cfg.SyncInterval)
	if !journalOK && strings.TrimSpace(cfg.SyncInterval) != "" {
		log.WithField("sync_interval", cfg.SyncInterval).Warn("ignoring invalid or too-short sync_interval (minimum 1m)")
	}
	priceInterval, priceOK := parseSyncInterval(cfg.PriceSyncInterval)
	if !priceOK && strings.TrimSpace(cfg.PriceSyncInterval) != "" {
		log.WithField("price_sync_interval", cfg.PriceSyncInterval).Warn("ignoring invalid or too-short price_sync_interval (minimum 1m)")
	}
	if !journalOK && !priceOK {
		return
	}

	ctx, cancel := context.WithCancel(parentCtx)
	scheduledSyncMu.Lock()
	if scheduledSyncMu.cancel != nil {
		scheduledSyncMu.cancel()
	}
	scheduledSyncMu.cancel = cancel
	scheduledSyncMu.Unlock()

	if journalOK {
		startIntervalTicker(ctx, registry, "journal_sync", journalInterval, SyncRequest{Journal: true})
	}
	if priceOK {
		startIntervalTicker(ctx, registry, "price_sync", priceInterval, SyncRequest{Prices: true})
	}
}

func startIntervalTicker(ctx context.Context, registry *worker.Registry, name string, interval time.Duration, req SyncRequest) {
	log.WithFields(log.Fields{"job": name, "interval": interval.String()}).Info("Scheduled background sync enabled")
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, active := registry.FindActiveByType("sync"); active {
					continue
				}
				if _, err := registry.SubmitRecoverable(ctx, "sync", req, map[string]any{
					"journal":   req.Journal,
					"prices":    req.Prices,
					"scheduled": true,
				}); err != nil {
					log.WithError(err).WithField("job", name).Warn("scheduled sync submission failed")
				}
			}
		}
	}()
}

type SyncRequest struct {
	Journal      bool `json:"journal"`
	Prices       bool `json:"prices"`
	ForcePrices  bool `json:"force_prices"`
	ForceJournal bool `json:"force_journal"`
	Portfolios   bool `json:"portfolios"`
	WarmXIRR     bool `json:"warm_xirr"`
	// ActiveSnapshot hints which snapshot backs the currently-visible screen
	// so sync can refresh only that snapshot eagerly and leave others lazy.
	ActiveSnapshot string `json:"active_snapshot"`
}

// Sync executes the requested sync stages synchronously and returns the
// response payload together with a (possibly empty) slice of per-step
// diagnostic messages that should be surfaced to operators via the job
// Details field.
//
// progressFn, when non-nil, is forwarded to [model.SyncCommodities] so that
// the caller receives incremental "X of Y commodities" updates while the
// price-scraper stage is in progress.  Pass nil when progress reporting is
// not needed (e.g. the one-shot /api/init bootstrap).
func Sync(db *gorm.DB, request SyncRequest, progressFn func(completed, total int)) (gin.H, []string) {
	cache.Clear()
	invalidateJournalDirtyCache()

	var journalResult model.SyncResult
	var details []string

	if request.Journal {
		var err error
		journalResult, err = model.SyncJournal(db, request.ForceJournal)
		if err != nil {
			return gin.H{
				"success":      false,
				"failed_stage": journalResult.FailedStage,
				"message":      journalResult.Message,
			}, details
		}
		_ = metadata.Set(db, model.LastJournalSyncKey, time.Now().Format(time.RFC3339))
	}

	if request.Prices && config.IsFeatureEnabled(config.FeatureModuleMarketData, "prices") {
		commoditiesResult, err := model.SyncCommodities(db, request.ForcePrices, progressFn)
		// Accumulate per-commodity failures into details regardless of whether
		// the overall sync succeeded or failed.
		details = append(details, commoditiesResult.Failures...)
		if err != nil {
			// Some commodities may have been updated before the failure; clear caches and mark snapshots dirty.
			cache.Clear()
			service.WarmCacheSync(db)
			_ = markAllSnapshotsDirty(db)
			return gin.H{
				"success":      false,
				"failed_stage": "commodities",
				"message":      err.Error(),
			}, details
		}
		err = model.SyncCII(db)
		if err != nil {
			cache.Clear()
			service.WarmCacheSync(db)
			_ = markAllSnapshotsDirty(db)
			return gin.H{
				"success":      false,
				"failed_stage": "cii",
				"message":      err.Error(),
			}, details
		}
	}

	if request.Portfolios && config.IsFeatureEnabled(config.FeatureModuleWealth, "portfolio") {
		err := model.SyncPortfolios(db)
		if err != nil {
			cache.Clear()
			service.WarmCacheSync(db)
			_ = markAllSnapshotsDirty(db)
			return gin.H{
				"success":      false,
				"failed_stage": "portfolios",
				"message":      err.Error(),
			}, details
		}
	}

	// Clear any caches that may have been repopulated mid-sync by concurrent
	// requests, then warm the market price and FX-rate in-memory caches
	// synchronously so the subsequent XIRR/snapshot stages and the first API
	// request after sync do not race on lazy initialization.
	cache.Clear()
	service.WarmCacheSync(db)

	// Wrap XIRR calculations in the job flow: pre-compute XIRR for every
	// investment account and store the results in the SQLite computation cache.
	// WarmXIRRCache is conditional because it only makes sense when investment
	// data may have changed (journal or price sync was requested). Any accounts
	// whose XIRR solver did not converge are recorded as Details so operators
	// can investigate without having to inspect server logs.
	//
	// Snapshot refresh policy:
	// 1) mark all snapshot read-models dirty when actual data changes,
	// 2) eagerly refresh only the currently active snapshot (if supplied),
	// 3) let other snapshot-backed endpoints refresh lazily on first access.
	dataChanged := (request.Journal && !journalResult.Skipped) || (request.Prices && config.IsFeatureEnabled(config.FeatureModuleMarketData, "prices"))
	if (dataChanged || request.WarmXIRR) && config.IsFeatureEnabled(config.FeatureModuleWealth, "investments") {
		xirrWarnings := service.WarmXIRRCache(db)
		details = append(details, xirrWarnings...)
	}
	if dataChanged {
		if err := markAllSnapshotsDirty(db); err != nil {
			return gin.H{
				"success":      false,
				"failed_stage": "snapshot_dirty",
				"message":      err.Error(),
			}, details
		}

		active := parseSnapshotKind(request.ActiveSnapshot)
		if active != "" {
			if err := refreshSnapshotByKind(db, active); err != nil {
				return gin.H{
					"success":      false,
					"failed_stage": string(active) + "_snapshot",
					"message":      err.Error(),
				}, details
			}
		}
		if !testing.Testing() {
			go warmRemainingSnapshots(db, active)
		}
	}

	return gin.H{
		"success":       true,
		"posting_count": journalResult.PostingCount,
		"price_count":   journalResult.PriceCount,
	}, details
}
