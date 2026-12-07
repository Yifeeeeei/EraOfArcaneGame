package api

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
	"eraofarcane/model"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// WSConnection represents a WebSocket connection for a player in a room
type WSConnection struct {
	conn     *websocket.Conn
	playerID string
	roomID   string
	slot     int
	mu       sync.Mutex
	queue    func([]byte)
}

// SendJSON sends a JSON message through the WebSocket
func (wsc *WSConnection) SendJSON(v any) error {
	wsc.mu.Lock()
	defer wsc.mu.Unlock()
	if err := wsc.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	return wsc.conn.WriteJSON(v)
}

func (wsc *WSConnection) writeEvent(payload []byte) error {
	wsc.mu.Lock()
	defer wsc.mu.Unlock()
	if err := wsc.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	return wsc.conn.WriteMessage(websocket.TextMessage, payload)
}
func sendActionResult(wsc *WSConnection, requestID string, err error, metadata ...map[string]any) {
	if requestID == "" {
		if err != nil {
			wsc.queueJSON(map[string]any{"type": "error", "message": err.Error()})
		}
		return
	}
	result := map[string]any{
		"type":       "action_result",
		"request_id": requestID,
		"ok":         err == nil,
	}
	if err != nil {
		result["message"] = err.Error()
	}
	for _, fields := range metadata {
		for key, value := range fields {
			result[key] = value
		}
	}
	wsc.queueJSON(result)
}

func (wsc *WSConnection) queueJSON(message any) {
	if encoded, err := json.Marshal(message); err == nil {
		wsc.queue(encoded)
	}
}

