package api

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/internal/agentprofile"
	"eraofarcane/match"
	"eraofarcane/model"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Browsers can negotiate per-message deflate without context takeover. Large
// four-seat snapshots contain many repeated card fields. CLI clients that do
// not request the extension keep using uncompressed messages.
var upgrader = websocket.Upgrader{EnableCompression: true}

const (
	wsJoinTimeout            = 10 * time.Second
	wsJoinLimit              = 16 << 10
	wsHandshakeTimeout       = 5 * time.Second
	wsWriteTimeout           = 20 * time.Second
	wsPingInterval           = 30 * time.Second
	wsPongTimeout            = 3 * wsPingInterval
	wsReadLimit              = 1 << 20
	wsCloseReplaced          = 4001
	wsClosePluginUnavailable = 4002
)

// WSConnection represents a WebSocket connection for a player in a room
type WSConnection struct {
	conn   *websocket.Conn
	events chan []byte
	cause  atomic.Value // first local transport failure, never peer-provided text
}

// Only the join handshake writes synchronously. Concurrent broadcasts queue
// until the client knows its role and seat.
func (wsc *WSConnection) writeHandshake(v any) error {
	if err := wsc.conn.SetWriteDeadline(time.Now().Add(wsHandshakeTimeout)); err != nil {
		return err
	}
	return wsc.conn.WriteJSON(v)
}

func (wsc *WSConnection) rejectJoin(err error) {
	msg := map[string]any{"type": "error", "message": err.Error()}
	if errors.Is(err, match.ErrSeatExpired) {
		msg["code"] = "seat_expired"
	}
	_ = wsc.writeHandshake(msg)
}

func (wsc *WSConnection) recordFailure(operation string, err error) {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		operation += " timeout"
	} else if err != nil {
		operation += " failed"
	}
	wsc.cause.CompareAndSwap(nil, operation)
}

func (wsc *WSConnection) disconnectReason() string {
	if reason, ok := wsc.cause.Load().(string); ok {
		return reason
	}
	return "closed"
}

func (wsc *WSConnection) writeLoop(done <-chan match.ConnectionEnd) {
	defer wsc.conn.Close()
	ping := time.NewTicker(wsPingInterval)
	defer ping.Stop()
	for {
		select {
		case reason := <-done:
			if reason == match.ConnectionPluginUnavailable {
				wsc.recordFailure("plugin unavailable", nil)
				_ = wsc.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(wsClosePluginUnavailable, "plugin unavailable"), time.Now().Add(wsHandshakeTimeout))
			} else if reason == match.ConnectionReplaced {
				wsc.recordFailure("connection replaced", nil)
				_ = wsc.conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(wsCloseReplaced, "connection replaced"), time.Now().Add(wsHandshakeTimeout))
			}
			return
		case <-ping.C:
			if err := wsc.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(wsWriteTimeout)); err != nil {
				wsc.recordFailure("ping", err)
				return
			}
		case payload := <-wsc.events:
			wsc.conn.EnableWriteCompression(len(payload) >= 1024)
			err := wsc.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err == nil {
				err = wsc.conn.WriteMessage(websocket.TextMessage, payload)
			}
			if err != nil {
				wsc.recordFailure("write", err)
				return
			}
		}
	}
}

func (wsc *WSConnection) queue(payload []byte) {
	select {
	case wsc.events <- payload:
	default:
		// Do not block an engine callback or silently skip part of a turn.
		wsc.recordFailure("send queue full", nil)
		_ = wsc.conn.Close()
	}
}

// Gorilla's frame limit applies to wire bytes. Also bound the decoded size
// when the browser negotiated compression.
func readActionMessage(conn *websocket.Conn) ([]byte, error) {
	_, reader, err := conn.NextReader()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(reader, wsReadLimit+1))
	if len(raw) > wsReadLimit {
		return nil, websocket.ErrReadLimit
	}
	return raw, err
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

