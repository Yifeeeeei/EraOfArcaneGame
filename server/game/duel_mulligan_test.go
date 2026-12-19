package game

import (
	"testing"

	"eraofarcane/model"
)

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
