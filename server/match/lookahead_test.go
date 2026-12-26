package match

import (
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"testing"
	"time"
)

func TestPlannedOpponentPlaysInASoloRoom(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	rm := NewRoomManager()
	const id = "royal-heavy-fire-v1"
	room, err := rm.CreateSoloRoomWithProfile(id)
	if err != nil {
		t.Fatal(err)
	}
	defer rm.RemoveRoom(room.ID)
	deck, err := model.ParseDeckCode(bot.DeckCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := room.JoinRoom("human", "Human", deck, func(game.GameEvent) {}); err != nil {
		t.Fatal(err)
	}
	if err := room.StartGame(); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	ai := room.Players[1]
	follows := ai.IsBot && ai.SendFn != nil
	engine := room.Engine
	room.mu.Unlock()
	if !follows {
		t.Fatal("the look-ahead seat does not follow the match events")
	}
	if err := engine.HandleAction(0, game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": true}}); err != nil {
		t.Fatal(err)
	}
	// Pass the first turn and wait until the AI has completed its own.
	answered := false
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		view := engine.GetStateForPlayer(0)
		if view["current_turn"] == 1 {
			answered = true
		} else if answered {
			return
		}
		if view["decision_player"] != 0 {
			continue
		}
		switch view["phase"] {
		case "main":
			_ = engine.HandleAction(0, game.ActionMessage{Action: "end_turn"})
		case "defense_window":
			_ = engine.HandleAction(0, game.ActionMessage{Action: "no_defend"})
		}
	}
	t.Fatalf("no progress: %v", engine.GetStateForPlayer(0)["phase"])
}
