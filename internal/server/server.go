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
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/gen/paisa/v1/paisav1connect"
	"github.com/ananthakumaran/paisa/internal/generator"
	"github.com/ananthakumaran/paisa/internal/model"
	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/ananthakumaran/paisa/internal/model/template"
	"github.com/ananthakumaran/paisa/internal/prediction"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/server/goal"
	"github.com/ananthakumaran/paisa/internal/server/liabilities"
	"github.com/ananthakumaran/paisa/internal/service/worker"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/ananthakumaran/paisa/web"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store/memstore"
	"gorm.io/gorm"
)

func Build(db *gorm.DB, enableCompression bool) *gin.Engine {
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
	if enableCompression {
		router.Use(gzip.Gzip(gzip.DefaultCompression))
	}

	router.Use(Logger(log.StandardLogger()), gin.Recovery())

	router.Use(TokenAuthMiddleware(db))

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

	router.GET("/v1/_app/*filepath", func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/v1/_app/immutable/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/v1/manifest.webmanifest", func(c *gin.Context) {
		c.FileFromFS("/static/v1/manifest.webmanifest", http.FS(web.Static))
	})

	router.GET("/v1/site.webmanifest", func(c *gin.Context) {
		c.FileFromFS("/static/v1/site.webmanifest", http.FS(web.Static))
	})

	router.GET("/v1/sw.js", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.FileFromFS("/static/v1/sw.js", http.FS(web.Static))
	})

	router.GET("/v1/sw.js.map", func(c *gin.Context) {
		c.FileFromFS("/static/v1/sw.js.map", http.FS(web.Static))
	})

	router.GET("/v1/workbox-:file", func(c *gin.Context) {
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/v1/pwa-:name.png", func(c *gin.Context) {
		c.FileFromFS("/static"+c.Request.URL.Path, http.FS(web.Static))
	})

	router.GET("/manifest.webmanifest", func(c *gin.Context) {
		c.FileFromFS("/static/manifest.webmanifest", http.FS(web.Static))
	})

	router.GET("/site.webmanifest", func(c *gin.Context) {
		c.FileFromFS("/static/site.webmanifest", http.FS(web.Static))
	})

	router.GET("/sw.js", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		c.FileFromFS("/static/sw.js", http.FS(web.Static))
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

	router.POST("/api/auth/login", Login(db))
	router.POST("/api/auth/logout", Logout(db))

	router.GET("/api/config", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		var now *time.Time
		if utils.IsNowDefined() {
			n := utils.Now()
			now = &n
		}
		lastPriceUpdate, _ := metadata.GetOrDefault(requestDB, model.LastPriceSyncKey, "")

		// Check if journal is dirty (cached; see journal_dirty.go)
		isJournalDirty := isJournalDirty(requestDB)

		telemetry.writeHeaders(c)
		resp := gin.H{
			"config":            config.GetConfig(),
			"accounts":          accounting.AllAccounts(requestDB),
			"commodities":       accounting.AllCommodities(requestDB),
			"now":               now,
			"schema":            config.GetSchema(),
			"last_price_update": lastPriceUpdate,
			"is_journal_dirty":  isJournalDirty,
		}
		if deprecatedKeys := config.GetDeprecatedConfigKeys(); len(deprecatedKeys) > 0 {
			resp["deprecated_keys"] = deprecatedKeys
		}
		c.JSON(200, resp)
	})

	writeGroup.POST("/api/config", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}

		err = config.SaveConfig(body)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		invalidateJournalDirtyCache()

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

		if existing, ok := registry.FindActiveByType("sync"); ok {
			c.JSON(http.StatusAccepted, gin.H{"job_id": existing.ID, "deduplicated": true})
			return
		}

		jobID, err := registry.SubmitRecoverable(context.Background(), "sync", syncRequest, map[string]any{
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

		for _, job := range registry.List() {
			c.SSEvent("job", job)
		}
		c.Writer.Flush()

		events, cancel := registry.Subscribe()
		defer cancel()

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
		requestDB, telemetry := beginRequestTelemetry(db)
		snapshotStart := time.Now()
		if payload, ok := getDashboardSnapshotPayload(requestDB); ok {
			c.Header("X-Paisa-Perf-Dashboard-Source", "snapshot")
			c.Header("X-Paisa-Perf-Dashboard-Snapshot-Ms", strconv.FormatInt(time.Since(snapshotStart).Milliseconds(), 10))
			telemetry.writeHeaders(c)
			c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
			return
		}
		c.Header("X-Paisa-Perf-Dashboard-Source", "live")
		c.Header("X-Paisa-Perf-Dashboard-Snapshot-Ms", strconv.FormatInt(time.Since(snapshotStart).Milliseconds(), 10))
		result, timings := buildDashboardWithTimings(requestDB)
		if encoded := encodeDashboardStageTimings(timings); encoded != "" {
			c.Header("X-Paisa-Perf-Dashboard-Stages-Ms", encoded)
		}
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/networth", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		reportCurrency := c.Query("report_currency")
		if reportCurrency == "" {
			if payload, ok := getNetworthSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetNetworth(requestDB, reportCurrency)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})
	router.GET("/api/networth/projection", func(c *gin.Context) {
		req, ok := parseNetworthProjectionRequest(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetNetworthProjection(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/projection/dna", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetFinancialDNA(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/simulate", func(c *gin.Context) {
		var req SimulateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			// If no body or invalid JSON, use defaults
			req = SimulateRequest{}
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionSimulate(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/projection/goals", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionGoals(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/whatif", func(c *gin.Context) {
		var req WhatIfRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			req = WhatIfRequest{}
		}
		if len(req.Scenarios) > 5 {
			req.Scenarios = req.Scenarios[:5]
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionWhatIf(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/drawdown", func(c *gin.Context) {
		var req DrawdownRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			req = DrawdownRequest{}
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionDrawdown(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/assets/balance", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return assets.GetBalanceByModeAsOf(requestDB, c.Query("report_currency"), c.Query("flat") == "true", asOfDate)
		})
	})

	router.GET("/api/investment", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetInvestment(requestDB, c.Query("report_currency"))
		})
	})
	router.GET("/api/gain", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		if payload, ok := getGainSnapshotPayload(requestDB); ok {
			c.Header("X-Paisa-Perf-Report-Source", "snapshot")
			telemetry.writeHeaders(c)
			c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
			return
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetGain(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})
	router.GET("/api/gain/:account", func(c *gin.Context) {
		account := c.Param("account")
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetAccountGain(requestDB, account, asOfDate)
		})
	})
	router.GET("/api/account/:account/balance", func(c *gin.Context) {
		account := c.Param("account")
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return assets.GetAccountBalanceAsOf(requestDB, account, c.Query("report_currency"), asOfDate)
		})
	})
	router.GET("/api/income", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetIncome(requestDB, parseYearsParam(c.Query("years")), parseUntilYearParam(c.Query("until_year")))
		})
	})
	router.GET("/api/income/investment", func(c *gin.Context) {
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
	router.GET("/api/expense", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetExpense(requestDB, parseYearsParam(c.Query("years")), parseUntilYearParam(c.Query("until_year")), c.Query("report_currency"))
		})
	})
	router.GET("/api/expense/daily", func(c *gin.Context) {
		from, to, ok := parseExpenseDailyRange(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDailyExpense(requestDB, from, to, c.Query("group_by") == "category")
		})
	})

	router.GET("/api/budget", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetBudget(requestDB)
		})
	})

	router.GET("/api/cash_flow", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetCashFlow(requestDB)
		})
	})
	router.GET("/api/income_statement", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetIncomeStatement(requestDB)
		})
	})
	router.GET("/api/recurring", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetRecurringTransactions(requestDB)
		})
	})
	router.GET("/api/allocation", func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		if payload, ok := getAllocationSnapshotPayload(requestDB); ok {
			c.Header("X-Paisa-Perf-Report-Source", "snapshot")
			telemetry.writeHeaders(c)
			c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
			return
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetAllocation(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})
	router.POST("/api/allocation/rebalance", RebalanceHandler(db))
	writeGroup.POST("/api/allocation/targets", SaveAllocationTargetsHandler(db))
	router.GET("/api/currency-exposure", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetCurrencyExposure(requestDB)
		})
	})
	router.GET("/api/portfolio_allocation", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetPortfolioAllocation(requestDB)
		})
	})
	router.GET("/api/ledger", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetLedger(requestDB)
		})
	})
	router.GET("/api/sankey", func(c *gin.Context) {
		GetSankeyHandler(db, c)
	})
	writeGroup.POST("/api/price/delete", func(c *gin.Context) {
		c.JSON(200, ClearPriceCache(db))
	})
	router.GET("/api/price", func(c *gin.Context) {
		GetPricesHandler(db, c)
	})
	router.GET("/api/price/filters", func(c *gin.Context) {
		GetPriceFilters(db, c)
	})
	router.GET("/api/price/currencies", func(c *gin.Context) {
		GetPriceCurrencies(db, c)
	})
	router.GET("/api/price/export", func(c *gin.Context) {
		ExportPricesHandler(db, c)
	})
	router.GET("/api/price/providers", func(c *gin.Context) {
		c.JSON(200, GetPriceProviders(db))
	})
	router.GET("/api/fx-rates", func(c *gin.Context) {
		GetFXRatesHandler(db, c)
	})

	writeGroup.POST("/api/price/providers/delete/:provider", func(c *gin.Context) {
		provider := c.Param("provider")
		c.JSON(200, ClearPriceProviderCache(db, provider))
	})

	router.POST("/api/price/autocomplete", func(c *gin.Context) {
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
		GetTransactionsHandler(db, c)
	})
	router.GET("/api/transaction/raw", GetRawTransactionHandler())
	writeGroup.POST("/api/transaction/patch", PatchTransactionHandler(db))
	router.POST("/api/parser/parse", ParseTransactionHandler(db))
	writeGroup.POST("/api/parser/create-transaction", CreateParsedTransactionHandler(db))
	writeGroup.POST("/api/transaction/add", AddTransactionHandler(db))
	router.GET("/api/harvest", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetHarvest(requestDB)
		})
	})

	router.GET("/api/capital_gains", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetCapitalGains(requestDB)
		})
	})

	router.GET("/api/schedule_al", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetScheduleAL(requestDB)
		})
	})
	router.GET("/api/diagnosis", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDiagnosis(requestDB)
		})
	})
	router.GET("/api/diagnosis/duplicates", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDuplicatesAndOutliers(requestDB)
		})
	})
	writeGroup.POST("/api/diagnosis/duplicates/suppress", func(c *gin.Context) {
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
	router.GET("/api/doctor/findings", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetUnifiedFindings(requestDB)
		})
	})
	router.GET("/api/doctor/dismissed", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDismissedFindings(requestDB)
		})
	})
	writeGroup.POST("/api/doctor/dismiss", func(c *gin.Context) {
		var req DismissRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := DismissFinding(db, req); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, gin.H{"success": true})
	})
	writeGroup.POST("/api/doctor/undismiss", func(c *gin.Context) {
		var req UndismissRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		if err := UndismissFinding(db, req); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, gin.H{"success": true})
	})

	router.GET("/api/backup/export", HandleExportBackup)

	router.GET("/api/liabilities/interest", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return liabilities.GetInterest(requestDB)
		})
	})

	router.GET("/api/liabilities/balance", func(c *gin.Context) {
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return liabilities.GetBalance(requestDB)
		})
	})

	router.GET("/api/liabilities/repayment", func(c *gin.Context) {
		c.JSON(200, liabilities.GetRepayment(db))
	})

	router.GET("/api/logs", func(c *gin.Context) {
		c.JSON(200, GetLogs())
	})

	router.GET("/api/editor/files", func(c *gin.Context) {
		c.JSON(200, GetFiles(db))
	})

	router.POST("/api/editor/file", func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		result, err := GetFile(ledgerFile)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, result)
	})

	router.POST("/api/editor/file/delete_backups", func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		result, err := DeleteBackups(ledgerFile)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, result)
	})

	router.POST("/api/editor/validate", func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		result, err := ValidateFile(ledgerFile)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, result)
	})

	writeGroup.POST("/api/editor/save", func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		c.JSON(200, SaveFile(db, ledgerFile))
	})

	router.GET("/api/sheets/files", func(c *gin.Context) {
		c.JSON(200, GetSheets(db))
	})

	router.POST("/api/sheets/file", func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		result, err := GetSheet(sheetFile)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, result)
	})

	router.POST("/api/sheets/file/delete_backups", func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		result, err := DeleteSheetBackups(sheetFile)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(200, result)
	})

	writeGroup.POST("/api/sheets/save", func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		c.JSON(200, SaveSheetFile(db, sheetFile))
	})

	router.GET("/api/account/tf_idf", func(c *gin.Context) {
		c.JSON(200, prediction.GetTfIdf(db))
	})

	router.GET("/api/templates", func(c *gin.Context) {
		c.JSON(200, gin.H{"templates": template.All()})
	})

	router.POST("/api/import/preview", handleImportPreview)
	router.POST("/api/import/statement", HandleParseStatement(db))
	writeGroup.POST("/api/import/commit", HandleCommitImport(db))
	router.GET("/api/import/last", HandleGetLastImport(db))
	writeGroup.POST("/api/import/undo", HandleUndoLastImport(db))
	router.GET("/api/import/pending", HandleGetPendingImports(db))
	writeGroup.POST("/api/import/approve", HandleApprovePendingImports(db))
	router.GET("/api/import/presets", handleGetImportPresets(db))
	writeGroup.POST("/api/import/presets", handleUpsertImportPreset(db))
	writeGroup.DELETE("/api/import/presets", handleDeleteImportPreset(db))

	router.GET("/api/rules", HandleGetRules(db))
	writeGroup.POST("/api/rules", HandleSaveRule(db))
	writeGroup.DELETE("/api/rules/:id", HandleDeleteRule(db))

	writeGroup.POST("/api/templates/upsert", func(c *gin.Context) {
		var t template.Template
		if !BindJSONOrError(c, &t) {
			return
		}

		c.JSON(200, gin.H{"template": template.Upsert(t.Name, t.Content), "saved": true})
	})

	writeGroup.POST("/api/templates/delete", func(c *gin.Context) {
		var t template.Template
		if !BindJSONOrError(c, &t) {
			return
		}

		template.Delete(t.Name)
		c.JSON(200, gin.H{"success": true})
	})

	router.GET("/api/goals", func(c *gin.Context) {
		c.JSON(200, gin.H{"goals": goal.GetGoalSummaries(db)})
	})

	router.GET("/api/goals/:type/:name", func(c *gin.Context) {
		c.JSON(200, goal.GetGoalDetails(db, c.Param("type"), c.Param("name")))
	})

	router.GET("/api/credit_cards", func(c *gin.Context) {
		c.JSON(200, GetCreditCards(db))
	})

	router.GET("/api/credit_cards/:account", func(c *gin.Context) {
		c.JSON(200, GetCreditCard(db, c.Param("account")))
	})

	router.GET("/api/account_notes", func(c *gin.Context) {
		GetAllAccountNotes(db, c)
	})

	router.GET("/api/account_notes/:account", func(c *gin.Context) {
		GetAccountNote(db, c)
	})

	writeGroup.POST("/api/account_notes/upsert", func(c *gin.Context) {
		UpsertAccountNote(db, c)
	})

	writeGroup.POST("/api/account_notes/delete", func(c *gin.Context) {
		DeleteAccountNote(db, c)
	})

	// ── Connect-RPC (typed) endpoints ────────────────────────────────────────
	// Mount the Connect handler under /connect/.  Auth is handled by the shared
	// TokenAuthMiddleware which already guards both /api/ and /connect/ prefixes.
	connectPath, connectHandler := paisav1connect.NewPaisaServiceHandler(
		&paisaServiceServer{db: db},
	)
	router.Any("/connect"+connectPath+"*action", gin.WrapH(http.StripPrefix("/connect", connectHandler)))

	router.NoRoute(func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
		if web.IndexV1 != "" && (c.Request.URL.Path == "/v1" || strings.HasPrefix(c.Request.URL.Path, "/v1/")) {
			c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(web.IndexV1))
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(web.Index))
	})

	return router
}

