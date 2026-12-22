package game

import (
	"testing"

	"eraofarcane/model"
)

func TestShackleWaitsForThunderDrumBeforeDiscard(t *testing.T) {
	for _, reveal := range []bool{true, false} {
		e := setupReportedBugEngine(t)
		p := e.State.Players[0]
		drum := NewCardInstance(baseCard(t, "2311002"), 0, 1)
		p.Equipment[0] = drum
		shackle := NewCardInstance(baseCard(t, "2501001"), 0, 1)
		p.Deck = []*CardInstance{shackle, NewCardInstance(baseCard(t, "1021002"), 0, 1)}
		// A suspended reveal must not also queue a stale hand-limit discard.
		placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
		for len(p.Hand) < e.handLimitForPlayer(p) {
			p.Hand = append(p.Hand, NewCardInstance(baseCard(t, "1021002"), 0, 1))
		}
		e.drawCards(0, 1)
		if a := e.State.PendingAction; a == nil || a.Type != "thunder_drum_mark" || !cardInstanceInSlice(p.Hand, shackle) {
			t.Fatal("the offered reveal must resolve while the drawn card is in hand")
		}
		wantMarks := 0
		if reveal {
			wantMarks = 1
			resolvePendingSelection(t, e, 0, shackle.InstanceID)
		} else {
			resolvePendingSelection(t, e, 0)
		}
		if a := e.State.PendingAction; a == nil || a.Type != "shackle_draw" || drum.Statuses["雷鼓标记"] != wantMarks ||
			len(p.Graveyard) != 1 || p.Graveyard[0] != shackle || p.RevealedHand[shackle.InstanceID] {
			t.Fatalf("reveal=%v: must settle the mark and discard before offering a redraw, marks=%d pending=%v",
				reveal, drum.Statuses["雷鼓标记"], a)
		}
		resolvePendingSelection(t, e, 0)
		if len(p.Hand) != e.handLimitForPlayer(p) || len(p.Deck) != 1 || e.State.PendingAction != nil || e.State.Phase != PhaseMain {
			t.Fatalf("declining the redraw must resume play without forcing a second discard, pending=%v", e.State.PendingAction)
		}
	}
}

func TestShackleChainResumesSilverleafAfterRedraws(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	item := NewCardInstance(baseCard(t, "2021101"), 0, 1)
	p.Hand = []*CardInstance{item}
	p.Elements[model.ElementArcane] = 1
	for _, id := range []string{"2501001", "2501001", "2501001", "1021002", "1021002", "1021002"} {
		p.Deck = append(p.Deck, NewCardInstance(baseCard(t, id), 0, 1))
	}
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": item.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if a := e.State.PendingAction; a == nil || a.Type != "shackle_draw" {
			t.Fatalf("expected Shackle redraw %d, got %v", i+1, a)
		}
		resolvePendingSelection(t, e, 0, "draw")
	}
	if a := e.State.PendingAction; a == nil || a.Type != "lost_silverleaf_discard" || len(a.Candidates) != 2 {
		t.Fatalf("Silverleaf must see both replacements and no Shackles, got %v", a)
	}
	resolvePendingSelection(t, e, 0, p.Hand[0].InstanceID)
	if e.State.PendingAction != nil || e.State.Phase != PhaseMain || len(p.Hand) != 1 ||
		len(p.Deck) != 1 || len(p.Graveyard) != 5 || p.DrawCountThisTurn != 5 || p.Elements[model.ElementArcane] != 0 {
		t.Fatalf("unexpected final state: hand=%d deck=%d graveyard=%d draws=%d phase=%s", len(p.Hand), len(p.Deck),
			len(p.Graveyard), p.DrawCountThisTurn, e.State.Phase)
	}
}
