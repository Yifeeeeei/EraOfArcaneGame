package api

import (
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/match"
	"net/http"
	"strings"
)

// Wins belong to the signed-in seat. Include duels against invited bots and
// older practice games, regardless of the recent-games limit or saved replays.
func (c *Cloud) soloWins(w http.ResponseWriter, r *http.Request) {
	rows, err := c.db.QueryContext(r.Context(), `
		SELECT DISTINCT COALESCE(ai.bot_profile,''), ai.name
		FROM seats me JOIN matches m ON m.id=me.match_id
		JOIN seats ai ON ai.match_id=m.id AND ai.slot=1-me.slot
		WHERE me.username=$1 AND m.mode='1v1' AND m.status='finished'
		AND m.result->>'winner'=me.slot::text
		AND ai.username IS NULL AND starts_with(ai.player_id,'bot_')`, identity(r))
	if err != nil {
		jsonError(w, "读取挑战记录失败", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	// Prior to bot_profile, only the server-assigned bot name was recorded.
	legacy := map[string]string{}
	profiles := bot.Profiles()
	for _, p := range profiles {
		legacy["AI · "+p.Name] = p.ID
	}
	won := map[string]bool{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			jsonError(w, "读取挑战记录失败", http.StatusServiceUnavailable)
			return
		}
		if id == "" {
			id = legacy[strings.Replace(name, "（挑战）", "（强化）", 1)]
		}
		won[id] = true
	}
	if rows.Err() != nil {
		jsonError(w, "读取挑战记录失败", http.StatusServiceUnavailable)
		return
	}
	wins := []string{}
	for _, p := range profiles {
		if won[p.ID] {
			wins = append(wins, p.ID)
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"wins": wins})
}

func handleCreateSoloRoom(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Profile string `json:"profile"`
		}
		if err := decodeRequestLimit(w, r, &req, 4096); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		profile, err := bot.LookupProfile(req.Profile)
		if err != nil {
			jsonError(w, "unknown AI profile", http.StatusBadRequest)
			return
		}
		room, err := rm.CreateSoloRoomWithProfile(profile.ID)
		if err != nil {
			roomCreationError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"room_id": room.ID, "profile": profile.ID, "opponent": profile.Name})
	}
}
