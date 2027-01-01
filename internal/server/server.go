package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/cache"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/generator"
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/apitoken"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/service/worker"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/ananthakumaran/paisa/web"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func Build(db *gorm.DB, enableCompression bool) *gin.Engine {
	router, _ := buildWithRegistry(db, enableCompression, false)
	return router
}

// BuildDesktop builds the HTTP router for Wails desktop mode and starts
// scheduled sync and background snapshot warm-up.
func BuildDesktop(ctx context.Context, db *gorm.DB) *gin.Engine {
	router, registry := buildWithRegistry(db, false, true)
	StartScheduledSync(ctx, registry)
	StartJournalWatcher(ctx, registry)
	if !config.GetConfig().Readonly {
		go warmRemainingSnapshots(db, "")
	}
	return router
}

func buildWithRegistry(db *gorm.DB, enableCompression bool, isDesktop bool) (*gin.Engine, *worker.Registry) {
	gin.SetMode(gin.ReleaseMode)

	registry := worker.NewRegistry(db)
	registry.RegisterRecoverable("sync", func(_ context.Context, payload json.RawMessage, progress func(int, int)) ([]string, error) {
		var syncRequest SyncRequest
		if err := json.Unmarshal(payload, &syncRequest); err != nil {
			return nil, fmt.Errorf("invalid persisted sync payload: %w", err)
		}
		result, details := Sync(db, syncRequest, progress)
		if success, ok := result["success"].(bool); ok && !success {
			message, _ := result["message"].(string)
			if message == "" {
				message = "sync failed"
			}
			return details, errors.New(message)
		}
		return details, nil
	})
	if err := registry.RecoverInterrupted(context.Background()); err != nil {
		log.WithError(err).Warn("failed to recover interrupted jobs")
	}

	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	if enableCompression {
		router.Use(gzip.Gzip(gzip.DefaultCompression))
	}

	router.Use(Logger(log.StandardLogger()), gin.Recovery(), securityHeadersMiddleware(), perfMetricsMiddleware())

	if !isDesktop {
		router.Use(TokenAuthMiddleware(db))
	}

	// writeGroup applies ReadonlyMiddleware to all mutating endpoints.
	writeGroup := router.Group("", ReadonlyMiddleware())

	router.GET("/robots.txt", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte("User-agent: *\nDisallow: /"))
	})

	router.GET("/_app/*filepath", func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/_app/immutable/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/manifest.webmanifest", func(c *gin.Context) {
		c.Header("Content-Type", "application/manifest+json; charset=utf-8")
		c.FileFromFS("/static/manifest.webmanifest", http.FS(web.Static))
	})

	router.GET("/site.webmanifest", func(c *gin.Context) {
		c.Header("Content-Type", "application/manifest+json; charset=utf-8")
		c.FileFromFS("/static/site.webmanifest", http.FS(web.Static))
	})

	router.GET("/sw.js", func(c *gin.Context) {
		c.Header("Content-Type", "application/javascript; charset=utf-8")
		c.Header("Service-Worker-Allowed", "/")
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.FileFromFS("/static/sw.js", http.FS(web.Static))
	})

	router.GET("/service-worker.js", func(c *gin.Context) {
		c.Header("Content-Type", "application/javascript; charset=utf-8")
		c.Header("Service-Worker-Allowed", "/")
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.FileFromFS("/static/service-worker.js", http.FS(web.Static))
	})

	router.GET("/sw.js.map", func(c *gin.Context) {
		c.FileFromFS("/static/sw.js.map", http.FS(web.Static))
	})

	router.GET("/workbox-:file", func(c *gin.Context) {
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/pwa-:name.png", func(c *gin.Context) {
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/api/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{"success": true})
	})

	router.GET("/api/auth/providers", AuthProvidersHandler())
	router.GET("/api/auth/oidc/login", OIDCLoginHandler())
	router.GET("/api/auth/oidc/callback", OIDCCallbackHandler(db))
	router.POST("/api/auth/login", Login(db))
	router.POST("/api/auth/logout", Logout(db))
	router.GET("/api/auth/verify-token", VerifyApiTokenHandler(db))
	router.GET("/api/auth/tokens", ListApiTokensHandler(db))
	writeGroup.POST("/api/auth/tokens", RequireInteractiveSessionMiddleware(), CreateApiTokenHandler(db))
	writeGroup.DELETE("/api/auth/tokens/:id", RequireInteractiveSessionMiddleware(), DeleteApiTokenHandler(db))

	router.GET("/api/config", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		var now *time.Time
		if utils.IsNowDefined() {
			n := utils.Now()
			now = &n
		}
		lastPriceUpdate, _ := metadata.GetOrDefault(requestDB, model.LastPriceSyncKey, "")
		lastJournalSync, _ := metadata.GetOrDefault(requestDB, model.LastJournalSyncKey, "")

		// Check if journal is dirty (cached; see journal_dirty.go)
		isJournalDirty := isJournalDirty(requestDB)

		accounts := accounting.AllAccounts(requestDB)
		telemetry.writeHeaders(c)
		resp := gin.H{
			"config":            config.GetSanitizedConfig(),
			"accounts":          accounts,
			"commodities":       accounting.AllCommodities(requestDB),
			"now":               now,
			"schema":            config.GetSchema(),
			"last_price_update": lastPriceUpdate,
			"last_journal_sync": lastJournalSync,
			"is_journal_dirty":  isJournalDirty,
			"journal_watcher":   GetJournalWatcherStatus(),
		}
		if closedAccounts, closedDates := collectClosedAccountsWithDates(accounts); len(closedAccounts) > 0 {
			resp["closed_accounts"] = closedAccounts
			if len(closedDates) > 0 {
				resp["closed_account_dates"] = closedDates
			}
		}
		if deprecatedKeys := config.GetDeprecatedConfigKeys(); len(deprecatedKeys) > 0 {
			resp["deprecated_keys"] = deprecatedKeys
		}
		c.JSON(200, resp)
	})

	writeGroup.POST("/api/config", RequireInteractiveSessionMiddleware(), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		prevCfg := config.GetConfig()
		prevFeatures := prevCfg.Features
		prevAccounts := prevCfg.UserAccounts
		err = config.SaveConfig(body)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		if !userAccountsEqual(prevAccounts, config.GetConfig().UserAccounts) {
			invalidateAllSessions(db)
		}
		cache.Clear()
		invalidateJournalDirtyCache()
		markAllSnapshotsDirty(db)
		applyNewlyEnabledFeatures(db, registry, prevFeatures, config.GetConfig().Features)
		RestartScheduledSync()
		RestartJournalWatcher()

		c.JSON(200, gin.H{"success": true})
	})
	writeGroup.POST("/api/config/provider-debug-http", UpdateProviderHTTPDebug())

	writeGroup.POST("/api/init", func(c *gin.Context) {
		generator.Demo(config.GetConfigDir())
		config.LoadConfigFile(config.GetConfigPath())
		// Ignore the result and details; /api/init is a one-shot bootstrap.
		_, _ = Sync(db, SyncRequest{Journal: true, Prices: true, Portfolios: true}, nil)
		c.JSON(200, gin.H{"success": true})
	})

	writeGroup.POST("/api/sync", func(c *gin.Context) {
		var syncRequest SyncRequest
		if !BindJSONOrError(c, &syncRequest) {
			return
		}

		jobID, deduplicated, err := registry.SubmitUniqueRecoverable(context.Background(), "sync", syncRequest, map[string]any{
			"journal":         syncRequest.Journal,
			"prices":          syncRequest.Prices,
			"force_prices":    syncRequest.ForcePrices,
			"active_snapshot": syncRequest.ActiveSnapshot,
			"portfolios":      syncRequest.Portfolios,
		})
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		if deduplicated {
			c.JSON(http.StatusAccepted, gin.H{"job_id": jobID, "deduplicated": true})
			return
		}

		c.JSON(http.StatusAccepted, gin.H{"job_id": jobID})
	})

	writeGroup.POST("/api/jobs/clear", func(c *gin.Context) {
		if err := registry.ClearTerminal(); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	router.GET("/api/jobs/stream", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")

		events, cancel := registry.Subscribe()
		defer cancel()

		for _, job := range registry.List() {
			c.SSEvent("job", job)
		}
		c.Writer.Flush()

		for {
			select {
			case <-c.Request.Context().Done():
				return
			case job, ok := <-events:
				if !ok {
					return
				}
				c.SSEvent("job", job)
				c.Writer.Flush()
			case <-time.After(30 * time.Second):
				c.SSEvent("ping", "ok")
				c.Writer.Flush()
			}
		}
	})
	router.GET("/api/jobs/:id", func(c *gin.Context) {
		job, ok := registry.Get(c.Param("id"))
		if !ok {
			RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "job not found")
			return
		}
		c.JSON(http.StatusOK, job)
	})

	router.GET("/api/dashboard", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		snapshotStart := time.Now()
		if c.Query("as_of_date") == "" {
			if payload, ok := getDashboardSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Dashboard-Source", "snapshot")
				c.Header("X-Paisa-Perf-Dashboard-Snapshot-Ms", strconv.FormatInt(time.Since(snapshotStart).Milliseconds(), 10))
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Dashboard-Source", "live")
		c.Header("X-Paisa-Perf-Dashboard-Snapshot-Ms", strconv.FormatInt(time.Since(snapshotStart).Milliseconds(), 10))
		result, timings := buildDashboardWithTimingsAsOf(requestDB, asOfDate)
		if encoded := encodeDashboardStageTimings(timings); encoded != "" {
			c.Header("X-Paisa-Perf-Dashboard-Stages-Ms", encoded)
		}
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	registerWealthRoutes(router, writeGroup, db)
	registerPlanningRoutes(router, writeGroup, db)
	registerImportRoutes(router, writeGroup, db)

	router.GET("/api/income", FeatureMiddleware("cash_flow", "income"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetIncomeAsOf(requestDB, parseYearsParam(c.Query("years")), parseUntilYearParamWithDefault(c.Query("until_year"), asOfDate.Year()), asOfDate)
		})
	})
	router.GET("/api/income/investment", FeatureMiddleware("wealth", "income"), func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		if c.Request.URL.RawQuery == "" {
			if payload, ok := getInvestmentIncomeSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(200, "application/json; charset=utf-8", payload)
				return
			}
		}

		asOfDate, ok := parseAsOfDateOrYear(c)
		if !ok {
			return
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetInvestmentIncome(requestDB, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})
	router.GET("/api/expense", FeatureMiddleware("cash_flow", "expenses"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		years := c.Query("years")
		untilYear := c.Query("until_year")
		reportCurr := c.Query("report_currency")
		tag := c.Query("tag")
		requestDB, telemetry := beginRequestTelemetry(db)
		if years == "" && untilYear == "" && reportCurr == "" && tag == "" && c.Query("as_of_date") == "" {
			if payload, ok := getExpenseSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetExpenseAsOfWithTag(requestDB, parseYearsParam(years), parseUntilYearParamWithDefault(untilYear, asOfDate.Year()), reportCurr, asOfDate, tag)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})
	router.GET("/api/expense/daily", FeatureMiddleware("cash_flow", "expenses"), func(c *gin.Context) {
		from, to, ok := parseExpenseDailyRange(c)
		if !ok {
			return
		}
		if c.Query("as_of_date") != "" && c.Query("to") == "" {
			asOfDate, okAsOf := parseAsOfDate(c)
			if !okAsOf {
				return
			}
			to = asOfDate
			if from.After(to) {
				from = utils.ToDate(time.Date(to.Year(), time.January, 1, 0, 0, 0, 0, to.Location()))
			}
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDailyExpense(requestDB, from, to, c.Query("group_by") == "category", c.Query("report_currency"))
		})
	})

	router.GET("/api/budget", FeatureMiddleware("cash_flow", "budget"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			if c.Query("as_of_date") != "" {
				return GetBudgetAsOf(requestDB, asOfDate, false)
			}
			return GetBudget(requestDB)
		})
	})
	writeGroup.POST("/api/budget/targets", FeatureMiddleware("cash_flow", "budget"), SaveBudgetTargetsHandler())

	router.GET("/api/cash_flow", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		tag := c.Query("tag")
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			if tag != "" {
				return GetCashFlowAsOfWithTag(requestDB, asOfDate, tag)
			}
			if c.Query("as_of_date") != "" {
				return GetCashFlowAsOf(requestDB, asOfDate)
			}
			return GetCashFlow(requestDB)
		})
	})
	router.GET("/api/tags", func(c *gin.Context) {
		GetTagsHandler(db, c)
	})
	router.GET("/api/income_statement", FeatureMiddleware("cash_flow", "statement"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			if c.Query("as_of_date") != "" {
				return GetIncomeStatementAsOf(requestDB, asOfDate)
			}
			return GetIncomeStatement(requestDB)
		})
	})
	router.GET("/api/report/summary", GetReportSummaryHandler(db))
	router.GET("/api/recurring", FeatureMiddleware("cash_flow", "recurring"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetRecurringTransactionsAsOf(requestDB, asOfDate)
		})
	})
	router.GET("/api/cash_flow/liquidity_forecast", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		days, _ := strconv.Atoi(c.Query("days"))
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetLiquidityForecastAsOf(requestDB, days, asOfDate)
		})
	})
	router.GET("/api/allocation", FeatureMiddleware("wealth", "allocation"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		if c.Query("as_of_date") == "" {
			if payload, ok := getAllocationSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetAllocationAsOf(requestDB, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})
	router.POST("/api/allocation/rebalance", FeatureMiddleware("wealth", "allocation"), RebalanceHandler(db))
	writeGroup.POST("/api/allocation/targets", FeatureMiddleware("wealth", "allocation"), SaveAllocationTargetsHandler(db))
	router.GET("/api/currency-exposure", FeatureMiddleware("wealth", "portfolio"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetCurrencyExposureAsOf(requestDB, asOfDate)
		})
	})
	router.GET("/api/portfolio_allocation", FeatureMiddleware("wealth", "portfolio"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetPortfolioAllocationAsOf(requestDB, asOfDate)
		})
	})
	router.GET("/api/ledger", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetLedger(requestDB)
		})
	})
	router.GET("/api/sankey", FeatureMiddleware("cash_flow", "sankey"), func(c *gin.Context) {
		GetSankeyHandler(db, c)
	})
	writeGroup.POST("/api/price/delete", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		c.JSON(200, ClearPriceCache(db))
	})
	router.GET("/api/price", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		GetPricesHandler(db, c)
	})
	router.GET("/api/price/filters", FeatureAnyMiddleware([2]string{"market_data", "prices"}, [2]string{"market_data", "fx"}), func(c *gin.Context) {
		GetPriceFilters(db, c)
	})
	router.GET("/api/price/currencies", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		GetPriceCurrencies(db, c)
	})
	router.GET("/api/price/export", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		ExportPricesHandler(db, c)
	})
	router.GET("/api/price/providers", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		c.JSON(200, GetPriceProviders(db))
	})
	router.GET("/api/price/health", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		GetPriceHealthHandler(db, c)
	})
	router.GET("/api/price/securities", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		GetSecuritiesOverviewHandler(db, c)
	})
	router.GET("/api/fx-rates", FeatureMiddleware("market_data", "fx"), func(c *gin.Context) {
		GetFXRatesHandler(db, c)
	})

	writeGroup.POST("/api/price/providers/delete/:provider", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		provider := c.Param("provider")
		c.JSON(200, ClearPriceProviderCache(db, provider))
	})

	router.POST("/api/price/autocomplete", FeatureMiddleware("market_data", "prices"), func(c *gin.Context) {
		var autoCompleteRequest AutoCompleteRequest
		if !BindJSONOrError(c, &autoCompleteRequest) {
			return
		}

		c.JSON(200, GetPriceAutoCompletions(db, autoCompleteRequest))
	})

	router.GET("/api/transaction/balanced", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetBalancedPostings(requestDB)
		})
	})
	router.GET("/api/transaction", func(c *gin.Context) {
		GetTransactionsHandler(resolveCollectionDB(c, db), c)
	})
	router.GET("/api/transaction/raw", GetRawTransactionHandler())
	writeGroup.POST("/api/transaction/patch", FeatureMiddleware("transactions_tools", "patching"), PatchTransactionHandler(db))
	writeGroup.POST("/api/transaction/bulk-triage", FeatureMiddleware("transactions_tools", "bulk_triage"), BulkTriageHandler())
	router.POST("/api/parser/parse", FeatureMiddleware("global_ui", "quick_add"), ParseTransactionHandler(db))
	writeGroup.POST("/api/parser/create-transaction", FeatureMiddleware("global_ui", "quick_add"), CreateParsedTransactionHandler(db))
	writeGroup.POST("/api/transaction/add", FeatureMiddleware("global_ui", "quick_add"), AddTransactionHandler(db))
	router.GET("/api/account/closed", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		closed, closedDates := collectClosedAccountsWithDates(accounting.AllAccounts(requestDB))
		if closed == nil {
			closed = []string{}
		}
		telemetry.writeHeaders(c)
		resp := gin.H{"closed_accounts": closed}
		if len(closedDates) > 0 {
			resp["closed_account_dates"] = closedDates
		}
		c.JSON(http.StatusOK, resp)
	})
	writeGroup.POST("/api/account/reconcile", FeatureMiddleware("transactions_tools", "reconcile"), ReconcileAccountHandler())
	writeGroup.POST("/api/account/lifecycle", FeatureMiddleware("transactions_tools", "lifecycle"), AccountLifecycleHandler())
	router.GET("/api/diagnosis", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDiagnosis(requestDB)
		})
	})
	router.GET("/api/diagnosis/duplicates", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDuplicatesAndOutliers(requestDB)
		})
	})
	writeGroup.POST("/api/diagnosis/duplicates/suppress", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		var req SuppressRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := SuppressDuplicate(db, req); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, gin.H{"success": true})
	})
	router.GET("/api/doctor/findings", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		if payload, ok := getDoctorSnapshotPayload(requestDB); ok {
			c.Header("X-Paisa-Perf-Report-Source", "snapshot")
			telemetry.writeHeaders(c)
			c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
			return
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetUnifiedFindings(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})
	router.GET("/api/system/setup_check", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetSetupCheck(requestDB)
		})
	})
	router.GET("/api/alerts", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		if c.Query("as_of_date") == "" {
			if payload, ok := getAlertsSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetAlertsAsOf(requestDB, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})
	router.GET("/api/alerts/state", HandleGetAlertStates(db))
	writeGroup.POST("/api/alerts/state", HandleUpdateAlertStates(db))
	router.GET("/api/system/metrics", func(c *gin.Context) {
		c.JSON(http.StatusOK, globalPerfMetrics.snapshot())
	})
	writeGroup.POST("/api/system/metrics/reset", func(c *gin.Context) {
		globalPerfMetrics.reset()
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	router.GET("/api/doctor/dismissed", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDismissedFindings(requestDB)
		})
	})
	writeGroup.POST("/api/doctor/dismiss", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		var req DismissRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := DismissFinding(db, req); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		_ = setSnapshotDirty(db, snapshotKindAlerts, true)
		_ = setSnapshotDirty(db, snapshotKindDoctor, true)
		c.JSON(200, gin.H{"success": true})
	})
	writeGroup.POST("/api/doctor/undismiss", FeatureMiddleware("ledger", "health"), func(c *gin.Context) {
		var req UndismissRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := UndismissFinding(db, req); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		_ = setSnapshotDirty(db, snapshotKindAlerts, true)
		_ = setSnapshotDirty(db, snapshotKindDoctor, true)
		c.JSON(200, gin.H{"success": true})
	})

	router.GET("/api/backup/export", FeatureMiddleware("global_ui", "backup"), HandleExportBackup)
	router.GET("/api/backup/preview", FeatureMiddleware("global_ui", "backup"), HandlePreviewBackup)

	router.GET("/api/logs", FeatureMiddleware("global_ui", "logs"), func(c *gin.Context) {
		c.JSON(200, GetLogs())
	})

	router.GET("/api/account/tree", GetAccountTreeHandler(db))

	router.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			RespondError(c, http.StatusNotFound, "NOT_FOUND", "API endpoint not found")
			return
		}
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(web.Index))
	})

	return router, registry
}

