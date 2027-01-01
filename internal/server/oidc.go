package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/session"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

const (
	oidcTxCookieName = "paisa_oidc_tx"
	oidcTxTTL        = 5 * time.Minute
)

type oidcTxState struct {
	nonce       string
	verifier    string
	redirectURL string
	expiresAt   time.Time
}

var (
	oidcTxMu    sync.Mutex
	oidcTxStore = make(map[string]oidcTxState)
)

func saveOIDCTx(state string, tx oidcTxState) {
	now := time.Now()
	oidcTxMu.Lock()
	defer oidcTxMu.Unlock()
	if len(oidcTxStore) > 128 {
		for k, v := range oidcTxStore {
			if now.After(v.expiresAt) {
				delete(oidcTxStore, k)
			}
		}
		if len(oidcTxStore) > 512 {
			oidcTxStore = make(map[string]oidcTxState)
		}
	}
	oidcTxStore[state] = tx
}

func popOIDCTx(state string) (oidcTxState, bool) {
	oidcTxMu.Lock()
	defer oidcTxMu.Unlock()
	tx, ok := oidcTxStore[state]
	if ok {
		delete(oidcTxStore, state)
	}
	if !ok || time.Now().After(tx.expiresAt) {
		return oidcTxState{}, false
	}
	return tx, true
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func setOIDCTxCookie(c *gin.Context, state string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcTxCookieName,
		Value:    state,
		Path:     "/api/auth/oidc",
		MaxAge:   int(oidcTxTTL.Seconds()),
		HttpOnly: true,
		Secure:   isHTTPSRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearOIDCTxCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     oidcTxCookieName,
		Value:    "",
		Path:     "/api/auth/oidc",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPSRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func resolveOIDCRedirectURL(c *gin.Context, cfg config.OIDCConfig) string {
	if trimmed := strings.TrimSpace(cfg.RedirectURL); trimmed != "" {
		return trimmed
	}
	scheme := "http"
	if isHTTPSRequest(c) {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/api/auth/oidc/callback", scheme, c.Request.Host)
}

func buildOIDCOAuth2Config(cfg config.OIDCConfig, provider *oidc.Provider, redirectURL string) oauth2.Config {
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	return oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURL:  redirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       scopes,
	}
}

type oidcIDClaims struct {
	Subject           string `json:"sub"`
	Email             string `json:"email"`
	EmailVerified     *bool  `json:"email_verified"`
	PreferredUsername string `json:"preferred_username"`
}

func isOIDCUserAllowed(cfg config.OIDCConfig, claims oidcIDClaims) bool {
	if len(cfg.AllowedEmails) == 0 && len(cfg.AllowedUsers) == 0 {
		return false
	}
	if len(cfg.AllowedEmails) > 0 && claims.Email != "" {
		emailVerified := claims.EmailVerified == nil || *claims.EmailVerified
		if emailVerified {
			for _, allowed := range cfg.AllowedEmails {
				if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(claims.Email)) {
					return true
				}
			}
		}
	}
	for _, allowed := range cfg.AllowedUsers {
		trimmed := strings.TrimSpace(allowed)
		if trimmed == "" {
			continue
		}
		if claims.PreferredUsername != "" && trimmed == claims.PreferredUsername {
			return true
		}
		if claims.Subject != "" && trimmed == claims.Subject {
			return true
		}
	}
	return false
}

func redirectLoginError(c *gin.Context, msg string) {
	c.Redirect(http.StatusFound, "/login?error="+url.QueryEscape(msg))
}

// AuthProvidersHandler returns which authentication methods are enabled for the login UI.
func AuthProvidersHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := config.GetConfig()
		oidcCfg := config.GetEffectiveOIDC()
		name := strings.TrimSpace(oidcCfg.ProviderName)
		if name == "" {
			name = "OIDC"
		}
		c.JSON(http.StatusOK, gin.H{
			"password": len(cfg.UserAccounts) > 0,
			"oidc": gin.H{
				"enabled": oidcCfg.Enabled,
				"name":    name,
			},
		})
	}
}