// Browsers send private fields after upgrading so they stay out of HTTP
// request logs. Legacy CLI clients and older pages still join via query parameters.
type wsJoin struct {
	IsBot      bool   `json:"is_bot"`
	BotProfile string `json:"bot_profile"`
	Type       string `json:"type"`
	PlayerID   string `json:"player_id"`
	PlayerName string `json:"player_name"`
	DeckCode   string `json:"deck_code"`
	Role       string `json:"role"`
	Seat       string `json:"seat"`
	Resume     bool   `json:"resume"`
	MatchID    string `json:"match_id"`

	requestedSeat int
	deck          *model.Deck
	room          *match.Room
}

func (j *wsJoin) readFrame(conn *websocket.Conn) error {
	if err := conn.SetReadDeadline(time.Now().Add(wsJoinTimeout)); err != nil {
		return fmt.Errorf("unable to read join frame")
	}
	kind, reader, err := conn.NextReader()
	if err != nil || kind != websocket.TextMessage {
		return fmt.Errorf("expected join frame")
	}
	// SetReadLimit would send a close frame before we can explain the error.
	// Limit the whole message, including any continuation frames, instead.
	raw, err := io.ReadAll(io.LimitReader(reader, wsJoinLimit+1))
	if err != nil {
		return fmt.Errorf("incomplete join frame")
	}
	if len(raw) > wsJoinLimit {
		return fmt.Errorf("join frame too large")
	}
	if json.Unmarshal(raw, j) != nil || j.Type != "join" {
		return fmt.Errorf("invalid join frame")
	}
	return nil
}

func (j *wsJoin) validate(roomID string) (int, error) {
	spectator := j.Role == "spectator"
	profile, err := agentprofile.Normalize(j.IsBot, j.BotProfile)
	if err != nil {
		return http.StatusBadRequest, err
	}
	if spectator && j.IsBot {
		return http.StatusBadRequest, errors.New("spectators cannot declare a controller")
	}
	j.BotProfile = profile
	if j.Resume {
		// The room already holds the name, deck and current seat.
		if spectator || j.room == nil || j.PlayerID == "" {
			return http.StatusNotFound, match.ErrSeatExpired
		}
		return http.StatusOK, nil
	}
	j.requestedSeat = -1
	if !spectator && j.Seat != "" {
		seat, err := strconv.Atoi(j.Seat)
		if err != nil || seat < 0 {
			return http.StatusBadRequest, fmt.Errorf("invalid seat")
		}
		j.requestedSeat = seat
	}
	if roomID == "" || j.PlayerID == "" || j.PlayerName == "" || (!spectator && j.DeckCode == "") {
		return http.StatusBadRequest, fmt.Errorf("missing parameters")
	}
	if !spectator {
		deck, err := model.ParseDeckCode(j.DeckCode)
		if err != nil {
			return http.StatusBadRequest, fmt.Errorf("invalid deck: %w", err)
		}
		if err := deck.Validate(cards.PlayableCardDB); err != nil {
			return http.StatusBadRequest, fmt.Errorf("invalid deck: %w", err)
		}
		j.deck = deck
	}
	if j.room == nil {
		return http.StatusNotFound, fmt.Errorf("room not found")
	}
	// Give legacy query clients the same validation message before upgrading.
	if !spectator {
		if err := match.ValidateDeckVersion(j.deck, j.room.Options.Version); err != nil {
			return http.StatusBadRequest, err
		}
	}
	return http.StatusOK, nil
}

