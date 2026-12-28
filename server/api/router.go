package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
	"eraofarcane/model"
	"eraofarcane/plugin"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SetupRoutes keeps the original local playtest configuration.
func SetupRoutes(mux *http.ServeMux, rm *match.RoomManager) {
	SetupRoutesWithOptions(mux, rm, RouteOptions{TestRooms: true})
}

type RouteOptions struct {
	APIOnly      bool
	TestRooms    bool
	AdventureDir string
}

func SetupRoutesWithOptions(mux *http.ServeMux, rm *match.RoomManager, opts RouteOptions) {
	// API routes (registered before static file handler)
	mux.HandleFunc("GET /api/cards", cardCatalogHandler())
	mux.HandleFunc("/api/deck/validate", handleValidateDeck)
	mux.HandleFunc("GET /api/room/options", handleRoomOptions)
	mux.HandleFunc("/api/room/create", handleCreateRoom(rm, false))
	mux.HandleFunc("GET /api/bots", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(plugin.Profiles())
	})
	mux.HandleFunc("/api/solo/create", handleCreateSoloRoom(rm))
	mux.HandleFunc("/api/tutorial/create", handleCreateTutorialRoom(rm))
	mux.HandleFunc("POST /api/tutorial/leave", handleLeaveTutorialRoom(rm))
	registerAdventure(mux, rm, opts.AdventureDir)
	mux.HandleFunc("/api/room/list", handleListRooms(rm))
	mux.HandleFunc("/api/room/info", handleRoomInfo(rm))
	if opts.TestRooms {
		mux.HandleFunc("/api/test-room/create", handleCreateRoom(rm, true))
		mux.HandleFunc("/api/test-room/add-card", handleTestRoomAddCard(rm))
		mux.HandleFunc("/api/test-room/elements", handleTestRoomElements(rm))
		mux.HandleFunc("/api/test-room/card-state", handleTestRoomCardState(rm))
		mux.HandleFunc("/api/test-room/state", handleTestRoomState(rm))
	} else {
		mux.HandleFunc("/api/test-room/", func(w http.ResponseWriter, _ *http.Request) {
			jsonError(w, "此服务器已关闭后台测试房间", http.StatusForbidden)
		})
	}

	// WebSocket
	mux.HandleFunc("/ws", HandleWebSocket(rm))

	// Serve static files (last, as "/" catches everything). Browser caching can
	// hide frontend fixes during rapid local playtests, so keep these fresh.
	if !opts.APIOnly {
		mux.Handle("/", noCacheStatic(http.FileServer(http.Dir("../web"))))
	}
}

func noCacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Older direct game links may contain a seat ID in their query.
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Cache-Control", "no-store, max-age=0")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}
		next.ServeHTTP(w, r)
	})
}

// The supported pool and its printed rule metadata are fixed for the life
// of a server. Share the bytes, never a player's instance or cost modifiers.
func cardCatalogHandler() http.HandlerFunc {
	catalog := sync.OnceValues(func() ([]byte, string) {
		body, err := marshalCardCatalog()
		if err != nil {
			return nil, ""
		}
		return body, fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	})
	return func(w http.ResponseWriter, r *http.Request) {
		body, etag := catalog()
		if body == nil {
			jsonError(w, "card catalog unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", etag)
		http.ServeContent(w, r, "cards.json", time.Time{}, bytes.NewReader(body))
	}
}

func marshalCardCatalog() ([]byte, error) {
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
	return json.Marshal(response)
}

// Leave io.EOF distinguishable for endpoints where an empty body is legal.
// Reject extra JSON values before making a change to a room.
func decodeRequest(w http.ResponseWriter, r *http.Request, dest any) error {
	return decodeRequestLimit(w, r, dest, 1<<20)
}

func decodeRequestLimit(w http.ResponseWriter, r *http.Request, dest any, limit int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("expected one JSON value")
	}
	return nil
}

func handleValidateDeck(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		DeckCode string `json:"deck_code"`
		Version  string `json:"version"`
	}
	if err := decodeRequest(w, r, &req); err != nil {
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
	if err := match.ValidateDeckVersion(deck, req.Version); err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Return deck info
	heroCard := cards.PlayableCardDB[deck.HeroID]
	versions := match.RoomVersions(req.Version)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"valid":              true,
		"card_pool":          strings.Join(versions, " · "),
		"supported_versions": versions,
		"hero_name":          heroCard.Name,
		"hero_id":            deck.HeroID,
		"main_count":         len(deck.MainDeck),
		"skill_count":        len(deck.SkillPool),
		"extra_count":        len(deck.ExtraDeck),
	})
}

func handleRoomOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"versions":           cards.SupportedVersionNames,
		"turn_seconds":       match.TurnDurations,
		"disconnect_seconds": match.DisconnectDurations,
	})
}

func handleCreateRoom(rm *match.RoomManager, testMode bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req match.RoomRequest
		if err := decodeRequest(w, r, &req); err != nil && err != io.EOF {
			jsonError(w, "房间设置格式不正确", http.StatusBadRequest)
			return
		}
		room, err := rm.CreateMultiplayerRoom(req, testMode)
		if err != nil {
			switch err {
			case match.ErrRoomCapacity, match.ErrDraining:
				roomCreationError(w, err)
			case match.ErrRoomNumberTaken:
				jsonError(w, err.Error(), http.StatusConflict)
			default:
				jsonError(w, err.Error(), http.StatusBadRequest)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			RoomID   string         `json:"room_id"`
			Mode     game.MatchMode `json:"mode"`
			TestMode bool           `json:"test_mode,omitempty"`
			match.RoomOptions
		}{room.ID, room.Mode, room.TestMode, room.Options})
	}
}

func roomCreationError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if err == match.ErrRoomCapacity || err == match.ErrDraining {
		code = http.StatusServiceUnavailable
	}
	jsonError(w, err.Error(), code)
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
		if err := decodeRequest(w, r, &req); err != nil {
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
		if err := decodeRequest(w, r, &req); err != nil {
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
			var err error
			if player, err = strconv.Atoi(raw); err != nil {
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
		if err := decodeRequest(w, r, &req); err != nil {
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
			if room.IsTutorial() || room.IsAdventure() {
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
		if room == nil || room.IsAdventure() {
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
