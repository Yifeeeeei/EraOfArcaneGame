package game

import "testing"

func TestBoardAuraView(t *testing.T) {
	e := setupReportedBugEngine(t)
	ps := e.State.Players[0]
	check := func(card *CardInstance, inactive bool) {
		t.Helper()
		for _, own := range []bool{true, false} {
			view := e.projectCardForPlayer(ps, card, own)
			if (view["aura_inactive"] == true) != inactive {
				t.Fatalf("%s own=%v: expected inactive=%v, got %v", card.Card.Name, own, inactive, view["aura_inactive"])
			}
		}
	}
	emerald := equipEmeraldForTest(t, e, 0)
	check(emerald, false)
	ps.Shield = 0
	check(emerald, true)
	if ps.Shield != 0 {
		t.Fatal("rendering an aura changed the shield")
	}
	spirit := placeUnit(baseCard(t, "1521101"), 0, 1, 0, e)
	check(spirit, false)
	spirit.Statuses[moonlitSpiritAuraSpentStatus] = 1
	check(spirit, true)
	tanuki := placeUnit(baseCard(t, "1221006"), 0, 1, 1, e)
	check(tanuki, true)
	placeUnit(baseCard(t, "1221013"), 0, 0, 1, e)
	placeUnit(baseCard(t, "1221013"), 0, 2, 1, e)
	check(tanuki, false)
}
