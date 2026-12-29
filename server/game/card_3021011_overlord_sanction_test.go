package game

import (
	"maps"
	"testing"

	"eraofarcane/model"
)

func TestOverlordSanctionLearnAndAutomaticPayment(t *testing.T) {
	e, skill := displaySpellDuel(t, "3021011")
	p := e.State.Players[0]
	p.Skills[0] = nil
	p.SkillPool = []*CardInstance{skill}
	p.Elements = map[string]int{model.ElementFire: 5, model.ElementWater: 9}
	if pool := e.GetStateForPlayer(0)["you"].(map[string]any)["skill_pool"].([]map[string]any); pool[0]["strict_cost"] != "single_element" {
		t.Fatal("skill pool must expose the single-element requirement")
	}
	before := maps.Clone(p.Elements)
	learn := ActionMessage{Action: "learn_skill", Data: map[string]any{
		"instance_id": skill.InstanceID,
		"payment":     map[string]int{model.ElementFire: 5, model.ElementWater: 4},
	}}
	if err := e.HandleAction(0, learn); err == nil || !maps.Equal(p.Elements, before) || p.Skills[0] != nil {
		t.Fatal("mixed learn payment must fail without spending or learning")
	}
	delete(learn.Data, "payment")
	if err := e.HandleAction(0, learn); err != nil {
		t.Fatal(err)
	}
	if p.Elements[model.ElementFire] != 5 || p.Elements[model.ElementWater] != 0 || displayedSpell(t, e)["strict_cost"] != "single_element" {
		t.Fatalf("learn payment or public restriction is incorrect: %v", p.Elements)
	}
}

func TestOverlordSanctionOwnUsePayment(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, sanction := displaySpellDuel(t, "3021011")
			p := e.State.Players[0]
			fire := readySkill(baseCard(t, "3121001"), 0)
			p.Skills[1] = fire
			for i := range 2 {
				placeUnit(baseCard(t, "1121102"), i, 0, 0, e)
			}
			main, boost := sanction, fire
			if role == skillPurposeAttackBoost || role == skillPurposeDefenseBoost {
				main, boost = fire, sanction
			}
			action := modifierAttack(main, boost)
			if role == skillPurposeDefend || role == skillPurposeDefenseBoost {
				e.State.CurrentTurn = 1
				attacker := readySkill(baseCard(t, "3121001"), 1)
				e.State.Players[1].Skills[0] = attacker
				if err := e.HandleAction(1, modifierAttack(attacker)); err != nil {
					t.Fatal(err)
				}
				action = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID}}}
			}
			p.Elements = map[string]int{model.ElementWater: 4, model.ElementFire: 3}
			before := maps.Clone(p.Elements)
			action.Data["payment"] = map[string]int{model.ElementFire: 3, model.ElementWater: 2}
			if err := e.HandleAction(0, action); err == nil || !maps.Equal(p.Elements, before) || fire.IsHorizontal || sanction.IsHorizontal {
				t.Fatal("mixed payment must be rejected before commitment")
			}
			if main == sanction {
				action.Data["payment"] = map[string]int{model.ElementFire: 1, model.ElementWater: 4}
			} else {
				delete(action.Data, "payment")
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			if p.Elements[model.ElementFire] != 2 || p.Elements[model.ElementWater] != 0 || !fire.IsHorizontal || !sanction.IsHorizontal {
				t.Fatalf("expected 1 fire and 4 water to be paid: %v", p.Elements)
			}
			// Defense has already resolved and discarded its per-use records.
			if action.Action == "cast_spell" && (sanction.usePayment[model.ElementWater] != 4 || fire.usePayment[model.ElementFire] != 1) {
				t.Fatalf("wrong attribution: sanction=%v, fireball=%v, pool=%v", sanction.usePayment, fire.usePayment, p.Elements)
			}
		})
	}
}

func TestOverlordSanctionsMayChooseDifferentElements(t *testing.T) {
	e, first := displaySpellDuel(t, "3021011")
	p := e.State.Players[0]
	second := readySkill(baseCard(t, "3021011"), 0)
	p.Skills[1] = second
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	p.Elements = map[string]int{model.ElementFire: 5, model.ElementWater: 4}
	action := modifierAttack(first, second)
	action.Data["payment"] = map[string]int{model.ElementFire: 5, model.ElementWater: 3}
	if err := e.HandleAction(0, action); err == nil || first.IsHorizontal || second.IsHorizontal {
		t.Fatal("one all-fire payment does not satisfy both cards")
	}
	action.Data["payment"] = map[string]int{model.ElementFire: 4, model.ElementWater: 4}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if p.Elements[model.ElementFire] != 1 || p.Elements[model.ElementWater] != 0 || len(first.usePayment) != 1 || len(second.usePayment) != 1 {
		t.Fatalf("first %v, second %v, pool %v", first.usePayment, second.usePayment, p.Elements)
	}
}

