package game

import (
	"testing"

	"eraofarcane/model"
)

func TestSorceryModifiersAcrossSkillPool(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1011103"), 0, 0, 0, e) // 断指
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 2})
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 4, RemainingUses: 1})
	var sorceries, spells int
	for _, card := range sortedSupportedCards(t) {
		if !card.IsSkill() {
			continue
		}
		skill := readySkill(card, 0)
		p.Skills[0] = skill
		if !hasCardTag(card, "咒术") {
			spells++
			if !isCombatSpellCard(card) {
				t.Errorf("%s %s should count as a spell even at zero printed power", card.Number, card.Name)
			}
			continue
		}
		sorceries++
		addSoulMarkerToSpell(skill)
		if skill.PowerBonus != 0 || skill.Statuses[soulMarkerStatus] != 0 {
			t.Errorf("%s %s gained a soul marker", card.Number, card.Name)
		}
		info := e.cardToInfo(skill)
		e.projectSpellQuotes(info, p, skill, true)
		current, attack := e.currentSpellPower(skill), e.effectiveSpellPower(0, skill, nil)
		if current != 0 || attack != 0 || info["power"] != -1 || info["effective_attack_power"] != nil ||
			info["effective_defense_power"] != nil || canInstanceBeWeakened(skill) {
			t.Errorf("%s %s acquired spell stats: current=%d attack=%d view=%v/%v", card.Number, card.Name,
				current, attack, info["power"], info["effective_attack_power"])
		}
	}
	if sorceries == 0 || spells == 0 {
		t.Fatal("missing skill pool")
	}
	t.Logf("checked %d sorceries and %d combat spells", sorceries, spells)
}

func TestSorceryOldBonusCannotCreatePower(t *testing.T) {
	e, siphon := displaySpellDuel(t, "3621015")
	siphon.PowerBonus = 3
	if displayedSpell(t, e)["power"] != -1 || e.currentSpellPower(siphon) != 0 {
		t.Fatal("a spurious bonus from an earlier match should not create power")
	}
}

func TestEmberWitchCanBuffBoundZeroPowerSpell(t *testing.T) {
	e, sorcery := displaySpellDuel(t, "3621010")
	p := e.State.Players[0]
	bound := readySkill(baseCard(t, "3011101"), 0)
	p.Hero.BoundSkills = []*CardInstance{bound, readySkill(baseCard(t, "3621015"), 0)}
	e.destroyUnit(placeUnit(baseCard(t, "1521015"), 0, 0, 0, e), 0)
	if a := e.State.PendingAction; a == nil || len(a.Candidates) != 1 || a.Candidates[0]["instance_id"] != bound.InstanceID {
		t.Fatal("the witch should offer only the bound zero-power spell")
	}
	resolvePendingSelection(t, e, 0, bound.InstanceID)
	if e.currentSpellPower(bound) != 2 || sorcery.PowerBonus != 0 {
		t.Fatal("only the bound spell should gain power")
	}
	scroll := readySkill(baseCard(t, "2221110"), 0)
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 2, RemainingUses: 1})
	if got := e.effectiveSpellPower(0, scroll, nil); got != 2 {
		t.Errorf("zero-power spell scroll should also receive the bonus, got %d", got)
	}
}

func TestStoneforgeTargetsSpellsIncludingBoundAndDefenseOnly(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	artisan := placeUnit(baseCard(t, "1121003"), 0, 0, 0, e)
	p.Skills[0] = readySkill(baseCard(t, "3621010"), 0)
	artisan.BoundSkills = []*CardInstance{readySkill(baseCard(t, "3621015"), 0)}
	use := ActionMessage{Action: "use_ability", Data: map[string]any{
		"ability_type": "per_turn", "instance_id": artisan.InstanceID,
	}}
	if err := e.HandleAction(0, use); err == nil || artisan.IsHorizontal || e.State.PendingAction != nil {
		t.Fatal("sorceries alone must not allow paying the artisan's cost")
	}
	p.Skills[1] = readySkill(baseCard(t, "3221004"), 0)
	bound := readySkill(baseCard(t, "3121001"), 0)
	artisan.BoundSkills = append(artisan.BoundSkills, bound)
	if err := e.HandleAction(0, use); err != nil {
		t.Fatal(err)
	}
	choice := e.State.PendingAction
	if choice == nil || len(choice.Candidates) != 2 {
		t.Fatal("expected the defense spell and the bound spell")
	}
	for _, candidate := range choice.Candidates {
		if id := candidate["instance_id"]; id != p.Skills[1].InstanceID && id != bound.InstanceID {
			t.Fatalf("unexpected target %v", candidate["name"])
		}
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
		"selected": []any{p.Skills[0].InstanceID},
	}}); err == nil || e.State.PendingAction != choice {
		t.Fatal("reject an invalid selection without spending the pending bonus")
	}
	resolvePendingSelection(t, e, 0, bound.InstanceID)
	if got := e.currentSpellPower(bound); got != bound.Card.Power+2 {
		t.Fatalf("bound spell has %d power", got)
	}
}

