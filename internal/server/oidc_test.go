package server

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockOIDCServer struct {
	server        *httptest.Server
	privKey       *rsa.PrivateKey
	kid           string
	lastChallenge string
	nextNonce     string
	nextEmail     string
	nextVerified  bool
	nextUser      string
	nextSub       string
}

func newMockOIDCServer(t *testing.T) *mockOIDCServer {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	m := &mockOIDCServer{
		privKey:      privKey,
		kid:          "test-key-1",
		nextEmail:    "alice@example.com",
		nextVerified: true,
		nextUser:     "alice",
		nextSub:      "sub-alice-123",
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                m.server.URL,
			"authorization_endpoint":                m.server.URL + "/authorize",
			"token_endpoint":                        m.server.URL + "/token",
			"jwks_uri":                              m.server.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})

	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		pub := m.privKey.PublicKey
		n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kty": "RSA",
					"use": "sig",
					"alg": "RS256",
					"kid": m.kid,
					"n":   n,
					"e":   e,
				},
			},
		})
	})

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		verifier := r.Form.Get("code_verifier")
		if m.lastChallenge != "" {
			sum := sha256.Sum256([]byte(verifier))
			gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
			if gotChallenge != m.lastChallenge {
				http.Error(w, "invalid code_verifier", http.StatusBadRequest)
				return
			}
		}

		now := time.Now().Unix()
		idToken := signMockJWT(t, m.privKey, m.kid, map[string]any{
			"iss":                m.server.URL,
			"aud":                "paisa-client",
			"sub":                m.nextSub,
			"email":              m.nextEmail,
			"email_verified":     m.nextVerified,
			"preferred_username": m.nextUser,
			"nonce":              m.nextNonce,
			"iat":                now,
			"exp":                now + 300,
		})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token",
			"token_type":   "Bearer",
			"expires_in":   300,
			"id_token":     idToken,
		})
	})

	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func signMockJWT(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	headerBytes, err := json.Marshal(map[string]any{
		"alg": "RS256",
		"typ": "JWT",
		"kid": kid,
	})
	require.NoError(t, err)
	claimsBytes, err := json.Marshal(claims)
	require.NoError(t, err)

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	require.NoError(t, err)

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func loadOIDCTestConfig(t *testing.T, issuerURL, allowedEmailsYAML, allowedUsersYAML string) {
	t.Helper()
	orig := config.GetConfig()
	t.Cleanup(func() {
		_ = config.LoadConfig(
			fmt.Appendf(nil, "journal_path: %s\ndb_path: %s", orig.JournalPath, orig.DBPath),
			"",
		)
	})

	yaml := fmt.Sprintf(`journal_path: main.ledger
db_path: paisa.db
oidc:
  enabled: true
  provider_name: Pocket ID
  issuer_url: %s
  client_id: paisa-client
  client_secret: super-secret-client-secret
  redirect_url: http://example.test/api/auth/oidc/callback
%s%s`, issuerURL, allowedEmailsYAML, allowedUsersYAML)
	require.NoError(t, config.LoadConfig([]byte(yaml), ""))
}

func TestOIDC_FullLoginFlow_AndAuthEnforcement(t *testing.T) {
	db := openTestDB(t)
	mockIdP := newMockOIDCServer(t)
	loadOIDCTestConfig(t, mockIdP.server.URL, "  allowed_emails:\n    - alice@example.com\n", "")

	router := Build(db, false)

	// 1. Unauthenticated /api/ping is rejected when OIDC is enabled (even with empty user_accounts).
	pingUnauth := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	pingUnauthRec := httptest.NewRecorder()
	router.ServeHTTP(pingUnauthRec, pingUnauth)
	assert.Equal(t, http.StatusUnauthorized, pingUnauthRec.Code)

	// 2. /api/auth/providers is public and reports OIDC enabled.
	provReq := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	provRec := httptest.NewRecorder()
	router.ServeHTTP(provRec, provReq)
	require.Equal(t, http.StatusOK, provRec.Code)
	assert.Contains(t, provRec.Body.String(), `"enabled":true`)
	assert.Contains(t, provRec.Body.String(), `"Pocket ID"`)
	assert.Contains(t, provRec.Body.String(), `"password":false`)

	// 3. /api/auth/oidc/login sets tx cookie and redirects to IdP with PKCE + nonce.
	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/login", nil)
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusFound, loginRec.Code)

	loc, err := url.Parse(loginRec.Header().Get("Location"))
	require.NoError(t, err)
	q := loc.Query()
	state := q.Get("state")
	nonce := q.Get("nonce")
	challenge := q.Get("code_challenge")
	assert.NotEmpty(t, state)
	assert.NotEmpty(t, nonce)
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, challenge)

	mockIdP.lastChallenge = challenge
	mockIdP.nextNonce = nonce

	var txCookie *http.Cookie
	for _, ck := range loginRec.Result().Cookies() {
		if ck.Name == oidcTxCookieName {
			txCookie = ck
			break
		}
	}
	require.NotNil(t, txCookie)

	// 4. /api/auth/oidc/callback exchanges code, verifies ID token + allowlist, sets paisa_session.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?code=auth-code-1&state="+url.QueryEscape(state), nil)
	cbReq.AddCookie(txCookie)
	cbRec := httptest.NewRecorder()
	router.ServeHTTP(cbRec, cbReq)
	require.Equal(t, http.StatusFound, cbRec.Code)
	assert.Equal(t, "/", cbRec.Header().Get("Location"))

	var sessionCookie *http.Cookie
	for _, ck := range cbRec.Result().Cookies() {
		if ck.Name == sessionCookieName {
			sessionCookie = ck
			break
		}
	}
	require.NotNil(t, sessionCookie)
	assert.True(t, sessionCookie.HttpOnly)

	// 5. Authenticated /api/ping and /api/config succeed; client_secret is redacted.
	pingAuth := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	pingAuth.AddCookie(sessionCookie)
	pingAuthRec := httptest.NewRecorder()
	router.ServeHTTP(pingAuthRec, pingAuth)
	assert.Equal(t, http.StatusOK, pingAuthRec.Code)

	cfgReq := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	cfgReq.AddCookie(sessionCookie)
	cfgRec := httptest.NewRecorder()
	router.ServeHTTP(cfgRec, cfgReq)
	require.Equal(t, http.StatusOK, cfgRec.Code)
	assert.NotContains(t, cfgRec.Body.String(), "super-secret-client-secret")
	assert.Contains(t, cfgRec.Body.String(), config.RedactedSecret)
}