func Listen(db *gorm.DB, host string, port int) {
	router, registry := buildWithRegistry(db, true, false)
	address := net.JoinHostPort(host, strconv.Itoa(port))

	switch host {
	case "", "0.0.0.0", "::":
		log.Infof("Listening on all interfaces (%s)", address)
	default:
		log.Infof("Listening on http://%s", address)
	}

	srv := &http.Server{
		Addr:              address,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	StartScheduledSync(ctx, registry)
	StartJournalWatcher(ctx, registry)
	if !config.GetConfig().Readonly {
		go warmRemainingSnapshots(db, "")
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.WithError(err).Warn("Server forced to shutdown")
		}
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Next()
	}
}

const (
	ctxAuthMethodKey   = "paisa_auth_method"
	authMethodSession  = "session"
	authMethodApiToken = "api_token"
	authMethodLegacy   = "legacy"
)

// RequireInteractiveSessionMiddleware blocks bearer API tokens from accessing
// sensitive administrative routes (config mutation, API token management) when
// authentication is enabled.
func RequireInteractiveSessionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !config.IsAuthEnabled() {
			c.Next()
			return
		}
		if c.GetString(ctxAuthMethodKey) == authMethodApiToken {
			AbortWithError(c, http.StatusForbidden, ErrCodeForbidden, "API tokens cannot perform this action; use an interactive session")
			return
		}
		c.Next()
	}
}