func Listen(db *gorm.DB, host string, port int) {
	router := Build(db, true)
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

func TokenAuthMiddleware(db *gorm.DB) gin.HandlerFunc {
	store, err := memstore.NewCtx(1024)
	if err != nil {
		log.Fatal(err)
	}

	quota := throttled.RateQuota{
		MaxRate:  throttled.PerMin(6),
		MaxBurst: 3,
	}

	rateLimiter, err := throttled.NewGCRARateLimiterCtx(store, quota)
	if err != nil {
		log.Fatal(err)
	}

	return func(c *gin.Context) {
		userAccounts := config.GetConfig().UserAccounts
		path := c.Request.URL.Path
		isProtected := strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/connect/")
		if len(userAccounts) == 0 || !isProtected {
			c.Next()
			return
		}

		// The login endpoint is always accessible so callers can obtain a token.
		if c.Request.URL.Path == "/api/auth/login" {
			c.Next()
			return
		}

		rateKey := "auth:" + c.ClientIP()
		_, detail, _ := rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 0)
		if detail.Remaining <= 0 {
			AbortWithError(c, http.StatusTooManyRequests, ErrCodeTooManyRequests, "Too many requests")
			return
		}

		authHeader := c.Request.Header.Get("X-Auth")
		if authHeader == "" {
			rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
			AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Missing credentials")
			return
		}

		// Session token path: UUIDs contain only hex digits and hyphens, never colons.
		if !strings.Contains(authHeader, ":") {
			if isValidSessionToken(db, authHeader) {
				c.Next()
				return
			}
		} else if config.GetConfig().AllowLegacyAuth {
			// Legacy username:password path – only active when explicitly enabled.
			tokens := strings.SplitN(authHeader, ":", 2)
			hashed := utils.Sha256(tokens[1])
			for _, userAccount := range userAccounts {
				if subtle.ConstantTimeCompare([]byte(userAccount.Username), []byte(tokens[0])) == 1 &&
					subtle.ConstantTimeCompare([]byte(userAccount.Password), []byte("sha256:"+hashed)) == 1 {
					c.Next()
					return
				}
			}
		}

		rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
		AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid username or password")

	}
}
