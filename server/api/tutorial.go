package api

import (
	"encoding/json"
	"eraofarcane/game"
	"eraofarcane/match"
	"errors"
	"net/http"
)

func handleCreateTutorialRoom(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		lesson := r.URL.Query().Get("lesson_id")
		if lesson == "" {
			lesson = game.TutorialLessonID
		}
		room, owner, code, err := rm.CreateTutorialRoom(lesson)
		if errors.Is(err, game.ErrUnknownLesson) {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			roomCreationError(w, err)
			return
		}
		room.BindOwner(identity(r))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"room_id": room.ID, "player_id": owner, "deck_code": code, "lesson_id": lesson})
	}
}

func handleLeaveTutorialRoom(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RoomID     string `json:"room_id"`
			PlayerID   string `json:"player_id"`
			LeaveToken string `json:"tutorial_leave_token"`
		}
		if err := decodeRequestLimit(w, r, &req, 4096); err != nil || req.RoomID == "" || req.PlayerID == "" {
			jsonError(w, "invalid tutorial seat", http.StatusBadRequest)
			return
		}
		rm.CloseTutorial(req.RoomID, req.PlayerID, identity(r), req.LeaveToken)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	}
}
