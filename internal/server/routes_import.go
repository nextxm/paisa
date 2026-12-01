package server

import (
	"net/http"

	"github.com/ananthakumaran/paisa/internal/model/template"
	"github.com/ananthakumaran/paisa/internal/prediction"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerImportRoutes mounts editor, sheets, template, import, and rule routes.
func registerImportRoutes(router *gin.Engine, writeGroup *gin.RouterGroup, db *gorm.DB) {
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
}
