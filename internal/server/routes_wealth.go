package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/server/liabilities"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerWealthRoutes mounts networth, assets, investments, gains, liabilities,
// credit card, and account note routes.
func registerWealthRoutes(router *gin.Engine, writeGroup *gin.RouterGroup, db *gorm.DB) {
	router.GET("/api/explain", func(c *gin.Context) {
		GetExplainHandler(db, c)
	})

	router.GET("/api/health/scorecard", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetFinancialHealthScorecardAsOf(requestDB, asOfDate)
		})
	})

	router.GET("/api/networth", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		reportCurrency := c.Query("report_currency")
		hasAsOf := c.Query("as_of_date") != ""
		if !hasAsOf && reportCurrency == "" {
			if payload, ok := getNetworthSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetNetworthAsOf(requestDB, reportCurrency, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/assets/balance", FeatureMiddleware("wealth", "assets"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		flat := c.Query("flat") == "true"
		reportCurr := c.Query("report_currency")
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		if reportCurr == "" && c.Query("as_of_date") == "" {
			if payload, ok := getAssetsBalanceSnapshotPayload(requestDB, flat); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := assets.GetBalanceByModeAsOf(requestDB, reportCurr, flat, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/assets/statement", FeatureMiddleware("wealth", "assets"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		reportCurr := c.Query("report_currency")
		groupBy := c.Query("group_by")
		horizons := c.Query("horizons")
		includeClosed := c.Query("include_closed") == "true"
		requestDB := resolveCollectionDB(c, db)
		respondJSONWithTelemetry(requestDB, c, func(txDB *gorm.DB) any {
			return assets.GetStatementAsOf(txDB, reportCurr, groupBy, horizons, includeClosed, asOfDate)
		})
	})

	router.GET("/api/investment", FeatureAnyMiddleware([2]string{"wealth", "investments"}, [2]string{"wealth", "inv_timeline"}), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		reportCurr := c.Query("report_currency")
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		if reportCurr == "" && c.Query("as_of_date") == "" {
			if payload, ok := getInvestmentSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetInvestmentAsOf(requestDB, reportCurr, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/gain", FeatureMiddleware("wealth", "investments"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		var startDate *time.Time
		if rawStart := strings.TrimSpace(c.Query("start_date")); rawStart != "" {
			parsed, err := time.Parse("2006-01-02", rawStart)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date, expected YYYY-MM-DD"})
				return
			}
			startDate = &parsed
		}
		benchmark := c.Query("benchmark")
		reportCurr := c.Query("report_currency")
		requestDB, telemetry := beginRequestTelemetry(resolveCollectionDB(c, db))
		if c.Query("as_of_date") == "" && benchmark == "" && startDate == nil && reportCurr == "" {
			if payload, ok := getGainSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetGainWithCurrency(requestDB, asOfDate, startDate, reportCurr, benchmark)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/gain/trades", FeatureMiddleware("wealth", "investments"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		var startDate *time.Time
		if rawStart := strings.TrimSpace(c.Query("start_date")); rawStart != "" {
			parsed, err := time.Parse("2006-01-02", rawStart)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid start_date, expected YYYY-MM-DD"})
				return
			}
			startDate = &parsed
		}
		includeClosed := c.Query("include_closed") == "true"
		reportCurr := c.Query("report_currency")
		requestDB := resolveCollectionDB(c, db)
		respondJSONWithTelemetry(requestDB, c, func(txDB *gorm.DB) any {
			trades := GetPortfolioTradesAsOf(txDB, asOfDate, includeClosed, startDate)
			return ConvertTradesToCurrency(txDB, trades, reportCurr, asOfDate)
		})
	})

	router.GET("/api/gain/:account", FeatureMiddleware("wealth", "investments"), func(c *gin.Context) {
		account := c.Param("account")
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		benchmark := c.Query("benchmark")
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetAccountGain(requestDB, account, asOfDate, benchmark)
		})
	})

	router.GET("/api/wealth/maturity_and_fees", FeatureAnyMiddleware([2]string{"wealth", "investments"}, [2]string{"wealth", "income"}), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetMaturityAndFeesAsOf(requestDB, asOfDate)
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

	router.GET("/api/liabilities/interest", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		if c.Query("as_of_date") == "" {
			if payload, ok := getLiabilitiesInterestSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := liabilities.GetInterestAsOf(requestDB, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/liabilities/balance", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		if c.Query("as_of_date") == "" {
			if payload, ok := getLiabilitiesBalanceSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := liabilities.GetBalanceAsOf(requestDB, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/liabilities/payoff", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		extra, _ := strconv.ParseFloat(c.Query("extra_monthly"), 64)
		expRet, _ := strconv.ParseFloat(c.Query("expected_invest_return"), 64)
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetDebtPayoffAsOf(requestDB, extra, expRet, asOfDate)
		})
	})

	router.GET("/api/liabilities/repayment", func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		c.JSON(200, liabilities.GetRepaymentAsOf(db, asOfDate))
	})

	router.GET("/api/credit_cards", func(c *gin.Context) {
		c.JSON(200, GetCreditCards(db))
	})

	router.GET("/api/credit_cards/:account", func(c *gin.Context) {
		c.JSON(200, GetCreditCard(db, c.Param("account")))
	})

	router.GET("/api/account_notes", FeatureMiddleware("transactions_tools", "notes"), func(c *gin.Context) {
		GetAllAccountNotes(db, c)
	})

	router.GET("/api/account_notes/:account", FeatureMiddleware("transactions_tools", "notes"), func(c *gin.Context) {
		GetAccountNote(db, c)
	})

	writeGroup.POST("/api/account_notes/upsert", FeatureMiddleware("transactions_tools", "notes"), func(c *gin.Context) {
		UpsertAccountNote(db, c)
	})

	writeGroup.POST("/api/account_notes/delete", FeatureMiddleware("transactions_tools", "notes"), func(c *gin.Context) {
		DeleteAccountNote(db, c)
	})

	router.POST("/api/corporate_action/preview", FeatureMiddleware("wealth", "investments"), PreviewCorporateActionHandler(db))
	writeGroup.POST("/api/corporate_action/apply", FeatureMiddleware("wealth", "investments"), ApplyCorporateActionHandler(db))

	router.GET("/api/taxonomies", FeatureMiddleware("wealth", "taxonomy"), GetTaxonomies())
	router.GET("/api/taxonomies/templates", FeatureMiddleware("wealth", "taxonomy"), GetTaxonomyTemplates())
	router.GET("/api/taxonomies/:id/evaluate", FeatureMiddleware("wealth", "taxonomy"), EvaluateTaxonomyHandler(db))
	router.POST("/api/taxonomies/:id/rebalance", FeatureMiddleware("wealth", "taxonomy"), RebalanceTaxonomyHandler(db))
	writeGroup.POST("/api/taxonomies", FeatureMiddleware("wealth", "taxonomy"), CreateTaxonomy(db))
	writeGroup.PATCH("/api/taxonomies/:id", FeatureMiddleware("wealth", "taxonomy"), UpdateTaxonomy())
	writeGroup.DELETE("/api/taxonomies/:id", FeatureMiddleware("wealth", "taxonomy"), DeleteTaxonomy())
	writeGroup.POST("/api/taxonomies/:id/categories", FeatureMiddleware("wealth", "taxonomy"), AddTaxonomyCategory())
	writeGroup.PATCH("/api/taxonomies/:id/categories/:catId", FeatureMiddleware("wealth", "taxonomy"), UpdateTaxonomyCategory())
	writeGroup.DELETE("/api/taxonomies/:id/categories/:catId", FeatureMiddleware("wealth", "taxonomy"), DeleteTaxonomyCategory())
	writeGroup.PUT("/api/taxonomies/:id/assignments", FeatureMiddleware("wealth", "taxonomy"), SetTaxonomyAssignments())
}
