package game

import "testing"

func TestDuelHealingAndFullLifeGain(t *testing.T) {
	e := setupReportedBugEngine(t)
	guard := placeUnit(baseCard(t, "1521016"), 0, 0, 0, e)
	healing := readySkill(baseCard(t, "3521001"), 0)
	limit := maxLife(guard)
	guard.CurrentLife = limit - 1
	if got := e.healUnit(guard, 2, healing); got != 1 || guard.CurrentLife != limit || maxLife(guard) != limit {
		t.Fatal("healing up to full should not trigger the already-full effect")
	}
	guard.Statuses[StatusPetrify] = 1
	if got := e.healUnit(guard, 2, healing); got != 0 || maxLife(guard) != limit || guard.CurrentLife != limit {
		t.Fatal("active petrification must suppress the full-health trigger")
	}
	guard.CurrentLife--
	if got := e.healUnit(guard, 2, healing); got != 1 || guard.CurrentLife != limit {
		t.Fatal("petrification does not prevent ordinary healing")
	}
	equipEmeraldForTest(t, e, 0)
	if got := e.healUnit(guard, 2, healing); got != 1 || maxLife(guard) != limit+1 || guard.CurrentLife != limit+1 {
		t.Fatal("suppressed petrification should allow one life gain for a full-health heal")
	}
}

func TestDuelBloodSandLifeCostUnderEmerald(t *testing.T) {
	e := setupEffectTest(t)
	array := readySkill(baseCard(t, "3411102"), 0)
	e.State.Players[0].Skills[0] = array
	equipEmeraldForTest(t, e, 1)
	unit := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	before := unit.CurrentLife
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.PlayerID != 1 || p.Type != "blood_sand_array_payment" {
		t.Fatal("expected the starting player's life or load choice")
	}
	start := len(e.log)
	resolvePendingSelection(t, e, 1, unit.InstanceID+":")
	if unit.CurrentLife != before-1 || unit.DamageTakenThisTurn != 0 || e.State.Players[1].Shield != 2 || array.Statuses[bloodSandArrayMarkerStatus] != 1 {
		t.Fatal("life payment should cost life and charge Blood Sand once even with a shield")
	}
	for _, evt := range e.log[start:] {
		if evt.Type == "damage" || evt.Type == "shield_block" {
			t.Fatalf("life payment should not generate %q", evt.Type)
		}
	}
}
