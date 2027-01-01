package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/session"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"github.com/throttled/throttled/v2"
	"github.com/throttled/throttled/v2/store/memstore"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func newAuthRateLimiter() *throttled.GCRARateLimiterCtx {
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
	return rateLimiter
}

const (
	sessionCacheTTL   = time.Minute
	sessionCookieName = "paisa_session"
)

func isHTTPSRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func setSessionCookie(c *gin.Context, token string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isHTTPSRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPSRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
}

type cachedSession struct {
	expiresAt   time.Time
	cachedUntil time.Time
}

var (
	sessionCacheMu sync.RWMutex
	sessionCache   = make(map[string]cachedSession)
)

func isValidSessionToken(db *gorm.DB, token string) bool {
	now := time.Now()
	sessionCacheMu.RLock()
	entry, ok := sessionCache[token]
	sessionCacheMu.RUnlock()
	if ok && now.Before(entry.cachedUntil) && now.Before(entry.expiresAt) {
		return true
	}

	s, err := session.FindByToken(db, token)
	if err != nil {
		if ok {
			invalidateSessionCache(token)
		}
		return false
	}

	cachedUntil := now.Add(sessionCacheTTL)
	if s.ExpiresAt.Before(cachedUntil) {
		cachedUntil = s.ExpiresAt
	}
	sessionCacheMu.Lock()
	if len(sessionCache) > 512 {
		for k, v := range sessionCache {
			if !now.Before(v.cachedUntil) || !now.Before(v.expiresAt) {
				delete(sessionCache, k)
			}
		}
		if len(sessionCache) > 1024 {
			sessionCache = make(map[string]cachedSession)
		}
	}
	sessionCache[token] = cachedSession{
		expiresAt:   s.ExpiresAt,
		cachedUntil: cachedUntil,
	}
	sessionCacheMu.Unlock()
	return true
}

func invalidateSessionCache(token string) {
	sessionCacheMu.Lock()
	delete(sessionCache, token)
	sessionCacheMu.Unlock()
}

func invalidateAllSessions(db *gorm.DB) {
	sessionCacheMu.Lock()
	sessionCache = make(map[string]cachedSession)
	sessionCacheMu.Unlock()
	if db != nil {
		if err := db.Exec("DELETE FROM sessions").Error; err != nil {
			log.Warnf("failed to revoke sessions after config update: %v", err)
		}
	}
}

func userAccountsEqual(a, b []config.UserAccount) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Username != b[i].Username || !strings.EqualFold(a[i].Password, b[i].Password) {
			return false
		}
	}
	return true
}

// loginRequest is the expected JSON body for POST /api/auth/login.
type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// loginResponse is returned on a successful login.
type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Username  string    `json:"username"`
}

// Logout returns a handler for POST /api/auth/logout.
// It deletes the session identified by the X-Auth token (best-effort) so that
// the token can no longer be used even before its natural expiry.
func Logout(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.Request.Header.Get("X-Auth")
		if token == "" {
			token, _ = c.Cookie(sessionCookieName)
		}
		if token != "" {
			invalidateSessionCache(token)
			if err := session.DeleteByToken(db, token); err != nil {
				log.Warnf("logout: failed to delete session token: %v", err)
			}
		}
		clearSessionCookie(c)
		c.JSON(http.StatusOK, gin.H{"success": true})
	}
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// verifyPassword checks a plaintext password against a stored bcrypt or legacy sha256 hash.
func verifyPassword(storedHash, plainPassword string) bool {
	if strings.HasPrefix(storedHash, "$2a$") || strings.HasPrefix(storedHash, "$2b$") || strings.HasPrefix(storedHash, "$2y$") {
		return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(plainPassword)) == nil
	}
	hashed := utils.Sha256(plainPassword)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(storedHash)), []byte("sha256:"+hashed)) == 1
}

// Login returns a handler for POST /api/auth/login.
// It validates the supplied credentials against the configured user accounts
// and, on success, creates a session in the database and returns the session
// token together with its expiry time.
func Login(db *gorm.DB) gin.HandlerFunc {
	rateLimiter := newAuthRateLimiter()
	return func(c *gin.Context) {
		rateKey := "login:" + c.ClientIP()
		_, detail, _ := rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 0)
		if detail.Remaining <= 0 {
			AbortWithError(c, http.StatusTooManyRequests, ErrCodeTooManyRequests, "Too many requests")
			return
		}

		var req loginRequest
		if !BindJSONOrError(c, &req) {
			return
		}

		authenticated := false
		for _, ua := range config.GetConfig().UserAccounts {
			if subtle.ConstantTimeCompare([]byte(ua.Username), []byte(req.Username)) == 1 &&
				verifyPassword(ua.Password, req.Password) {
				authenticated = true
				break
			}
		}

		if !authenticated {
			rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
			AbortWithError(c, http.StatusUnauthorized, ErrCodeUnauthorized, "Invalid username or password")
			return
		}

		s, err := session.Create(db, req.Username)
		if err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, "Failed to create session")
			return
		}

		setSessionCookie(c, s.Token, s.ExpiresAt)
		c.JSON(http.StatusOK, loginResponse{
			Token:     s.Token,
			ExpiresAt: s.ExpiresAt,
			Username:  s.Username,
		})
	}
}
