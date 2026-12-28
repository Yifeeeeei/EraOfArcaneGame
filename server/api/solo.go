package api

import (
	"encoding/json"
	"eraofarcane/match"
	"eraofarcane/plugin"
	"net/http"
	"slices"
	"strings"
)

// Wins belong to the signed-in seat. Include duels against invited bots and
// older practice games, regardless of the recent-games limit or saved replays.
func (c *Cloud) soloWins(w http.ResponseWriter, r *http.Request) {
	rows, err := c.db.QueryContext(r.Context(), `
		SELECT DISTINCT COALESCE(ai.bot_profile, st.bot_profile, ''), ai.name
		FROM seats me JOIN matches m ON m.id=me.match_id
		JOIN seats ai ON ai.match_id=m.id AND ai.slot=1-me.slot
		LEFT JOIN match_stat_seats st ON ai.bot_profile IS NULL AND st.match_id=m.id
			AND st.slot=ai.slot AND st.bot_source IN ('builtin','plugin')
		WHERE me.username=$1 AND m.mode='1v1' AND m.status='finished'
		AND m.result->>'winner'=me.slot::text
		AND ai.username IS NULL AND starts_with(ai.player_id,'bot_')`, identity(r))
	if err != nil {
		jsonError(w, "读取挑战记录失败", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	// The oldest built-in seats predate both profile IDs and match stats.
	// Names must never grant credit for a similarly named third-party AI.
	legacy := map[string]string{}
	for _, p := range plugin.Profiles() {
		if !strings.Contains(p.ID, "/") {
			legacy["AI · "+p.Name] = p.ID
		}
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
		if plugin.ValidID(id) {
			won[id] = true
		}
	}
	if rows.Err() != nil {
		jsonError(w, "读取挑战记录失败", http.StatusServiceUnavailable)
		return
	}
	// A provider can be temporarily offline when the lobby loads. Keep
	// historical IDs and let the client count the currently available ones.
	wins := make([]string, 0, len(won))
	for id := range won {
		wins = append(wins, id)
	}
	slices.Sort(wins)
	w.Header().Set("Cache-Control", "private, no-store")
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
		profile, err := plugin.Lookup(req.Profile)
		if err != nil {
			jsonError(w, "unknown AI profile", http.StatusBadRequest)
			return
		}
		room, err := rm.CreateSoloRoomWithOpponent(profile)
		if err != nil {
			roomCreationError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"room_id": room.ID, "profile": profile.ID, "opponent": profile.Name})
	}
}
