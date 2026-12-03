package api

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
	"eraofarcane/model"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
)

// SetupRoutes configures all HTTP routes
func SetupRoutes(mux *http.ServeMux, rm *match.RoomManager) {
	// API routes (registered before static file handler)
	mux.HandleFunc("/api/cards", handleGetCards)
	mux.HandleFunc("/api/deck/validate", handleValidateDeck)
	mux.HandleFunc("/api/room/create", handleCreateRoom(rm))
	mux.HandleFunc("/api/solo/create", handleCreateSoloRoom(rm))
	mux.HandleFunc("/api/tutorial/create", handleCreateTutorialRoom(rm))
	mux.HandleFunc("/api/room/list", handleListRooms(rm))
	mux.HandleFunc("/api/room/info", handleRoomInfo(rm))
	mux.HandleFunc("/api/test-room/create", handleCreateTestRoom(rm))
	mux.HandleFunc("/api/test-room/add-card", handleTestRoomAddCard(rm))
	mux.HandleFunc("/api/test-room/elements", handleTestRoomElements(rm))
	mux.HandleFunc("/api/test-room/card-state", handleTestRoomCardState(rm))
	mux.HandleFunc("/api/test-room/state", handleTestRoomState(rm))

	// WebSocket
	mux.HandleFunc("/ws", HandleWebSocket(rm))

	// Serve static files (last, as "/" catches everything). Browser caching can
	// hide frontend fixes during rapid local playtests, so keep these fresh.
	mux.Handle("/", noCacheStatic(http.FileServer(http.Dir("../web"))))
}

func noCacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Cache-Control", "no-store, max-age=0")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}
		next.ServeHTTP(w, r)
	})
}

func handleGetCards(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	response := make(map[string]map[string]any, len(cards.PlayableCardDB))
	for id, card := range cards.PlayableCardDB {
		entry := map[string]any{
			"number":           card.Number,
			"type":             card.Type,
			"name":             card.Name,
			"category":         card.Category,
			"tag":              card.Tag,
			"description":      card.Description,
			"quote":            card.Quote,
			"elements_cost":    card.ElementsCost,
			"elements_gain":    card.ElementsGain,
			"elements_expense": card.ElementsExpense,
			"version_number":   card.VersionNum,
			"version_name":     card.VersionName,
			"attack":           card.Attack,
			"life":             card.Life,
			"duration":         card.Duration,
			"power":            card.Power,
			"spawns":           card.Spawns,
			"output_path":      card.OutputPath,
		}
		if len(card.EffectCategories) > 0 {
			entry["effect_categories"] = card.EffectCategories
		}
		if len(card.EffectOptionality) > 0 {
			entry["effect_optionality"] = card.EffectOptionality
		}
		for key, value := range game.CardRuleInfo(card) {
			entry[key] = value
		}
		response[id] = entry
	}
	json.NewEncoder(w).Encode(response)
}

func handleValidateDeck(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		DeckCode string `json:"deck_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	deck, err := model.ParseDeckCode(req.DeckCode)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := deck.Validate(cards.PlayableCardDB); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Return deck info
	heroCard := cards.PlayableCardDB[deck.HeroID]
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"valid":       true,
		"card_pool":   cards.BaseVersionName,
		"hero_name":   heroCard.Name,
		"hero_id":     deck.HeroID,
		"main_count":  len(deck.MainDeck),
		"skill_count": len(deck.SkillPool),
		"extra_count": len(deck.ExtraDeck),
	})
}

func handleCreateRoom(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		room, err := createRequestedRoom(w, r, rm, false)
		if err != nil {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"room_id": room.ID,
			"mode":    room.Mode,
		})
	}
}

func handleCreateTestRoom(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		room, err := createRequestedRoom(w, r, rm, true)
		if err != nil {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"room_id":   room.ID,
			"test_mode": true,
			"mode":      room.Mode,
		})
	}
}

func createRequestedRoom(w http.ResponseWriter, r *http.Request, rm *match.RoomManager, testMode bool) (*match.Room, error) {
	var req struct {
		Mode game.MatchMode `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		jsonError(w, "invalid room options", http.StatusBadRequest)
		return nil, err
	}
	switch req.Mode {
	case game.ModeTeams:
		return rm.CreateTeamRoom(testMode), nil
	case "", game.ModeDuel:
		if testMode {
			return rm.CreateTestRoom(), nil
		}
		return rm.CreateRoom(), nil
	default:
		jsonError(w, "invalid room mode", http.StatusBadRequest)
		return nil, fmt.Errorf("invalid room mode")
	}
}

