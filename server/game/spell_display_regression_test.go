package game

import (
	"testing"

	"eraofarcane/model"
)

func displaySpellDuel(t *testing.T, id string) (*Engine, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	for i, p := range e.State.Players {
		p.Hero = placeUnit(baseCard(t, "4311003"), i, 1, 1, e)
		setAllElements(p, 20)
	}
	s := readySkill(baseCard(t, id), 0)
	e.State.Players[0].Skills[0] = s
	return e, s
}

func displayedSpell(t *testing.T, e *Engine) map[string]any {
	t.Helper()
	return e.GetStateForPlayer(0)["you"].(map[string]any)["skills"].([]any)[0].(map[string]any)
}

func displaySpellEvent(t *testing.T, e *Engine, kind string) map[string]any {
	t.Helper()
	for i := len(e.log) - 1; i >= 0; i-- {
		if e.log[i].Type == kind {
			return e.log[i].Data
		}
	}
	t.Fatalf("missing %s", kind)
	return nil
}

func assertDisplayedCast(t *testing.T, e *Engine, power, attack, total int) {
	t.Helper()
	event := displaySpellEvent(t, e, "spell_cast")
	if event["power"] != total {
		t.Errorf("spell_cast total power = %v, want %d", event["power"], total)
	}
	for i, view := range []map[string]any{e.GetStateForPlayer(0), e.GetStateForPlayer(1), e.GetStateForSpectator()} {
		spell := view["pending_spell"].(map[string]any)
		main := spell["skill"].(map[string]any)
		if spell["attack"] != attack || spell["power"] != total {
			t.Errorf("viewer %d, pending attack/power = %v/%v, want %d/%d", i, spell["attack"], spell["power"], attack, total)
		}
		if main["current_attack"] != attack || main["power"] != power {
			t.Errorf("viewer %d, declared main attack/power = %v/%v, want %d/%d", i, main["current_attack"], main["power"], attack, power)
		}
	}
}

func TestEarthResonanceCompanionDisplayAndDamage(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421013")
	target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	if got := e.effectiveSpellDamage(0, skill, skill.Card.Attack, nil); got != 1 {
		t.Errorf("a hero is not a companion: got %d attack without companions", got)
	}
	placeUnit(baseCard(t, "1021002"), 0, 0, 0, e)
	placeUnit(baseCard(t, "1121102"), 0, 1, 0, e)
	low := placeUnit(baseCard(t, "1121102"), 0, 2, 0, e)
	low.CurrentLife = 3
	info := displayedSpell(t, e)
	if info["attack"] != 3 || info["current_attack"] != 3 || info["effective_attack_power"] != 9 {
		t.Errorf("field attack/current/power=%v/%v/%v", info["attack"], info["current_attack"], info["effective_attack_power"])
	}
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 9, 3, 9)
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if hit := displaySpellEvent(t, e, "spell_hit"); hit["power"] != 9 || hit["damage"] != 3 || target.CurrentLife != 2 {
		t.Errorf("hit %v, target remaining %d", hit["damage"], target.CurrentLife)
	}
}

func chargeBloodPledge(t *testing.T) (*Engine, *CardInstance, *CardInstance) {
	t.Helper()
	e, skill := displaySpellDuel(t, "3621101")
	p := e.State.Players[0]
	friend := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	enemy := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	action := modifierAttack(skill)
	action.Data["target_owner"] = float64(0)
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	info := displayedSpell(t, e)
	if p.Elements[model.ElementShadow] != 21 || friend.CurrentLife != 4 {
		t.Errorf("friendly hit: life=%d shadow=%d", friend.CurrentLife, p.Elements[model.ElementShadow])
	}
	for key, want := range map[string]int{
		"attack": 2, "current_attack": 2, "next_attack_power": 4,
		"effective_attack_power": 4, "effective_attack_boost_power": 2,
		"effective_defense_power": 2, "effective_defense_boost_power": 2,
	} {
		if info[key] != want {
			t.Errorf("after friendly hit, %s = %v, want %d", key, info[key], want)
		}
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	setAllElements(p, 20)
	return e, skill, enemy
}

func TestBloodPledgeRealFriendlyCastAndNextAttack(t *testing.T) {
	e, skill, enemy := chargeBloodPledge(t)
	p := e.State.Players[0]
	if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	boost := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[1] = boost
	if err := e.HandleAction(0, modifierAttack(skill, boost)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 4, 2, 7)
	sources := displaySpellEvent(t, e, "spell_cast")["power_sources"].([]SpellPowerSource)
	if len(sources) != 2 || !sources[0].IsMain || sources[0].Power != 4 || sources[1].IsMain || sources[1].Power != 3 {
		t.Errorf("expected Blood Pledge (4) plus Fireball (3): %+v", sources)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if hit := displaySpellEvent(t, e, "spell_hit"); hit["power"] != 7 || hit["damage"] != 2 || enemy.CurrentLife != 3 || len(p.TempModifiers) != 0 {
		t.Errorf("hit %v, target remaining %d modifiers %v", hit["damage"], enemy.CurrentLife, p.TempModifiers)
	}
}

func TestBloodPledgeOtherUsesRetainMainAttackBonus(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, pledge, _ := chargeBloodPledge(t)
			fire := readySkill(baseCard(t, "3121001"), 0)
			e.State.Players[0].Skills[1] = fire
			if role == skillPurposeAttackBoost {
				if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
					t.Fatal(err)
				}
				if err := e.HandleAction(0, modifierAttack(fire, pledge)); err != nil {
					t.Fatal(err)
				}
				assertDisplayedCast(t, e, 3, 1, 5)
				pending := e.GetStateForPlayer(1)["pending_spell"].(map[string]any)
				declared := pending["boost_skills"].([]map[string]any)[0]
				if declared["power"] != 2 || declared["next_attack_power"] != nil {
					t.Fatalf("boost power=%v next_attack_power=%v", declared["power"], declared["next_attack_power"])
				}
				if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
					t.Fatal(err)
				}
			} else {
				attacker := readySkill(baseCard(t, "3121001"), 1)
				e.State.Players[1].Skills[0] = attacker
				if err := e.HandleAction(1, modifierAttack(attacker)); err != nil {
					t.Fatal(err)
				}
				main, boost := pledge, fire
				if role == skillPurposeDefenseBoost {
					main, boost = fire, pledge
				}
				if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{
					"skill_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID},
				}}); err != nil {
					t.Fatal(err)
				}
				attempt := displaySpellEvent(t, e, "defense_attempt")
				if attempt["attack_power"] != 3 || attempt["defense_power"] != 5 {
					t.Fatalf("attack/defense power=%v/%v", attempt["attack_power"], attempt["defense_power"])
				}
			}
			if info := displayedSpell(t, e); info["next_attack_power"] != 4 || info["current_attack"] != 2 {
				t.Fatalf("lost the main-only bonus after %s: %v/%v", role, info["next_attack_power"], info["current_attack"])
			}
		})
	}
}

