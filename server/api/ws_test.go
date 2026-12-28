package api

import (
	"bytes"
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"eraofarcane/match"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const testDeckCode = "4311003 // 1021001 1021001 1021002 1021002 1021004 1021004 1021005 1021005 1021006 1021006 1021007 1021007 1021008 1021008 1021009 1021009 1021010 1021010 1021011 1021011 1021012 1021012 1021013 1021013 1021014 1021014 1021015 1021015 1021016 1021016 // 3321002 3021008 3021009 3021001 3021002 3021003 3021004 3021005 3021006 3021007"

func setupTestServer(t *testing.T) (*httptest.Server, *match.RoomManager) {
	t.Helper()

	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatalf("Failed to load cards: %v", err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}

	rm := match.NewRoomManager()
	mux := http.NewServeMux()
	SetupRoutes(mux, rm)

	server := httptest.NewServer(mux)
	return server, rm
}

func connectWS(t *testing.T, server *httptest.Server, roomID, playerID, playerName string) *websocket.Conn {
	t.Helper()

	import_net_url := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, " ", "%20"), "/", "%2F")
	}
	_ = import_net_url

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/ws?room=" + roomID + "&player_id=" + playerID + "&player_name=" + playerName + "&deck_code=" + strings.ReplaceAll(testDeckCode, " ", "%20")

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WebSocket dial failed: %v", err)
	}
	// Fixture requests can queue several full states before the test reads them.
	if tcp, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
		if err := tcp.SetReadBuffer(1 << 20); err != nil {
			t.Fatalf("set WebSocket test receive buffer: %v", err)
		}
	}
	return conn
}

func connectSpectatorWS(t *testing.T, server *httptest.Server, roomID, spectatorID, spectatorName string) *websocket.Conn {
	t.Helper()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/ws?room=" + roomID + "&player_id=" + spectatorID + "&player_name=" + spectatorName + "&role=spectator"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Spectator WebSocket dial failed: %v", err)
	}
	return conn
}

func readMessage(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read message: %v", err)
	}
	var result map[string]any
	json.Unmarshal(msg, &result)
	return result
}

func sendAction(t *testing.T, conn *websocket.Conn, action string, data map[string]any) {
	t.Helper()
	msg := map[string]any{"action": action, "data": data}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to send action: %v", err)
	}
}

func readMatchingMessage(t *testing.T, conn *websocket.Conn, matches func(map[string]any) bool) map[string]any {
	t.Helper()
	for range 32 {
		message := readMessage(t, conn)
		if matches(message) {
			return message
		}
	}
	t.Fatal("expected WebSocket message did not arrive")
	return nil
}

func readRoomEvent(t *testing.T, conn *websocket.Conn, name string, matches func(map[string]any) bool) map[string]any {
	t.Helper()
	msg := readMatchingMessage(t, conn, func(msg map[string]any) bool {
		event, _ := msg["event"].(map[string]any)
		data, _ := event["data"].(map[string]any)
		return event["type"] == name && (matches == nil || matches(data))
	})
	return msg["event"].(map[string]any)["data"].(map[string]any)
}

