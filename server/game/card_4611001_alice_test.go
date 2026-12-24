package game

import "testing"

// Room 2349: the same skill bar contained three sorceries and two spells.
func TestAliceOffersOnlyCombatSpells(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	p.Hero = placeUnit(baseCard(t, "4611001"), 0, 1, 1, e)
	for i, number := range []string{"3621015", "3621008", "3621012", "3621010", "3621002"} {
		p.Skills[i] = readySkill(baseCard(t, number), 0)
	}
	ally := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	e.destroyUnit(ally, 0)
	choice := e.State.PendingAction
	if choice == nil || choice.Type != "alice_boost_spell" || len(choice.Candidates) != 2 {
		t.Fatal("Alice should offer only Dead Fury and Bloodsuck")
	}
	for i, slot := range []int{1, 4} {
		if choice.Candidates[i]["instance_id"] != p.Skills[slot].InstanceID {
			t.Fatalf("unexpected target %v", choice.Candidates[i]["name"])
		}
	}
	for _, slot := range []int{0, 2, 3} {
		sorcery := p.Skills[slot]
		err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
			"selected": []any{sorcery.InstanceID},
		}})
		if err == nil || e.State.PendingAction != choice || sorcery.PowerBonus != 0 || e.cardToInfo(sorcery)["power"] != -1 {
			t.Fatalf("invalid target %s should leave the boost pending", sorcery.Card.Name)
		}
	}
	spell := p.Skills[4]
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	if spell.PowerBonus != 1 || e.cardToInfo(spell)["power"] != 5 || e.State.PendingAction != nil {
		t.Fatal("Bloodsuck should display 5 power after Alice's boost")
	}
	setAllElements(p, 5)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	if err := e.HandleAction(0, modifierAttack(spell)); err != nil {
		t.Fatal(err)
	}
	if cast := e.State.PendingSpell; cast == nil || cast.TotalPower != 5 {
		t.Fatal("attack must use the same boosted power as the skill bar")
	}
}

func TestAliceReservesHerUseOnlyForAnEligibleSpell(t *testing.T) {
	for _, manual := range []bool{false, true} {
		e := setupReportedBugEngine(t)
		e.SetManualTriggerOrder(0, manual)
		p := e.State.Players[0]
		p.Hero = placeUnit(baseCard(t, "4611001"), 0, 1, 1, e)
		p.Skills[0] = readySkill(baseCard(t, "3621015"), 0)
		p.Hero.BoundSkills = []*CardInstance{readySkill(baseCard(t, "3621010"), 0)}
		e.destroyUnit(placeUnit(baseCard(t, "1021001"), 0, 0, 0, e), 0)
		if e.State.PendingAction != nil || p.Hero.UsedThisTurn != 0 {
			t.Fatalf("manual=%t: sorceries alone should not prompt or consume the trigger", manual)
		}
		spell := readySkill(baseCard(t, "3121001"), 0)
		p.Hero.BoundSkills = append(p.Hero.BoundSkills, spell)
		e.destroyUnit(placeUnit(baseCard(t, "1021001"), 0, 0, 0, e), 0)
		if a := e.State.PendingAction; a == nil || a.Type != "alice_boost_spell" || len(a.Candidates) != 1 ||
			a.Candidates[0]["instance_id"] != spell.InstanceID {
			t.Fatalf("manual=%t: expected only the bound spell", manual)
		}
		resolvePendingSelection(t, e, 0, spell.InstanceID)
		if spell.PowerBonus != 1 || p.Hero.UsedThisTurn != 1 {
			t.Fatal("boost should apply once to the bound spell")
		}
	}
}
