package game

import (
	"testing"

	"eraofarcane/model"
)

func TestSkyPhantasmCopiesCombatSpellsOnly(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	sky, donor := readySkill(baseCard(t, "3311101"), 0), readySkill(baseCard(t, "3321002"), 0)
	p.Skills[0], p.Skills[1] = sky, donor
	p.Skills[2] = readySkill(baseCard(t, "3521001"), 0) // 聚能咒术
	p.Skills[3] = readySkill(baseCard(t, "3221101"), 0) // 驱动咒术
	p.Elements[model.ElementLight], p.Elements[model.ElementAir] = 2, 3
	placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": sky.InstanceID, "target_type": "none",
	}}); err != nil {
		t.Fatal(err)
	}
	pending := e.State.PendingAction
	if pending == nil || pending.Type != "spell_copy_choice" || len(pending.Candidates) != 1 ||
		!candidateContains(pending.Candidates, donor.InstanceID) {
		t.Fatal("苍穹幻韵 must offer 雷击 and exclude both sorceries")
	}
}

func TestSkyPhantasmUsesCopiedPowerAndOnlyTapsThePhysicalSource(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, sky := displaySpellDuel(t, "3311101")
			p := e.State.Players[0]
			fire, donor := readySkill(baseCard(t, "3121001"), 0), readySkill(baseCard(t, "3321106"), 0)
			p.Skills[1], p.Skills[2] = fire, donor
			defending := role == skillPurposeDefend || role == skillPurposeDefenseBoost
			for owner := range e.State.Players {
				placeUnit(baseCard(t, "1021001"), owner, 0, 0, e)
			}
			if defending {
				e.State.CurrentTurn = 1
				enemy := readySkill(baseCard(t, "3121001"), 1)
				e.State.Players[1].Skills[0] = enemy
				if err := e.HandleAction(1, modifierAttack(enemy)); err != nil {
					t.Fatal(err)
				}
			}
			main, want := sky, donor.Card.Power
			if role == skillPurposeAttackBoost || role == skillPurposeDefenseBoost {
				main, want = fire, want+fire.Card.Power
			}
			action := modifierAttack(main)
			if defending {
				action = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}}}
			}
			if main == fire {
				action.Data["boost_ids"] = []any{sky.InstanceID}
			}
			action.Data["spell_copies"] = map[string]any{sky.InstanceID: donor.InstanceID}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			var power any
			if defending {
				power = displaySpellEvent(t, e, "defense_attempt")["defense_power"]
			} else {
				power = displaySpellEvent(t, e, "spell_cast")["power"]
			}
			if power != want || !sky.IsHorizontal || donor.IsHorizontal {
				t.Fatalf("苍穹幻韵 power=%v want=%d tapped=%t donor tapped=%t", power, want, sky.IsHorizontal, donor.IsHorizontal)
			}
		})
	}
}

func TestRapidSandstormAffectsBothPlayersScrollSpells(t *testing.T) {
	for _, owner := range []int{0, 1} {
		e := setupEffectTest(t)
		p := e.State.Players[0]
		storm := readySkill(baseCard(t, "3421015"), owner)
		storm.Statuses[StatusAbilityDuration] = 2
		e.State.Players[owner].Skills[0] = storm
		scroll := e.newCardInstance(baseCard(t, "2121003"), 0, 1)
		p.Hand = []*CardInstance{scroll}
		p.Elements[model.ElementFire] = 2
		target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
		before := target.CurrentLife
		if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{
			"instance_id": scroll.InstanceID, "target_col": 0, "target_row": 0,
		}}); err != nil {
			t.Fatal(err)
		}
		if cast := e.State.PendingSpell; cast == nil || cast.TotalPower != 2 {
			t.Errorf("owner %d: 急袭沙暴 should reduce 灼烧卷轴 to 2 power", owner)
		}
		if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
			t.Fatal(err)
		}
		if target.CurrentLife != before || target.Statuses[StatusBurn] != 1 {
			t.Errorf("owner %d: a zero attack still burns, life %d/%d statuses=%v", owner, target.CurrentLife, before, target.Statuses)
		}
	}
}

