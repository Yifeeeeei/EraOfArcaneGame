package game

import (
	"testing"

	"eraofarcane/model"
)

func modifierAttack(main *CardInstance, boosts ...*CardInstance) ActionMessage {
	data := map[string]any{"instance_id": main.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0}
	if len(boosts) > 0 {
		ids := make([]any, len(boosts))
		for i, boost := range boosts {
			ids[i] = boost.InstanceID
		}
		data["boost_ids"] = ids
	}
	return ActionMessage{Action: "cast_spell", Data: data}
}

func TestNextUseBonusEndsWithTheSelectedSpellUse(t *testing.T) {
	for _, source := range []string{"2321110", "3321108"} {
		for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
			t.Run(source+"/"+string(role), func(t *testing.T) {
				e := setupReportedBugEngine(t)
				seat := 0
				if role == skillPurposeDefend || role == skillPurposeDefenseBoost {
					seat = 1
				}
				p := e.State.Players[seat]
				for _, ps := range e.State.Players {
					setAllElements(ps, 10)
				}
				target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
				attack := readySkill(baseCard(t, "3121001"), 0)
				e.State.Players[0].Skills[0] = attack
				chosen := readySkill(baseCard(t, "3321101"), seat)
				chosen.EnterTurn = e.State.TurnNumber
				p.Skills[1] = chosen
				grant := e.newCardInstance(baseCard(t, source), seat, e.State.TurnNumber)
				if source == "2321110" {
					e.triggerEffects(TriggerOnUseItem, grant, nil, nil)
					resolvePendingSelection(t, e, seat, chosen.InstanceID)
				} else {
					e.triggerEffects(TriggerOnEnter, grant, nil, nil)
				}
				if e.effectiveSkillPowerForPurpose(seat, chosen, role) != chosen.Card.Power+1 ||
					e.temporarySpellDamageBonus(seat, chosen) != 1 || len(p.TempModifiers) != 2 {
					t.Fatal("preview must leave both halves of the next-use bonus available")
				}
				if preview := e.allocateSpellPowerBonuses(seat, []*CardInstance{chosen}, nil, role, "", false); preview[chosen.InstanceID] != 1 || len(p.TempModifiers) != 2 {
					t.Fatal("planning the declaration spent a use or incorrectly added attack to power")
				}
				cast := modifierAttack(attack)
				switch role {
				case skillPurposeAttack:
					cast = modifierAttack(chosen)
				case skillPurposeAttackBoost:
					cast = modifierAttack(attack, chosen)
				}
				if err := e.HandleAction(0, cast); err != nil {
					t.Fatal(err)
				}
				if seat == 0 {
					damage, power := chosen.Card.Attack+1, chosen.Card.Power+1
					if role == skillPurposeAttackBoost {
						damage, power = attack.Card.Attack, power+attack.Card.Power
					}
					if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != power {
						t.Fatalf("expected %d power from the committed attack", power)
					}
					before := target.CurrentLife
					if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
						t.Fatal(err)
					}
					if target.CurrentLife != before-damage {
						t.Fatalf("expected %d damage, got %d", damage, before-target.CurrentLife)
					}
				} else {
					data := map[string]any{"skill_ids": []any{chosen.InstanceID}}
					if role == skillPurposeDefenseBoost {
						p.Skills[0] = readySkill(baseCard(t, "3121001"), 1)
						data["skill_ids"] = []any{p.Skills[0].InstanceID}
						data["boost_ids"] = []any{chosen.InstanceID}
					}
					if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: data}); err != nil {
						t.Fatal(err)
					}
				}
				if len(p.TempModifiers) != 0 || e.temporarySpellDamageBonus(seat, chosen) != 0 {
					t.Fatalf("%s left a bonus for a later attack: %+v", role, p.TempModifiers)
				}
			})
		}
	}
}

