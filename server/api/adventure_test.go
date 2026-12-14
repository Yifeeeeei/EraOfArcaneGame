package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"eraofarcane/adventure"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/match"
)

type expeditionReply struct {
	State  adventure.Run
	Code   string
	Battle struct {
		Room string
		ID   string `json:"player_id"`
	}
}

func expeditionServer(t *testing.T, dir string) (*httptest.Server, *match.RoomManager) {
	t.Helper()
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	rm := match.NewRoomManager()
	mux := http.NewServeMux()
	SetupRoutesWithOptions(mux, rm, RouteOptions{AdventureDir: dir})
	srv := httptest.NewServer(mux)
	t.Cleanup(func() {
		srv.Close()
		for _, r := range rm.ListRooms() {
			rm.RemoveRoom(r.ID)
		}
	})
	return srv, rm
}

func adventurePost(h http.Handler, req adventureRequest) *httptest.ResponseRecorder {
	body, _ := json.Marshal(req)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/adventure", bytes.NewReader(body)))
	return w
}

func expedition(t *testing.T, srv *httptest.Server, code, action string, revision uint64, expected int) expeditionReply {
	t.Helper()
	req := adventureRequest{Code: code, Action: adventure.Action{Action: action, Revision: revision, Node: "shoal"}}
	w := adventurePost(srv.Config.Handler, req)
	if w.Code != expected || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s status %d: %s", action, w.Code, w.Body)
	}
	if bytes.Contains(w.Body.Bytes(), []byte(`"Seed"`)) || bytes.Contains(w.Body.Bytes(), []byte(`"Owner"`)) {
		t.Fatal("private journal exposed")
	}
	var reply expeditionReply
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if code != "" && reply.Code != "" {
		t.Fatal("recovery code returned after creation")
	}
	return reply
}

func TestAdventurePrivateMatchAndResume(t *testing.T) {
	dir := t.TempDir()
	srv, rm := expeditionServer(t, dir)
	r := expedition(t, srv, "", "start", 0, 200)
	if len(r.Code) != 48 || r.State.Revision != 1 || r.State.Stage != "map" {
		t.Fatal("missing journal")
	}
	expedition(t, srv, r.Code, "win", 1, 400)
	b := expedition(t, srv, r.Code, "enter", 1, 200)
	if b.State.Oath != "banner" || b.State.Rank != 1 {
		t.Fatal("client without an oath should receive the default")
	}
	room := rm.GetRoom(b.Battle.Room)
	if room == nil || !room.AdventureOwner(b.Battle.ID) || room.TestMode {
		t.Fatal("missing private room")
	}
	if _, err := room.JoinRoom("someone", "未受邀", r.State.Deck(), nil); err == nil {
		t.Fatal("another player joined")
	}
	if _, err := room.ConnectSpectator("visitor", "观战", nil); err == nil {
		t.Fatal("spectator joined")
	}
	for _, url := range []string{"/api/room/list", "/api/room/info?id=" + room.ID} {
		w := httptest.NewRecorder()
		srv.Config.Handler.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if bytes.Contains(w.Body.Bytes(), []byte(room.ID)) || strings.Contains(url, "info") && w.Code != 404 {
			t.Fatalf("room discovery %s", w.Body)
		}
	}
	resumed := expedition(t, srv, r.Code, "enter", 2, 200)
	if resumed.Battle != b.Battle || resumed.State.Revision != 2 {
		t.Fatal("new room created on resume")
	}
	// connectWS intentionally supplies an unrelated legal deck in the join.
	conn := connectWS(t, srv, room.ID, b.Battle.ID, "guest")
	defer conn.Close()
	st := readRoomEvent(t, conn, "state_sync", nil)
	if st["adventure"].(map[string]any)["node"] != "shoal" ||
		st["you"].(map[string]any)["hero"].(map[string]any)["number"] != r.State.Hero {
		t.Fatal("join replaced the server's deck")
	}
	next := connectWS(t, srv, room.ID, b.Battle.ID, "guest2")
	defer next.Close()
	readRoomEvent(t, next, "state_sync", nil)
	sendAction(t, next, "surrender", nil)
	readRoomEvent(t, next, "game_over", nil)
	lost := expedition(t, srv, r.Code, "load", 0, 200)
	if lost.State.Stage != "lost" || lost.State.Revision != 3 || lost.State.Last.Result != "loss" {
		t.Fatalf("lost state: %+v", lost.State)
	}
	// Both tabs saw the same lamp. Only one request may spend it.
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses <- adventurePost(srv.Config.Handler, adventureRequest{Code: r.Code, Action: adventure.Action{Action: "retry", Revision: 3}}).Code
		}()
	}
	wg.Wait()
	a, c := <-statuses, <-statuses
	if !(a == 200 && c == 409 || a == 409 && c == 200) {
		t.Fatalf("retry statuses %d %d", a, c)
	}
	retry := expedition(t, srv, r.Code, "enter", 4, 200)
	if retry.Battle.ID == b.Battle.ID || retry.State.Lamp != "spent" {
		t.Fatal("retry did not create a fresh seat")
	}
	// A cold process has a journal, but no in-memory rooms.
	restarted, _ := expeditionServer(t, dir)
	saved := expedition(t, restarted, r.Code, "load", 0, 200)
	if saved.State.Stage != "map" || saved.State.Last.Result != "interrupted" || saved.State.Revision != 6 || saved.State.Lamp != "spent" {
		t.Fatalf("wrong recovery: %+v", saved.State)
	}
	again := expedition(t, restarted, r.Code, "enter", 6, 200)
	expedition(t, restarted, r.Code, "abandon", again.State.Revision, 200)
	if restartedRoom := expedition(t, restarted, r.Code, "load", 0, 200); restartedRoom.State.Stage != "failed" {
		t.Fatal("abandon did not close run")
	}
}

