package game

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"
)

func TestDrawCounterDoesNotRevealTheDraw(t *testing.T) {
	checkThirdDrawPrivacy(t, false)
}

func TestSearchCounterDoesNotRevealTheDraw(t *testing.T) {
	checkThirdDrawPrivacy(t, true)
}

func checkThirdDrawPrivacy(t *testing.T, search bool) {
	t.Helper()
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic", true: "manual"}[manual], func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, manual)
			a, b := e.State.Players[0], e.State.Players[1]
			drawn := e.newCardInstance(baseCard(t, "1121003"), 0, 0)
			a.Deck, a.Hand, a.DrawCountThisTurn = []*CardInstance{drawn}, nil, 2
			// Two public observers allow ordering without including the face-down rune.
			a.Equipment[0] = e.newCardInstance(baseCard(t, "2311002"), 0, 0)
			a.Equipment[1] = e.newCardInstance(baseCard(t, "2311101"), 0, 0)
			water := placeUnit(baseCard(t, "1221003"), 1, 0, 0, e)
			rune := e.newCardInstance(baseCard(t, "2221010"), 1, 0)
			b.Hand = []*CardInstance{rune}
			b.Elements["水"] = 2
			if err := e.placeCounterTrap(1, rune, 0); err != nil {
				t.Fatal(err)
			}
			from := len(e.log)
			if search {
				if got := e.searchDeckCardToHand(0, drawn.InstanceID); got != drawn {
					t.Fatal("search failed to take the selected card")
				}
			} else {
				e.drawCards(0, 1)
			}
			if manual {
				resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "2311101", "2311002")...)
			}
			if p := e.State.PendingAction; p == nil || p.PlayerID != 0 || p.Type != "thunder_drum_mark" {
				t.Fatal("the drawing player should be offered a choice to reveal the card")
			}
			resolvePendingSelection(t, e, 0) // Keep the draw hidden.
			if a.DrawCountThisTurn != 3 || a.DrawnTurn[drawn.InstanceID] != e.State.TurnNumber ||
				a.Equipment[1].Statuses[skyCityZenithStoneMarkerStatus] != 1 || a.RevealedHand[drawn.InstanceID] {
				t.Fatal("the third card must count once for the stone and stay hidden after declining the drum")
			}

			assertHidden := func(where string, payload any, card *CardInstance) {
				t.Helper()
				data, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				for _, value := range []string{card.Card.Number, card.Card.Name, card.InstanceID} {
					if bytes.Contains(data, []byte(strconv.Quote(value))) {
						t.Errorf("%s exposes the hidden card", where)
						break
					}
				}
			}
			checkPrompt := func(where string, payload any) {
				t.Helper()
				prompt, _ := payload.(map[string]any)
				context, _ := prompt["context"].(map[string]any)
				if prompt["type"] != "counter_trigger" || prompt["player_id"] != 1 ||
					context["trigger"] != "draw" || context["source_player"] != 0 || context["draw_count"] != 3 {
					t.Fatalf("%s missing the counter owner's public draw context", where)
				}
				if _, ok := context["source"]; ok {
					t.Errorf("%s includes the drawn card in the counter context", where)
				}
				assertHidden(where, prompt, drawn)
			}
			events := 0
			for _, event := range e.log[from:] {
				if event.Type == "pending_action" && event.Data["type"] == "counter_trigger" {
					events++
					if event.Player != 1 {
						t.Fatal("the counter prompt must be private to the rune owner")
					}
					checkPrompt("event", event.Data)
				}
			}
			if events != 1 {
				t.Fatalf("got %d counter prompts, want one", events)
			}
			view := e.GetStateForPlayer(1)
			checkPrompt("reconnect", view["pending_action"])
			assertHidden("counter owner's view", view, drawn)
			assertHidden("spectator's view", e.GetStateForSpectator(), drawn)

			before := effectiveElementsGain(water)["水"]
			resolvePendingSelection(t, e, 1, rune.InstanceID)
			resolvePendingSelection(t, e, 1, water.InstanceID)
			if effectiveElementsGain(water)["水"] != before+2 || e.State.PendingAction != nil || e.triggerBatch != nil {
				t.Fatal("the rune must resolve normally and finish the draw group")
			}
		})
	}
}

