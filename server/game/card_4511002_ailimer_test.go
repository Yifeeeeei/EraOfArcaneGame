package game

import "testing"

func TestAilimerUnlocksWhenFifthShackleEntersOpponentGraveyard(t *testing.T) {
	for _, path := range []string{"auto discard", "mill"} {
		t.Run(path, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			own, other := e.State.Players[0], e.State.Players[1]
			own.Hero = placeUnit(baseCard(t, "4511002"), 0, 1, 1, e)
			other.Hero = placeUnit(baseCard(t, "4311003"), 1, 1, 1, e)
			shackle := func() *CardInstance {
				return e.newCardInstance(baseCard(t, "2501001"), 1, 1)
			}
			for i := 0; i < 4; i++ {
				e.addToGraveyard(1, shackle())
			}
			if cardHasActiveUltimate(own.Hero) {
				t.Fatal("four shackles must leave Ailimer locked")
			}
			if path == "mill" {
				e.addToGraveyard(1, shackle())
			} else {
				other.Deck = []*CardInstance{shackle(), e.newCardInstance(baseCard(t, "1021002"), 1, 1)}
				e.drawCards(1, 1)
				if p := e.State.PendingAction; p == nil || p.Type != "shackle_draw" {
					t.Fatalf("expected optional shackle draw, got %v", p)
				}
			}
			if !cardHasActiveUltimate(own.Hero) {
				t.Fatal("the fifth shackle must unlock Ailimer immediately, before any optional draw")
			}
			if path == "auto discard" {
				resolvePendingSelection(t, e, 1)
				if len(other.Hand) != 0 || len(other.Deck) != 1 {
					t.Fatal("declining the replacement draw must leave the deck untouched")
				}
			}
			e.addToGraveyard(1, shackle())
			unlocks := 0
			for _, event := range e.log {
				if event.Data["effect"] == "ailimer_unlocked" {
					unlocks++
				}
			}
			if unlocks != 1 {
				t.Fatalf("expected exactly one unlock event, got %d", unlocks)
			}
		})
	}
}
