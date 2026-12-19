package api

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestWebSocketResumeRestoresExistingSeat(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	first := connectWS(t, server, room.ID, "first", "First")
	defer first.Close()
	readMessage(t, first)
	second := connectWS(t, server, room.ID, "second", "Second")
	defer second.Close()
	readMessage(t, second)
	sendAction(t, first, "room_ready", map[string]any{"ready": true})
	sendAction(t, second, "room_ready", map[string]any{"ready": true})
	pr163ReadStateSync(t, second)
	sendAction(t, second, "mulligan", map[string]any{"keep": true})
	pr163ReadStateSync(t, second)
	second.Close()

	resumed := openFrameJoin(t, server.URL, room.ID)
	if err := resumed.WriteJSON(map[string]any{"type": "join", "resume": true, "player_id": "second"}); err != nil {
		t.Fatal(err)
	}
	msg := readMessage(t, resumed)
	data, _ := msg["data"].(map[string]any)
	if msg["type"] != "joined" || data["slot"] != float64(1) || data["reconnected"] != true {
		t.Fatalf("expected to resume seat 1, got %v", msg)
	}
	if state := pr163ReadStateSync(t, resumed); state["mulligan_done"].([]any)[1] != true {
		t.Fatal("resume lost the original player's opening decision")
	}
}

func TestWebSocketResumeNeverClaimsNewSeat(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	expectExpired := func(c *websocket.Conn) {
		t.Helper()
		if msg := readMessage(t, c); msg["type"] != "error" || msg["code"] != "seat_expired" {
			t.Fatalf("expected an expired seat, got %v", msg)
		}
		if room.GetPlayerSlot("old") != -1 {
			t.Fatal("resume allocated a new seat")
		}
	}
	// Even a complete, otherwise valid join request must not fall back to a new seat.
	fields := map[string]any{
		"type": "join", "resume": true, "player_id": "old", "player_name": "Old", "deck_code": testDeckCode, "seat": "0",
	}
	for _, id := range []string{room.ID, "missing"} {
		c := openFrameJoin(t, server.URL, id)
		if err := c.WriteJSON(fields); err != nil {
			t.Fatal(err)
		}
		expectExpired(c)
	}
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?room=" + room.ID +
		"&resume=true&player_id=old&player_name=Old&deck_code=" + url.QueryEscape(testDeckCode)
	c, _, err := websocket.DefaultDialer.Dial(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	expectExpired(c)

	fresh := connectWS(t, server, room.ID, "new", "New")
	defer fresh.Close()
	msg := readMessage(t, fresh)
	data, _ := msg["data"].(map[string]any)
	if msg["type"] != "joined" || data["slot"] != float64(0) || data["reconnected"] != false {
		t.Fatalf("ordinary join did not get the first free seat: %v", msg)
	}
}