func TestNextAttackBonusSurvivesDefenseAndBoost(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	pledge := readySkill(baseCard(t, "3621101"), 0)
	fire := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[0], p.Skills[1] = pledge, fire
	e.triggerEffects(TriggerOnSpellHit, pledge, nil, map[string]any{
		"attacker": 0, "spell_source": pledge, "actual_friendly_damage_by_instance": map[string]int{"friendly": 1},
	})
	e.addTemporaryModifier(0, TemporaryModifier{
		Type: TempModNextAttackSpellPowerBonus, SourceCardNumber: "3321104", Amount: 3, RemainingUses: 1,
	})
	if len(p.TempModifiers) != 3 {
		t.Fatal("expected the two Blood Pledge bonuses and Gather Momentum")
	}
	e.allocateSpellPowerBonuses(0, []*CardInstance{pledge}, nil, skillPurposeDefend, skillPurposeDefenseBoost, true)
	if len(p.TempModifiers) != 3 {
		t.Fatal("main defense spent a main-attack bonus")
	}
	power, _, _ := e.commitAttackSpellPower(0, fire, []*CardInstance{pledge})
	if power != fire.Card.Power+pledge.Card.Power+3 || len(p.TempModifiers) != 2 {
		t.Fatal("the attack must spend Gather Momentum but preserve both bonuses on the boost")
	}
	power, _, _ = e.commitAttackSpellPower(0, pledge, nil)
	if power != pledge.Card.Power+2 || e.temporarySpellDamageBonus(0, pledge) != 1 {
		t.Fatal("Blood Pledge must carry both bonuses to its next main attack")
	}
}

func TestNextUseAttackBonusEndsOnMissOrCancellation(t *testing.T) {
	for _, ending := range []string{"defended", "target lost", "wind hole"} {
		t.Run(ending, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			a, d := e.State.Players[0], e.State.Players[1]
			setAllElements(a, 10)
			setAllElements(d, 10)
			target := placeUnit(baseCard(t, "1121006"), 1, 0, 0, e)
			rush := readySkill(baseCard(t, "3321101"), 0)
			rush.EnterTurn = e.State.TurnNumber
			a.Skills[0] = rush
			e.triggerEffects(TriggerOnUseItem, e.newCardInstance(baseCard(t, "2321110"), 0, 1), nil, nil)
			resolvePendingSelection(t, e, 0, rush.InstanceID)
			reply := ActionMessage{Action: "no_defend"}
			switch ending {
			case "defended":
				d.Skills[0] = readySkill(baseCard(t, "3121003"), 1)
				reply = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{d.Skills[0].InstanceID}}}
			case "wind hole":
				d.Skills[0] = readySkill(baseCard(t, "3321008"), 1)
			}
			if err := e.HandleAction(0, modifierAttack(rush)); err != nil {
				t.Fatal(err)
			}
			if len(a.TempModifiers) != 1 || e.temporarySpellDamageBonus(0, rush) != 1 {
				t.Fatal("the attack bonus must remain available until the attack resolves")
			}
			if ending == "target lost" {
				e.destroyUnitWithCause(target, 1, DeathCauseSacrifice)
			}
			if err := e.HandleAction(1, reply); err != nil {
				t.Fatal(err)
			}
			if ending == "wind hole" {
				resolvePendingSelection(t, e, 1, d.Skills[0].InstanceID)
			}
			if e.State.Phase != PhaseMain || e.State.PendingSpell != nil || len(a.TempModifiers) != 0 ||
				ending != "target lost" && target.CurrentLife != maxLife(target) {
				t.Fatal("a missed or cancelled spell must consume its attack bonus without dealing damage")
			}
		})
	}
}

func TestManaBoosterCFreeBoostEndsWithTurn(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	booster := e.newCardInstance(baseCard(t, "2021015"), 0, 1)
	p.Hand = []*CardInstance{booster}
	p.Elements[model.ElementArcane] = 2
	fire := readySkill(baseCard(t, "3121001"), 0)
	ray := readySkill(baseCard(t, "3121003"), 0)
	p.Skills[0], p.Skills[1] = fire, ray
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": booster.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		if totalCost(e.actionBaseSkillUseCost(p, ray, role)) != 0 {
			t.Fatalf("the whole-turn waiver must include %s", role)
		}
	}
	if err := e.HandleAction(0, modifierAttack(fire, ray)); err != nil {
		t.Fatal(err)
	}
	if fire.Statuses[StatusCooldown] != 2 || ray.Statuses[StatusCooldown] != 2 || len(p.TempModifiers) != 2 {
		t.Fatal("both skills must receive cooldown without consuming the whole-turn waiver")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if e.State.CurrentTurn != 1 || len(p.TempModifiers) != 0 || totalCost(e.actionBaseSkillUseCost(p, ray, skillPurposeDefenseBoost)) == 0 {
		t.Fatal("both mana booster effects must expire before the opponent's turn")
	}
}

