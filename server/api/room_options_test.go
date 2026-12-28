package api

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"eraofarcane/match"
	"eraofarcane/model"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func roomOptionCall(t *testing.T, h http.Handler, path, body string, status int, reply any) {
	t.Helper()
	method := http.MethodPost
	if body == "" {
		method = http.MethodGet
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	if rec.Code != status {
		t.Fatalf("%s returned %d, want %d: %s", path, rec.Code, status, rec.Body)
	}
	if reply != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), reply); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMultiplayerRoomSettings(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()
	h := server.Config.Handler
	var choices struct {
		Versions   []string `json:"versions"`
		Turn       []int    `json:"turn_seconds"`
		Disconnect []int    `json:"disconnect_seconds"`
	}
	roomOptionCall(t, h, "/api/room/options", "", 200, &choices)
	if !slices.Equal(choices.Versions, cards.SupportedVersionNames) ||
		!slices.Equal(choices.Turn, match.TurnDurations) || !slices.Equal(choices.Disconnect, match.DisconnectDurations) {
		t.Fatalf("room options do not match server settings: %+v", choices)
	}
	const path = "/api/room/create"
	for _, bad := range []string{
		`{"room_id":"0123"}`, `{"room_id":"123"}`, `{"room_id":"12345"}`, `{"room_id":"abc4"}`,
		`{"mode":"team"}`, `{"version":"未知"}`, `{"turn_seconds":-1}`, `{"turn_seconds":301}`,
		`{"disconnect_seconds":20}`, `{"disconnect_seconds":"30"}`,
	} {
		roomOptionCall(t, h, path, bad, 400, nil)
	}
	if len(rm.ListRooms()) != 0 {
		t.Fatal("invalid room settings must not reserve any numbers")
	}
	type response struct {
		RoomID string         `json:"room_id"`
		Mode   game.MatchMode `json:"mode"`
		match.RoomOptions
	}
	const options = `{"room_id":"7214","mode":"2v2","version":"基础包","turn_seconds":120,"disconnect_seconds":30}`
	want := match.RoomOptions{Version: cards.BaseVersionName, TurnSeconds: 120, DisconnectSeconds: 30}
	var created response
	roomOptionCall(t, h, path, options, 200, &created)
	defer rm.RemoveRoom(created.RoomID)
	if created.RoomID != "7214" || created.Mode != game.ModeTeams || created.RoomOptions != want {
		t.Fatalf("created %+v", created)
	}
	roomOptionCall(t, h, path, `{"room_id":"7214"}`, 409, nil)
	roomOptionCall(t, h, "/api/test-room/create", options, 409, nil)
	var info match.RoomOptions
	var list []match.RoomOptions
	roomOptionCall(t, h, "/api/room/info?id=7214", "", 200, &info)
	roomOptionCall(t, h, "/api/room/list", "", 200, &list)
	if info != want || len(list) != 1 || list[0] != want {
		t.Fatalf("settings lost or replaced: %+v / %+v", info, list)
	}
	for _, tc := range []struct {
		body  string
		grace int
	}{
		{`{}`, 0}, {`{"mode":"2v2"}`, 90}, {`{"mode":"2v2","disconnect_seconds":0}`, 0},
	} {
		var got response
		roomOptionCall(t, h, path, tc.body, 200, &got)
		defer rm.RemoveRoom(got.RoomID)
		if len(got.RoomID) != 4 || got.Version != choices.Versions[len(choices.Versions)-1] || got.TurnSeconds != 0 || got.DisconnectSeconds != tc.grace {
			t.Fatalf("incorrect defaults for %s: %+v", tc.body, got)
		}
	}
}

func TestRoomNumberReservedOnceAcrossConcurrentRequests(t *testing.T) {
	rm := match.NewRoomManager()
	req := match.RoomRequest{RoomID: "9999"}
	const attempts = 12
	start := make(chan struct{})
	results := make(chan error, attempts)
	for range attempts {
		go func() {
			<-start
			_, err := rm.CreateMultiplayerRoom(req, false)
			results <- err
		}()
	}
	close(start)
	wins := 0
	for range attempts {
		switch err := <-results; err {
		case nil:
			wins++
		case match.ErrRoomNumberTaken:
		default:
			t.Fatalf("unexpected error reserving 9999: %v", err)
		}
	}
	if wins != 1 || rm.GetRoom(req.RoomID) == nil {
		t.Fatalf("number assigned %d times", wins)
	}
	rm.RemoveRoom(req.RoomID)
	if _, err := rm.CreateMultiplayerRoom(req, false); err != nil {
		t.Fatalf("number unavailable after room removal: %v", err)
	}
	rm.RemoveRoom(req.RoomID)
}

func TestRoomVersionEnforcedForAllDeckZonesAndTeamBots(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()
	bot.Install(t)
	h := server.Config.Handler
	room, err := rm.CreateMultiplayerRoom(match.RoomRequest{Mode: game.ModeTeams, Version: cards.BaseVersionName}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer rm.RemoveRoom(room.ID)
	deck, err := model.ParseDeckCode(testDeckCode)
	if err != nil {
		t.Fatal(err)
	}
	duel, err := rm.CreateMultiplayerRoom(match.RoomRequest{Mode: game.ModeDuel, Version: cards.BaseVersionName}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer rm.RemoveRoom(duel.ID)
	for _, lobby := range []*match.Room{room, duel} {
		seat, err := lobby.JoinRoom("base", "base", deck, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := seat.AddBot(1, bot.ProfileID); err == nil || !strings.Contains(err.Error(), cards.BaseVersionName) {
			t.Fatalf("%s AI bypassed version check: %v", lobby.Mode, err)
		}
	}
	var pool struct {
		Name     string   `json:"card_pool"`
		Versions []string `json:"supported_versions"`
	}
	roomOptionCall(t, h, "/api/deck/validate", `{"version":"基础包","deck_code":"`+testDeckCode+`"}`, 200, &pool)
	if pool.Name != cards.BaseVersionName || !slices.Equal(pool.Versions, []string{cards.BaseVersionName}) {
		t.Fatalf("validation returned the wrong pool: %+v", pool)
	}
	for _, code := range []string{
		strings.Replace(testDeckCode, "4311003", "4011101", 1),
		strings.Replace(testDeckCode, "1021001", "1011101", 1),
		strings.Replace(testDeckCode, "3021008", "3021101", 1),
		testDeckCode + " // 2001101",
	} {
		var rejected map[string]string
		roomOptionCall(t, h, "/api/deck/validate", `{"version":"基础包","deck_code":"`+code+`"}`, 400, &rejected)
		message := rejected["error"]
		if !strings.Contains(message, cards.RoyalConflictVersionName) {
			t.Fatal(message)
		}
		roomOptionCall(t, h, "/api/deck/validate", `{"version":"王权纷争","deck_code":"`+code+`"}`, 200, nil)
		query := url.Values{"room": {room.ID}, "player_id": {"p"}, "player_name": {"P"}, "deck_code": {code}}
		roomOptionCall(t, h, "/ws?"+query.Encode(), "", 400, nil)
		conn := openFrameJoin(t, server.URL, room.ID)
		if err := conn.WriteJSON(map[string]string{"type": "join", "player_id": "p", "player_name": "P", "deck_code": code}); err != nil {
			t.Fatal(err)
		}
		checkJoinRejected(t, conn, message)
	}
	if room.RoomInfo()["player_count"] != 1 {
		t.Fatal("rejected decks must not occupy seats")
	}
}