func TestOverlordSanctionCannotDivertStrictArcaneToFireball(t *testing.T) {
	e, sanction := displaySpellDuel(t, "3021011")
	p := e.State.Players[0]
	fire := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[1] = fire
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	p.Elements = map[string]int{model.ElementFire: 4}
	p.StrictArcane = 1
	action := modifierAttack(sanction, fire)
	action.Data["payment"] = map[string]int{model.ElementFire: 4, model.ElementArcane: 1}
	if err := e.HandleAction(0, action); err == nil || p.StrictArcane != 1 || p.Elements[model.ElementFire] != 4 {
		t.Fatal("after reserving 4 fire, restricted arcane cannot cover Fireball")
	}
	delete(action.Data, "payment")
	p.Elements[model.ElementWater] = 4
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if p.StrictArcane != 1 || p.Elements[model.ElementFire] != 3 || p.Elements[model.ElementWater] != 0 {
		t.Fatalf("expected 4 water and 1 fire to be spent, got %v plus %d strict arcane", p.Elements, p.StrictArcane)
	}
}

func TestOverlordSanctionLeavesOrdinaryArcaneForFireball(t *testing.T) {
	e, sanction := displaySpellDuel(t, "3021011")
	p := e.State.Players[0]
	fire := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[1] = fire
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	p.Elements = map[string]int{model.ElementFire: 4, model.ElementArcane: 1}
	p.StrictArcane = 1
	action := modifierAttack(sanction, fire)
	action.Data["payment"] = map[string]int{model.ElementFire: 4, model.ElementArcane: 1}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if p.StrictArcane != 1 || totalElementCost(p.Elements) != 0 || fire.usePayment[model.ElementArcane] != 1 {
		t.Fatalf("expected ordinary arcane to pay for Fireball, got %v plus %d strict arcane", p.Elements, p.StrictArcane)
	}
}

func TestOverlordSanctionCountsBothArcaneSourcesAsOneElement(t *testing.T) {
	for _, restricted := range []int{3, 4} {
		e, sanction := displaySpellDuel(t, "3021011")
		p := e.State.Players[0]
		fire := readySkill(baseCard(t, "3121001"), 0)
		p.Skills[1] = fire
		placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		p.Elements = map[string]int{model.ElementFire: 1, model.ElementArcane: 4 - restricted}
		p.StrictArcane = restricted
		action := modifierAttack(sanction, fire)
		if restricted == 3 {
			action.Data["payment"] = map[string]int{model.ElementFire: 1, model.ElementArcane: 4}
		}
		if err := e.HandleAction(0, action); err != nil {
			t.Fatal(err)
		}
		if p.StrictArcane != 0 || totalElementCost(p.Elements) != 0 || sanction.usePayment[model.ElementArcane] != 4 || fire.usePayment[model.ElementFire] != 1 {
			t.Fatalf("restricted arcane %d: unexpected payment %v, %v, pool %v", restricted, sanction.usePayment, fire.usePayment, p.Elements)
		}
	}
}

func TestOverlordSanctionUsesPrintedAttack(t *testing.T) {
	e, skill := displaySpellDuel(t, "3021011")
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	back := placeUnit(baseCard(t, "1121102"), 1, 0, 2, e)
	info := displayedSpell(t, e)
	if info["attack"] != 3 || info["current_attack"] != 3 || info["effective_attack_power"] != 9 {
		t.Errorf("attack/current/power = %v/%v/%v", info["attack"], info["current_attack"], info["effective_attack_power"])
	}
	action := modifierAttack(skill)
	action.Data["target_row"] = 2
	action.Data["payment"] = map[string]int{model.ElementWater: 4}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 9, 3, 9)
	before := back.CurrentLife
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if damage := before - back.CurrentLife; damage != 3 {
		t.Fatalf("piercing hit did %d damage, want 3", damage)
	}
}

func TestOverlordSanctionBoostAfterIceDissolve(t *testing.T) {
	e, attack, _, target := iceBoostDuel(t, 0)
	p := e.State.Players[1]
	main := readySkill(baseCard(t, "3121001"), 1)
	sanction := readySkill(baseCard(t, "3021011"), 1)
	p.Skills[0], p.Skills[1] = main, sanction
	p.Elements = map[string]int{model.ElementFire: 3, model.ElementWater: 2}
	setElementsGain(target, map[string]int{model.ElementWater: 2})
	if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, main.InstanceID)
	requireIceBoost(t, e, 1, 0, sanction.InstanceID)
	if e.State.PendingAction.Candidates[0]["strict_cost"] != "single_element" {
		t.Fatal("the additional boost must expose the single-element payment constraint")
	}
	data := map[string]any{"selected": []any{sanction.InstanceID}, "payment": map[string]int{model.ElementFire: 2, model.ElementWater: 2}}
	if err := e.HandleAction(1, ActionMessage{Action: "resolve_action", Data: data}); err == nil || target.IsHorizontal || sanction.IsHorizontal {
		t.Fatal("mixed payment accepted after Ice Dissolve")
	}
	delete(data, "payment")
	data["overexert_ids"] = []any{target.InstanceID}
	if err := e.HandleAction(1, ActionMessage{Action: "resolve_action", Data: data}); err != nil {
		t.Fatal(err)
	}
	if !target.IsHorizontal || !sanction.IsHorizontal || p.Elements[model.ElementFire] != 2 || p.Elements[model.ElementWater] != 0 {
		t.Fatalf("expected to overexert for 2 water and spend 2 water from pool, got %v", p.Elements)
	}
}