// HandleWebSocket handles WebSocket connections for game communication
func HandleWebSocket(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID := r.URL.Query().Get("room")
		playerID := r.URL.Query().Get("player_id")
		playerName := r.URL.Query().Get("player_name")
		deckCode := r.URL.Query().Get("deck_code")
		role := r.URL.Query().Get("role")
		isSpectator := role == "spectator"
		requestedSeat := -1
		if text := r.URL.Query().Get("seat"); !isSpectator && text != "" {
			var err error
			requestedSeat, err = strconv.Atoi(text)
			if err != nil || requestedSeat < 0 {
				http.Error(w, "invalid seat", http.StatusBadRequest)
				return
			}
		}

		if roomID == "" || playerID == "" || playerName == "" || (!isSpectator && deckCode == "") {
			http.Error(w, "missing parameters", http.StatusBadRequest)
			return
		}

		var deck *model.Deck
		if !isSpectator {
			// Parse and validate deck
			var err error
			deck, err = model.ParseDeckCode(deckCode)
			if err != nil {
				http.Error(w, "invalid deck: "+err.Error(), http.StatusBadRequest)
				return
			}
			if err := deck.Validate(cards.PlayableCardDB); err != nil {
				http.Error(w, "invalid deck: "+err.Error(), http.StatusBadRequest)
				return
			}
		}

		// Get or verify room
		room := rm.GetRoom(roomID)
		if room == nil {
			http.Error(w, "room not found", http.StatusNotFound)
			return
		}

		// Upgrade to WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("WebSocket upgrade failed: %v", err)
			return
		}

		wsc := &WSConnection{
			conn:     conn,
			playerID: playerID,
			roomID:   roomID,
			slot:     -1,
		}

		defer conn.Close()
		events := make(chan []byte, 256)
		done := make(chan struct{})
		defer close(done)
		go func() {
			for {
				select {
				case <-done:
					return
				case payload := <-events:
					if wsc.writeEvent(payload) != nil {
						_ = conn.Close()
						return
					}
				}
			}
		}()
		wsc.queue = func(payload []byte) {
			select {
			case <-done:
			case events <- payload:
			default:
				_ = conn.Close()
			}
		}

		// Join room (handles both new join and reconnection)
		var eventMu sync.Mutex
		var lastStateRevision uint64
		sendFn := func(event game.GameEvent) {
			eventMu.Lock()
			defer eventMu.Unlock()
			if event.Type == "state_sync" {
				if revision, ok := event.Data["revision"].(uint64); ok {
					if revision < lastStateRevision {
						return
					}
					lastStateRevision = revision
				}
			}
			msg, err := json.Marshal(map[string]any{
				"type":  "game_event",
				"event": event,
			})
			if err != nil {
				log.Printf("Failed to encode room event: %v", err)
				return
			}
			wsc.queue(msg)
		}

		slot := -1
		isReconnect := false
		var seat match.PlayerSeat
		if isSpectator {
			if err := room.JoinSpectator(playerID, playerName, sendFn); err != nil {
				wsc.SendJSON(map[string]any{"type": "error", "message": err.Error()})
				return
			}
			defer func() {
				room.DisconnectSpectator(playerID)
				log.Printf("Spectator %s disconnected from room %s", playerID, roomID)
			}()
			log.Printf("Spectator %s (%s) joined room %s", playerName, playerID, roomID)
		} else {
			seat, err = room.JoinRoomAt(playerID, playerName, deck, requestedSeat, sendFn)
			if err != nil {
				wsc.SendJSON(map[string]any{"type": "error", "message": err.Error()})
				return
			}
			slot, isReconnect = seat.Slot, seat.Reconnected
			defer func() {
				seat.Disconnect()
				room.BroadcastLobby()
				log.Printf("Player %s disconnected from room %s", playerID, roomID)
			}()
			wsc.slot = slot

			if isReconnect {
				log.Printf("Player %s (%s) reconnected to room %s as slot %d", playerName, playerID, roomID, slot)
			} else {
				log.Printf("Player %s (%s) joined room %s as slot %d", playerName, playerID, roomID, slot)
			}
		}

		// Notify about joining
		wsc.SendJSON(map[string]any{
			"type": "joined",
			"data": map[string]any{
				"room_id":     roomID,
				"slot":        slot,
				"role":        role,
				"room":        room.RoomInfo(),
				"reconnected": isReconnect,
			},
		})
		room.BroadcastLobby()

		if isSpectator {
			if engine := room.EngineSnapshot(); engine != nil {
				stateEvent := game.GameEvent{
					Type:   "state_sync",
					Player: -1,
					Data:   engine.GetStateForSpectator(),
				}
				room.LogStateSync(-1)
				sendFn(stateEvent)
			}
		} else if isReconnect {
			// Send current game state immediately on reconnection
			if engine := room.EngineSnapshot(); engine != nil {
				stateEvent := game.GameEvent{
					Type:   "state_sync",
					Player: slot,
					Data:   room.PlayerStateView(slot),
				}
				room.LogStateSync(slot)
				sendFn(stateEvent)
			}
		} else {
			// If room is full, start the game (first time only)
			if room.ShouldStart() {
				if err := room.StartGame(); err != nil {
					log.Printf("Failed to start game: %v", err)
					wsc.SendJSON(map[string]any{"type": "error", "message": err.Error()})
				} else {
					// Send initial state to connected players and spectators.
					room.BroadcastState()
				}
			}
		}

		// Read loop
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					log.Printf("WebSocket error: %v", err)
				}
				break
			}

			var action game.ActionMessage
			if err := json.Unmarshal(message, &action); err != nil {
				room.LogMalformedClientMessage(slot, playerID, string(message), err)
				wsc.SendJSON(map[string]any{"type": "error", "message": "invalid action format"})
				continue
			}
			if action.Action == "client_log" {
				room.LogClientLog(slot, playerID, action.Data)
				continue
			}
			if isSpectator {
				actionErr := fmt.Errorf("spectators cannot act")
				room.LogActionError(slot, playerID, action, actionErr)
				sendActionResult(wsc, action.RequestID, actionErr)
				continue
			}
			if !seat.IsCurrent() {
				_ = wsc.SendJSON(map[string]any{"type": "error", "message": "此席位已在另一连接打开"})
				break
			}
			switch action.Action {
			case "room_ready", "room_move", "room_add_bot", "room_remove_bot":
				var err error
				if action.Action == "room_ready" {
					if ready, ok := action.Data["ready"].(bool); ok {
						err = seat.SetReady(ready)
					} else {
						err = fmt.Errorf("invalid ready value")
					}
				} else {
					raw, ok := action.Data["seat"].(float64)
					to := int(raw)
					if !ok || raw != float64(to) {
						err = fmt.Errorf("invalid seat")
					} else {
						switch action.Action {
						case "room_move":
							if err = seat.Move(to); err == nil {
								slot = to
								wsc.SendJSON(map[string]any{"type": "room_seat", "data": map[string]any{"slot": slot}})
							}
						case "room_add_bot":
							profile, ok := action.Data["profile"].(string)
							if !ok || profile == "" {
								err = fmt.Errorf("请选择 AI 卡组")
							} else {
								err = seat.AddBot(to, profile)
							}
						case "room_remove_bot":
							err = seat.RemoveBot(to)
						}
					}
				}
				sendActionResult(wsc, action.RequestID, err)
				if err == nil {
					room.BroadcastLobby()
					if room.ShouldStart() && room.StartGame() == nil {
						room.BroadcastState()
					}
				}
				continue
			}
			room.LogClientAction(slot, playerID, action)

			engine := room.EngineSnapshot()
			if engine == nil {
				actionErr := fmt.Errorf("game not started")
				room.LogActionError(slot, playerID, action, actionErr)
				sendActionResult(wsc, action.RequestID, actionErr)
				continue
			}

			revision, executed, actionErr := engine.HandleActionWithRevision(slot, action)
			if actionErr != nil {
				room.LogActionError(slot, playerID, action, actionErr)
			}
			sendActionResult(wsc, action.RequestID, actionErr, map[string]any{
				"revision": revision, "state_advanced": executed,
			})
			// The engine is unlocked here. Broadcast filtered views even on errors:
			// executed errors may mutate state; stale preflight errors need a resync.
			room.BroadcastState()
		}
	}
}
