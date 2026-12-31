package game

import (
	"testing"

	"eraofarcane/model"
)

func equipDuelWinterBow(t *testing.T, e *Engine, owner, marks int) (*CardInstance, *CardInstance) {
	t.Helper()
	bow := NewCardInstance(baseCard(t, "2211002"), owner, e.State.TurnNumber)
	e.State.Players[owner].Equipment[0] = bow
	e.triggerEffects(TriggerOnEnter, bow, nil, nil)
	if len(bow.BoundSkills) != 1 || bow.BoundSkills[0].Card.Number != "3201002" {
		t.Fatal("winter bow should bind Winter Comes")
	}
	bow.Statuses[winterBowWaterMark] = marks
	bow.BoundSkills[0].IsHorizontal = false
	return bow, bow.BoundSkills[0]
}

func duelWinterAttack(skill *CardInstance) ActionMessage {
	return ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": skill.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
	}}
}

func TestDuelWinterBowDistinguishesSorceryFromSpellScroll(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	own, winter := equipDuelWinterBow(t, e, 0, 4)
	enemy, _ := equipDuelWinterBow(t, e, 1, 4)
	target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	p.Elements[model.ElementArcane] = 2
	p.Elements[model.ElementWater] = 6
	p.Skills[0] = readySkill(baseCard(t, "3021005"), 0) // 奥术箭矢 is a 咒术.
	if err := e.HandleAction(0, duelWinterAttack(p.Skills[0])); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 2 || own.Statuses[winterBowWaterMark] != 4 || enemy.Statuses[winterBowWaterMark] != 4 {
		t.Fatalf("a resolved sorcery must not charge either bow: life=%d own=%v enemy=%v", target.CurrentLife, own.Statuses, enemy.Statuses)
	}
	if err := e.HandleAction(0, duelWinterAttack(winter)); err == nil || winter.IsHorizontal || p.Elements[model.ElementWater] != 6 {
		t.Fatal("a sorcery cannot provide the fifth mark for Winter Comes")
	}
	scroll := NewCardInstance(baseCard(t, "2221008"), 0, 1)
	p.Hand = append(p.Hand, scroll)
	if err := e.HandleAction(0, duelWinterAttack(scroll)); err != nil {
		t.Fatal(err)
	}
	if own.Statuses[winterBowWaterMark] != 5 || enemy.Statuses[winterBowWaterMark] != 5 || p.Elements[model.ElementWater] != 4 {
		t.Fatalf("the scroll should charge both bows without an extra payment: own=%v enemy=%v water=%v", own.Statuses, enemy.Statuses, p.Elements)
	}
}

