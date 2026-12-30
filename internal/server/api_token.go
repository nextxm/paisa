package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ananthakumaran/paisa/internal/model/apitoken"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type createApiTokenRequest struct {
	Name string `json:"name" binding:"required"`
}

func extractApiToken(c *gin.Context) string {
	if token := strings.TrimSpace(c.GetHeader("X-Auth")); token != "" {
		return token
	}
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// ListApiTokensHandler returns all generated API tokens (without hashes).
func ListApiTokensHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokens, err := apitoken.List(db)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "Failed to list API tokens")
			return
		}
		c.JSON(http.StatusOK, gin.H{"tokens": tokens})
	}
}

// CreateApiTokenHandler creates a new API token and returns the raw secret once.
func CreateApiTokenHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req createApiTokenRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		record, rawToken, err := apitoken.Create(db, req.Name)
		if err != nil {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, err.Error())
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"id":         record.ID,
			"name":       record.Name,
			"prefix":     record.Prefix,
			"token":      rawToken,
			"created_at": record.CreatedAt,
		})
	}
}

// DeleteApiTokenHandler revokes an API token by ID.
func DeleteApiTokenHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id64 == 0 {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, "Invalid token ID")
			return
		}
		deleted, err := apitoken.Delete(db, uint(id64))
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "Failed to revoke API token")
			return
		}
		if !deleted {
			RespondError(c, http.StatusNotFound, ErrCodeInvalidRequest, "Token not found")
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	}
}

// VerifyApiTokenHandler strictly validates the caller's X-Auth / Bearer API token.
// Unlike general browser routes, this always requires a valid generated API token
// even when user_accounts is empty.
func VerifyApiTokenHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := extractApiToken(c)
		if raw == "" {
			AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "API token required")
			return
		}
		record, ok := apitoken.Verify(db, raw)
		if !ok {
			AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid or revoked API token")
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"valid": true,
			"name":  record.Name,
		})
	}
}
