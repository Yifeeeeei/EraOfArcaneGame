package match

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"eraofarcane/adventure"
	"eraofarcane/cards"
	"eraofarcane/game"
)

func TestLegacyCostViewPreservesSingleQuote(t *testing.T) {
	first := map[string]int{"火": 2, "地": 1}
	second := map[string]int{"火": 3, "地": 0}
	hand := map[string]any{
		"effective_elements_cost":         second,
		"effective_elements_cost_options": []map[string]int{first, second},
	}
	beam := map[string]any{"number": "3501101", "rainbow_light_markers": 1, "needs_target": true}
	hero := map[string]any{"bound_skills": []map[string]any{beam}}
	view := map[string]any{
		"hand":                       []map[string]any{hand},
		"units":                      [3][3]any{{hero}},
		"attack_target_cost_options": map[string]any{},
	}
	legacyCostView(view)
	if got := hand["effective_elements_cost"].(map[string]int); got["地"] != 1 || got["火"] != 2 ||
		len(hand) != 1 || len(beam) != 2 || beam["needs_target"] != false || len(view) != 2 {
		t.Fatalf("unexpected v1 cost preview: %v", view)
	}
}

func TestAdventureReplayCompatibility(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	game.RegisterAllCardEffects()
	rm := NewRoomManager()
	defer func() {
		for _, room := range rm.ListRooms() {
			rm.RemoveRoom(room.ID)
		}
	}()
	var save adventure.Save
	for _, action := range []string{"start", "enter"} {
		if err := save.Apply(adventure.Action{Journey: "crown", Action: action, Node: "c_gate"}); err != nil {
			t.Fatal(err)
		}
	}
	save.First, save.Seed = 0, 91
	hooks := AdventureHooks{Record: func(_ string, step adventure.BattleStep) error {
		save.Battle.Steps = append(save.Battle.Steps, step)
		return nil
	}}
	room, _, err := rm.CreateAdventureRoom(&save, hooks)
	if err != nil {
		t.Fatal(err)
	}
	a := room.adventure
	engine := room.adventureEngine(room.ID, &playback{active: true})
	seats := [2]game.MatchSeat{{Name: a.heroName, Deck: a.deck}, {Deck: room.Players[1].Deck, IsBot: true}}
	if err := engine.SetupAdventureGame(seats, a.first, a.config); err != nil {
		t.Fatal(err)
	}

	// Simulate the previous build using a private copy, leaving the live card DB intact.
	hero := engine.State.Players[0].Hero
	printed := hero.Card
	old := *printed
	old.Description += " (previous wording)"
	legacy := *save.Battle
	legacy.Version, legacy.RulesVersion = 1, 0
	for _, action := range []game.ActionMessage{
		{Action: "mulligan", Data: map[string]any{"keep": true}},
		{Action: "set_trigger_order", Data: map[string]any{"manual": true}},
	} {
		raw, err := json.Marshal(action)
		if err != nil {
			t.Fatal(err)
		}
		step := adventure.BattleStep{Action: raw}
		hero.Card = printed
		step.Check, err = legacyBattleFingerprint(engine, step)
		if err != nil {
			t.Fatal(err)
		}
		legacy.Steps = append(legacy.Steps, step)
		hero.Card = &old
		if _, _, err := room.handleMatchAction(engine, 0, action); err != nil {
			t.Fatal(err)
		}
	}
	rm.RemoveRoom(room.ID)

	current := *save.Battle
	resume := func(log *adventure.BattleLog, wantErr bool) {
		t.Helper()
		save.Battle = log
		restored, result, err := rm.CreateAdventureRoom(&save, hooks)
		if wantErr {
			if !errors.Is(err, ErrAdventureReplay) || restored != nil || result != nil || len(rm.ListRooms()) != 0 {
				t.Fatalf("inconsistent battle was accepted: %v", err)
			}
			return
		}
		if err != nil || result != nil || restored == nil {
			t.Fatalf("could not resume: %v", err)
		}
		defer rm.RemoveRoom(restored.ID)
		state := restored.Engine.State
		if !state.MulliganDone[0] || state.Players[0].Hero.Card.Description != printed.Description {
			t.Fatal("mulligan or current card wording was lost")
		}
	}
	resume(&current, false)
	save.Seed++
	resume(&current, true)
	save.Seed--
	unsupported := current
	unsupported.RulesVersion++
	resume(&unsupported, true)
	unsupported = current
	unsupported.Version++
	resume(&unsupported, true)

	broken := legacy
	broken.Steps = slices.Clone(legacy.Steps)
	broken.Steps[1].Check = "damaged"
	resume(&broken, true)
	if broken.Version != 1 || broken.RulesVersion != 0 || broken.Steps[0].Check != legacy.Steps[0].Check {
		t.Fatal("partially migrated a damaged legacy log")
	}
	resume(&legacy, false)
	if legacy.Version != battleLogVersion || legacy.RulesVersion != battleRulesVersion ||
		legacy.Steps[0].Check != current.Steps[0].Check || legacy.Steps[1].Check != current.Steps[1].Check {
		t.Fatal("verified legacy log did not upgrade to the same rule checks")
	}
	resume(&legacy, false)
}
