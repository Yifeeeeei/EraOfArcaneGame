package match

import (
	"bytes"
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

func newTeamForBroadcast(tb testing.TB, send func(game.GameEvent)) *Room {
	tb.Helper()
	tb.Setenv("ARCANE_ROOM_LOG_DIR", tb.TempDir())
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			tb.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	manager := NewRoomManager()
	room := manager.CreateTeamRoom(false)
	tb.Cleanup(func() { manager.RemoveRoom(room.ID) })
	for i := range 4 {
		deck, err := bot.Deck()
		if err != nil {
			tb.Fatal(err)
		}
		seat, err := room.JoinRoom(fmt.Sprintf("private-%d", i), "P", deck, send)
		if err != nil {
			tb.Fatal(err)
		}
		if err := seat.SetReady(true); err != nil {
			tb.Fatal(err)
		}
	}
	for i := range 2 {
		if err := room.JoinSpectator(fmt.Sprintf("viewer-%d", i), "V", send); err != nil {
			tb.Fatal(err)
		}
	}
	if err := room.StartGame(); err != nil {
		tb.Fatal(err)
	}
	return room
}

func BenchmarkTeamBroadcastWithReplay(b *testing.B) {
	room := newTeamForBroadcast(b, func(game.GameEvent) {})
	b.ReportAllocs()
	for b.Loop() {
		room.BroadcastState()
	}
}

func TestTeamSyncReplayPreservesPublicSnapshotsPerRecipient(t *testing.T) {
	var deliveries []game.GameEvent
	var engine *game.Engine
	room := newTeamForBroadcast(t, func(e game.GameEvent) {
		if e.Type == "state_sync" {
			deliveries = append(deliveries, e)
			// Simulate another action completing between two deliveries, while
			// the first public snapshot is already cached for this batch.
			if len(deliveries) == 1 {
				if err := engine.HandleAction(0, game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": true}}); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	engine = room.EngineSnapshot()
	public := make(map[uint64][]byte)
	for range 2 {
		state := engine.GetStateForSpectator()
		view, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		public[state["revision"].(uint64)] = view
		room.BroadcastState()
	}
	if len(deliveries) != 12 || len(public) != 2 || deliveries[0].Data["revision"] == deliveries[1].Data["revision"] {
		t.Fatal("expected a delivery per seat and viewer for two different revisions")
	}
	data, err := os.ReadFile(room.Logger.Path())
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte{'\n'}) {
		var row struct {
			Kind     string          `json:"kind"`
			Player   int             `json:"player"`
			Snapshot json.RawMessage `json:"snapshot"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		if row.Kind != "state_sync" {
			continue
		}
		if n >= len(deliveries) || deliveries[n].Player != row.Player {
			t.Fatalf("unexpected sync recipient at record %d", n)
		}
		event := deliveries[n]
		if !bytes.Equal(public[event.Data["revision"].(uint64)], row.Snapshot) {
			t.Fatalf("sync %d missing or logged a non-public snapshot", n)
		}
		if row.Player < 0 {
			raw, err := json.Marshal(event.Data)
			if err != nil || !bytes.Equal(raw, row.Snapshot) {
				t.Fatal("viewer received a different snapshot")
			}
		} else if you := event.Data["you"].(map[string]any); you["player_id"] != row.Player || you["hand"] == nil {
			t.Fatal("player did not get the correct private view")
		}
		n++
	}
	if n != len(deliveries) {
		t.Fatal("replay is missing state_sync records")
	}
}

func TestSpectatorReplacementOwnsItsDisconnect(t *testing.T) {
	room := &Room{}
	first, err := room.ConnectSpectator("viewer", "First", nil)
	if err != nil {
		t.Fatal(err)
	}
	received := 0
	second, err := room.ConnectSpectator("viewer", "Second", func(game.GameEvent) { received++ })
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.Done:
	default:
		t.Fatal("replacing a spectator must retire the old socket")
	}
	first.Disconnect()
	room.BroadcastLobby()
	if received != 1 || room.RoomInfo()["spectator_count"] != 1 {
		t.Fatal("old disconnect unregistered the new spectator")
	}
	second.Disconnect()
	if room.RoomInfo()["spectator_count"] != 0 || len(room.Spectators) != 0 {
		t.Fatal("spectator retained after closing the current socket")
	}
}

func TestDisconnectedGameOverCanRemoveRoomInsideEngineCallback(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	deck, err := bot.Deck()
	if err != nil {
		t.Fatal(err)
	}
	manager := NewRoomManager()
	room := manager.CreateTestRoom()
	first, err := room.JoinRoom("player", "First", deck, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := room.JoinRoom("other", "Other", deck, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = room.StartGame(); err != nil {
		t.Fatal(err)
	}
	var gameOver, finalState bool
	viewer, err := room.ConnectSpectator("viewer", "Viewer", func(event game.GameEvent) {
		switch event.Type {
		case "game_over":
			gameOver = true
		case "state_sync":
			finalState = event.Data["phase"] == "game_over" && event.Data["is_spectator"] == true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.Disconnect()
	replacement, err := room.JoinRoom("player", "First", deck, nil)
	if err != nil {
		t.Fatal(err)
	}
	surrender := game.ActionMessage{Action: "surrender"}
	if _, executed, err := first.HandleAction(surrender); err == nil || executed {
		t.Fatal("replaced player connection executed an action")
	}
	first.Disconnect()
	replacement.Disconnect()
	other.Disconnect()
	// A timer, tutorial step, or bot can finish a game with nobody online.
	done := make(chan error, 1)
	go func() { done <- room.EngineSnapshot().HandleAction(0, surrender) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("room cleanup attempted to re-enter the engine lock")
	}
	if manager.GetRoom(room.ID) != nil {
		t.Fatal("finished room survived its last human connection")
	}
	room.BroadcastState()
	select {
	case <-viewer.Done:
		t.Fatal("spectator connection closed before its final snapshot")
	default:
	}
	if !gameOver || !finalState {
		t.Fatal("spectator did not receive terminal event and public state")
	}
}

func TestOnlyUnoccupiedRoomsExpire(t *testing.T) {
	t.Setenv("ARCANE_ROOM_LOG_DIR", t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		manager := NewRoomManager()
		room := manager.CreateRoom()
		unused := manager.CreateTestRoom()
		time.Sleep(roomIdleTimeout - time.Second)
		seat, err := room.JoinRoom("human", "Player", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if manager.GetRoom(unused.ID) != nil || manager.GetRoom(room.ID) != room {
			t.Fatal("expiry failed to distinguish unused and active rooms")
		}
		seat.Disconnect()
		time.Sleep(roomIdleTimeout - time.Second)
		if manager.GetRoom(room.ID) == nil {
			t.Fatal("reconnected room inherited its previous expiry")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if manager.GetRoom(room.ID) != nil {
			t.Fatal("empty room was not released")
		}
		if _, err := room.JoinRoom("human", "Player", nil, nil); err == nil {
			t.Fatal("expired room accepted a stale join")
		}
	})
}

func TestRoomNumberExhaustionAndReuse(t *testing.T) {
	manager := NewRoomManager()
	for i := range 10000 {
		id := fmt.Sprintf("%04d", i)
		manager.rooms[id] = &Room{ID: id}
	}
	if manager.CreateTeamRoom(false) != nil {
		t.Fatal("room numbers must be unique and four digits")
	}
	manager.RemoveRoom("0007")
	room := manager.CreateRoom()
	if room == nil || room.ID != "0007" {
		t.Fatal("the last free room number should be reusable")
	}
	manager.RemoveRoom(room.ID)
}
