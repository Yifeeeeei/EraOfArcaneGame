package game

import "testing"

func TestSearchDrawTriggersBeforeWhaleContinuationAndDiscard(t *testing.T) {
	for _, mode := range []string{"auto", "manual"} {
		t.Run(mode, func(t *testing.T) {
			e, barrier := displaySpellDuel(t, "3121008")
			e.SetManualTriggerOrder(0, mode == "manual")
			p := e.State.Players[0]
			whale := placeUnit(baseCard(t, "1211102"), 0, 0, 0, e)
			whale.Statuses[flowerSeaDreamWhaleCreationCountStatus] = 1
			placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
			drum := e.newCardInstance(baseCard(t, "2311002"), 0, 1)
			p.Equipment[0] = drum
			for len(p.Hand) < 4 {
				p.Hand = append(p.Hand, e.newCardInstance(baseCard(t, "1021001"), 0, 1))
			}
			bloom := e.newCardInstance(baseCard(t, "2201101"), 0, 1)
			p.Deck = []*CardInstance{bloom}

			requireChoice := func(want string) {
				t.Helper()
				a := e.State.PendingAction
				if a == nil {
					t.Fatalf("expected %s, no pending action", want)
				}
				if a.PlayerID != 0 || a.Type != want {
					t.Fatalf("expected %s for player 0, got %s for player %d", want, a.Type, a.PlayerID)
				}
			}
			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": barrier.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			requireChoice("flower_sea_dream_whale_search")
			resolvePendingSelection(t, e, 0, bloom.InstanceID)

			requireChoice("thunder_drum_mark")
			if len(p.Hand) != 5 || !containsCardInstance(p.Hand, bloom) || whale.Statuses[flowerSeaDreamWhaleCreationCountStatus] != 2 {
				t.Fatal("the search continuation must wait until the draw trigger resolves")
			}
			resolvePendingSelection(t, e, 0, bloom.InstanceID)
			requireChoice("discard")
			if !p.RevealedHand[bloom.InstanceID] || thunderDrumMarks(drum) != 1 || whale.Statuses[flowerSeaDreamWhaleCreationCountStatus] != 0 {
				t.Fatal("expected the reveal, drum mark and whale counter reset before the hand limit discard")
			}

			// Discard the card just revealed. A late drum prompt could no longer mark it.
			resolvePendingSelection(t, e, 0, bloom.InstanceID)
			if len(p.Hand) != 4 || !containsCardInstance(p.Graveyard, bloom) || p.DrawCountThisTurn != 1 || thunderDrumMarks(drum) != 1 ||
				e.State.PendingAction != nil || e.State.Phase != PhaseMain || barrier.Statuses[StatusAbilityDuration] != 1 {
				t.Fatal("the discard should resume the original cast without repeating the draw or reveal")
			}
		})
	}
}

func TestNestedSearchWaitsForOrderedRevealsAndSelfDiscard(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
	for len(p.Hand) < e.handLimitForPlayer(p) {
		p.Hand = append(p.Hand, e.newCardInstance(baseCard(t, "1021001"), 0, 1))
	}
	drum := e.newCardInstance(baseCard(t, "2311002"), 0, 1)
	stone := e.newCardInstance(baseCard(t, "2311101"), 0, 1)
	p.Equipment[0], p.Equipment[1] = drum, stone
	shackle := e.newCardInstance(baseCard(t, "2501001"), 0, 1)
	p.Deck = []*CardInstance{shackle}
	var resumed int
	e.runTriggerGroup("检索", []orderedTrigger{{source: drum, run: func() {
		e.searchDeckCardToHandThen(0, shackle.InstanceID, func(*CardInstance) { resumed++ })
	}}})
	resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "2311002", "2311101")...)
	if a := e.State.PendingAction; a == nil || a.Type != "thunder_drum_mark" || resumed != 0 ||
		!containsCardInstance(p.Hand, shackle) || stone.Statuses[skyCityZenithStoneMarkerStatus] != 0 {
		t.Fatal("Shackle must remain available for the first ordered reveal")
	}
	resolvePendingSelection(t, e, 0, shackle.InstanceID)
	if a := e.State.PendingAction; a == nil || a.Type != "shackle_draw" || resumed != 0 ||
		thunderDrumMarks(drum) != 1 || stone.Statuses[skyCityZenithStoneMarkerStatus] != 1 || !containsCardInstance(p.Graveyard, shackle) {
		t.Fatal("both observers must finish before the drawn card discards itself")
	}
	resolvePendingSelection(t, e, 0)
	if resumed != 1 || e.State.PendingAction != nil || e.triggerBatch != nil || len(p.Hand) != e.handLimitForPlayer(p) {
		t.Fatal("resume the search once, without an obsolete overflow prompt")
	}
}

func TestNestedDrawRevealsBeforeHandLimit(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
	for len(p.Hand) < e.handLimitForPlayer(p) {
		p.Hand = append(p.Hand, e.newCardInstance(baseCard(t, "1021001"), 0, 1))
	}
	drum := e.newCardInstance(baseCard(t, "2311002"), 0, 1)
	p.Equipment[0] = drum
	shackle := e.newCardInstance(baseCard(t, "2501001"), 0, 1)
	p.Deck = []*CardInstance{shackle}
	e.runTriggerGroup("抽牌", []orderedTrigger{{source: drum, run: func() { e.drawCards(0, 1) }}})
	for _, want := range []string{"thunder_drum_mark", "shackle_draw"} {
		if a := e.State.PendingAction; a == nil || a.Type != want {
			t.Fatalf("expected %s before checking the hand limit", want)
		}
		resolvePendingSelection(t, e, 0)
	}
	if e.State.PendingAction != nil || e.triggerBatch != nil || !containsCardInstance(p.Graveyard, shackle) {
		t.Fatal("the self-discard should clear the overflow")
	}
}
