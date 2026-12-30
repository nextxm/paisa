package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ananthakumaran/paisa/web"
	"github.com/stretchr/testify/require"
)

func TestUIRoutingPrimary(t *testing.T) {
	origIndex := web.Index
	t.Cleanup(func() {
		web.Index = origIndex
	})

	web.Index = "<html><body>primary-ui</body></html>"

	db := openTestDB(t)
	router := Build(db, false)

	for _, path := range []string{"/", "/transactions", "/wealth", "/capture"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, "path=%s", path)
		require.Equal(t, web.Index, w.Body.String(), "path=%s", path)
	}

	// /service-worker.js must not fall through to the SPA HTML fallback.
	req := httptest.NewRequest(http.MethodGet, "/service-worker.js", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.NotContains(t, w.Header().Get("Content-Type"), "text/html")
	require.Contains(t, w.Header().Get("Content-Type"), "application/javascript")
	require.Equal(t, "/", w.Header().Get("Service-Worker-Allowed"))

	// /manifest.webmanifest must be served with manifest+json Content-Type.
	mReq := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	mW := httptest.NewRecorder()
	router.ServeHTTP(mW, mReq)
	require.Equal(t, http.StatusOK, mW.Code)
	require.Contains(t, mW.Header().Get("Content-Type"), "application/manifest+json")
}