func TestMindTemperingAllowsBoundSpellsAndExcludesSorceries(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	mind := readySkill(baseCard(t, "3021012"), 0)
	p.Skills[0], p.Skills[1] = mind, readySkill(baseCard(t, "3521001"), 0)
	host := placeUnit(baseCard(t, "1111001"), 0, 0, 0, e)
	breath := readySkill(baseCard(t, "3101001"), 0)
	host.BoundSkills = []*CardInstance{breath}
	p.Elements[model.ElementArcane] = 10
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": mind.InstanceID, "target_type": "none",
	}}); err != nil {
		t.Fatal(err)
	}
	pending := e.State.PendingAction
	if pending == nil || len(pending.Candidates) != 1 || !candidateContains(pending.Candidates, breath.InstanceID) {
		t.Fatal("心炼 should offer 火焰吐息 and exclude 治疗术")
	}
	resolvePendingSelection(t, e, 0, breath.InstanceID)
	resolvePendingSelection(t, e, 0, "power")
	if breath.PowerBonus != 3 {
		t.Fatalf("心炼 gave the bound spell %d power", breath.PowerBonus)
	}
}

func TestSevenGodsBlessingCountsBoundSkills(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	blessing := readySkill(baseCard(t, "3021104"), 0)
	blessing.Statuses[StatusAbilityDuration] = 1
	host := placeUnit(baseCard(t, "1111001"), 0, 0, 0, e)
	breath := readySkill(baseCard(t, "3101001"), 0)
	host.BoundSkills = []*CardInstance{breath}
	p.Skills[0] = blessing
	if got := e.effectiveSpellPower(0, breath, nil); got != breath.Card.Power+2 {
		t.Fatalf("distinct bound spell should gain 2 power, got %d", got)
	}
	fire := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[1] = fire
	if got := e.effectiveSpellPower(0, fire, nil); got != fire.Card.Power {
		t.Errorf("bound and learned fire spells duplicate a category, got power %d", got)
	}
	if got := e.effectiveSkillUseCost(p, fire)[model.ElementFire]; got != fire.Card.ElementsExpense[model.ElementFire] {
		t.Errorf("bound and learned fire spells duplicate a category, got cost %d", got)
	}
}

func TestFieldSpellEffectsIncludeAttachedSkills(t *testing.T) {
	t.Run("lion guardian", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		host := placeUnit(baseCard(t, "1111001"), 0, 0, 0, e)
		breath := readySkill(baseCard(t, "3101001"), 0)
		host.BoundSkills = []*CardInstance{breath}
		guardian := readySkill(baseCard(t, "3121102"), 0)
		e.State.Players[0].Skills[0] = guardian
		if err := (Card3121102LionGuardian{}).OnDefend(&EffectContext{
			Engine: e, Source: guardian, PlayerID: 0, OpponentID: 1, ExtraData: map[string]any{"defense_success": true},
		}); err != nil {
			t.Fatal(err)
		}
		if breath.PowerBonus != 1 || guardian.PowerBonus != 0 {
			t.Fatal("雄狮之守护 should improve 火焰吐息 only")
		}
	})
	t.Run("arcane flow", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		host := placeUnit(baseCard(t, "4011102"), 0, 1, 1, e)
		e.State.Players[0].Hero = host
		host.BoundSkills = []*CardInstance{readySkill(baseCard(t, "3601101"), 0)}
		flow := readySkill(baseCard(t, "3021106"), 0)
		e.State.Players[0].Skills[0] = flow
		if got := e.effectiveSpellPower(0, flow, nil); got != flow.Card.Power {
			t.Fatalf("奥能流贯 should count a non-arcane bound spell, got %d", got)
		}
	})
	t.Run("goshawk", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		host := NewCardInstance(baseCard(t, "2011001"), 0, 1)
		e.State.Players[0].Equipment[0] = host
		air := readySkill(baseCard(t, "3321002"), 0)
		host.BoundSkills = []*CardInstance{air}
		goshawk := readySkill(baseCard(t, "3321108"), 0)
		e.State.Players[0].Skills[0] = goshawk
		e.triggerEffects(TriggerOnEnter, goshawk, nil, nil)
		if pending := e.State.PendingAction; pending == nil || !candidateContains(pending.Candidates, air.InstanceID) {
			t.Fatal("唤灵术 苍鹰 should allow a bound air spell")
		}
		resolvePendingSelection(t, e, 0, air.InstanceID)
		if got := e.effectiveSpellPower(0, air, nil); got != air.Card.Power+1 {
			t.Fatalf("唤灵术 苍鹰 should give the selected bound spell 1 power, got %d", got)
		}
	})
}