// HandleWebSocket handles WebSocket connections for game communication
func HandleWebSocket(rm *match.RoomManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		roomID := query.Get("room")
		frameJoin := query.Get("join") == "frame"
		var join wsJoin
		if !frameJoin {
			join = wsJoin{
				room:     rm.GetRoom(roomID),
				PlayerID: query.Get("player_id"), PlayerName: query.Get("player_name"),
				DeckCode: query.Get("deck_code"), Role: query.Get("role"), Seat: query.Get("seat"),
			}
			if query.Has("resume") {
				resume, err := strconv.ParseBool(query.Get("resume"))
				if err != nil {
					http.Error(w, "invalid resume", http.StatusBadRequest)
					return
				}
				join.Resume = resume
			}
			if status, err := join.validate(roomID); err != nil {
				http.Error(w, err.Error(), status)
				return
			}
		}

		// Upgrade to WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("WebSocket upgrade failed: %v", err)
			return
		}

		defer conn.Close()
		conn.SetReadLimit(wsReadLimit)
		wsc := &WSConnection{conn: conn}
		if frameJoin {
			err := join.readFrame(conn)
			// Authenticate and attach to the same room even if its number is reused.
			join.room = rm.GetRoom(roomID)
			if user := identity(r); err == nil && user != "" && join.room != nil {
				requested := join.PlayerID
				join.PlayerID, err = join.room.AccountPlayer(user, join.Role == "spectator")
				// A tutorial has no persistent match ID. Its private seat
				// distinguishes attempts by the same account in a reused room.
				if (join.room.IsTutorial() || strings.HasPrefix(requested, match.TutorialPlayerPrefix)) && requested != join.PlayerID {
					err = match.ErrSeatExpired
				}
				if join.Resume && join.MatchID != "" && join.room.RoomInfo()["match_id"] != join.MatchID {
					err = match.ErrSeatExpired
				}
			}
			if err == nil {
				_, err = join.validate(roomID)
			}
			if err != nil {
				wsc.rejectJoin(err)
				return
			}
		}
		room := join.room
		playerID, playerName := join.PlayerID, join.PlayerName
		isSpectator := join.Role == "spectator"
		resetReadDeadline := func(string) error {
			return conn.SetReadDeadline(time.Now().Add(wsPongTimeout))
		}
		if err := resetReadDeadline(""); err != nil {
			return
		}
		conn.SetPongHandler(resetReadDeadline)
		wsc.events = make(chan []byte, 256)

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
		var done <-chan match.ConnectionEnd
		if isSpectator {
			viewer, err := room.ConnectSpectator(playerID, playerName, sendFn)
			if err != nil {
				wsc.rejectJoin(err)
				return
			}
			done = viewer.Done
			defer func() {
				viewer.Disconnect()
				room.BroadcastLobby()
				log.Printf("Spectator disconnected from room %s (%s)", roomID, wsc.disconnectReason())
			}()
			log.Printf("Spectator joined room %s", roomID)
		} else {
			if join.Resume {
				seat, err = room.ResumePlayerWithAgent(playerID, join.BotProfile, sendFn)
			} else {
				seat, err = room.JoinRoomWithAgent(playerID, playerName, join.deck, join.requestedSeat, join.BotProfile, sendFn)
			}
			if err != nil {
				wsc.rejectJoin(err)
				return
			}
			slot, isReconnect = seat.Slot, seat.Reconnected
			done = seat.Done
			defer func() {
				seat.Disconnect()
				room.BroadcastLobby()
				log.Printf("Player disconnected from room %s slot %d (%s)", roomID, slot, wsc.disconnectReason())
			}()

			if isReconnect {
				log.Printf("Player reconnected to room %s as slot %d", roomID, slot)
			} else {
				log.Printf("Player joined room %s as slot %d", roomID, slot)
			}
		}

		// Keep transport diagnostics in the room timeline, before disconnect
		// can release the last seat. Never log the peer's close text.
		joinedAt := time.Now()
		var closeCode int
		defer func() {
			reason := wsc.disconnectReason()
			if reason == "plugin unavailable" {
				closeCode = wsClosePluginUnavailable
			} else if reason == "connection replaced" {
				closeCode = wsCloseReplaced
			}
			room.LogPlayerEvent("transport_closed", slot, "", map[string]any{
				"reason":      reason,
				"close_code":  closeCode,
				"duration_ms": time.Since(joinedAt).Milliseconds(),
			})
		}()

		// Notify about joining
		joined := map[string]any{
			"room_id":     roomID,
			"slot":        slot,
			"role":        join.Role,
			"room":        room.RoomInfo(),
			"reconnected": isReconnect,
			"is_bot":      seat.AgentProfile != "",
			"bot_profile": seat.AgentProfile,
		}
		if seat.TutorialLeaveToken != "" {
			joined["tutorial_leave_token"] = seat.TutorialLeaveToken
		}
		if err := wsc.writeHandshake(map[string]any{"type": "joined", "data": joined}); err != nil {
			wsc.recordFailure("join", err)
			return
		}
		go wsc.writeLoop(done)
		room.SyncLobby(sendFn)

		if isSpectator || isReconnect {
			// The last restored seat starts the clock and refreshes both clients.
			if isSpectator || !seat.FinishRestoreJoin() {
				room.SendState(slot, sendFn)
			}
		} else {
			// If room is full, start the game (first time only)
			if room.ShouldStart() {
				if err := room.StartGame(); err != nil {
					log.Printf("Failed to start game: %v", err)
					wsc.queueJSON(map[string]any{"type": "error", "message": err.Error()})
				} else {
					// Send initial state to connected players and spectators.
					room.BroadcastState()
				}
			}
		}

		// Read loop
		for {
			message, err := readActionMessage(conn)
			if err != nil {
				var closeErr *websocket.CloseError
				if errors.As(err, &closeErr) {
					closeCode = closeErr.Code
				}
				if errors.Is(err, websocket.ErrReadLimit) {
					closeCode = websocket.CloseMessageTooBig
					wsc.recordFailure("message too large", nil)
					_ = conn.WriteControl(websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.CloseMessageTooBig, ""), time.Now().Add(wsHandshakeTimeout))
				} else if !websocket.IsCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					wsc.recordFailure("read", err)
				}
				break
			}

			var action game.ActionMessage
			if err := json.Unmarshal(message, &action); err != nil {
				room.LogMalformedClientMessage(slot, playerID, string(message), err)
				wsc.queueJSON(map[string]any{"type": "error", "message": "invalid action format"})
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
				// The writer owns the closing handshake, including the code
				// telling a replaced browser to stop reconnecting.
				continue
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
								wsc.queueJSON(map[string]any{"type": "room_seat", "data": map[string]any{"slot": slot}})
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
					if room.ShouldStart() {
						if err := room.StartGame(); err == nil {
							room.BroadcastState()
						} else if errors.Is(err, match.ErrDraining) {
							wsc.queueJSON(map[string]any{"type": "error", "message": err.Error()})
						}
					}
				}
				continue
			}
			// Old clients can still send their saved preference. Force automatic
			// ordering at the live boundary; historical journals replay unchanged.
			if action.Action == "set_trigger_order" {
				action.Data = map[string]any{"manual": false}
			}
			room.LogClientAction(slot, playerID, action)

			engine := room.EngineSnapshot()
			if engine == nil {
				actionErr := fmt.Errorf("game not started")
				room.LogActionError(slot, playerID, action, actionErr)
				sendActionResult(wsc, action.RequestID, actionErr)
				continue
			}

			revision, executed, actionErr := seat.HandleAction(action)
			if actionErr != nil {
				room.LogActionError(slot, playerID, action, actionErr)
			}
			sendActionResult(wsc, action.RequestID, actionErr, map[string]any{
				"revision": revision, "state_advanced": executed,
			})
			// Executed errors may mutate the board. Preflight failures leave it
			// untouched, so only the client with the stale view needs a refresh.
			if executed {
				room.BroadcastState()
			} else {
				room.SendState(slot, sendFn)
			}
		}
	}
}
