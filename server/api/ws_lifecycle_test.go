package api

import (
	"encoding/json"
	"eraofarcane/match"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWebSocketDuelPresenceAndSharedDeadline(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	grace := 30
	room, err := manager.CreateMultiplayerRoom(match.RoomRequest{
		TurnSeconds: 60, DisconnectSeconds: &grace,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.RemoveRoom(room.ID)
	connect := func(id string) *websocket.Conn {
		t.Helper()
		c := connectWS(t, server, room.ID, id, id)
		t.Cleanup(func() { c.Close() })
		if readMessage(t, c)["type"] != "joined" {
			t.Fatal("join failed")
		}
		return c
	}
	checkPresence := func(c *websocket.Conn, online bool) float64 {
		t.Helper()
		e := readMessage(t, c)["event"].(map[string]any)
		data := e["data"].(map[string]any)
		if e["type"] != "seat_presence" || data["connected"].([]any)[0] != online {
			t.Fatalf("expected seat 0 online=%v, received %v", online, e["type"])
		}
		if online {
			if data["disconnect_deadlines_ms"] != nil {
				t.Fatal("reconnect retained deadline")
			}
			return 0
		}
		end := data["disconnect_deadlines_ms"].([]any)[0].(float64)
		if remain := end - data["server_ms"].(float64); remain <= 0 || remain > 30000 {
			t.Fatalf("unexpected disconnect deadline %v", remain)
		}
		return end
	}
	clock := func(c *websocket.Conn) float64 {
		t.Helper()
		return pr163ReadStateSync(t, c)["turn_clock"].(map[string]any)["deadline_ms"].(float64)
	}
	a, b := connect("a"), connect("b")
	for _, c := range []*websocket.Conn{a, b} {
		sendAction(t, c, "room_ready", map[string]any{"ready": true})
	}
	opening := clock(a)
	if clock(b) != opening {
		t.Fatal("different opening clocks")
	}
	a.Close()
	offline := checkPresence(b, false)
	watch := connectSpectatorWS(t, server, room.ID, "watch", "viewer")
	defer watch.Close()
	if readMessage(t, watch)["type"] != "joined" || checkPresence(watch, false) != offline || clock(watch) != opening {
		t.Fatal("late viewer missing original deadlines")
	}
	a = connect("a")
	for _, c := range []*websocket.Conn{a, b, watch} {
		checkPresence(c, true)
	}
	if clock(a) != opening {
		t.Fatal("reconnect reset turn clock")
	}
}

func TestWebSocketTeamPresenceAndPrivateResync(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateTeamRoom(false)
	defer manager.RemoveRoom(room.ID)
	checkPresence := func(c *websocket.Conn, online bool) {
		t.Helper()
		msg := readMessage(t, c)
		event, _ := msg["event"].(map[string]any)
		want := map[string]any{"connected": []any{true, true, online, true}}
		if !online {
			data, _ := event["data"].(map[string]any)
			ends, _ := data["disconnect_deadlines_ms"].([]any)
			now, _ := data["server_ms"].(float64)
			if len(ends) != 4 || now <= 0 {
				t.Fatalf("missing disconnect countdown: %v", data)
			}
			end, _ := ends[2].(float64)
			if left := end - now; left <= 0 || left > 90000 {
				t.Fatalf("invalid remaining grace: %v", left)
			}
			want["disconnect_deadlines_ms"] = []any{float64(0), float64(0), end, float64(0)}
			want["server_ms"] = now
		}
		if msg["type"] != "game_event" || event["type"] != "seat_presence" ||
			event["player"] != float64(-1) || !reflect.DeepEqual(event["data"], want) {
			t.Fatalf("expected presence only (seat 2 online=%v), received %v", online, event["type"])
		}
	}
	connect := func(i int) *websocket.Conn {
		t.Helper()
		c := connectWS(t, server, room.ID, "secret-"+strconv.Itoa(i), "Player")
		t.Cleanup(func() { c.Close() })
		if msg := readMessage(t, c); msg["type"] != "joined" || msg["data"].(map[string]any)["slot"] != float64(i) {
			t.Fatalf("invalid join for seat %d", i)
		}
		return c
	}
	var players [4]*websocket.Conn
	for i := range players {
		players[i] = connect(i)
		sendAction(t, players[i], "room_ready", map[string]any{"ready": true})
	}
	for _, c := range players {
		pr163ReadStateSync(t, c)
	}
	// Stale commands need a corrective private view only at the submitting seat.
	if err := players[0].WriteJSON(map[string]any{
		"request_id": "stale", "action": "end_turn", "expected_revision": 99999,
	}); err != nil {
		t.Fatal(err)
	}
	if msg := pr163ReadActionResult(t, players[0], "stale"); msg["ok"] != false || msg["state_advanced"] != false {
		t.Fatal("expected command rejection before execution")
	}
	pr163ReadStateSync(t, players[0])
	players[2].Close()
	for _, i := range []int{0, 1, 3} {
		checkPresence(players[i], false)
	}
	viewer := connectSpectatorWS(t, server, room.ID, "watch", "Viewer")
	defer viewer.Close()
	if readMessage(t, viewer)["type"] != "joined" {
		t.Fatal("spectator join failed")
	}
	checkPresence(viewer, false)
	if state := pr163ReadStateSync(t, viewer); state["is_spectator"] != true {
		t.Fatal("expected public viewer state")
	}
	players[2] = connect(2)
	for _, c := range players {
		checkPresence(c, true)
	}
	checkPresence(viewer, true)
	pr163ReadStateSync(t, players[2])

	// Taking over a live seat does not introduce a false offline/online cycle.
	replacement := connect(2)
	checkPresence(replacement, true)
	pr163ReadStateSync(t, replacement)
	checkSocketClose(t, players[2], 4001)
	sendAction(t, replacement, "mulligan", map[string]any{"keep": true})
	readMatchingMessage(t, viewer, func(msg map[string]any) bool {
		event, _ := msg["event"].(map[string]any)
		if event["type"] == "seat_presence" {
			t.Fatal("replacing an online socket changed public presence")
		}
		state, _ := event["data"].(map[string]any)
		return event["type"] == "state_sync" && state["mulligan_done"].([]any)[2] == true
	})
}

// Budget the time a frame would spend on a narrow link without sleeping in
// the test. The server uses one absolute deadline for all writes of a message.
type narrowLink struct {
	net.Listener
	bytes atomic.Int64
}

func (l *narrowLink) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &narrowConn{Conn: c, link: l}, nil
}

type narrowConn struct {
	net.Conn
	link     *narrowLink
	deadline time.Time
	budget   int64
}

func (c *narrowConn) SetWriteDeadline(deadline time.Time) error {
	if deadline != c.deadline {
		c.deadline = deadline
		c.budget = int64(time.Until(deadline).Seconds() * (8 << 10))
	}
	return c.Conn.SetWriteDeadline(deadline)
}

func (c *narrowConn) Write(p []byte) (int, error) {
	c.budget -= int64(len(p))
	if !c.deadline.IsZero() && c.budget < 0 {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := c.Conn.Write(p)
	c.link.bytes.Add(int64(n))
	return n, err
}

func TestWebSocketTeamSnapshotsOnNarrowLink(t *testing.T) {
	t.Run("browser", func(t *testing.T) { testTeamSnapshotsOnNarrowLink(t, true) })
	t.Run("without compression", func(t *testing.T) { testTeamSnapshotsOnNarrowLink(t, false) })
}

func testTeamSnapshotsOnNarrowLink(t *testing.T, compressed bool) {
	t.Helper()
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateTeamRoom(false)
	defer manager.RemoveRoom(room.ID)
	slow := httptest.NewUnstartedServer(HandleWebSocket(manager))
	link := &narrowLink{Listener: slow.Listener}
	slow.Listener = link
	slow.Start()
	defer slow.Close()
	dialer := websocket.Dialer{EnableCompression: compressed}
	endpoint := "ws" + strings.TrimPrefix(slow.URL, "http") + "/ws?room=" + room.ID + "&join=frame"
	c, response, err := dialer.Dial(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	join := map[string]string{
		"type": "join", "player_id": "slow", "player_name": "L", "deck_code": testDeckCode,
	}
	if err := c.WriteJSON(join); err != nil {
		t.Fatal(err)
	}
	if msg := readMessage(t, c); msg["type"] != "joined" {
		t.Fatalf("join: %v", msg["type"])
	}
	for i := 1; i < 4; i++ {
		id := strconv.Itoa(i)
		other := connectWS(t, server, room.ID, id, id)
		defer other.Close()
		readMessage(t, other)
		sendAction(t, other, "room_ready", map[string]any{"ready": true})
	}
	readRoomEvent(t, c, "room_update", func(view map[string]any) bool {
		players, _ := view["players"].([]any)
		ready := 0
		for _, p := range players {
			if p.(map[string]any)["ready"] == true {
				ready++
			}
		}
		return ready == 3
	})
	before := link.bytes.Load()
	sendAction(t, c, "room_ready", map[string]any{"ready": true})
	state := pr163ReadStateSync(t, c)
	if state["phase"] != "mulligan" || state["mode"] != "2v2" {
		t.Fatal("missing team opening state")
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	wire := link.bytes.Load() - before
	t.Logf("opening state %d bytes, complete delivery %d bytes on wire", len(raw), wire)
	if strings.Contains(response.Header.Get("Sec-WebSocket-Extensions"), "permessage-deflate") != compressed {
		t.Fatal("compression negotiation did not match client capabilities")
	}
	if compressed && wire >= int64(len(raw))/2 {
		t.Fatal("browser did not receive a compressed team snapshot")
	}
	sendAction(t, c, "mulligan", map[string]any{"keep": true})
	if next := pr163ReadStateSync(t, c); next["mulligan_done"].([]any)[0] != true {
		t.Fatal("connection did not survive the next action")
	}
	rejoined := openFrameJoin(t, server.URL, room.ID)
	if err := rejoined.WriteJSON(join); err != nil {
		t.Fatal(err)
	}
	msg := readMessage(t, rejoined)
	data, _ := msg["data"].(map[string]any)
	if msg["type"] != "joined" || data["slot"] != float64(0) || data["reconnected"] != true {
		t.Fatal("did not reclaim team seat")
	}
	checkSocketClose(t, c, 4001)
	if next := pr163ReadStateSync(t, rejoined); next["mulligan_done"].([]any)[0] != true {
		t.Fatal("resume lost the previously acknowledged choice")
	}
}

func TestWebSocketCompressedMessagesKeepDecodedLimits(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	dial := func() *websocket.Conn {
		t.Helper()
		dialer := websocket.Dialer{EnableCompression: true}
		endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?room=" + room.ID + "&join=frame"
		c, _, err := dialer.Dial(endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	oversizedJoin := dial()
	if err := oversizedJoin.WriteMessage(websocket.TextMessage, []byte(strings.Repeat(" ", wsJoinLimit+1))); err != nil {
		t.Fatal(err)
	}
	checkJoinRejected(t, oversizedJoin, "join frame too large")
	c := dial()
	if err := c.WriteJSON(map[string]string{
		"type": "join", "role": "spectator", "player_id": "viewer", "player_name": "V",
	}); err != nil {
		t.Fatal(err)
	}
	if readMessage(t, c)["type"] != "joined" {
		t.Fatal("spectator join failed")
	}
	if err := c.WriteMessage(websocket.TextMessage, []byte(strings.Repeat(" ", wsReadLimit+1))); err != nil {
		t.Fatal(err)
	}
	checkSocketClose(t, c, websocket.CloseMessageTooBig)
}

func checkSocketClose(t *testing.T, c *websocket.Conn, code int) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, code) {
				t.Fatalf("expected WebSocket close %d, got %v", code, err)
			}
			return
		}
	}
}

func openFrameJoin(t *testing.T, serverURL, room string) *websocket.Conn {
	t.Helper()
	endpoint := "ws" + strings.TrimPrefix(serverURL, "http") + "/ws?room=" + room + "&join=frame"
	conn, _, err := websocket.DefaultDialer.Dial(endpoint, http.Header{"Origin": {serverURL}})
	if err != nil {
		t.Fatalf("upgrade before join: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestWebSocketRoomLogHasSanitizedCloseDiagnostics(t *testing.T) {
	t.Setenv("ARCANE_ROOM_LOG_DIR", t.TempDir())
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	c := openFrameJoin(t, server.URL, room.ID)
	if err := c.WriteJSON(map[string]string{
		"type": "join", "role": "spectator", "player_id": "viewer-secret", "player_name": "viewer-name",
	}); err != nil {
		t.Fatal(err)
	}
	if readMessage(t, c)["type"] != "joined" {
		t.Fatal("spectator join failed")
	}
	readRoomEvent(t, c, "room_update", func(map[string]any) bool { return true })
	if err := c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4100, "private-close-text"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	checkSocketClose(t, c, 4100)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		raw, err := os.ReadFile(room.Logger.Path())
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			var entry struct {
				Kind   string         `json:"kind"`
				Player int            `json:"player"`
				Data   map[string]any `json:"data"`
			}
			if json.Unmarshal([]byte(line), &entry) != nil || entry.Kind != "transport_closed" {
				continue
			}
			if strings.Contains(line, "private-close-text") || strings.Contains(line, "viewer-") {
				t.Fatal("peer-provided text in transport diagnostics")
			}
			if entry.Player != -1 || entry.Data["close_code"] != float64(4100) || entry.Data["reason"] != "read failed" || entry.Data["duration_ms"] == nil {
				t.Fatal("missing transport diagnostics")
			}
			return
		}
	}
	t.Fatal("missing transport_closed event")
}

func TestWebSocketFrameAndQueryJoinsShareSeats(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	const playerID = "private-player-id"
	join := func(fields map[string]string, slot float64) *websocket.Conn {
		t.Helper()
		c := openFrameJoin(t, server.URL, room.ID)
		if err := c.WriteJSON(fields); err != nil {
			t.Fatal(err)
		}
		msg := readMessage(t, c)
		data, _ := msg["data"].(map[string]any)
		if msg["type"] != "joined" || data["slot"] != slot || data["role"] != fields["role"] {
			t.Fatalf("unexpected join: %v", msg)
		}
		body, err := json.Marshal(msg)
		if err != nil || strings.Contains(string(body), fields["player_id"]) || strings.Contains(string(body), testDeckCode) {
			t.Fatal("private join fields in response")
		}
		return c
	}
	fields := map[string]string{
		"type": "join", "player_id": playerID, "player_name": "测试玩家", "deck_code": testDeckCode, "seat": "1",
	}
	join(fields, 1)
	viewer := join(map[string]string{
		"type": "join", "role": "spectator", "player_id": "private-viewer-id", "player_name": "观众",
	}, -1)
	// A query-based client can resume the same seat, then switch back to the browser.
	legacy := connectWS(t, server, room.ID, playerID, "Player")
	defer legacy.Close()
	if msg := readMessage(t, legacy); msg["type"] != "joined" || msg["data"].(map[string]any)["slot"] != float64(1) {
		t.Fatalf("query client did not resume seat 1: %v", msg)
	}
	delete(fields, "seat")
	player := join(fields, 1)
	sendAction(t, player, "room_ready", map[string]any{"ready": true})
	readRoomEvent(t, viewer, "room_update", func(view map[string]any) bool {
		players, _ := view["players"].([]any)
		return len(players) == 1 && players[0].(map[string]any)["ready"] == true
	})
}

func TestWebSocketJoinValidationOrder(t *testing.T) {
	server, _ := setupTestServer(t)
	defer server.Close()
	for _, tc := range []struct {
		name    string
		fields  map[string]string
		status  int
		message string
	}{
		{"seat first", map[string]string{"seat": "-1"}, 400, "invalid seat"},
		{"missing identity", map[string]string{"deck_code": "bad"}, 400, "missing parameters"},
		{"invalid deck", map[string]string{"player_id": "p", "player_name": "P", "deck_code": "bad"}, 400, "invalid deck:"},
		{"unknown room", map[string]string{"player_id": "p", "player_name": "P", "deck_code": testDeckCode}, 404, "room not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := url.Values{"room": {"0000"}}
			for field, value := range tc.fields {
				q.Set(field, value)
			}
			resp, err := http.Get(server.URL + "/ws?" + q.Encode())
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != tc.status || !strings.HasPrefix(string(body), tc.message) {
				t.Fatalf("query validation: status %d, body %q, err %v", resp.StatusCode, body, err)
			}
			conn := openFrameJoin(t, server.URL, "0000")
			tc.fields["type"] = "join"
			if err := conn.WriteJSON(tc.fields); err != nil {
				t.Fatal(err)
			}
			checkJoinRejected(t, conn, strings.TrimSpace(string(body)))
		})
	}
}

func TestWebSocketRequiresValidFirstFrame(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	for _, tc := range []struct {
		body, message string
	}{
		{`{"action":"room_ready"}`, "invalid join frame"},
		{`{"type":"join"}{}`, "invalid join frame"},
		{`{"type":"join","seat":1}`, "invalid join frame"},
		{strings.Repeat(" ", wsJoinLimit+1), "join frame too large"},
	} {
		conn := openFrameJoin(t, server.URL, room.ID)
		if err := conn.WriteMessage(websocket.TextMessage, []byte(tc.body)); err != nil {
			t.Fatal(err)
		}
		checkJoinRejected(t, conn, tc.message)
	}
}

func checkJoinRejected(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	if msg := readMessage(t, conn); msg["type"] != "error" || msg["message"] != want {
		t.Fatalf("expected join error %q, got %v", want, msg)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("unexpected message after rejected join")
	} else if n, ok := err.(net.Error); ok && n.Timeout() {
		t.Fatal("socket left open after rejected join")
	}
}

func TestWebSocketReplacementsReceiveLobbyWithoutPrivateIDs(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	const playerID, spectatorID = "seat-resume-id", "spectator-resume-id"
	checkPublic := func(data any) {
		t.Helper()
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{playerID, spectatorID, "log_path"} {
			if strings.Contains(string(raw), private) {
				t.Fatalf("private field %q in public room view", private)
			}
		}
	}
	join := func(spectator bool) *websocket.Conn {
		t.Helper()
		var c *websocket.Conn
		if spectator {
			c = connectSpectatorWS(t, server, room.ID, spectatorID, "Viewer")
		} else {
			c = connectWS(t, server, room.ID, playerID, "Player")
		}
		t.Cleanup(func() { c.Close() })
		msg := readMessage(t, c)
		if msg["type"] != "joined" {
			t.Fatalf("joined must precede queued room events, got %v", msg["type"])
		}
		checkPublic(msg)
		return c
	}
	oldPlayer, oldViewer := join(false), join(true)
	player, viewer := join(false), join(true)
	for _, old := range []*websocket.Conn{oldPlayer, oldViewer} {
		checkSocketClose(t, old, 4001)
	}
	sendAction(t, player, "room_ready", map[string]any{"ready": true})
	for _, c := range []*websocket.Conn{player, viewer} {
		view := readRoomEvent(t, c, "room_update", func(view map[string]any) bool {
			players, _ := view["players"].([]any)
			return len(players) == 1 && players[0].(map[string]any)["ready"] == true
		})
		if view["spectator_count"] != float64(1) || view["player_count"] != float64(1) {
			t.Fatal("old disconnect changed current room membership")
		}
		checkPublic(view)
	}
	for _, path := range []string{"/api/room/list", "/api/room/info?id=" + room.ID} {
		res, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		var view any
		err = json.NewDecoder(res.Body).Decode(&view)
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("room query %s failed, status %d, err %v", path, res.StatusCode, err)
		}
		checkPublic(view)
	}
}

func TestWebSocketUsesSameHostBrowserOrigin(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	url := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/ws?room=" + room.ID + "&player_id=viewer&player_name=Viewer&role=spectator"
	for _, origin := range []string{"https://other.invalid", server.URL} {
		conn, response, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {origin}})
		if conn != nil {
			defer conn.Close()
		}
		if response != nil && response.Body != nil {
			defer response.Body.Close()
		}
		if origin == server.URL {
			if err != nil || readMessage(t, conn)["type"] != "joined" {
				t.Fatalf("same-host join failed: %v", err)
			}
		} else if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
			t.Fatalf("expected a rejected browser origin, got response %v, err %v", response, err)
		}
	}
}