func TestOIDC_RejectsUnauthorizedUser_AndEmptyAllowlist(t *testing.T) {
	db := openTestDB(t)
	mockIdP := newMockOIDCServer(t)

	// Case A: User email not on allowlist
	loadOIDCTestConfig(t, mockIdP.server.URL, "  allowed_emails:\n    - owner@example.com\n", "")
	router := Build(db, false)

	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/login", nil)
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusFound, loginRec.Code)

	loc, _ := url.Parse(loginRec.Header().Get("Location"))
	mockIdP.lastChallenge = loc.Query().Get("code_challenge")
	mockIdP.nextNonce = loc.Query().Get("nonce")

	var txCookie *http.Cookie
	for _, ck := range loginRec.Result().Cookies() {
		if ck.Name == oidcTxCookieName {
			txCookie = ck
		}
	}
	require.NotNil(t, txCookie)

	cbReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?code=c1&state="+url.QueryEscape(loc.Query().Get("state")), nil)
	cbReq.AddCookie(txCookie)
	cbRec := httptest.NewRecorder()
	router.ServeHTTP(cbRec, cbReq)
	require.Equal(t, http.StatusFound, cbRec.Code)
	assert.True(t, strings.HasPrefix(cbRec.Header().Get("Location"), "/login?error="))

	for _, ck := range cbRec.Result().Cookies() {
		assert.NotEqual(t, sessionCookieName, ck.Name, "unauthorized user must not receive session cookie")
	}

	// Case B: Fail-closed when both allowed_emails and allowed_users are empty
	assert.False(t, isOIDCUserAllowed(config.OIDCConfig{Enabled: true}, oidcIDClaims{
		Subject: "sub-1",
		Email:   "alice@example.com",
	}))
}

func TestOIDC_DesktopBypass_AndEnvRecoveryOverride(t *testing.T) {
	db := openTestDB(t)
	mockIdP := newMockOIDCServer(t)
	loadOIDCTestConfig(t, mockIdP.server.URL, "  allowed_emails:\n    - alice@example.com\n", "")

	// Desktop router skips TokenAuthMiddleware even when OIDC is enabled.
	desktopRouter, _ := buildWithRegistry(db, false, true)
	req := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	rec := httptest.NewRecorder()
	desktopRouter.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// PAISA_OIDC_ENABLED=false overrides paisa.yaml for emergency recovery.
	t.Setenv("PAISA_OIDC_ENABLED", "false")
	assert.False(t, config.IsAuthEnabled())

	webRouter := Build(db, false)
	provReq := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	provRec := httptest.NewRecorder()
	webRouter.ServeHTTP(provRec, provReq)
	require.Equal(t, http.StatusOK, provRec.Code)
	assert.Contains(t, provRec.Body.String(), `"enabled":false`)
}
