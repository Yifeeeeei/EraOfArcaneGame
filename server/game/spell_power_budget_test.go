package game

import "testing"

func TestOwnerAttackPowerPlanQuotesSharedChargesBeforeScaling(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	main := readySkill(baseCard(t, "2221008"), 0) // water scroll
	boost := readySkill(baseCard(t, "3221003"), 0)
	p.Hand, p.Skills[0] = []*CardInstance{main}, boost
	p.Equipment[0] = NewCardInstance(baseCard(t, "2611102"), 0, 1) // halve, round up
	if e.projectCardForPlayer(p, boost, true)["attack_power_plan"] != nil {
		t.Fatal("ordinary cards should use the existing per-role quotes")
	}
	e.addNextElementSpellPowerBonus(0, "水", 4)
	before := e.effectiveSpellPower(0, main, []*CardInstance{boost})
	owner := e.playerStateToInfo(p, true)
	scroll := owner["hand"].([]map[string]any)[0]["attack_power_plan"].(*attackPowerPlan)
	plan := owner["skills"].([]any)[0].(map[string]any)["attack_power_plan"].(*attackPowerPlan)
	if len(scroll.Charges) != 1 || len(plan.Charges) != 1 || scroll.Charges[0] != plan.Charges[0] ||
		len(plan.Scales) != 1 || plan.Scales[0] != [2]int{1, 2} || plan.ByMain[main.InstanceID] != 9 {
		t.Fatalf("expected shared water charge and paired +2 before rounding: %+v %+v", scroll, plan)
	}
	// Only the main receives the +4. Halve main and boost separately.
	charge := p.TempModifiers[plan.Charges[0]]
	got := (scroll.Main+1)/2 + (plan.ByMain[main.InstanceID]-charge.Amount+1)/2
	if got != before || charge.RemainingUses != 1 || main.IsHorizontal || boost.IsHorizontal {
		t.Fatalf("preview %d want %d without spending the charge or using cards", got, before)
	}
	if public := e.projectCardForPlayer(p, boost, false); public["attack_power_plan"] != nil {
		t.Fatal("opponents must not see an owner's attack planning data")
	}
}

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
	power, sources, bonuses := e.commitAttackSpellPower(0, drive, []*CardInstance{first, second})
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
