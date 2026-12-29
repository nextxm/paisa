package server

import (
	"net/http"

	projectionbuckets "github.com/ananthakumaran/paisa/internal/projection/buckets"
	"github.com/ananthakumaran/paisa/internal/server/goal"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerPlanningRoutes mounts projection, simulation, tax, and goal routes.
func registerPlanningRoutes(router *gin.Engine, writeGroup *gin.RouterGroup, db *gorm.DB) {
	router.GET("/api/networth/projection", FeatureAnyMiddleware([2]string{"planning", "projection"}, [2]string{"planning", "whatif"}, [2]string{"planning", "drawdown"}, [2]string{"planning", "buckets"}), func(c *gin.Context) {
		req, ok := parseNetworthProjectionRequest(c)
		if !ok {
			return
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetNetworthProjection(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/projection/dna", FeatureAnyMiddleware([2]string{"planning", "projection"}, [2]string{"planning", "whatif"}, [2]string{"planning", "drawdown"}, [2]string{"planning", "buckets"}), func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetFinancialDNA(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/simulate", FeatureMiddleware("planning", "projection"), func(c *gin.Context) {
		var req SimulateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			req = SimulateRequest{}
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionSimulate(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.GET("/api/projection/goals", FeatureAnyMiddleware([2]string{"planning", "projection"}, [2]string{"planning", "goals"}), func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionGoals(requestDB)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/whatif", FeatureMiddleware("planning", "whatif"), func(c *gin.Context) {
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

	router.POST("/api/projection/drawdown", FeatureMiddleware("planning", "drawdown"), func(c *gin.Context) {
		var req DrawdownRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			req = DrawdownRequest{}
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionDrawdown(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})

	router.POST("/api/projection/buckets", FeatureMiddleware("planning", "buckets"), func(c *gin.Context) {
		var req projectionbuckets.SimulationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			req = projectionbuckets.SimulationRequest{}
		}
		requestDB, telemetry := beginRequestTelemetry(db)
		result := GetProjectionBuckets(requestDB, req)
		telemetry.writeHeaders(c)
		c.JSON(200, result)
	})
	writeGroup.PUT("/api/projection/buckets/config", FeatureMiddleware("planning", "buckets"), UpdateBucketStrategyConfig())
	writeGroup.DELETE("/api/projection/buckets/config", FeatureMiddleware("planning", "buckets"), DeleteBucketStrategyConfig())

	router.GET("/api/harvest", FeatureMiddleware("tax", "harvest"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetHarvest(requestDB, asOfDate)
		})
	})

	router.GET("/api/capital_gains", FeatureMiddleware("tax", "capital_gains"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		jur := c.Query("jurisdiction")
		requestDB, telemetry := beginRequestTelemetry(db)
		if jur == "" && c.Query("as_of_date") == "" {
			if payload, ok := getCapitalGainsSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetCapitalGainsAsOf(requestDB, jur, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/tax_lots", FeatureAnyMiddleware([2]string{"tax", "lot_explorer"}, [2]string{"tax", "capital_gains"}, [2]string{"tax", "harvest"}), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		jur := c.Query("jurisdiction")
		fy := c.Query("fy")
		requestDB, telemetry := beginRequestTelemetry(db)
		if jur == "" && fy == "" && c.Query("as_of_date") == "" {
			if payload, ok := getTaxLotsSnapshotPayload(requestDB); ok {
				c.Header("X-Paisa-Perf-Report-Source", "snapshot")
				telemetry.writeHeaders(c)
				c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
				return
			}
		}
		c.Header("X-Paisa-Perf-Report-Source", "live")
		result := GetTaxLots(requestDB, jur, fy, asOfDate)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, result)
	})

	router.GET("/api/tax/summary", FeatureAnyMiddleware([2]string{"tax", "tax_planner"}, [2]string{"tax", "capital_gains"}, [2]string{"tax", "harvest"}), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetTaxPlanningSummary(requestDB, c.Query("fy"), asOfDate)
		})
	})

	router.GET("/api/tax/schedule_fa", FeatureAnyMiddleware([2]string{"tax", "schedule_fa"}, [2]string{"tax", "capital_gains"}, [2]string{"tax", "schedule_al"}), GetScheduleFAHandler(db))

	router.GET("/api/export/tax_pack", ExportFYTaxPackHandler(db))

	router.GET("/api/schedule_al", FeatureMiddleware("tax", "schedule_al"), func(c *gin.Context) {
		asOfDate, ok := parseAsOfDate(c)
		if !ok {
			return
		}
		respondJSONWithTelemetry(db, c, func(requestDB *gorm.DB) any {
			return GetScheduleAL(requestDB, asOfDate)
		})
	})

	router.GET("/api/goals", FeatureMiddleware("planning", "goals"), func(c *gin.Context) {
		c.JSON(200, gin.H{"goals": goal.GetGoalSummaries(db)})
	})

	router.GET("/api/goals/:type/:name", FeatureMiddleware("planning", "goals"), func(c *gin.Context) {
		c.JSON(200, goal.GetGoalDetails(db, c.Param("type"), c.Param("name")))
	})
}