func TokenAuthMiddleware(db *gorm.DB) gin.HandlerFunc {
	rateLimiter := newAuthRateLimiter()

	return func(c *gin.Context) {
		userAccounts := config.GetConfig().UserAccounts
		authEnabled := config.IsAuthEnabled()
		path := c.Request.URL.Path
		isProtected := strings.HasPrefix(path, "/api/")
		if !isProtected {
			c.Next()
			return
		}

		// Public / self-validating auth endpoints.
		if path == "/api/auth/login" ||
			path == "/api/auth/logout" ||
			path == "/api/auth/verify-token" ||
			path == "/api/auth/providers" ||
			path == "/api/auth/oidc/login" ||
			path == "/api/auth/oidc/callback" {
			c.Next()
			return
		}

		authHeader := extractApiToken(c)
		if !authEnabled {
			if authHeader != "" {
				_, _ = apitoken.Verify(db, authHeader)
			}
			c.Next()
			return
		}

		if authHeader == "" {
			if cookieToken, err := c.Cookie(sessionCookieName); err == nil {
				authHeader = cookieToken
			}
		}

		// Validate credentials BEFORE charging the auth rate limiter so valid
		// authenticated requests are never blocked by prior unauthenticated calls.
		if authHeader != "" {
			if !strings.Contains(authHeader, ":") {
				if isValidSessionToken(db, authHeader) {
					c.Set(ctxAuthMethodKey, authMethodSession)
					c.Next()
					return
				}
				if _, ok := apitoken.Verify(db, authHeader); ok {
					c.Set(ctxAuthMethodKey, authMethodApiToken)
					c.Next()
					return
				}
			} else if config.GetConfig().AllowLegacyAuth {
				tokens := strings.SplitN(authHeader, ":", 2)
				for _, userAccount := range userAccounts {
					if subtle.ConstantTimeCompare([]byte(userAccount.Username), []byte(tokens[0])) == 1 &&
						verifyPassword(userAccount.Password, tokens[1]) {
						c.Set(ctxAuthMethodKey, authMethodLegacy)
						c.Next()
						return
					}
				}
			}
		}

		rateKey := "auth:" + c.ClientIP()
		reached, _, _ := rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
		if reached {
			AbortWithError(c, http.StatusTooManyRequests, ErrCodeTooManyRequests, "Too many requests")
			return
		}

		if authHeader == "" {
			AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Missing credentials")
			return
		}

		AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid username or password")

	}
}
