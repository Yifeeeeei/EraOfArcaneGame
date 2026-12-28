package api

import (
	"context"
	"encoding/json"
	"eraofarcane/game"
	"eraofarcane/match"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestTutorialRoomIsPrivateAndUsesFixedDeck(t *testing.T) {
	server, rm := setupTestServer(t)
	defer server.Close()
	game.RegisterAllCardEffects()
	resp, err := http.Post(server.URL+"/api/tutorial/create", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result struct {
		RoomID   string `json:"room_id"`
		PlayerID string `json:"player_id"`
		DeckCode string `json:"deck_code"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || result.PlayerID == "" || result.DeckCode == "" {
		t.Fatal("missing tutorial identity")
	}
	room := rm.GetRoom(result.RoomID)
	defer rm.RemoveRoom(room.ID)
	if !room.IsTutorial() || room.TestMode {
		t.Fatal("tutorial must be private and not editable by test APIs")
	}
	if _, err = room.JoinRoom("other-player", "Other", nil, nil); err == nil {
		t.Fatal("another human joined tutorial")
	}
	if err = room.JoinSpectator("watcher", "Watcher", nil); err == nil {
		t.Fatal("tutorial allowed spectator")
	}
	list, err := http.Get(server.URL + "/api/room/list")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	var rooms []any
	if err = json.NewDecoder(list.Body).Decode(&rooms); err != nil || len(rooms) != 0 {
		t.Fatal("tutorial appeared in public lobby")
	}
	deck, _ := game.TutorialDecks()
	if _, err = room.JoinRoom(result.PlayerID, "Learner", deck, nil); err != nil {
		t.Fatal(err)
	}
	if err = room.StartGame(); err != nil {
		t.Fatal(err)
	}
	view := room.PlayerStateView(0)
	if view["tutorial"] == nil || view["phase"] != "main" || view["tutorial"].(map[string]any)["lesson_id"] != game.TutorialLessonID {
		t.Fatal("lesson wasn't attached to real game")
	}
	raw, _ := json.Marshal(room.RoomInfo())
	if strings.Contains(string(raw), result.PlayerID) {
		t.Fatal("room info exposed reserved identity")
	}
	if _, err = room.JoinRoom(result.PlayerID, "Learner", deck, nil); err != nil {
		t.Fatal("reserved owner could not reconnect", err)
	}
}

func TestTutorialEndpointRequiresPost(t *testing.T) {
	server, _ := setupTestServer(t)
	defer server.Close()
	resp, err := http.Get(server.URL + "/api/tutorial/create")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 405 {
		t.Fatal("expected POST-only endpoint")
	}
}

// Keep cloud room deadlines enabled, but fail any attempt to save a tutorial.
type noTutorialJournal struct{ match.Journal }

func (noTutorialJournal) Begin(string, game.MatchMode, []match.JournalSeat, *match.ReplayStart) (string, error) {
	return "", errors.New("tutorial must not enter account match history")
}

func TestCloudTutorialRefreshAndExplicitLeave(t *testing.T) {
	srv, rm := setupTestServer(t)
	defer srv.Close()
	rm.SetJournal(noTutorialJournal{})
	game.RegisterAllCardEffects()
	asUser := func(r *http.Request, user string) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), identityKey{}, user))
	}
	handler := srv.Config.Handler
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, asUser(r, "student"))
	}))
	defer cloud.Close()
	create := func() (string, string) {
		t.Helper()
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, asUser(httptest.NewRequest("POST", "/api/tutorial/create?lesson_id=fire-wind", nil), "student"))
		var info map[string]string
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &info) != nil {
			t.Fatalf("create: %d %s", res.Code, res.Body)
		}
		return info["room_id"], info["player_id"]
	}
	leave := func(user, roomID, playerID, token string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"room_id": roomID, "player_id": playerID, "tutorial_leave_token": token})
		req := httptest.NewRequest("POST", "/api/tutorial/leave", strings.NewReader(string(body)))
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, asUser(req, user))
		if res.Code != 200 || strings.TrimSpace(res.Body.String()) != `{"ok":true}` {
			t.Fatalf("leave: %d %s", res.Code, res.Body)
		}
	}
	join := func(roomID, playerID string, resume bool) *websocket.Conn {
		t.Helper()
		ws := openFrameJoin(t, cloud.URL, roomID)
		if err := ws.WriteJSON(map[string]any{
			"type": "join", "player_id": playerID, "player_name": "Learner", "deck_code": testDeckCode, "resume": resume,
		}); err != nil {
			t.Fatal(err)
		}
		return ws
	}
	roomID, playerID := create()
	defer rm.RemoveRoom(roomID)
	ws := join(roomID, playerID, false)
	token := readMessage(t, ws)["data"].(map[string]any)["tutorial_leave_token"].(string)
	state := readRoomEvent(t, ws, "state_sync", nil)
	if state["tutorial"].(map[string]any)["index"] != float64(0) || rm.GetRoom(roomID).RoomInfo()["match_id"] != nil {
		t.Fatal("tutorial should open at step zero without a match ID")
	}
	if err := ws.WriteJSON(map[string]any{"action": "tutorial_continue", "request_id": "next", "expected_revision": state["revision"]}); err != nil {
		t.Fatal(err)
	}
	readRoomEvent(t, ws, "state_sync", func(view map[string]any) bool {
		return view["tutorial"].(map[string]any)["index"] == float64(1)
	})
	ws.Close()
	leave("someone-else", roomID, playerID, token)
	leave("student", roomID, playerID+"-old", token)
	resumed := join(roomID, playerID, true)
	current := readMessage(t, resumed)["data"].(map[string]any)["tutorial_leave_token"].(string)
	if current == "" || current == token {
		t.Fatal("reconnecting must rotate the tutorial leave token")
	}
	step := readRoomEvent(t, resumed, "state_sync", nil)
	if step["tutorial"].(map[string]any)["index"] != float64(1) {
		t.Fatal("refresh did not resume the in-memory lesson")
	}
	// A request from the displaced tab can arrive after the new socket joined.
	leave("student", roomID, playerID, token)
	leave("student", roomID, playerID, "")
	if err := resumed.WriteJSON(map[string]any{"action": "tutorial_continue", "request_id": "next2", "expected_revision": step["revision"]}); err != nil {
		t.Fatal(err)
	}
	readRoomEvent(t, resumed, "state_sync", func(view map[string]any) bool {
		return view["tutorial"].(map[string]any)["index"] == float64(2)
	})
	leave("student", roomID, playerID, current)
	leave("student", roomID, playerID, current)
	if rm.GetRoom(roomID) != nil || readMessage(t, join(roomID, playerID, true))["code"] != "seat_expired" {
		t.Fatal("explicit exit left a resumable seat")
	}
	next, nextID := create()
	defer rm.RemoveRoom(next)
	// A delayed leave or reconnect from a previous lesson must not affect
	// a different attempt that happens to receive the same four-digit number.
	leave("student", next, playerID, current)
	if readRoomEvent(t, join(next, nextID, false), "state_sync", nil)["tutorial"].(map[string]any)["index"] != float64(0) {
		t.Fatal("a new attempt did not start from the beginning")
	}
	if readMessage(t, join(next, playerID, true))["code"] != "seat_expired" {
		t.Fatal("stale tutorial resume took a new seat")
	}
	ordinary := rm.CreateRoom()
	defer rm.RemoveRoom(ordinary.ID)
	leave("student", ordinary.ID, playerID, current)
	if rm.GetRoom(ordinary.ID) != ordinary {
		t.Fatal("tutorial exit removed an ordinary room")
	}
}

func TestTutorialSelectsAndPinsLesson(t *testing.T) {
	srv, rm := setupTestServer(t)
	defer srv.Close()
	game.RegisterAllCardEffects()
	for _, id := range []string{"unknown", "fire-wind", "fire-union", "fire-night", "dawn-duel", "first-duel-v1", "power-v1", "lines-v1", "timing-v1"} {
		t.Run(id, func(t *testing.T) {
			resp, err := http.Post(srv.URL+"/api/tutorial/create?lesson_id="+id, "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if id == "unknown" {
				if resp.StatusCode != http.StatusBadRequest || len(rm.ListRooms()) != 0 {
					t.Fatal("invalid lesson allocated a room")
				}
				return
			}
			var reply map[string]string
			if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
				t.Fatal(err)
			}
			human, enemy, err := game.LessonDecks(id)
			if err != nil || resp.StatusCode != 200 || reply["lesson_id"] != id || reply["deck_code"] != human.ToDeckCode() {
				t.Fatal("wrong lesson or deck")
			}
			room := rm.GetRoom(reply["room_id"])
			if room == nil || !room.IsTutorial() {
				t.Fatal("missing tutorial room")
			}
			defer rm.RemoveRoom(room.ID)
			// Joining with another lesson's deck must keep the selected scenario.
			other, _ := game.TutorialDecks()
			if _, err := room.JoinRoom(reply["player_id"], "学员", other, nil); err != nil {
				t.Fatal(err)
			}
			if err := room.StartGame(); err != nil {
				t.Fatal(err)
			}
			state := room.PlayerStateView(0)
			if state["tutorial"].(map[string]any)["lesson_id"] != id || room.Players[0].Deck.ToDeckCode() != human.ToDeckCode() || room.Players[1].Deck.ToDeckCode() != enemy.ToDeckCode() {
				t.Fatal("client replaced the authored lesson")
			}
		})
	}
}