func TestExternalAgentJoinFrame(t *testing.T) {
	srv, rm := setupTestServer(t)
	defer srv.Close()
	for _, tc := range []struct {
		declared    bool
		input, want string
		valid       bool
	}{
		{true, "CoDeX_1-2", "codex_1-2", true}, {true, "", "external", true}, {false, "", "", true},
		{false, "codex", "", false}, {true, "bad name", "", false}, {true, "-prefix", "", false},
		{true, strings.Repeat("a", 33), "", false}, {true, strings.Repeat("a", 32), strings.Repeat("a", 32), true},
	} {
		r := rm.CreateRoom()
		ws := openFrameJoin(t, srv.URL, r.ID)
		if err := ws.WriteJSON(map[string]any{"type": "join", "player_id": "p1", "player_name": "player", "deck_code": testDeckCode, "is_bot": tc.declared, "bot_profile": tc.input}); err != nil {
			t.Fatal(err)
		}
		msg := readMessage(t, ws)
		if !tc.valid {
			if msg["type"] != "error" {
				t.Fatal("invalid declaration accepted", tc.input)
			}
		} else {
			if msg["type"] != "joined" {
				t.Fatal("join failed", tc.input, msg["type"])
			}
			data := msg["data"].(map[string]any)
			if data["is_bot"] != tc.declared || data["bot_profile"] != tc.want {
				t.Fatal("incorrect join acknowledgement", tc.input)
			}
		}
		ws.Close()
		rm.RemoveRoom(r.ID)
	}
}
