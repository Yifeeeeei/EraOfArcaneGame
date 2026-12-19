package game

import "testing"

func TestSpellDeclarationPreviewMatchesCommittedMastery(t *testing.T) {
	for _, tc := range []struct {
		number string
		role   skillPurpose
		level  int
		power  int
		attack int
	}{
		{"3421003", skillPurposeAttack, 0, 5, 2},
		{"3421003", skillPurposeAttackBoost, 2, 6, 3},
		{"3421003", skillPurposeDefend, 0, 5, 2},
		{"3421003", skillPurposeDefenseBoost, 2, 6, 3},
		{"3421001", skillPurposeDefend, 0, 4, 0},
		{"3421001", skillPurposeDefenseBoost, 2, 6, 0},
		{"3421106", skillPurposeAttack, 2, 7, 2},
	} {
		t.Run(tc.number+"/"+string(tc.role), func(t *testing.T) {
			e, skill := displaySpellDuel(t, tc.number)
			skill.Statuses[StatusMastery] = tc.level
			fire := readySkill(baseCard(t, "3121001"), 0)
			e.State.Players[0].Skills[1] = fire
			defending := tc.role == skillPurposeDefend || tc.role == skillPurposeDefenseBoost
			if defending {
				e.State.CurrentTurn = 1
				incoming := readySkill(fire.Card, 1)
				e.State.Players[1].Skills[0] = incoming
				placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
				if err := e.HandleAction(1, modifierAttack(incoming)); err != nil {
					t.Fatal(err)
				}
			} else {
				placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			}

			logs := len(e.log)
			powerKey := "effective_" + string(tc.role) + "_power"
			if tc.role == skillPurposeDefend {
				powerKey = "effective_defense_power"
			}
			for range 2 {
				view := displayedSpell(t, e)
				if view[powerKey] != tc.power || view["power"] != e.currentSpellPower(skill) {
					t.Fatalf("current = %v, %s = %v, expected quote %d", view["power"], powerKey, view[powerKey], tc.power)
				}
				if tc.role == skillPurposeAttack && view["attack_before_boosts"] != tc.attack {
					t.Fatalf("preview attack = %v, want %d", view["attack_before_boosts"], tc.attack)
				}
			}
			if skill.Statuses[StatusMastery] != tc.level || skill.PowerBonus != 0 || skill.AttackBonus != 0 || len(e.log) != logs {
				t.Fatal("preview advanced actual mastery or emitted an event")
			}

			main, boosts := skill, []*CardInstance{}
			total := tc.power
			if isBoostPurpose(tc.role) {
				main, boosts = fire, []*CardInstance{skill}
				total += fire.Card.Power
			}
			if defending {
				data := map[string]any{"skill_ids": []any{main.InstanceID}}
				if len(boosts) > 0 {
					data["boost_ids"] = []any{skill.InstanceID}
				}
				if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: data}); err != nil {
					t.Fatal(err)
				}
				if actual := displaySpellEvent(t, e, "defense_attempt")["defense_power"]; actual != total {
					t.Fatalf("committed defense = %v, want %d", actual, total)
				}
			} else {
				if err := e.HandleAction(0, modifierAttack(main, boosts...)); err != nil {
					t.Fatal(err)
				}
				if len(boosts) == 0 {
					assertDisplayedCast(t, e, tc.power, tc.attack, total)
				} else {
					assertDisplayedCast(t, e, fire.Card.Power, fire.Card.Attack, total)
				}
			}
			if skill.Statuses[StatusMastery] != tc.level+1 {
				t.Fatal("committed use must advance mastery exactly once")
			}
		})
	}
}

func TestSpellDeclarationPreviewFirstAttack(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421003")
	ps := e.State.Players[0]
	ps.Hero = placeUnit(baseCard(t, "4211101"), 0, 1, 1, e)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	ps.Equipment[0] = readySkill(baseCard(t, "2611102"), 0)
	skill.Statuses[StatusWeaken] = 1
	ps.Hero.Statuses[StatusPetrify] = 1
	if e.spellDeclarationPreview(skill, skillPurposeAttack).PowerBonus != 0 {
		t.Fatal("petrified hero predicted first-attack bonus")
	}
	delete(ps.Hero.Statuses, StatusPetrify)
	for _, role := range []skillPurpose{skillPurposeCurrent, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		if e.spellDeclarationPreview(skill, role).PowerBonus != 0 {
			t.Fatalf("first attack leaked into %s", role)
		}
	}
	// 4 printed + 1 mastery + 3 first attack, then halved and weakened.
	view := displayedSpell(t, e)
	if view["effective_attack_power"] != 3 || view["power"] != 1 ||
		ps.Hero.Statuses[coralBellyFirstSpellAttackUsedStatus] != 0 {
		t.Fatal("wrong scaling order or first attack spent during preview")
	}
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 3, 2, 3)
	if skill.PowerBonus != 3 || ps.Hero.Statuses[coralBellyFirstSpellAttackUsedStatus] != 1 {
		t.Fatal("real cast did not commit the first attack once")
	}
}

func TestSpellDeclarationPreviewUsesPhysicalSource(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421003")
	ps := e.State.Players[0]
	copying := readySkill(baseCard(t, "3311101"), 0)
	ps.Skills[1] = copying
	copyForm := e.copiedSpellForm(copying, skill)
	if e.spellDeclarationPreview(copyForm, skillPurposeAttack) != copyForm {
		t.Fatal("copying another card must not advance the donor's mastery")
	}
	skill.IsHorizontal = true
	if e.spellDeclarationPreview(skill, skillPurposeAttack) != skill {
		t.Fatal("unavailable skill gained preview mastery")
	}
	skill.IsHorizontal = false
	ps.Skills[0] = nil
	ps.Hero.BoundSkills = []*CardInstance{skill}
	if e.spellDeclarationPreview(skill, skillPurposeAttack).Statuses[StatusMastery] != 1 {
		t.Fatal("a bound spell should advance when used")
	}
	ps.Hero = placeUnit(baseCard(t, "4211101"), 0, 1, 1, e)
	scroll := NewCardInstance(baseCard(t, "2121003"), 0, 1)
	ps.Hand = []*CardInstance{scroll}
	if e.spellDeclarationPreview(scroll, skillPurposeAttack).PowerBonus != 3 ||
		e.spellDeclarationPreview(scroll, skillPurposeAttackBoost) != scroll {
		t.Fatal("a hand scroll should be eligible for first attack only as the main")
	}
}
