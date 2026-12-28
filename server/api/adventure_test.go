package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"eraofarcane/adventure"
	"eraofarcane/adventure/content"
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
	for _, private := range []string{"Seed", "Owner", "Battle", "EnemyDeck", "Steps", "Check"} {
		if bytes.Contains(w.Body.Bytes(), []byte(`"`+private+`"`)) {
			t.Fatal("private journal exposed", private)
		}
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
	sendAction(t, conn, "set_trigger_order", map[string]any{"manual": true})
	// Wait for a stable point: the opponent has redrawn but the player still
	// has an unresolved opening choice. A refresh must not replay the draw.
	paused := readRoomEvent(t, conn, "state_sync", func(view map[string]any) bool {
		return view["you"].(map[string]any)["manual_trigger_order"] == false && view["mulligan_done"].([]any)[1] == true
	})
	conn.Close()
	live := expedition(t, srv, r.Code, "enter", 2, 200)
	if live.Battle != b.Battle || live.State.Stage != "battle" {
		t.Fatal("refresh created a new battle")
	}
	next := connectWS(t, srv, live.Battle.Room, live.Battle.ID, "guest2")
	defer next.Close()
	if refreshed := readRoomEvent(t, next, "state_sync", nil); !reflect.DeepEqual(paused, refreshed) {
		t.Fatal("refresh changed a live battle")
	}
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
	restarted, cold := expeditionServer(t, dir)
	saved := expedition(t, restarted, r.Code, "load", 0, 200)
	if saved.State.Stage != "battle" || saved.State.Revision != 5 || saved.State.Lamp != "spent" || len(cold.ListRooms()) != 0 {
		t.Fatalf("wrong recovery: %+v", saved.State)
	}
	again := expedition(t, restarted, r.Code, "enter", 5, 200)
	if again.Battle.ID == retry.Battle.ID || again.Battle.ID == "" {
		t.Fatal("stale credentials reused")
	}
	expedition(t, restarted, r.Code, "abandon", again.State.Revision, 200)
	if restartedRoom := expedition(t, restarted, r.Code, "load", 0, 200); restartedRoom.State.Stage != "failed" {
		t.Fatal("abandon did not close run")
	}
}

