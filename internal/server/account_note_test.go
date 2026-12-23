package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountNotesHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openTestDB(t)

	router := gin.New()
	router.GET("/api/account_notes", func(c *gin.Context) { GetAllAccountNotes(db, c) })
	router.GET("/api/account_notes/:account", func(c *gin.Context) { GetAccountNote(db, c) })
	router.POST("/api/account_notes/upsert", func(c *gin.Context) { UpsertAccountNote(db, c) })
	router.POST("/api/account_notes/delete", func(c *gin.Context) { DeleteAccountNote(db, c) })

	// Missing account note returns found: false
	req, _ := http.NewRequest(http.MethodGet, "/api/account_notes/Assets:Checking:SBI", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var getResp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &getResp))
	assert.Equal(t, false, getResp["found"])

	// Upsert invalid JSON returns 400
	badReq, _ := http.NewRequest(http.MethodPost, "/api/account_notes/upsert", bytes.NewBufferString(`{}`))
	badReq.Header.Set("Content-Type", "application/json")
	wBad := httptest.NewRecorder()
	router.ServeHTTP(wBad, badReq)
	assert.Equal(t, http.StatusBadRequest, wBad.Code)

	// Upsert valid note
	body, _ := json.Marshal(accountNoteRequest{Account: "Assets:Checking:SBI", Note: "Primary salary account"})
	upReq, _ := http.NewRequest(http.MethodPost, "/api/account_notes/upsert", bytes.NewReader(body))
	upReq.Header.Set("Content-Type", "application/json")
	wUp := httptest.NewRecorder()
	router.ServeHTTP(wUp, upReq)
	assert.Equal(t, http.StatusOK, wUp.Code)

	// GetAllAccountNotes returns 1 note
	allReq, _ := http.NewRequest(http.MethodGet, "/api/account_notes", nil)
	wAll := httptest.NewRecorder()
	router.ServeHTTP(wAll, allReq)
	assert.Equal(t, http.StatusOK, wAll.Code)
	var allResp struct {
		AccountNotes []struct {
			Account string `json:"account"`
			Note    string `json:"note"`
		} `json:"account_notes"`
	}
	require.NoError(t, json.Unmarshal(wAll.Body.Bytes(), &allResp))
	require.Len(t, allResp.AccountNotes, 1)
	assert.Equal(t, "Primary salary account", allResp.AccountNotes[0].Note)

	// Delete note
	delBody, _ := json.Marshal(map[string]string{"account": "Assets:Checking:SBI"})
	delReq, _ := http.NewRequest(http.MethodPost, "/api/account_notes/delete", bytes.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/json")
	wDel := httptest.NewRecorder()
	router.ServeHTTP(wDel, delReq)
	assert.Equal(t, http.StatusOK, wDel.Code)

	// Verify deleted
	wAfter := httptest.NewRecorder()
	router.ServeHTTP(wAfter, req)
	require.NoError(t, json.Unmarshal(wAfter.Body.Bytes(), &getResp))
	assert.Equal(t, false, getResp["found"])
}
