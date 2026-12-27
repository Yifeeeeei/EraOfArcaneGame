package match

import (
	"eraofarcane/game"
	"reflect"
	"testing"
	"time"
)

func TestDisconnectPlayerAndSpectatorWithSameIDAreRoleSpecific(t *testing.T) {
	room := &Room{
		ID:         "same-id",
		IsStarted:  true,
		Spectators: make(map[string]*RoomSpectator),
	}
	room.Players[0] = &RoomPlayer{
		ID:          "shared",
		Name:        "Player",
		SendFn:      func(game.GameEvent) {},
		IsConnected: true,
	}
	room.Spectators["shared"] = &RoomSpectator{
		ID:          "shared",
		Name:        "Watcher",
		SendFn:      func(game.GameEvent) {},
		IsConnected: true,
	}

	room.DisconnectPlayer("shared")

	if room.Players[0] == nil || room.Players[0].IsConnected {
		t.Fatalf("player connection should be marked disconnected")
	}
	if spectator := room.Spectators["shared"]; spectator == nil || !spectator.IsConnected || spectator.SendFn == nil {
		t.Fatalf("spectator should remain connected after player disconnect, got %+v", spectator)
	}

	spectator := room.Spectators["shared"]
	room.DisconnectSpectator("shared")

	if room.Players[0] == nil || room.Players[0].SendFn != nil || room.Players[0].IsConnected {
		t.Fatalf("spectator disconnect should not reconnect or remove player, got %+v", room.Players[0])
	}
	if spectator.IsConnected || spectator.SendFn != nil || room.Spectators["shared"] != nil {
		t.Fatalf("disconnected spectator should release its callback and map entry, got %+v", spectator)
	}
}

func TestDisconnectPlayerDuringStartKeepsSeat(t *testing.T) {
	room := &Room{
		ID:         "starting",
		isStarting: true,
	}
	room.Players[0] = &RoomPlayer{
		ID:          "p1",
		Name:        "Player",
		SendFn:      func(game.GameEvent) {},
		IsConnected: true,
	}

	room.DisconnectPlayer("p1")

	if room.Players[0] == nil {
		t.Fatal("player seat should be kept while game start is in progress")
	}
	if room.Players[0].IsConnected || room.Players[0].SendFn != nil {
		t.Fatalf("player should be marked disconnected during start, got %+v", room.Players[0])
	}
}

func TestJoinRoomDuringStartDoesNotReplacePlayers(t *testing.T) {
	room := &Room{
		ID:         "starting-join",
		isStarting: true,
	}
	room.Players[0] = &RoomPlayer{ID: "p1", Name: "Player1"}
	room.Players[1] = &RoomPlayer{ID: "p2", Name: "Player2"}

	if _, err := room.JoinRoom("p3", "Player3", nil, nil); err == nil {
		t.Fatal("new players should not join while game start is in progress")
	}
}

