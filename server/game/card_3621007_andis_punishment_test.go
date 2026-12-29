package game

import (
	"testing"

	"eraofarcane/model"
)

func TestAndisPunishmentKeepsPowerUntilUse(t *testing.T) {
	e, skill := displaySpellDuel(t, "3621007")
	p := e.State.Players[0]
	friend := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	e.dealDamage(friend, 2, 0)
	// Complete three rounds, past the former two-round deadline.
	for range 6 {
		if err := e.HandleAction(e.State.CurrentTurn, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
	}
	e.dealDamage(friend, 1, 0)
	if got := displayedSpell(t, e)["next_use_power"]; got != 7 {
		t.Errorf("expected both damage events to apply, next-use power = %v", got)
	}
	p.Elements[model.ElementShadow] = 2
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 7, 2, 7)
	if displayedSpell(t, e)["next_use_power"] != nil || e.effectiveSpellPower(0, skill, nil) != 4 {
		t.Error("the next use should consume the whole bonus")
	}
}