// OIDCLoginHandler initiates an Authorization Code + PKCE OIDC login flow.
func OIDCLoginHandler() gin.HandlerFunc {
	rateLimiter := newAuthRateLimiter()
	return func(c *gin.Context) {
		rateKey := "oidc-login:" + c.ClientIP()
		_, detail, _ := rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
		if detail.Remaining < 0 {
			AbortWithError(c, http.StatusTooManyRequests, ErrCodeTooManyRequests, "Too many requests")
			return
		}

		oidcCfg := config.GetEffectiveOIDC()
		if !oidcCfg.Enabled || strings.TrimSpace(oidcCfg.IssuerURL) == "" || strings.TrimSpace(oidcCfg.ClientID) == "" {
			redirectLoginError(c, "OIDC is not configured")
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()

		provider, err := oidc.NewProvider(ctx, strings.TrimSpace(oidcCfg.IssuerURL))
		if err != nil {
			log.WithError(err).Warn("OIDC provider discovery failed")
			redirectLoginError(c, "Failed to contact OIDC provider")
			return
		}

		state, err := randomHex(32)
		if err != nil {
			redirectLoginError(c, "Failed to generate OIDC state")
			return
		}
		nonce, err := randomHex(32)
		if err != nil {
			redirectLoginError(c, "Failed to generate OIDC nonce")
			return
		}
		verifier := oauth2.GenerateVerifier()
		redirectURL := resolveOIDCRedirectURL(c, oidcCfg)

		saveOIDCTx(state, oidcTxState{
			nonce:       nonce,
			verifier:    verifier,
			redirectURL: redirectURL,
			expiresAt:   time.Now().Add(oidcTxTTL),
		})
		setOIDCTxCookie(c, state)

		oauth2Cfg := buildOIDCOAuth2Config(oidcCfg, provider, redirectURL)
		authURL := oauth2Cfg.AuthCodeURL(
			state,
			oidc.Nonce(nonce),
			oauth2.S256ChallengeOption(verifier),
		)
		c.Redirect(http.StatusFound, authURL)
	}
}

// OIDCCallbackHandler completes the OIDC login, verifies the ID token and allowlist,
// and mints a paisa_session cookie.
func OIDCCallbackHandler(db *gorm.DB) gin.HandlerFunc {
	rateLimiter := newAuthRateLimiter()
	return func(c *gin.Context) {
		rateKey := "oidc-cb:" + c.ClientIP()
		_, detail, _ := rateLimiter.RateLimitCtx(c.Request.Context(), rateKey, 1)
		if detail.Remaining < 0 {
			AbortWithError(c, http.StatusTooManyRequests, ErrCodeTooManyRequests, "Too many requests")
			return
		}

		clearOIDCTxCookie(c)

		if errParam := strings.TrimSpace(c.Query("error")); errParam != "" {
			desc := strings.TrimSpace(c.Query("error_description"))
			if desc != "" {
				redirectLoginError(c, fmt.Sprintf("OIDC error: %s (%s)", errParam, desc))
				return
			}
			redirectLoginError(c, fmt.Sprintf("OIDC error: %s", errParam))
			return
		}

		state := c.Query("state")
		txCookie, err := c.Cookie(oidcTxCookieName)
		if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(txCookie)) != 1 {
			redirectLoginError(c, "Invalid or expired OIDC state")
			return
		}

		tx, ok := popOIDCTx(state)
		if !ok {
			redirectLoginError(c, "OIDC login session expired; please try again")
			return
		}

		code := c.Query("code")
		if code == "" {
			redirectLoginError(c, "Missing OIDC authorization code")
			return
		}

		oidcCfg := config.GetEffectiveOIDC()
		if !oidcCfg.Enabled {
			redirectLoginError(c, "OIDC is disabled")
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()

		provider, err := oidc.NewProvider(ctx, strings.TrimSpace(oidcCfg.IssuerURL))
		if err != nil {
			log.WithError(err).Warn("OIDC provider discovery failed on callback")
			redirectLoginError(c, "Failed to verify OIDC provider")
			return
		}

		oauth2Cfg := buildOIDCOAuth2Config(oidcCfg, provider, tx.redirectURL)
		oauth2Token, err := oauth2Cfg.Exchange(ctx, code, oauth2.VerifierOption(tx.verifier))
		if err != nil {
			log.WithError(err).Warn("OIDC token exchange failed")
			redirectLoginError(c, "OIDC token exchange failed")
			return
		}

		rawIDToken, ok := oauth2Token.Extra("id_token").(string)
		if !ok || rawIDToken == "" {
			redirectLoginError(c, "OIDC provider did not return an id_token")
			return
		}

		verifier := provider.Verifier(&oidc.Config{ClientID: oidcCfg.ClientID})
		idToken, err := verifier.Verify(ctx, rawIDToken)
		if err != nil {
			log.WithError(err).Warn("OIDC id_token verification failed")
			redirectLoginError(c, "Invalid OIDC id_token")
			return
		}

		if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(tx.nonce)) != 1 {
			redirectLoginError(c, "OIDC nonce mismatch")
			return
		}

		var claims oidcIDClaims
		if err := idToken.Claims(&claims); err != nil {
			redirectLoginError(c, "Failed to parse OIDC claims")
			return
		}

		if !isOIDCUserAllowed(oidcCfg, claims) {
			redirectLoginError(c, "User is not authorized to access Paisa")
			return
		}

		username := strings.TrimSpace(claims.PreferredUsername)
		if username == "" {
			username = strings.TrimSpace(claims.Email)
		}
		if username == "" {
			username = strings.TrimSpace(claims.Subject)
		}

		s, err := session.Create(db, username)
		if err != nil {
			redirectLoginError(c, "Failed to create session")
			return
		}

		setSessionCookie(c, s.Token, s.ExpiresAt)
		c.Redirect(http.StatusFound, "/")
	}
}