func TestAdventureCheckpointAcrossIdleAndRestart(t *testing.T) {
	dir := t.TempDir()
	srv, rm := expeditionServer(t, dir)
	code := expedition(t, srv, "", "start", 0, 200).Code
	start := expedition(t, srv, code, "enter", 1, 200)
	room := rm.GetRoom(start.Battle.Room)
	seat, err := room.JoinRoom(start.Battle.ID, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = room.StartGame(); err != nil {
		t.Fatal(err)
	}
	if _, executed, err := seat.HandleAction(game.ActionMessage{Action: "set_trigger_order", Data: map[string]any{"manual": true}}); err != nil || executed {
		t.Fatal("trigger preference", executed, err)
	}
	if _, executed, err := seat.HandleAction(game.ActionMessage{Action: "resolve_action"}); err == nil || !executed {
		t.Fatal("missing rejected action with board revision")
	}
	deadline := time.Now().Add(4 * time.Second)
	for !room.PlayerStateView(0)["mulligan_done"].([]bool)[1] {
		if time.Now().After(deadline) {
			t.Fatal("bot did not choose opening hand")
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, _, err := seat.HandleAction(game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": false}}); err != nil {
		t.Fatal(err)
	}
	seat.Disconnect()
	before, err := json.Marshal(room.PlayerStateView(0))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		// Expire an idle room first, then cold-start from the same journal.
		rm.RemoveRoom(room.ID)
		if i == 1 {
			srv, rm = expeditionServer(t, dir)
		}
		if load := expedition(t, srv, code, "load", 0, 200); load.State.Stage != "battle" || len(rm.ListRooms()) != 0 {
			t.Fatal("map silently restarted battle")
		}
		expedition(t, srv, code, "equip", 2, 400)
		resumed := expedition(t, srv, code, "enter", 2, 200)
		room = rm.GetRoom(resumed.Battle.Room)
		if room == nil || resumed.Battle.ID == start.Battle.ID || resumed.State.Revision != 2 {
			t.Fatal("bad restored reservation")
		}
		if _, err := room.JoinRoom(start.Battle.ID, "", nil, nil); err == nil {
			t.Fatal("old owner joined recovered match")
		}
		after, err := json.Marshal(room.PlayerStateView(0))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("state changed after replay", err)
		}
		start = resumed
	}
	seat, err = room.JoinRoom(start.Battle.ID, "", nil, nil)
	if err != nil || !seat.Reconnected {
		t.Fatal(err)
	}
	if _, _, err := seat.HandleAction(game.ActionMessage{Action: "surrender"}); err != nil {
		t.Fatal(err)
	}
	seat.Disconnect()
	if lost := expedition(t, srv, code, "load", 0, 200); lost.State.Stage != "lost" || lost.State.Revision != 3 {
		t.Fatal("restored battle did not settle once")
	}
}

func TestAdventureLegacyMissingBattleIsLoss(t *testing.T) {
	dir := t.TempDir()
	srv, rm := expeditionServer(t, dir)
	code := expedition(t, srv, "", "start", 0, 200).Code
	joined := expedition(t, srv, code, "enter", 1, 200)
	key := sha256.Sum256([]byte(code))
	j := adventureJournal{dir: dir, rooms: rm}
	s, err := j.read(key)
	if err != nil {
		t.Fatal(err)
	}
	s.Battle = nil
	if err = j.write(key, s); err != nil {
		t.Fatal(err)
	}
	rm.RemoveRoom(joined.Battle.Room)
	for range 2 {
		lost := expedition(t, srv, code, "load", 0, 200)
		if lost.State.Stage != "lost" || lost.State.Revision != 3 || lost.State.Last.Result != "loss" {
			t.Fatal("unrecorded match reopened or settled twice")
		}
	}
}

func TestAdventureInvalidReplayPreservesRecord(t *testing.T) {
	dir := t.TempDir()
	srv, rm := expeditionServer(t, dir)
	code := expedition(t, srv, "", "start", 0, 200).Code
	b := expedition(t, srv, code, "enter", 1, 200)
	rm.RemoveRoom(b.Battle.Room)
	j := adventureJournal{rooms: rm, dir: dir}
	key := sha256.Sum256([]byte(code))
	s, err := j.read(key)
	if err != nil {
		t.Fatal(err)
	}
	s.Battle.Steps = []adventure.BattleStep{{Slot: 0, Action: json.RawMessage(`{"action":"surrender"}`), Check: "inconsistent"}}
	if err = j.write(key, s); err != nil {
		t.Fatal(err)
	}
	expedition(t, srv, code, "enter", 2, 503)
	after, err := j.read(key)
	if err != nil || !reflect.DeepEqual(after, s) || len(rm.ListRooms()) != 0 {
		t.Fatal("failed replay rewrote the save or leaked a room")
	}
	expedition(t, srv, code, "abandon", 2, 200)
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
	if len(r.State.Rolls) != len(r.State.Offers) {
		t.Fatal("missing offered packs")
	}
	for _, id := range r.State.Offers {
		roll := r.State.Rolls[id]
		if len(roll) != 6 {
			t.Fatal("pack size", id, roll)
		}
		for i, num := range roll {
			card := cards.PlayableCardDB[num]
			if card == nil || card.IsSkill() != (i >= 4) {
				t.Fatal("expected four main cards followed by two skills", id, roll)
			}
		}
		for _, num := range content.Book.Packs[id].Guaranteed {
			if !slices.Contains(roll, num) {
				t.Fatal("missing guaranteed card", id, num)
			}
		}
	}
	req := adventureRequest{Code: a.Code, Action: adventure.Action{Action: "pick", Revision: 3, ID: r.State.Offers[1]}}
	if adventurePost(j, req).Code != 200 || adventurePost(j, req).Code != 409 {
		t.Fatal("bad claim replay")
	}
	after := expedition(t, srv, a.Code, "load", 0, 200)
	chosen := req.Action.ID
	if !slices.Equal(after.State.Bag, r.State.Rolls[chosen]) || !slices.Equal(after.State.Packs, []string{chosen}) ||
		len(after.State.Rolls) != 1 || !slices.Equal(after.State.Rolls[chosen], r.State.Rolls[chosen]) {
		t.Fatal("claim not applied exactly once")
	}
	if err := os.WriteFile(j.path(key), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	expedition(t, srv, a.Code, "load", 0, 503)
}

func TestAdventureLegacyAndVolumeSeparation(t *testing.T) {
	dir := t.TempDir()
	srv, _ := expeditionServer(t, dir)
	h := srv.Config.Handler
	r := expedition(t, srv, "", "start", 0, 200)
	key := sha256.Sum256([]byte(r.Code))
	j := adventureJournal{dir: dir}
	// Old journals omitted the journey field. Only river can claim them.
	data, err := os.ReadFile(j.path(key))
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"journey":"river",`), nil, 1)
	if bytes.Contains(data, []byte("journey")) {
		t.Fatal("invalid legacy fixture")
	}
	if err = os.WriteFile(j.path(key), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"load", "abandon", "enter"} {
		for _, id := range []string{"moon", "crown", "unknown"} {
			w := adventurePost(h, adventureRequest{Code: r.Code, Action: adventure.Action{Journey: id, Action: action, Revision: 1, Node: "shoal"}})
			if w.Code != http.StatusBadRequest || bytes.Contains(w.Body.Bytes(), []byte(`"state"`)) {
				t.Fatalf("cross-volume %s/%s returned %d", id, action, w.Code)
			}
		}
	}
	got := expedition(t, srv, r.Code, "load", 0, 200)
	if got.State.Journey != "river" || got.State.Revision != 1 || got.State.Stage != "map" {
		t.Fatalf("legacy state lost: %+v", got.State)
	}
	for _, id := range []string{"river", "crown", "moon", "missing"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/adventure/book?journey="+id, nil))
		if id == "missing" {
			if w.Code != http.StatusNotFound {
				t.Fatalf("unexpected status: %d", w.Code)
			}
			continue
		}
		var page struct {
			Journey struct{ ID string }
			Nodes   map[string]struct {
				Threat string
				Cards  []string
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Journey.ID != id || len(page.Nodes) != 8 || bytes.Contains(w.Body.Bytes(), []byte(`"pairs"`)) {
			t.Fatalf("invalid public content for %s", id)
		}
		for node, f := range page.Nodes {
			if f.Threat == "" || len(f.Cards) == 0 {
				t.Fatalf("missing briefing for %s", node)
			}
		}
	}
}