func TestDuelWinterComesPaysBeforePiercingAnEmptySplashCenter(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	bow, winter := equipDuelWinterBow(t, e, 0, 5)
	front := placeUnit(baseCard(t, "1021003"), 1, 0, 0, e)
	left := placeUnit(baseCard(t, "1021003"), 1, 0, 2, e)
	right := placeUnit(baseCard(t, "1021003"), 1, 2, 2, e)
	action := duelWinterAttack(winter)
	action.Data["target_row"] = 2
	p.Elements[model.ElementWater] = 3
	if err := e.HandleAction(0, action); err == nil || winter.IsHorizontal || bow.Statuses[winterBowWaterMark] != 5 || p.Elements[model.ElementWater] != 3 {
		t.Fatal("failing the four-water cost must preserve all five marks")
	}
	p.Elements[model.ElementWater]++
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if !winter.IsHorizontal || bow.Statuses[winterBowWaterMark] != 1 || p.Elements[model.ElementWater] != 0 {
		t.Fatal("five marks and four water are due before the cast adds one mark")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	for _, unit := range []*CardInstance{left, right} {
		if unit.CurrentLife != 2 || unit.Statuses[StatusFreeze] != 1 {
			t.Fatalf("each adjacent unit should take one damage and freeze once: life=%d statuses=%v", unit.CurrentLife, unit.Statuses)
		}
	}
	if front.CurrentLife != 3 || front.Statuses[StatusFreeze] != 0 {
		t.Fatal("piercing the front line must not affect units outside the cross")
	}
}

func TestDuelWinterComesDefenseAndBoostCosts(t *testing.T) {
	for _, role := range []string{"defense", "defense boost", "attack boost"} {
		for _, marks := range []int{4, 5} {
			name := "insufficient marks"
			if marks == 5 {
				name = "paid"
			}
			t.Run(role+"/"+name, func(t *testing.T) {
				e := setupReportedBugEngine(t)
				attacker := e.State.Players[0]
				attack := readySkill(baseCard(t, "3121001"), 0)
				attacker.Skills[0] = attack
				attacker.Elements[model.ElementFire] = 1
				target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
				neighbor := placeUnit(baseCard(t, "1021003"), 1, 2, 0, e)
				owner, initialMarks := 0, marks
				if role != "attack boost" {
					// The incoming fireball charges the defender's bow before defense.
					owner, initialMarks = 1, marks-1
				}
				bow, winter := equipDuelWinterBow(t, e, owner, initialMarks)
				ps := e.State.Players[owner]
				ps.Elements[model.ElementWater] = 4
				action := duelWinterAttack(attack)
				if role == "attack boost" {
					action.Data["boost_ids"] = []any{winter.InstanceID}
				} else {
					if err := e.HandleAction(0, action); err != nil {
						t.Fatal(err)
					}
					action = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{winter.InstanceID}}}
					if role == "defense boost" {
						ps.Skills[0] = readySkill(baseCard(t, "3121001"), 1)
						ps.Elements[model.ElementFire] = 1
						action.Data["skill_ids"] = []any{ps.Skills[0].InstanceID}
						action.Data["boost_ids"] = []any{winter.InstanceID}
					}
				}
				err := e.HandleAction(owner, action)
				if marks < 5 {
					if err == nil || winter.IsHorizontal || ps.Elements[model.ElementWater] != 4 || bow.Statuses[winterBowWaterMark] != 4 || (role != "defense" && (ps.Skills[0].IsHorizontal || ps.Elements[model.ElementFire] != 1)) {
						t.Fatalf("an unpaid use must leave all sources untouched: err=%v marks=%v elements=%v", err, bow.Statuses, ps.Elements)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				wantMarks := 1
				if role != "defense" {
					wantMarks = 2
				}
				if !winter.IsHorizontal || ps.Elements[model.ElementWater] != 0 || bow.Statuses[winterBowWaterMark] != wantMarks {
					t.Fatalf("spend five marks once, then charge one per spell: marks=%v elements=%v", bow.Statuses, ps.Elements)
				}
				life := 3
				if role == "attack boost" {
					if e.State.PendingSpell == nil || e.State.PendingSpell.TotalPower != 11 {
						t.Fatal("Winter Comes should add eight power")
					}
					if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
						t.Fatal(err)
					}
					life--
				}
				if target.CurrentLife != life || neighbor.CurrentLife != 3 || target.Statuses[StatusFreeze] != 0 || neighbor.Statuses[StatusFreeze] != 0 {
					t.Fatal("Winter Comes must not contribute attack, splash or freeze when boosting or defending")
				}
			})
		}
	}
}

func TestDuelRedemptionHealsToMaximumBeforeGrantingLifeAndLoad(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	p.Hero = placeUnit(baseCard(t, "4511102"), 0, 1, 1, e)
	p.Hero.CurrentLife--
	enemy := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	light := readySkill(baseCard(t, "3501102"), 0)
	p.Skills[0] = light
	p.Elements[model.ElementLight] = 2
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": light.InstanceID, "target_type": "none"}}
	if err := e.HandleAction(0, cast); err == nil || light.IsHorizontal || p.Elements[model.ElementLight] != 2 || e.State.PendingAction != nil {
		t.Fatal("Eve and an enemy companion alone do not allow a cast or consume resources")
	}
	wounded := placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
	wounded.Statuses["max_life_bonus"] = 3
	wounded.CurrentLife = 1
	life, load := maxLife(wounded), effectiveElementsGain(wounded)[model.ElementLight]
	full := placeUnit(baseCard(t, "1021003"), 0, 1, 0, e)
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	pa := e.State.PendingAction
	if pa == nil || len(pa.Candidates) != 2 || !candidateContains(pa.Candidates, wounded.InstanceID) ||
		!candidateContains(pa.Candidates, full.InstanceID) || pa.MinSelect != 1 || pa.MaxSelect != 1 {
		t.Fatal("select exactly one friendly companion, wounded or healthy")
	}
	if pendingActionUI(pa)["immediate"] != true {
		t.Fatal("a single board click should resolve the healing target, as with Grace")
	}
	if !light.IsHorizontal || light.Statuses[StatusCooldown] != 1 || p.Elements[model.ElementLight] != 0 {
		t.Fatal("the cast should cost two light and apply cooldown one")
	}
	for _, invalid := range []*CardInstance{p.Hero, enemy} {
		if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{invalid.InstanceID}}}); err == nil || e.State.PendingAction != pa {
			t.Fatal("an invalid target must preserve the decision")
		}
	}
	resolvePendingSelection(t, e, 0, wounded.InstanceID)
	if wounded.CurrentLife != life+1 || maxLife(wounded) != life+1 || effectiveElementsGain(wounded)[model.ElementLight] != load+1 ||
		maxLife(full) != full.Card.Life || e.State.PendingAction != nil || e.State.PendingSpell != nil {
		t.Fatal("only the chosen companion should heal to its modified maximum and gain one life and light load")
	}
}
