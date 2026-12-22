package game

import (
	"testing"

	"eraofarcane/model"
)

func TestRavenRedrawsRequireANewHandSnapshot(t *testing.T) {
	deck, err := model.ParseDeckCode(testDeckCode)
	if err != nil {
		t.Fatal(err)
	}
	raven := *deck
	raven.HeroID = "4311002"
	for _, keepSecond := range []bool{true, false} {
		e := setupReportedBugEngine(t)
		if err := e.SetupDuelGame([2]MatchSeat{{Deck: &raven}, {Deck: deck}}, 1); err != nil {
			t.Fatal(err)
		}
		choose := func(seat int, keep bool, rev uint64, valid bool) {
			t.Helper()
			before := e.revision
			_, executed, err := e.HandleActionWithRevision(seat, ActionMessage{
				Action: "mulligan", ExpectedRevision: &rev, Data: map[string]any{"keep": keep},
			})
			if executed != valid || (err == nil) != valid || (!valid && before != e.revision) {
				t.Fatalf("seat %d at revision %d: executed=%v err=%v", seat, rev, executed, err)
			}
		}
		opening := e.revision
		if e.GetStateForPlayer(0)["redraws_remaining"] != 2 || e.GetStateForPlayer(1)["redraws_remaining"] != 1 {
			t.Fatal("wrong redraw allowance")
		}
		choose(0, false, opening, true)
		firstRedraw := e.revision
		choose(0, false, opening, false) // A duplicate must not spend the second opportunity.
		choose(1, true, opening, true)   // The opponent's original decision is independent.
		if e.State.Phase != PhaseMulligan || e.State.MulliganDone[0] ||
			e.GetStateForPlayer(0)["redraws_remaining"] != 1 || len(e.State.Players[0].Hand) != 5 {
			t.Fatal("Raven must be able to inspect the new hand before choosing again")
		}
		choose(0, keepSecond, firstRedraw, true)
		if e.State.Phase != PhaseMain || !e.State.MulliganDone[0] || len(e.State.Players[0].Hand) != 5 ||
			e.GetStateForPlayer(0)["redraws_remaining"] != 0 {
			t.Fatal("keeping or spending the final redraw must finish the opening exactly once")
		}
		if err := e.HandleAction(0, ActionMessage{Action: "mulligan", Data: map[string]any{"keep": false}}); err == nil ||
			len(e.State.Players[0].Hand) != 5 || e.State.Phase != PhaseMain {
			t.Fatal("a third redraw must be rejected without changing the hand or phase")
		}
	}
}

func TestDuelIndependentOpeningChoices(t *testing.T) {
	deck, err := model.ParseDeckCode(testDeckCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, edited := range []bool{false, true} {
		e := setupReportedBugEngine(t)
		if err := e.SetupDuelGame([2]MatchSeat{{Deck: deck}, {Deck: deck, IsBot: true}}, 0); err != nil {
			t.Fatal(err)
		}
		opening := e.revision
		play := func(seat int, keep, valid bool) {
			t.Helper()
			before := e.revision
			_, executed, err := e.HandleActionWithRevision(seat, ActionMessage{
				Action: "mulligan", ExpectedRevision: &opening, Data: map[string]any{"keep": keep},
			})
			if (err == nil) != valid || executed != valid || (!valid && e.revision != before) {
				t.Fatalf("seat=%d edit=%v executed=%v err=%v", seat, edited, executed, err)
			}
		}
		play(1, false, true)
		play(1, true, false)
		if edited {
			if err := e.DebugAddCard(0, "1021001", "hand", 1); err != nil {
				t.Fatal(err)
			}
		}
		play(0, true, !edited)
		if !edited && (e.State.Phase != PhaseMain || e.State.TurnNumber != 1 || e.revision != opening+2) {
			t.Fatal("both choices should start exactly one turn")
		}
		play(0, false, false)
	}
}
