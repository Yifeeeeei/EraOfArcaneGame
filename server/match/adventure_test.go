package match

import (
	"encoding/json"
	"errors"
	"math/rand"
	"slices"
	"testing"
	"time"

	"eraofarcane/adventure"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
)

// Drive real policies through several turns, then recover at a command
// boundary. This exercises seeded draws, instance targets and AI history.
func TestAdventureMultiTurnReplay(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	game.RegisterAllCardEffects()
	for _, volume := range []string{"river", "crown", "moon"} {
		t.Run(volume, func(t *testing.T) {
			rm := NewRoomManager()
			defer func() {
				for _, r := range rm.ListRooms() {
					rm.RemoveRoom(r.ID)
				}
			}()
			var save adventure.Save
			if err := save.Apply(adventure.Action{Journey: volume, Action: "start"}); err != nil {
				t.Fatal(err)
			}
			if err := save.Apply(adventure.Action{Journey: volume, Action: "enter", Node: save.Run.Choices[0]}); err != nil {
				t.Fatal(err)
			}
			save.First, save.Seed = 0, 91
			var final *adventure.Result
			hooks := AdventureHooks{
				Record: func(_ string, s adventure.BattleStep) error {
					save.Battle.Steps = append(save.Battle.Steps, s)
					return nil
				},
				Complete: func(_ string, result adventure.Result) { final = &result },
			}
			room, _, err := rm.CreateAdventureRoom(&save, hooks)
			if err != nil {
				t.Fatal(err)
			}
			seat, err := room.JoinRoom(save.Owner, "", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = room.StartGame(); err != nil {
				t.Fatal(err)
			}
			room.stopBot()
			<-room.botDone
			player := roomBot{slot: 0, id: save.Owner, policy: bot.New()}
			enemy := roomBot{slot: 1, id: "river_opponent", policy: room.adventure.policy}
			for len(save.Battle.Steps) < 80 && final == nil {
				if !room.playBotAction(room.Engine, player) && !room.playBotAction(room.Engine, enemy) {
					t.Fatal("both players blocked")
				}
			}
			seat.Disconnect()
			rm.RemoveRoom(room.ID)
			if len(save.Battle.Steps) < 5 {
				t.Fatal("battle ended before card actions")
			}
			// Resume just before the last step to compare the full private views.
			n := len(save.Battle.Steps) - 1
			last := save.Battle.Steps[n]
			save.Battle.Steps = save.Battle.Steps[:n]
			raw, err := json.Marshal(save)
			if err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			var copy adventure.Save
			if err = json.Unmarshal(raw, &copy); err != nil {
				t.Fatal(err)
			}
			room, result, err := rm.CreateAdventureRoom(&copy, hooks)
			if err != nil || result != nil {
				t.Fatal("replay diverged", result, err)
			}
			t.Logf("%d commands, %d bytes, replay %v", n, len(raw), time.Since(started))
			got, err := battleFingerprint(room.Engine, last)
			if err != nil || got != last.Check {
				t.Fatal("state changed during recovery", err)
			}
		})
	}
}

func TestAdventureResumePendingOrderAndFinalCommand(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	game.RegisterAllCardEffects()
	var save adventure.Save
	if err := save.Apply(adventure.Action{Journey: "crown", Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if err := save.Apply(adventure.Action{Journey: "crown", Action: "enter", Node: "c_gate"}); err != nil {
		t.Fatal(err)
	}
	save.Run.Relics = []string{"c_key"}
	save.First = 0
	// Fire Sprite is free and its entry prompts both the key and command.
	for seed := int64(1); seed <= 100; seed++ {
		main := slices.Clone(save.Run.Main)
		rand.New(rand.NewSource(seed)).Shuffle(len(main), func(i, j int) { main[i], main[j] = main[j], main[i] })
		if slices.Contains(main[:4], "1121001") {
			save.Seed = seed
			break
		}
	}
	rm := NewRoomManager()
	defer func() {
		for _, room := range rm.ListRooms() {
			rm.RemoveRoom(room.ID)
		}
	}()
	offline := true
	completed := 0
	hooks := AdventureHooks{
		Record: func(owner string, step adventure.BattleStep) error {
			if offline {
				return errors.New("storage unavailable")
			}
			if owner != save.Owner {
				return errors.New("wrong owner")
			}
			save.Battle.Steps = append(save.Battle.Steps, step)
			return nil
		},
		Complete: func(string, adventure.Result) { completed++ },
	}
	room, _, err := rm.CreateAdventureRoom(&save, hooks)
	if err != nil {
		t.Fatal(err)
	}
	seat, err := room.JoinRoom(save.Owner, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = room.StartGame(); err != nil {
		t.Fatal(err)
	}
	// Drive the same scheduler entry point synchronously for this fixture.
	room.stopBot()
	<-room.botDone
	ai := roomBot{slot: 1, id: "river_opponent", policy: room.adventure.policy}
	manual := game.ActionMessage{Action: "set_trigger_order", Data: map[string]any{"manual": true}}
	if _, executed, err := seat.HandleAction(manual); !errors.Is(err, errBattleWrite) || executed {
		t.Fatal("unpersisted action acknowledged")
	}
	if !room.playBotAction(room.Engine, ai) || room.Engine.State.MulliganDone[1] || room.adventure.retry == nil {
		t.Fatal("bot advanced without a durable move")
	}
	seat.Disconnect()
	offline = false
	if room.playBotAction(room.Engine, ai) {
		t.Fatal("AI acted in an empty room")
	}
	seat, err = room.JoinRoom(save.Owner, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !room.playBotAction(room.Engine, ai) || !room.Engine.State.MulliganDone[1] || room.adventure.retry != nil {
		t.Fatal("bot did not retry after storage recovered")
	}
	if _, _, err := seat.HandleAction(manual); err != nil {
		t.Fatal(err)
	}
	if _, _, err := seat.HandleAction(game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": true}}); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, c := range room.Engine.State.Players[0].Hand {
		if c.Card.Number == "1121001" {
			id = c.InstanceID
		}
	}
	summon := game.ActionMessage{Action: "summon", Data: map[string]any{"instance_id": id, "col": float64(0), "row": float64(0)}}
	if _, _, err := seat.HandleAction(summon); err != nil {
		t.Fatal(err)
	}
	pending := room.Engine.State.PendingAction
	if pending == nil || pending.Type != "trigger_order" || len(pending.Candidates) != 2 {
		t.Fatalf("expected manual order, got %+v", pending)
	}
	seat.Disconnect()
	rm.RemoveRoom(room.ID)
	room, result, err := rm.CreateAdventureRoom(&save, hooks)
	if err != nil || result != nil {
		t.Fatal("restore", result, err)
	}
	room.stopBot()
	<-room.botDone
	seat, err = room.JoinRoom(save.Owner, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := room.Engine.State.PendingAction; got == nil || got.DecisionID != pending.DecisionID || got.Type != "trigger_order" {
		t.Fatal("pending decision not restored")
	}
	reverse := []any{pending.Candidates[1]["instance_id"], pending.Candidates[0]["instance_id"]}
	if _, _, err := seat.HandleAction(game.ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": reverse}}); err != nil {
		t.Fatal(err)
	}
	if room.Engine.State.PendingAction != nil || room.Engine.State.Players[0].Elements["火"] < 1 {
		t.Fatal("restored trigger callbacks were lost")
	}
	if _, _, err := seat.HandleAction(game.ActionMessage{Action: "surrender"}); err != nil {
		t.Fatal(err)
	}
	if completed != 1 {
		t.Fatal("live completion missing")
	}
	seat.Disconnect()
	// A crash here left the last command on disk, but no committed result.
	room, result, err = rm.CreateAdventureRoom(&save, hooks)
	if err != nil || room != nil || result == nil || result.Result != "loss" || completed != 1 {
		t.Fatal("terminal command replay", result, err)
	}
	save.Battle.Steps[len(save.Battle.Steps)-1].Action = json.RawMessage(`{"action":"end_turn"}`)
	if room, _, err := rm.CreateAdventureRoom(&save, hooks); err == nil || room != nil || len(rm.ListRooms()) != 0 {
		t.Fatal("inconsistent replay was published")
	}
}
