package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/metadata"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const alertStatesMetadataKey = "alert_states"

type AlertState struct {
	Dismissed    bool   `json:"dismissed,omitempty"`
	SnoozedUntil string `json:"snoozed_until,omitempty"`
}

type AlertStateRequest struct {
	Action string   `json:"action"` // "dismiss" | "snooze" | "restore" | "dismiss_all" | "clear_all"
	ID     string   `json:"id,omitempty"`
	IDs    []string `json:"ids,omitempty"`
	Days   int      `json:"days,omitempty"`
}

var alertStateMu sync.Mutex

func pruneExpiredAlertStates(states map[string]AlertState, now time.Time) map[string]AlertState {
	out := make(map[string]AlertState, len(states))
	for id, st := range states {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if st.Dismissed {
			out[id] = AlertState{Dismissed: true}
			continue
		}
		if st.SnoozedUntil != "" {
			if t, err := time.Parse(time.RFC3339, st.SnoozedUntil); err == nil && t.After(now) {
				out[id] = AlertState{SnoozedUntil: st.SnoozedUntil}
			}
		}
	}
	return out
}

func loadAlertStates(db *gorm.DB, now time.Time) map[string]AlertState {
	raw, err := metadata.GetOrDefault(db, alertStatesMetadataKey, "")
	if err != nil || strings.TrimSpace(raw) == "" {
		return map[string]AlertState{}
	}
	var states map[string]AlertState
	if err := json.Unmarshal([]byte(raw), &states); err != nil || states == nil {
		return map[string]AlertState{}
	}
	return pruneExpiredAlertStates(states, now)
}

func saveAlertStates(db *gorm.DB, states map[string]AlertState) error {
	payload, err := json.Marshal(states)
	if err != nil {
		return err
	}
	return metadata.Set(db, alertStatesMetadataKey, string(payload))
}

func applyAlertStateAction(states map[string]AlertState, req AlertStateRequest, now time.Time) (map[string]AlertState, string) {
	next := pruneExpiredAlertStates(states, now)
	switch req.Action {
	case "dismiss":
		id := strings.TrimSpace(req.ID)
		if id == "" {
			return nil, "id is required for dismiss"
		}
		next[id] = AlertState{Dismissed: true}
	case "snooze":
		id := strings.TrimSpace(req.ID)
		if id == "" {
			return nil, "id is required for snooze"
		}
		days := req.Days
		if days <= 0 {
			days = 7
		}
		if days > 365 {
			days = 365
		}
		next[id] = AlertState{SnoozedUntil: now.AddDate(0, 0, days).Format(time.RFC3339)}
	case "restore":
		id := strings.TrimSpace(req.ID)
		if id == "" {
			return nil, "id is required for restore"
		}
		delete(next, id)
	case "dismiss_all":
		for _, rawID := range req.IDs {
			id := strings.TrimSpace(rawID)
			if id != "" {
				next[id] = AlertState{Dismissed: true}
			}
		}
	case "clear_all":
		return map[string]AlertState{}, ""
	default:
		return nil, "invalid action"
	}
	return next, ""
}

func HandleGetAlertStates(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		alertStateMu.Lock()
		defer alertStateMu.Unlock()
		states := loadAlertStates(db, time.Now())
		c.JSON(http.StatusOK, gin.H{"states": states})
	}
}

func HandleUpdateAlertStates(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req AlertStateRequest
		if !BindJSONOrError(c, &req) {
			return
		}
		alertStateMu.Lock()
		defer alertStateMu.Unlock()

		now := time.Now()
		current := loadAlertStates(db, now)
		next, errMsg := applyAlertStateAction(current, req, now)
		if errMsg != "" {
			RespondError(c, http.StatusBadRequest, ErrCodeInvalidRequest, errMsg)
			return
		}
		if err := saveAlertStates(db, next); err != nil {
			RespondError(c, http.StatusInternalServerError, ErrCodeInternalError, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"states": next})
	}
}