func TestFinishedRoomWaitsForCurrentPlayerConnectionsToLeave(t *testing.T) {
	manager := NewRoomManager()
	room := manager.CreateRoom()
	t.Cleanup(func() { manager.RemoveRoom(room.ID) })

	first, err := room.JoinRoom("p1", "Player 1", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := room.JoinRoom("p2", "Player 2", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	room.IsStarted = true

	second.Disconnect()
	if manager.GetRoom(room.ID) != room || room.RoomInfo()["player_count"] != 1 {
		t.Fatal("an active match should keep its reserved seat and count online players")
	}
	reconnected, err := room.JoinRoom("p2", "Player 2", nil, nil)
	if err != nil || !reconnected.Reconnected || reconnected.Slot != second.Slot {
		t.Fatalf("rejoin did not restore the reserved seat: %v", err)
	}
	second.Disconnect()
	if room.RoomInfo()["player_count"] != 2 {
		t.Fatal("an old disconnect should not affect the new connection")
	}

	if err := room.JoinSpectator("viewer", "Spectator", nil); err != nil {
		t.Fatal(err)
	}
	room.sendGameEvent(game.GameEvent{Type: "game_over", Player: -1}, -1)
	first.Disconnect()
	if manager.GetRoom(room.ID) != room {
		t.Fatal("finished match disappeared before the last player left")
	}
	if info := room.RoomInfo(); info["player_count"] != 1 || info["is_finished"] != true {
		t.Fatalf("unexpected finished room info: %v", info)
	}
	reconnected.Disconnect()
	if manager.GetRoom(room.ID) != nil || len(manager.ListRooms()) != 0 {
		t.Fatal("finished match should be removed even while a spectator is connected")
	}
	if _, err := room.JoinRoom("p1", "Player 1", nil, nil); err == nil {
		t.Fatal("a stale room reference should not accept a new connection after cleanup")
	}
}

func TestSendGameEventSnapshotsBeforeSending(t *testing.T) {
	room := &Room{
		ID:         "event-send",
		IsStarted:  true,
		Engine:     game.NewEngine("event-send", nil),
		Spectators: make(map[string]*RoomSpectator),
	}
	done := make(chan struct{}, 1)
	room.Spectators["watcher"] = &RoomSpectator{
		ID:          "watcher",
		Name:        "Watcher",
		IsConnected: true,
		SendFn: func(game.GameEvent) {
			_ = room.RoomInfo()
			done <- struct{}{}
		},
	}

	room.sendGameEvent(game.GameEvent{Type: "game_start", Player: -1}, -1)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sendGameEvent should not hold room lock while invoking SendFn")
	}
}

func TestSendGameEventSkipsSpectatorsBeforeStartPublished(t *testing.T) {
	room := &Room{
		ID:         "setup-events",
		Spectators: make(map[string]*RoomSpectator),
	}
	called := false
	room.Spectators["watcher"] = &RoomSpectator{
		ID:          "watcher",
		Name:        "Watcher",
		IsConnected: true,
		SendFn: func(game.GameEvent) {
			called = true
		},
	}

	room.sendGameEvent(game.GameEvent{Type: "phase_change", Player: -1}, -1)

	if called {
		t.Fatal("setup-time public events should not reach spectators before state_sync baseline is available")
	}
}

func TestSendGameEventProjectsPublicSpectatorFeedback(t *testing.T) {
	var playerEvents, spectatorEvents []game.GameEvent
	room := &Room{
		IsStarted: true,
		Engine:    &game.Engine{},
		Players: [4]*RoomPlayer{
			{SendFn: func(e game.GameEvent) { playerEvents = append(playerEvents, e) }},
		},
		Spectators: map[string]*RoomSpectator{
			"watcher": {SendFn: func(e game.GameEvent) { spectatorEvents = append(spectatorEvents, e) }},
		},
	}
	card := map[string]any{"instance_id": "card", "name": "Public card", "category": "气", "owner": 0}
	placement := map[string]any{"player": 0, "slot": 2, "card": card}
	legendary := map[string]any{"instance_id": "item", "name": "Public item", "category": "火", "owner": 0,
		"number": "2111001", "type": "道具", "tag": "传奇-装备-神器", "output_path": "output/2111001.jpg"}
	publicEquip := map[string]any{"player": 0, "slot": 3, "card": legendary}
	room.sendGameEvent(game.GameEvent{Type: "learn_skill", Player: -1, Data: placement}, -1)
	room.sendGameEvent(game.GameEvent{Type: "equip", Player: -1, Data: publicEquip}, -1)
	position := &game.Position{Col: 1, Row: 0}
	room.sendGameEvent(game.GameEvent{Type: "damage_prevented", Player: -1, Data: map[string]any{
		"source": map[string]any{"name": "Unrevealed prevention source"},
		"target": map[string]any{
			"instance_id": "unit", "name": "Public unit", "owner": 1, "position": position,
			"under_cards": []string{"Other card"},
		},
		"amount": 2,
		"reason": "field_prevention",
	}}, -1)
	room.sendGameEvent(game.GameEvent{Type: "equip", Player: -1, Data: map[string]any{
		"card": map[string]any{"name": "Face-down counter", "number": "2111001", "tag": "传奇-反制", "is_set_counter": true},
	}}, -1)
	room.sendGameEvent(game.GameEvent{Type: "learn_skill", Player: 0, Data: placement}, 0)
	room.sendGameEvent(game.GameEvent{Type: "pending_action", Player: 0}, 0)

	expected := []game.GameEvent{
		{Type: "learn_skill", Player: -1, Data: placement},
		{Type: "equip", Player: -1, Data: publicEquip},
		{Type: "damage_prevented", Player: -1, Data: map[string]any{
			"amount": 2,
			"target": map[string]any{
				"instance_id": "unit", "name": "Public unit", "owner": 1, "position": *position,
			},
		}},
	}
	if !reflect.DeepEqual(spectatorEvents, expected) {
		t.Fatalf("spectator feedback = %#v, want %#v", spectatorEvents, expected)
	}
	if len(playerEvents) != 6 || playerEvents[2].Data["source"] == nil {
		t.Fatalf("player should receive the original events, got %#v", playerEvents)
	}
}

func TestSearchResultReachesEverySeatButCandidatesStayPrivate(t *testing.T) {
	var seen [3][]string
	record := func(seat int) func(game.GameEvent) {
		return func(event game.GameEvent) { seen[seat] = append(seen[seat], event.Type) }
	}
	room := &Room{
		IsStarted: true, Engine: &game.Engine{},
		Players:    [4]*RoomPlayer{{SendFn: record(0)}, {SendFn: record(1)}},
		Spectators: map[string]*RoomSpectator{"watcher": {SendFn: record(2)}},
	}
	room.sendGameEvent(game.GameEvent{Type: "pending_action", Player: 0}, 0)
	room.sendGameEvent(game.GameEvent{Type: "search_reveal", Player: -1}, -1)
	room.sendGameEvent(game.GameEvent{Type: "search_card", Player: 0}, 0)
	want := [3][]string{{"pending_action", "search_reveal", "search_card"}, {"search_reveal"}, {"search_reveal"}}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("unexpected search delivery: got %v, want %v", seen, want)
	}
}

func TestBroadcastSpectatorStateDoesNotHoldRoomLock(t *testing.T) {
	engine := game.NewEngine("broadcast-state", nil)
	engine.State.Players[0] = &game.PlayerState{PlayerID: 0, PlayerName: "P1"}
	engine.State.Players[1] = &game.PlayerState{PlayerID: 1, PlayerName: "P2"}
	room := &Room{
		ID:         "broadcast-state",
		IsStarted:  true,
		Engine:     engine,
		Spectators: make(map[string]*RoomSpectator),
	}
	done := make(chan struct{}, 1)
	room.Spectators["watcher"] = &RoomSpectator{
		ID:          "watcher",
		Name:        "Watcher",
		IsConnected: true,
		SendFn: func(game.GameEvent) {
			_ = room.RoomInfo()
			done <- struct{}{}
		},
	}

	room.BroadcastSpectatorState()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("BroadcastSpectatorState should not hold room lock while serializing or sending")
	}
}