func TestWebSocketDuelReadinessAndGameFlow(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()

	// Create a room
	room := rm.CreateRoom()
	roomID := room.ID
	t.Logf("Created room: %s", roomID)

	// Player 1 connects
	conn1 := connectWS(t, server, roomID, "p1", "Player1")
	defer conn1.Close()

	msg1 := readMessage(t, conn1) // "joined" message
	t.Logf("P1 joined: %v", msg1["type"])
	if msg1["type"] != "joined" {
		t.Fatalf("Expected 'joined', got %v", msg1["type"])
	}

	// Player 2 fills the room, which must still wait for both ready actions.
	conn2 := connectWS(t, server, roomID, "p2", "Player2")
	defer conn2.Close()

	readMatchingMessage(t, conn2, func(msg map[string]any) bool { return msg["type"] == "joined" })
	spectator := connectSpectatorWS(t, server, roomID, "spectator", "Watcher")
	defer spectator.Close()
	readMatchingMessage(t, spectator, func(msg map[string]any) bool { return msg["type"] == "joined" })

	assertLobby := func(p1Ready, p2Ready bool) {
		t.Helper()
		view := readRoomEvent(t, spectator, "room_update", func(data map[string]any) bool {
			players, _ := data["players"].([]any)
			return len(players) == 2 &&
				players[0].(map[string]any)["ready"] == p1Ready &&
				players[1].(map[string]any)["ready"] == p2Ready
		})
		if view["requires_ready"] != true || view["is_started"] != false || room.EngineSnapshot() != nil {
			t.Fatal("the duel started without two ready players")
		}
		cover := view["players"].([]any)[0].(map[string]any)["hero"].(map[string]any)
		if cover["number"] != "4311003" || cover["output_path"] == "" {
			t.Fatalf("waiting player needs public hero artwork, got %v", cover)
		}
	}
	assertLobby(false, false)
	sendAction(t, conn1, "room_ready", map[string]any{"ready": true})
	assertLobby(true, false)
	sendAction(t, conn1, "room_ready", map[string]any{"ready": false})
	assertLobby(false, false)
	sendAction(t, conn2, "room_ready", map[string]any{"ready": true})
	assertLobby(false, true)
	sendAction(t, conn1, "room_ready", map[string]any{"ready": true})
	for _, conn := range []*websocket.Conn{conn1, conn2, spectator} {
		readRoomEvent(t, conn, "state_sync", func(state map[string]any) bool { return state["phase"] == "mulligan" })
	}

	sendAction(t, conn1, "mulligan", map[string]any{"keep": true})
	sendAction(t, conn2, "mulligan", map[string]any{"keep": true})
	state := readRoomEvent(t, conn1, "state_sync", func(state map[string]any) bool { return state["phase"] == "main" })
	sendAction(t, conn1, "set_trigger_order", map[string]any{"manual": true})
	view := readRoomEvent(t, conn1, "state_sync", func(state map[string]any) bool { return state["phase"] == "main" })
	if view["you"].(map[string]any)["manual_trigger_order"] != false {
		t.Fatal("legacy client enabled manual ordering")
	}
	turn := state["current_turn"]
	active := conn1
	if turn == float64(1) {
		active = conn2
	}
	sendAction(t, active, "end_turn", map[string]any{})
	readRoomEvent(t, conn1, "state_sync", func(state map[string]any) bool {
		return state["phase"] == "main" && state["current_turn"] != turn
	})
}

func TestWebSocketTeamLobbyManagesBotSeatsAndStartsMixedMatch(t *testing.T) {
	checkLobbyBotMatch(t, game.ModeTeams)
}

func TestWebSocketDuelLobbyInvitesBotAndResumesMatch(t *testing.T) {
	checkLobbyBotMatch(t, game.ModeDuel)
}