func TestAndisNextUseDisplayAndConsumption(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, skill := displaySpellDuel(t, "3621007")
			p := e.State.Players[0]
			friend := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
			enemy := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			fire := readySkill(baseCard(t, "3121001"), 0)
			p.Skills[1] = fire
			e.dealDamage(enemy, 1, 1)
			if info := displayedSpell(t, e); info["next_use_power"] != nil {
				t.Fatal("enemy damage granted a charge")
			}
			e.dealDamage(friend, 1, 0)
			e.dealDamage(friend, 2, 0)
			for _, viewer := range []map[string]any{e.GetStateForPlayer(0)["you"].(map[string]any), e.GetStateForPlayer(1)["opponent"].(map[string]any), e.GetStateForSpectator()["you"].(map[string]any)} {
				info := viewer["skills"].([]any)[0].(map[string]any)
				if info["power"] != 4 || info["next_attack_power"] != nil {
					t.Fatalf("changed reference or main-only power: %v/%v", info["power"], info["next_attack_power"])
				}
				for _, key := range []string{"next_use_power", "effective_attack_power", "effective_attack_boost_power", "effective_defense_power", "effective_defense_boost_power"} {
					if info[key] != 7 {
						t.Errorf("expected %s=7, got %v", key, info[key])
					}
				}
			}
			if len(p.TempModifiers) != 2 {
				t.Fatal("display spent a charge")
			}
			switch role {
			case skillPurposeAttack, skillPurposeAttackBoost:
				main, boost := skill, fire
				if role == skillPurposeAttackBoost {
					main, boost = fire, skill
				}
				if err := e.HandleAction(0, modifierAttack(main, boost)); err != nil {
					t.Fatal(err)
				}
				if role == skillPurposeAttack {
					assertDisplayedCast(t, e, 7, 2, 10)
				} else {
					assertDisplayedCast(t, e, 3, 1, 10)
					pending := e.GetStateForPlayer(1)["pending_spell"].(map[string]any)
					source := pending["boost_skills"].([]map[string]any)[0]
					if source["power"] != 7 || source["next_use_power"] != nil {
						t.Fatal("incorrect committed boost")
					}
				}
			case skillPurposeDefend, skillPurposeDefenseBoost:
				e.State.CurrentTurn = 1
				attacker := readySkill(baseCard(t, "3121001"), 1)
				e.State.Players[1].Skills[0] = attacker
				if err := e.HandleAction(1, modifierAttack(attacker)); err != nil {
					t.Fatal(err)
				}
				main, boost := skill, fire
				if role == skillPurposeDefenseBoost {
					main, boost = fire, skill
				}
				if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID}}}); err != nil {
					t.Fatal(err)
				}
				if got := displaySpellEvent(t, e, "defense_attempt")["defense_power"]; got != 10 {
					t.Fatalf("defense got %v", got)
				}
			}
			if info := displayedSpell(t, e); info["next_use_power"] != nil || info["power"] != 4 || len(p.TempModifiers) != 0 {
				t.Fatalf("next use was not spent exactly once: %v/%v", info["power"], info["next_use_power"])
			}
		})
	}
}

func TestBoundNextUsePowerExcludesSharedChargesAndOtherCopies(t *testing.T) {
	e, skill := displaySpellDuel(t, "3621007")
	p := e.State.Players[0]
	p.Skills[0] = nil
	p.Hero.BoundSkills = []*CardInstance{skill}
	friend := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	e.dealDamage(friend, 2, 0)
	other := readySkill(skill.Card, 0)
	p.Skills[0] = other
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 3, RemainingUses: 1})
	skill.Statuses[StatusWeaken] = 1
	bound := e.projectCardForPlayer(p, p.Hero, true)["bound_skills"].([]map[string]any)[0]
	if bound["power"] != 3 || bound["next_use_power"] != 5 || bound["effective_attack_power"] != 8 {
		t.Fatalf("bound power, reserved, main = %v, %v, %v", bound["power"], bound["next_use_power"], bound["effective_attack_power"])
	}
	if e.fieldSkillCandidateInfo(skill, "bound_skill", "own")["next_use_power"] != 5 || displayedSpell(t, e)["next_use_power"] != nil {
		t.Fatal("reservation did not stay with its bound instance")
	}
}
