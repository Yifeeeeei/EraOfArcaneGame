package api

import (
	"encoding/json"
	"eraofarcane/game"
	"net/http"
	"strings"
	"testing"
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