func TestInfusionRuneEWaivesLaterDefenseBoostOnlyForResetSpell(t *testing.T) {
	e := setupEffectTest(t)
	a, d := e.State.Players[0], e.State.Players[1]
	a.Hand, d.Hand = nil, nil
	a.Elements[model.ElementFire] = 2
	d.Elements[model.ElementFire], d.Elements[model.ElementArcane] = 3, 1
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	rune := e.newCardInstance(baseCard(t, "2021115"), 1, 1)
	rune.IsSetCounter, rune.IsHorizontal, rune.SlotIndex = true, true, 0
	d.Equipment[0] = rune
	ray, fire := readySkill(baseCard(t, "3121003"), 1), readySkill(baseCard(t, "3121001"), 1)
	d.Skills[0], d.Skills[1] = ray, fire
	for i := range 2 {
		a.Skills[i] = readySkill(baseCard(t, "3121001"), 0)
		if err := e.HandleAction(0, modifierAttack(a.Skills[i])); err != nil {
			t.Fatal(err)
		}
		data := map[string]any{"skill_ids": []any{ray.InstanceID}}
		if i == 1 {
			data = map[string]any{"skill_ids": []any{fire.InstanceID}, "boost_ids": []any{ray.InstanceID}}
		}
		if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: data}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			resolvePendingSelection(t, e, 1, rune.InstanceID)
			if ray.IsHorizontal || totalCost(e.actionBaseSkillUseCost(d, ray, skillPurposeDefenseBoost)) != 0 ||
				totalCost(e.actionBaseSkillUseCost(d, fire, skillPurposeDefenseBoost)) != 1 {
				t.Fatal("only the original main defender can now boost for free")
			}
		}
	}
	if !ray.IsHorizontal || !fire.IsHorizontal || totalCost(d.Elements) != 0 || totalCost(e.effectiveSkillUseCost(d, ray)) != 0 {
		t.Fatal("the second defense must pay for its new main only and preserve the waiver")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if totalCost(e.actionBaseSkillUseCost(d, ray, skillPurposeDefenseBoost)) != 2 {
		t.Fatal("the waiver must end on the attacking player's turn boundary")
	}
}

func TestManaBoosterCDefenseChargesPhysicalSkillsOnce(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	main := readySkill(baseCard(t, "3121001"), 0)
	sky := readySkill(baseCard(t, "3311101"), 0)
	donor := readySkill(baseCard(t, "3321002"), 0)
	p.Skills[0], p.Skills[1], p.Skills[2] = main, sky, donor
	e.triggerEffects(TriggerOnUseItem, e.newCardInstance(baseCard(t, "2021015"), 0, 1), nil, nil)
	e.triggerEffects(TriggerOnEnter, e.newCardInstance(baseCard(t, "1021015"), 0, 1), nil, nil)

	// A reflected spell can require defense during the booster's own turn.
	target := SpellTarget{Type: "unit", Position: *p.Hero.Position}
	if err := e.startVirtualSpellCastNoBoost(1, readySkill(baseCard(t, "3121001"), 1), target, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids":    []any{main.InstanceID},
		"boost_ids":    []any{sky.InstanceID},
		"spell_copies": map[string]any{sky.InstanceID: donor.InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if main.Statuses[StatusCooldown] != 2 || sky.Statuses[StatusCooldown] != 2 || donor.Statuses[StatusCooldown] != 0 {
		t.Fatalf("external cooldown must apply once per physical source, main=%d boost=%d donor=%d",
			main.Statuses[StatusCooldown], sky.Statuses[StatusCooldown], donor.Statuses[StatusCooldown])
	}
}
