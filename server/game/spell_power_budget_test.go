package game

import "testing"

func TestThunderlightCrownChargesAreSpentByDefense(t *testing.T) {
	e := setupEffectTest(t)
	defender := e.State.Players[1]
	first := readySkill(baseCard(t, "3321003"), 1)
	second := readySkill(baseCard(t, "3521105"), 1)
	defender.Skills[0], defender.Skills[1] = first, second
	defender.Elements["气"], defender.Elements["光"] = 10, 10
	attack := readySkill(baseCard(t, "3211101"), 0)
	charge := (Card2321104ThunderlightCrown{})
	for i := 0; i < 3; i++ {
		if err := charge.OnPerTurn(&EffectContext{Engine: e, PlayerID: 1}); err != nil {
			t.Fatal(err)
		}
	}
	obs, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	if want := first.Card.Power + second.Card.Power + 3; obs.EnemyDefensePower == nil || *obs.EnemyDefensePower != want {
		t.Fatalf("the public estimate should allocate the three charges once across both spells, want %d", want)
	}
	for _, round := range []struct {
		skill *CardInstance
		want  int
	}{{first, first.Card.Power + 3}, {second, second.Card.Power}} {
		e.State.PendingSpell = &SpellCast{AttackerID: 0, Skill: attack, TotalPower: 1,
			Target: SpellTarget{Type: "unit", Position: *defender.Hero.Position}}
		e.State.Phase = PhaseDefenseWindow
		err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{round.skill.InstanceID}}})
		if err != nil {
			t.Fatal(err)
		}
		var got int
		for _, event := range e.log {
			if event.Type == "defense_attempt" {
				got, _ = event.Data["defense_power"].(int)
			}
		}
		if got != round.want || len(defender.TempModifiers) != 0 {
			t.Fatalf("defense %s reached %d, want %d with every awarded charge spent", round.skill.Card.Name, got, round.want)
		}
	}
}

func TestOneShotSpellPowerIsAssignedToOneMatchingSource(t *testing.T) {
	e := setupEffectTest(t)
	drive := readySkill(baseCard(t, "3321002"), 0)
	first := readySkill(baseCard(t, "3321003"), 0)
	second := readySkill(baseCard(t, "3321103"), 0)
	e.addNextTaggedSpellPowerBonus(0, "聚能", 2)
	want := drive.Card.Power + first.Card.Power + second.Card.Power + 2
	if got := e.effectiveSpellPower(0, drive, []*CardInstance{first, second}); got != want ||
		len(e.State.Players[0].TempModifiers) != 1 {
		t.Fatalf("preview power %d, expected %d without spending charges", got, want)
	}
	power, sources, bonuses := e.commitAttackSpellPower(0, drive, []*CardInstance{first, second}, 0)
	if power != want || sources[1].Power != first.Card.Power+2 || sources[2].Power != second.Card.Power ||
		len(e.State.Players[0].TempModifiers) != 0 {
		t.Fatalf("power must be assigned once to the first qualifying boost: %+v", sources)
	}
	e.State.PendingSpell = &SpellCast{AttackerID: 0, Skill: drive, BoostSkills: []*CardInstance{first, second}, attackPowerBonuses: bonuses}
	second.PowerBonus++
	e.addNextTaggedSpellPowerBonus(0, "聚能", 4)
	e.refreshPendingSpellPowerForModifiedSkill(0, second)
	if got := e.State.PendingSpell.TotalPower; got != want+1 || len(e.State.Players[0].TempModifiers) != 1 {
		t.Fatalf("refresh must keep the original allocation and leave later grants for another cast: got %d", got)
	}
}