func checkLobbyBotMatch(t *testing.T, mode game.MatchMode) {
	t.Helper()
	server, rm := setupTestServer(t)
	defer server.Close()
	bot.Install(t, bot.DawnProfileID, bot.ThunderlightProfileID)
	room, err := rm.CreateMultiplayerRoom(match.RoomRequest{Mode: mode}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer rm.RemoveRoom(room.ID)
	human := connectWS(t, server, room.ID, "human", "Human")
	defer human.Close()
	spectator := connectSpectatorWS(t, server, room.ID, "watcher", "Watcher")
	defer spectator.Close()
	for _, conn := range []*websocket.Conn{human, spectator} {
		readMatchingMessage(t, conn, func(msg map[string]any) bool { return msg["type"] == "joined" })
	}
	check := func(conn *websocket.Conn, action string, data map[string]any, allowed bool) {
		t.Helper()
		if err := conn.WriteJSON(map[string]any{"action": action, "data": data, "request_id": action}); err != nil {
			t.Fatal(err)
		}
		msg := readMatchingMessage(t, conn, func(msg map[string]any) bool {
			return msg["type"] == "action_result" && msg["request_id"] == action
		})
		if msg["ok"] != allowed {
			t.Fatalf("%s %v: %v", action, data, msg)
		}
	}
	add := func(slot int, profile string, allowed bool) {
		t.Helper()
		check(human, "room_add_bot", map[string]any{"seat": slot, "profile": profile}, allowed)
	}
	check(spectator, "room_add_bot", map[string]any{"seat": 1, "profile": bot.ProfileID}, false)
	check(human, "room_remove_bot", map[string]any{"seat": 0}, false)
	add(0, bot.ProfileID, false)
	add(1, "unknown", false)
	if mode == game.ModeDuel {
		check(human, "room_move", map[string]any{"seat": 1}, false)
		check(human, "room_ready", map[string]any{"ready": true}, true)
	}
	add(1, bot.DawnProfileID, true)
	lobby := readRoomEvent(t, spectator, "room_update", func(data map[string]any) bool {
		return data["player_count"] == float64(2)
	})
	ai := lobby["players"].([]any)[1].(map[string]any)
	if lobby["requires_ready"] != true || lobby["players"].([]any)[0].(map[string]any)["ready"] != false ||
		ai["slot"] != float64(1) || ai["is_bot"] != true || ai["ready"] != true || ai["id"] != "" ||
		ai["bot_profile"] != bot.DawnProfileID ||
		ai["hero"].(map[string]any)["number"] != "4511003" {
		t.Fatalf("bot seat did not expose selected hero and readiness: %v", ai)
	}
	check(spectator, "room_remove_bot", map[string]any{"seat": 1}, false)
	check(human, "room_remove_bot", map[string]any{"seat": 1}, true)
	readRoomEvent(t, spectator, "room_update", func(data map[string]any) bool {
		return data["player_count"] == float64(1)
	})
	add(1, bot.ProfileID, true)
	if mode == game.ModeTeams {
		add(2, bot.ThunderlightProfileID, true)
		add(3, bot.DawnProfileID, true)
	} else {
		add(2, bot.ThunderlightProfileID, false)
	}
	if room.EngineSnapshot() != nil {
		t.Fatal("ready bots must wait for the human to ready")
	}
	check(human, "room_ready", map[string]any{"ready": true}, true)
	readRoomEvent(t, human, "state_sync", func(data map[string]any) bool { return data["phase"] == "mulligan" })
	check(human, "room_remove_bot", map[string]any{"seat": 1}, false)
	sendAction(t, human, "mulligan", map[string]any{"keep": true})
	main := readRoomEvent(t, human, "state_sync", func(data map[string]any) bool { return data["phase"] == "main" })
	if mode == game.ModeTeams {
		if main["bot_profile"] != nil || main["local_bot_match"] != nil {
			t.Fatal("team bot counted as a solo opponent")
		}
		return
	}
	assertOpponent := func(view map[string]any) {
		t.Helper()
		if view["bot_opponent"] != true || view["bot_profile"] != bot.ProfileID || view["local_bot_match"] != true {
			t.Fatal("missing duel AI identity")
		}
	}
	assertOpponent(main)
	if view := readRoomEvent(t, spectator, "state_sync", nil); view["bot_profile"] != nil || view["local_bot_match"] != nil {
		t.Fatal("spectator received a personal duel result")
	}
	resumed := connectWS(t, server, room.ID, "human", "Human")
	defer resumed.Close()
	assertOpponent(readRoomEvent(t, resumed, "state_sync", nil))
	sendAction(t, resumed, "surrender", nil)
	assertOpponent(readRoomEvent(t, resumed, "state_sync", func(data map[string]any) bool { return data["phase"] == "game_over" }))
}

func TestWebSocketSpectatorCanWatchWithoutDeck(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()

	room := rm.CreateRoom()
	roomID := room.ID

	conn1 := connectWS(t, server, roomID, "p1", "Player1")
	defer conn1.Close()
	if msg := readMessage(t, conn1); msg["type"] != "joined" {
		t.Fatalf("expected p1 joined, got %v", msg["type"])
	}

	conn2 := connectWS(t, server, roomID, "p2", "Player2")
	defer conn2.Close()
	readMatchingMessage(t, conn2, func(msg map[string]any) bool { return msg["type"] == "joined" })
	sendAction(t, conn1, "room_ready", map[string]any{"ready": true})
	sendAction(t, conn2, "room_ready", map[string]any{"ready": true})
	readRoomEvent(t, conn2, "state_sync", nil)

	spectator := connectSpectatorWS(t, server, roomID, "s1", "Watcher")
	defer spectator.Close()

	joined := readMessage(t, spectator)
	if joined["type"] != "joined" {
		t.Fatalf("expected spectator joined, got %v", joined["type"])
	}
	data := joined["data"].(map[string]any)
	if got := data["slot"]; got != float64(-1) {
		t.Fatalf("spectator should not occupy a player slot, got %v", got)
	}

	stateMsg := readMessage(t, spectator)
	if stateMsg["type"] != "game_event" {
		t.Fatalf("expected state sync event, got %v", stateMsg["type"])
	}
	event := stateMsg["event"].(map[string]any)
	if event["type"] != "state_sync" {
		t.Fatalf("expected state_sync, got %v", event["type"])
	}
	state := event["data"].(map[string]any)
	if state["is_spectator"] != true {
		t.Fatalf("state should be marked as spectator")
	}
	for _, key := range []string{"you", "opponent"} {
		player := state[key].(map[string]any)
		if _, ok := player["hand"]; ok {
			t.Fatalf("%s should not expose hand to spectator", key)
		}
		if _, ok := player["skill_pool"]; ok {
			t.Fatalf("%s should not expose skill pool to spectator", key)
		}
	}

	sendAction(t, spectator, "mulligan", map[string]any{"keep": true})
	errorMsg := readMessage(t, spectator)
	if errorMsg["type"] != "error" {
		t.Fatalf("expected spectator action error, got %v", errorMsg["type"])
	}
	if !strings.Contains(errorMsg["message"].(string), "spectators cannot act") {
		t.Fatalf("unexpected spectator error: %v", errorMsg["message"])
	}
}

func TestWebSocketActionResultCorrelatesRejectedAction(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()

	room := rm.CreateRoom()
	conn := connectWS(t, server, room.ID, "p1", "Player1")
	defer conn.Close()
	if msg := readMessage(t, conn); msg["type"] != "joined" {
		t.Fatalf("expected joined, got %v", msg["type"])
	}

	if err := conn.WriteJSON(map[string]any{
		"action":     "mulligan",
		"data":       map[string]any{"keep": true},
		"request_id": "request-17",
	}); err != nil {
		t.Fatalf("send requested action: %v", err)
	}
	result := readMatchingMessage(t, conn, func(msg map[string]any) bool { return msg["type"] == "action_result" })
	if result["type"] != "action_result" || result["request_id"] != "request-17" || result["ok"] != false {
		t.Fatalf("unexpected action result: %v", result)
	}
	if !strings.Contains(result["message"].(string), "game not started") {
		t.Fatalf("unexpected action error: %v", result["message"])
	}
}

func TestDeckValidationRejectsNonBaseCards(t *testing.T) {
	server, _ := setupTestServer(t)
	defer server.Close()

	reqBody := []byte(`{"deck_code":"4311003 // 1021001 1021001 1211203 1211203 1321002 1321002 1321010 1321010 1321012 1321012 1321013 1321013 1321105 1321105 1321204 1321204 1321205 1321205 1321207 1321207 1321210 1321210 2221205 2221205 2321006 2321006 2321201 2321201 2321202 2321202 // 3221209 3311201 3321002 3321007 3321015 3321106 3321206 3321207 3321208 3321209"}`)
	resp, err := http.Post(server.URL+"/api/deck/validate", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("validate request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected non-base deck to be rejected, got status %d", resp.StatusCode)
	}
}

func TestUnavailablePluginClosesSocketWithReason(t *testing.T) {
	srv, rm := setupTestServer(t)
	defer srv.Close()
	game.RegisterAllCardEffects()
	bot.InstallWithHandler(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	r, err := rm.CreateSoloRoom()
	if err != nil {
		t.Fatal(err)
	}
	defer rm.RemoveRoom(r.ID)
	ws := connectWS(t, srv, r.ID, "human", "human")
	defer ws.Close()
	ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		if _, _, err := ws.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, wsClosePluginUnavailable) {
				t.Fatalf("unexpected close: %v", err)
			}
			return
		}
	}
}