func TestAdventureDurableReward(t *testing.T) {
	dir := t.TempDir()
	srv, rm := expeditionServer(t, dir)
	a := expedition(t, srv, "", "start", 0, 200)
	b := expedition(t, srv, a.Code, "enter", 1, 200)
	key := saveKey(sha256.Sum256([]byte(a.Code)))
	j := &adventureJournal{dir: dir, rooms: rm}
	win := adventure.Result{Node: "shoal", Result: "win", Turns: 7, Life: 3}
	j.finish(key, "stale", win)
	if r := expedition(t, srv, a.Code, "load", 0, 200); r.State.Stage != "battle" {
		t.Fatal("stale result accepted")
	}
	// Simulate a temporarily unavailable save directory, even when run as root.
	j.dir = j.path(key)
	j.finish(key, b.Battle.ID, win)
	j.dir = dir
	if _, ok := j.pending.Load(key); !ok {
		t.Fatal("undelivered result dropped")
	}
	w := adventurePost(j, adventureRequest{Code: a.Code, Action: adventure.Action{Action: "load"}})
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	j.finish(key, b.Battle.ID, win)
	r := expedition(t, srv, a.Code, "load", 0, 200)
	if r.State.Stage != "reward" || len(r.State.Route) != 1 || r.State.Revision != 3 || len(r.State.Offers) != 3 {
		t.Fatal("reward not durable or duplicated")
	}
	req := adventureRequest{Code: a.Code, Action: adventure.Action{Action: "pick", Revision: 3, ID: r.State.Offers[1]}}
	if adventurePost(j, req).Code != 200 || adventurePost(j, req).Code != 409 {
		t.Fatal("bad claim replay")
	}
	after := expedition(t, srv, a.Code, "load", 0, 200)
	if len(after.State.Bag) != 3 || len(after.State.Packs) != 1 {
		t.Fatal("claim not applied exactly once")
	}
	if err := os.WriteFile(j.path(key), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	expedition(t, srv, a.Code, "load", 0, 503)
}
