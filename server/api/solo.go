package api

import (
	"encoding/json"
	"eraofarcane/match"
	"eraofarcane/plugin"
	"net/http"
)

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
