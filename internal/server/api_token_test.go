package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApiTokenLifecycleAndAuthMiddleware(t *testing.T) {
	db := openTestDB(t)
	router := Build(db, false)

	// 1. Verify fails without a token even when user_accounts is empty.
	req := httptest.NewRequest(http.MethodGet, "/api/auth/verify-token", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Create a token.
	createReq := httptest.NewRequest(http.MethodPost, "/api/auth/tokens", strings.NewReader(`{"name":"Pixel 8"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusCreated, createRec.Code)

	var created struct {
		ID     uint   `json:"id"`
		Name   string `json:"name"`
		Prefix string `json:"prefix"`
		Token  string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.Equal(t, "Pixel 8", created.Name)
	assert.True(t, strings.HasPrefix(created.Token, "paisa_"))
	assert.NotEmpty(t, created.Prefix)

	// 3. Verify succeeds with X-Auth.
	verifyReq := httptest.NewRequest(http.MethodGet, "/api/auth/verify-token", nil)
	verifyReq.Header.Set("X-Auth", created.Token)
	verifyRec := httptest.NewRecorder()
	router.ServeHTTP(verifyRec, verifyReq)
	assert.Equal(t, http.StatusOK, verifyRec.Code)

	// 4. Protected endpoints accept the API token when user_accounts is configured.
	configWithSingleAccount(t, "alice", "secret")
	protectedNoAuth := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	protectedNoAuthRec := httptest.NewRecorder()
	router.ServeHTTP(protectedNoAuthRec, protectedNoAuth)
	assert.Equal(t, http.StatusUnauthorized, protectedNoAuthRec.Code)

	protectedWithToken := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	protectedWithToken.Header.Set("X-Auth", created.Token)
	protectedWithTokenRec := httptest.NewRecorder()
	router.ServeHTTP(protectedWithTokenRec, protectedWithToken)
	assert.Equal(t, http.StatusOK, protectedWithTokenRec.Code)

	// 5. Revoking via the API token itself is forbidden; revoking via an interactive session succeeds.
	delWithTokReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/auth/tokens/%d", created.ID), nil)
	delWithTokReq.Header.Set("X-Auth", created.Token)
	delWithTokRec := httptest.NewRecorder()
	router.ServeHTTP(delWithTokRec, delWithTokReq)
	assert.Equal(t, http.StatusForbidden, delWithTokRec.Code)

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"alice","password":"secret"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code)
	var sessionCookie *http.Cookie
	for _, ck := range loginRec.Result().Cookies() {
		if ck.Name == sessionCookieName {
			sessionCookie = ck
			break
		}
	}
	require.NotNil(t, sessionCookie)

	delReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/auth/tokens/%d", created.ID), nil)
	delReq.AddCookie(sessionCookie)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	assert.Equal(t, http.StatusOK, delRec.Code)

	verifyAfterDelete := httptest.NewRequest(http.MethodGet, "/api/auth/verify-token", nil)
	verifyAfterDelete.Header.Set("X-Auth", created.Token)
	verifyAfterDeleteRec := httptest.NewRecorder()
	router.ServeHTTP(verifyAfterDeleteRec, verifyAfterDelete)
	assert.Equal(t, http.StatusUnauthorized, verifyAfterDeleteRec.Code)
}
