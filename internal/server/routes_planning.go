package server

import (
	"github.com/ananthakumaran/paisa/internal/server/goal"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerPlanningRoutes mounts projection, simulation, tax, and goal routes.
func registerPlanningRoutes(router *gin.Engine, db *gorm.DB) {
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

	router.GET("/api/goals", func(c *gin.Context) {
		c.JSON(200, gin.H{"goals": goal.GetGoalSummaries(db)})
	})

	router.GET("/api/goals/:type/:name", func(c *gin.Context) {
		c.JSON(200, goal.GetGoalDetails(db, c.Param("type"), c.Param("name")))
	})
}
