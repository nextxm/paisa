package server

import (
	"errors"
	"net/http"

	"github.com/ananthakumaran/paisa/internal/model/template"
	"github.com/ananthakumaran/paisa/internal/prediction"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// registerImportRoutes mounts editor, sheets, template, import, and rule routes.
func registerImportRoutes(router *gin.Engine, writeGroup *gin.RouterGroup, db *gorm.DB) {
	router.GET("/api/editor/files", FeatureMiddleware("ledger", "editor"), func(c *gin.Context) {
		c.JSON(200, GetFiles(db))
	})

	router.POST("/api/editor/file", FeatureMiddleware("ledger", "editor"), func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		result, err := GetFile(ledgerFile)
		if err != nil {
			status := http.StatusInternalServerError
			code := ErrCodeInternalError
			if errors.Is(err, errInvalidFileName) {
				status = http.StatusBadRequest
				code = ErrCodeInvalidRequest
			}
			RespondError(c, status, code, err.Error())
			return
		}
		c.JSON(200, result)
	})

	writeGroup.POST("/api/editor/file/delete_backups", FeatureMiddleware("ledger", "editor"), func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		result, err := DeleteBackups(ledgerFile)
		if err != nil {
			status := http.StatusInternalServerError
			code := ErrCodeInternalError
			if errors.Is(err, errInvalidFileName) {
				status = http.StatusBadRequest
				code = ErrCodeInvalidRequest
			}
			RespondError(c, status, code, err.Error())
			return
		}
		c.JSON(200, result)
	})

	router.POST("/api/editor/validate", FeatureMiddleware("ledger", "editor"), func(c *gin.Context) {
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

	writeGroup.POST("/api/editor/bulk_replace", FeatureMiddleware("ledger", "editor"), BulkReplaceHandler())

	writeGroup.POST("/api/editor/save", FeatureMiddleware("ledger", "editor"), func(c *gin.Context) {
		var ledgerFile LedgerFile
		if !BindJSONOrError(c, &ledgerFile) {
			return
		}

		c.JSON(200, SaveFile(db, ledgerFile))
	})

	router.GET("/api/sheets/files", FeatureMiddleware("ledger", "sheets"), func(c *gin.Context) {
		c.JSON(200, GetSheets(db))
	})

	router.POST("/api/sheets/file", FeatureMiddleware("ledger", "sheets"), func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		result, err := GetSheet(sheetFile)
		if err != nil {
			status := http.StatusInternalServerError
			code := ErrCodeInternalError
			if errors.Is(err, errInvalidFileName) {
				status = http.StatusBadRequest
				code = ErrCodeInvalidRequest
			}
			RespondError(c, status, code, err.Error())
			return
		}
		c.JSON(200, result)
	})

	writeGroup.POST("/api/sheets/file/delete_backups", FeatureMiddleware("ledger", "sheets"), func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		result, err := DeleteSheetBackups(sheetFile)
		if err != nil {
			status := http.StatusInternalServerError
			code := ErrCodeInternalError
			if errors.Is(err, errInvalidFileName) {
				status = http.StatusBadRequest
				code = ErrCodeInvalidRequest
			}
			RespondError(c, status, code, err.Error())
			return
		}
		c.JSON(200, result)
	})

	writeGroup.POST("/api/sheets/save", FeatureMiddleware("ledger", "sheets"), func(c *gin.Context) {
		var sheetFile SheetFile
		if !BindJSONOrError(c, &sheetFile) {
			return
		}

		c.JSON(200, SaveSheetFile(db, sheetFile))
	})

	router.GET("/api/account/tf_idf", func(c *gin.Context) {
		c.JSON(200, prediction.GetTfIdf(db))
	})

	router.GET("/api/templates", FeatureAnyMiddleware([2]string{"ledger", "import"}, [2]string{"global_ui", "quick_add"}), func(c *gin.Context) {
		c.JSON(200, gin.H{"templates": template.All()})
	})

	router.POST("/api/import/preview", FeatureMiddleware("ledger", "import"), handleImportPreview)
	router.POST("/api/import/statement", FeatureMiddleware("ledger", "import"), HandleParseStatement(db))
	writeGroup.POST("/api/import/commit", FeatureMiddleware("ledger", "import"), HandleCommitImport(db))
	router.GET("/api/import/last", FeatureMiddleware("ledger", "import"), HandleGetLastImport(db))
	writeGroup.POST("/api/import/undo", FeatureMiddleware("ledger", "import"), HandleUndoLastImport(db))
	router.GET("/api/import/pending", FeatureMiddleware("ledger", "import"), HandleGetPendingImports(db))
	writeGroup.POST("/api/import/approve", FeatureMiddleware("ledger", "import"), HandleApprovePendingImports(db))
	router.GET("/api/import/presets", FeatureMiddleware("ledger", "import"), handleGetImportPresets(db))
	writeGroup.POST("/api/import/presets", FeatureMiddleware("ledger", "import"), handleUpsertImportPreset(db))
	writeGroup.DELETE("/api/import/presets", FeatureMiddleware("ledger", "import"), handleDeleteImportPreset(db))

	router.GET("/api/rules", FeatureMiddleware("transactions_tools", "rules"), HandleGetRules(db))
	writeGroup.POST("/api/rules", FeatureMiddleware("transactions_tools", "rules"), HandleSaveRule(db))
	writeGroup.DELETE("/api/rules/:id", FeatureMiddleware("transactions_tools", "rules"), HandleDeleteRule(db))

	writeGroup.POST("/api/templates/upsert", FeatureAnyMiddleware([2]string{"ledger", "import"}, [2]string{"global_ui", "quick_add"}), func(c *gin.Context) {
		var t template.Template
		if !BindJSONOrError(c, &t) {
			return
		}

		c.JSON(200, gin.H{"template": template.Upsert(t.Name, t.Content), "saved": true})
	})

	writeGroup.POST("/api/templates/delete", FeatureAnyMiddleware([2]string{"ledger", "import"}, [2]string{"global_ui", "quick_add"}), func(c *gin.Context) {
		var t template.Template
		if !BindJSONOrError(c, &t) {
			return
		}

		template.Delete(t.Name)
		c.JSON(200, gin.H{"success": true})
	})
}
