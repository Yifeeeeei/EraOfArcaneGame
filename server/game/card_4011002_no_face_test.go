package game

import "testing"

func TestNoFaceChecksOnlyCurrentFieldAtOwnPrayer(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	p.Hero = placeUnit(baseCard(t, "4011002"), 0, 1, 1, e)
	life := p.Hero.CurrentLife
	p.Hand = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), 0, 1)}
	placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	e.triggerPrayerAbilities(0)
	if p.Hero.CurrentLife != life {
		t.Fatal("the hero's grid position must not count twice, and hands and enemy cards do not count")
	}
	// An arcane companion matches No Face. Multiple fire spells make a
	// second pair, but there is still only one prayer penalty.
	placeUnit(baseCard(t, "1021002"), 0, 0, 0, e)
	p.Skills[0] = readySkill(baseCard(t, "3121001"), 0)
	p.Skills[1] = readySkill(baseCard(t, "3121003"), 0)
	p.Deck = nil
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if p.Hero.CurrentLife != life {
		t.Fatal("the opponent's prayer step must not trigger No Face")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if p.Hero.CurrentLife != life-1 || e.State.Phase != PhaseMain {
		t.Fatalf("expected a single penalty despite the empty deck, life=%d phase=%s", p.Hero.CurrentLife, e.State.Phase)
	}
	p.Units[0][0] = nil
	p.Skills[1] = nil
	e.triggerPrayerAbilities(0)
	if p.Hero.CurrentLife != life-1 {
		t.Fatal("removed cards must not leave a lasting penalty")
	}
}