func TestSorceryKeepsNextSpellBonusesAndTriggersSkillEffects(t *testing.T) {
	e, rekindle := displaySpellDuel(t, "3121014")
	p := e.State.Players[0]
	ray := readySkill(baseCard(t, "3121003"), 0)
	p.Skills[1] = ray
	placeUnit(baseCard(t, "1021114"), 0, 0, 0, e) // 蛰蛙 triggers on 聚能 skills.
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 4, RemainingUses: 1})
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModNextAttackSpellPowerBonus, Amount: 3, RemainingUses: 1})
	e.addNextElementSpellPowerBonus(0, model.ElementFire, 3)
	e.addNextTaggedSpellPowerBonus(0, "聚能", 1)
	e.addNextElementSpellDamageBonus(0, model.ElementFire, 1)
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": rekindle.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	if got := displaySpellEvent(t, e, "spell_cast")["power"]; got != 0 {
		t.Errorf("sorcery cast gained %v power", got)
	}
	if got := e.currentSpellPower(ray); got != ray.Card.Power+1 {
		t.Errorf("expected the frog's skill trigger, got %d power", got)
	}
	if got := e.temporarySpellDamageBonus(0, ray); got != 1 {
		t.Errorf("missing next fire spell attack bonus, got %d", got)
	}
	if err := e.HandleAction(0, modifierAttack(ray)); err != nil {
		t.Fatal(err)
	}
	if cast := e.State.PendingSpell; cast == nil || cast.TotalPower != ray.Card.Power+1+4+3+3+1 {
		t.Errorf("next fire spell should receive all four charges, got %v", displaySpellEvent(t, e, "spell_cast")["power"])
	}
	if got := e.allocateSpellPowerBonuses(0, []*CardInstance{ray}, nil, skillPurposeAttack, skillPurposeAttackBoost, false); len(got) != 0 {
		t.Errorf("spent power bonuses remained available: %v", got)
	}
}

func TestSorceryFixedDamageDoesNotUseSpellAttackOrHitModifiers(t *testing.T) {
	e, arrow := displaySpellDuel(t, "3021005")
	fireball := readySkill(baseCard(t, "3121001"), 0)
	e.State.Players[0].Skills[1] = fireball
	placeUnit(baseCard(t, "1011103"), 0, 0, 0, e)
	target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	target.CurrentLife = 7
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillAttackBonus, Amount: 1, RemainingUses: 1})
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModNextSpellHitStatus, Status: StatusFreeze, Amount: 1, RemainingUses: 1})
	choices := e.decisionSpellTargets(e.State.Players[0], arrow, 1, nil, false)
	if len(choices) != 1 || choices[0].Damage != 1 || choices[0].Power != 0 {
		t.Errorf("AI should predict 1 damage without spell power, got %+v", choices)
	}
	if err := e.HandleAction(0, modifierAttack(arrow)); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 6 || target.Statuses[StatusFreeze] != 0 {
		t.Errorf("arrow should deal just 1 damage, life=%d freeze=%d", target.CurrentLife, target.Statuses[StatusFreeze])
	}
	if err := e.HandleAction(0, modifierAttack(fireball)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 3 || target.Statuses[StatusFreeze] != 1 {
		t.Errorf("fireball should deal 3 and freeze, life=%d freeze=%d", target.CurrentLife, target.Statuses[StatusFreeze])
	}
}
