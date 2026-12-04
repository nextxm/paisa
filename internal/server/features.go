package server

import (
	"context"
	"fmt"
	"net/http"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/service/worker"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// FeatureMiddleware rejects requests with 403 Forbidden when the given
// module/tab feature is disabled in paisa.yaml.
func FeatureMiddleware(module, tab string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !config.IsFeatureEnabled(module, tab) {
			name := module
			if tab != "" {
				name = fmt.Sprintf("%s.%s", module, tab)
			}
			AbortWithError(c, http.StatusForbidden, ErrCodeFeatureDisabled, fmt.Sprintf("feature %q is disabled", name))
			return
		}
		c.Next()
	}
}

// FeatureAnyMiddleware allows the request if at least one of the specified
// [module, tab] pairs is enabled.
func FeatureAnyMiddleware(checks ...[2]string) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, chk := range checks {
			if config.IsFeatureEnabled(chk[0], chk[1]) {
				c.Next()
				return
			}
		}
		AbortWithError(c, http.StatusForbidden, ErrCodeFeatureDisabled, "feature is disabled")
	}
}

// applyNewlyEnabledFeatures marks dirty snapshots and schedules a background sync
// for any precomputations required by features that were just enabled.
func applyNewlyEnabledFeatures(db *gorm.DB, registry *worker.Registry, prev, next config.FeaturesConfig) {
	flags := config.DiffNewlyEnabledFeatures(prev, next)
	if !flags.HasWork() {
		return
	}

	markDirty := func(kind snapshotKind, enabled bool) {
		if !enabled {
			return
		}
		if err := setSnapshotDirty(db, kind, true); err != nil {
			log.WithError(err).WithField("snapshot", kind).Warn("failed to mark snapshot dirty on feature enable")
		}
	}

	markDirty(snapshotKindNetworth, flags.RefreshNetworth)
	markDirty(snapshotKindGain, flags.RefreshGain)
	markDirty(snapshotKindAllocation, flags.RefreshAllocation)
	markDirty(snapshotKindInvestmentIncome, flags.RefreshInvIncome)
	markDirty(snapshotKindProjection, flags.RefreshProjection)
	markDirty(snapshotKindDashboard, flags.RefreshDashboard)

	if (flags.Prices || flags.Portfolios || flags.WarmXIRR) && registry != nil {
		if _, active := registry.FindActiveByType("sync"); !active {
			req := SyncRequest{
				Prices:     flags.Prices,
				Portfolios: flags.Portfolios,
				WarmXIRR:   flags.WarmXIRR,
			}
			if _, err := registry.SubmitRecoverable(context.Background(), "sync", req, map[string]any{
				"prices":     req.Prices,
				"portfolios": req.Portfolios,
				"warm_xirr":  req.WarmXIRR,
				"re_enabled": true,
			}); err != nil {
				log.WithError(err).Warn("failed to submit sync job for newly enabled features")
			}
		}
	}
}