func TestTideRuneCountsSearchesWithinOnePlayersTurn(t *testing.T) {
	e := setupEffectTest(t)
	a, b := e.State.Players[0], e.State.Players[1]
	a.Hand, a.DrawCountThisTurn = nil, 2
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	// The other player now acts in the same numbered round. Draws by the
	// previous player must start a fresh count even on the opponent's turn.
	if e.State.CurrentTurn != 1 || a.DrawCountThisTurn != 0 {
		t.Fatal("draw counts carried over when the acting player changed")
	}
	placeUnit(baseCard(t, "1221003"), 1, 0, 0, e)
	rune := e.newCardInstance(baseCard(t, "2221010"), 1, 0)
	b.Hand, b.Elements["水"] = []*CardInstance{rune}, 2
	if err := e.placeCounterTrap(1, rune, 0); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 4; n++ {
		if e.searchDeckCardToHand(0, a.Deck[0].InstanceID) == nil || a.DrawCountThisTurn != n {
			t.Fatalf("search %d should count as one draw", n)
		}
		if n == 3 {
			if p := e.State.PendingAction; p == nil || p.Type != "counter_trigger" || p.PlayerID != 1 || p.Context["draw_count"] != 3 {
				t.Fatal("the rune should be offered on the third search")
			}
			resolvePendingSelection(t, e, 1) // Leave the rune set for the fourth search.
		}
		if e.State.PendingAction != nil || !rune.IsSetCounter {
			t.Fatalf("unexpected counter window or spent rune after search %d", n)
		}
	}
}

func TestOkoruDrawsNotifyBothBoardsAndTideRuneOnlyOnThirdDraw(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic", true: "manual"}[manual], func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, manual)
			a, b := e.State.Players[0], e.State.Players[1]
			placeUnit(baseCard(t, "1221003"), 1, 0, 0, e)
			rune := e.newCardInstance(baseCard(t, "2221010"), 1, 0)
			b.Hand = []*CardInstance{rune}
			b.Elements["水"] = 2
			if err := e.placeCounterTrap(1, rune, 0); err != nil {
				t.Fatal(err)
			}
			okoru := e.newCardInstance(baseCard(t, "1611001"), 0, 0)
			hidden := e.newCardInstance(baseCard(t, "1121003"), 0, 0)
			dandelion := e.newCardInstance(baseCard(t, "1321003"), 0, 0)
			last := e.newCardInstance(baseCard(t, "1021001"), 0, 0)
			a.Hand, a.Deck = []*CardInstance{okoru}, []*CardInstance{hidden, dandelion, last}
			a.DrawCountThisTurn = 2
			a.Elements["暗"], a.Elements["气"] = 4, 1
			life := a.Hero.CurrentLife
			summon := func(card *CardInstance, col int) {
				t.Helper()
				if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
					"instance_id": card.InstanceID, "col": col, "row": 0,
				}}); err != nil {
					t.Fatal(err)
				}
			}
			summon(okoru, 0)
			resolvePendingSelection(t, e, 0, hidden.InstanceID, dandelion.InstanceID)
			p := e.State.PendingAction
			if p == nil || p.PlayerID != 1 || p.Type != "counter_trigger" || p.Context["draw_count"] != 3 || p.Context["source"] != nil {
				t.Fatal("Okoru's third draw should offer a private counter without showing the drawn card")
			}
			resolvePendingSelection(t, e, 1)
			if e.State.PendingAction != nil || !rune.IsSetCounter || a.DrawCountThisTurn != 4 || a.Hero.CurrentLife != life-2 {
				t.Fatal("declining the third draw must not offer the rune again on the fourth")
			}
			if a.RevealedHand[hidden.InstanceID] || !a.RevealedHand[dandelion.InstanceID] ||
				a.DrawnTurn[hidden.InstanceID] != e.State.TurnNumber || a.DrawnTurn[dandelion.InstanceID] != e.State.TurnNumber {
				t.Fatal("Okoru must apply the normal hand visibility and draw timing rules")
			}
			summon(dandelion, 1)
			if a.DrawCountThisTurn != 5 || len(a.Hand) != 2 || a.Hand[1] != last || e.State.PendingAction != nil || e.triggerBatch != nil {
				t.Fatal("Dandelion must draw once on entry without reopening the rune's window")
			}
		})
	}
}