type testRoomRequest struct {
	RoomID string `json:"room_id"`
	Player int    `json:"player"`
}

func testRoomFromRequest(rm *match.RoomManager, req testRoomRequest) (*match.Room, bool, string, int) {
	if req.RoomID == "" {
		return nil, false, "missing room id", http.StatusBadRequest
	}
	room := rm.GetRoom(req.RoomID)
	if room == nil {
		return nil, false, "room not found", http.StatusNotFound
	}
	if !room.TestMode {
		return nil, false, "room is not a test room", http.StatusForbidden
	}
	_, started := room.StartedEngine()
	if !started {
		return nil, false, "game is not started", http.StatusConflict
	}
	if req.Player < 0 || req.Player >= room.Capacity() {
		return nil, false, "invalid player", http.StatusBadRequest
	}
	return room, true, "", 0
}

func handleTestRoomAddCard(rm *match.RoomManager) http.HandlerFunc {
	type request struct {
		testRoomRequest
		CardNumber string `json:"card_number"`
		Zone       string `json:"zone"`
		Count      int    `json:"count"`
		Col        int    `json:"col"`
		Row        int    `json:"row"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		room, ok, message, code := testRoomFromRequest(rm, req.testRoomRequest)
		if !ok {
			jsonError(w, message, code)
			return
		}
		engine := room.EngineSnapshot()
		if engine == nil {
			jsonError(w, "game is not started", http.StatusConflict)
			return
		}
		if err := engine.DebugAddCardAt(req.Player, req.CardNumber, req.Zone, req.Count, req.Col, req.Row); err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		room.BroadcastState()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}
}

func handleTestRoomCardState(rm *match.RoomManager) http.HandlerFunc {
	type request struct {
		testRoomRequest
		game.DebugCardMutation
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		room, ok, message, code := testRoomFromRequest(rm, req.testRoomRequest)
		if !ok {
			jsonError(w, message, code)
			return
		}
		engine := room.EngineSnapshot()
		if engine == nil {
			jsonError(w, "game is not started", http.StatusConflict)
			return
		}
		if err := engine.DebugMutateCard(req.Player, req.DebugCardMutation); err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		room.BroadcastState()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}
}

func handleTestRoomState(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		player := 0
		if raw := r.URL.Query().Get("player"); raw != "" {
			if _, err := fmt.Sscanf(raw, "%d", &player); err != nil {
				jsonError(w, "invalid player", http.StatusBadRequest)
				return
			}
		}
		req := testRoomRequest{RoomID: r.URL.Query().Get("room_id"), Player: player}
		room, ok, message, code := testRoomFromRequest(rm, req)
		if !ok {
			jsonError(w, message, code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		engine := room.EngineSnapshot()
		if engine == nil {
			jsonError(w, "game is not started", http.StatusConflict)
			return
		}
		json.NewEncoder(w).Encode(engine.GetStateForPlayer(player))
	}
}

func handleTestRoomElements(rm *match.RoomManager) http.HandlerFunc {
	type request struct {
		testRoomRequest
		Elements map[string]int `json:"elements"`
		Mode     string         `json:"mode"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		room, ok, message, code := testRoomFromRequest(rm, req.testRoomRequest)
		if !ok {
			jsonError(w, message, code)
			return
		}
		engine := room.EngineSnapshot()
		if engine == nil {
			jsonError(w, "game is not started", http.StatusConflict)
			return
		}
		if err := engine.DebugUpdateElements(req.Player, req.Elements, req.Mode); err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		room.BroadcastState()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}
}

func handleListRooms(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rooms := rm.ListRooms()
		result := make([]map[string]any, 0, len(rooms))
		for _, room := range rooms {
			if room.IsTutorial() {
				continue
			}
			result = append(result, room.RoomInfo())
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

func handleRoomInfo(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID := r.URL.Query().Get("id")
		if roomID == "" {
			jsonError(w, "missing room id", http.StatusBadRequest)
			return
		}
		room := rm.GetRoom(roomID)
		if room == nil {
			jsonError(w, "room not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(room.RoomInfo())
	}
}

func jsonError(w http.ResponseWriter, message string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// GeneratePlayerID generates a random player ID
func GeneratePlayerID() string {
	return fmt.Sprintf("p_%d", rand.Intn(1000000))
}
