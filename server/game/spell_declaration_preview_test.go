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
		{"3421003", skillPurposeAttack, 0, 4, 1},
		{"3421003", skillPurposeAttackBoost, 2, 5, 2},
		{"3421003", skillPurposeDefend, 0, 4, 1},
		{"3421003", skillPurposeDefenseBoost, 2, 5, 2},
		{"3421001", skillPurposeDefend, 0, 2, 0},
		{"3421001", skillPurposeDefenseBoost, 2, 4, 0},
		{"3421106", skillPurposeAttack, 2, 6, 1},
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
	// 4 printed + 3 first attack, then halved and weakened.
	view := displayedSpell(t, e)
	if view["effective_attack_power"] != 3 || view["power"] != 1 ||
		ps.Hero.Statuses[coralBellyFirstSpellAttackUsedStatus] != 0 {
		t.Fatal("wrong scaling order or first attack spent during preview")
	}
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 3, 1, 3)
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
	if e.spellDeclarationPreview(skill, skillPurposeAttack).Statuses[StatusMastery] != 0 {
		t.Fatal("preview must use the bound spell’s existing mastery")
	}
	ps.Hero = placeUnit(baseCard(t, "4211101"), 0, 1, 1, e)
	scroll := NewCardInstance(baseCard(t, "2121003"), 0, 1)
	ps.Hand = []*CardInstance{scroll}
	if e.spellDeclarationPreview(scroll, skillPurposeAttack).PowerBonus != 3 ||
		e.spellDeclarationPreview(scroll, skillPurposeAttackBoost) != scroll {
		t.Fatal("a hand scroll should be eligible for first attack only as the main")
	}
}

func TestMasteryHitUsesOldTierAndAdvancesPhysicalSkill(t *testing.T) {
	for _, tc := range []struct{ level, attack, after int }{{0, 1, 3}, {2, 1, 6}, {3, 2, 6}, {5, 2, 6}} {
		e, skill := displaySpellDuel(t, "3421106")
		e.SetManualTriggerOrder(0, tc.level == 2)
		fieldVisit(skill)
		e.advanceMastery(skill, 0, tc.level)
		enemy := readySkill(baseCard(t, "3121001"), 1)
		e.State.Players[1].Skills[0] = enemy
		unit := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		for col := 1; col < 3; col++ {
			placeUnit(baseCard(t, "1121102"), 1, col, 0, e)
		}
		before := unit.CurrentLife
		if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
			t.Fatal(err)
		}
		assertDisplayedCast(t, e, 5+tc.attack, tc.attack, 5+tc.attack)
		if skill.Statuses[StatusMastery] != tc.level+1 {
			t.Fatal("mastery should advance once before hit")
		}
		if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
			t.Fatal(err)
		}
		if before-unit.CurrentLife != tc.attack || enemy.Statuses[StatusWeaken] != tc.attack || skill.Statuses[StatusMastery] != tc.after || skill.AttackBonus != tc.after/3 {
			t.Fatalf("level %d: damage=%d weaken=%d mastery=%d bonus=%d", tc.level, before-unit.CurrentLife, enemy.Statuses[StatusWeaken], skill.Statuses[StatusMastery], skill.AttackBonus)
		}
	}
}

func TestBoundMasteryResetSameTurn(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421003")
	ps := e.State.Players[0]
	ps.Skills[0] = nil
	ps.Hero.BoundSkills = []*CardInstance{skill}
	unit := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	unit.CurrentLife = 10
	for i := 0; i < 2; i++ {
		skill.IsHorizontal = false
		before := unit.CurrentLife
		if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
			t.Fatal(err)
		}
		assertDisplayedCast(t, e, 4+i, 1+i, 4+i)
		if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
			t.Fatal(err)
		}
		if before-unit.CurrentLife != 1+i || skill.Statuses[StatusMastery] != 1+i {
			t.Fatalf("cast %d: damage=%d mastery=%d", i, before-unit.CurrentLife, skill.Statuses[StatusMastery])
		}
	}
}

func TestSketchDoesNotConsumeMastery(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421003")
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	if err := e.payAndCastSketchSpell(0, skill, SpellTarget{Type: "unit"}, map[string]int{"地": 1}, ActionMessage{}); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 4, 1, 4)
	if skill.IsHorizontal || skill.Statuses[StatusMastery] != 0 {
		t.Fatal("sketch consumed the skill")
	}
}

func TestLateBoostMastery(t *testing.T) {
	e, main, ice, _ := iceBoostDuel(t, 1)
	p := e.State.Players[0]
	p.Elements["地"] = 10
	boost := readySkill(baseCard(t, "3421003"), 0)
	p.Skills[1] = boost
	startIceOnAttack(t, e, main, ice)
	requireIceBoost(t, e, 0, 0, boost.InstanceID)
	if got := e.State.PendingAction.Candidates[0]["power"]; got != 4 {
		t.Fatalf("late quote = %v", got)
	}
	resolvePendingSelection(t, e, 0, boost.InstanceID)
	if e.State.PendingSpell.TotalPower != 4 || boost.Statuses[StatusMastery] != 1 {
		t.Fatal("late boost applied its new tier")
	}
}

func TestMasteryRefreshPreservesOtherBuffs(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421106")
	e.advanceMastery(skill, 0, 2)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	skill.PowerBonus += 2
	e.refreshPendingSpellPowerForModifiedSkill(0, skill)
	if e.State.PendingSpell.TotalPower != 8 || skill.PowerBonus != 3 {
		t.Fatal("expected only the external bonus on this cast")
	}
}

func TestBurrowRejectsExcessBeforePayment(t *testing.T) {
	for level := 0; level <= 2; level++ {
		e, skill := displaySpellDuel(t, "3421107")
		e.advanceMastery(skill, 0, level)
		placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		action := modifierAttack(skill)
		extras := make([]any, level+1)
		for col := range extras {
			placeUnit(baseCard(t, "1021001"), 1, col, 2, e)
			extras[col] = map[string]any{"col": float64(col), "row": float64(2)}
		}
		action.Data["extra_targets"] = extras
		if err := e.HandleAction(0, action); err == nil || skill.IsHorizontal || skill.Statuses[StatusMastery] != level || e.State.Players[0].Elements["地"] != 20 {
			t.Fatalf("level %d: invalid cast accepted or spent resources", level)
		}
	}
}

func TestShelterFirstDefenseFailsAgainstFireball(t *testing.T) {
	e, fire := displaySpellDuel(t, "3121001")
	target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	before := target.CurrentLife
	shelter := readySkill(baseCard(t, "3421001"), 1)
	e.State.Players[1].Skills[0] = shelter
	if err := e.HandleAction(0, modifierAttack(fire)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{shelter.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	if before-target.CurrentLife != 1 || shelter.Statuses[StatusMastery] != 1 || e.currentSpellPower(shelter) != 4 {
		t.Fatalf("damage=%d mastery=%d next power=%d", before-target.CurrentLife, shelter.Statuses[StatusMastery], e.currentSpellPower(shelter))
	}
}

func TestBurrowEmptyCenterStacksWithMainSplash(t *testing.T) {
	e, skill := displaySpellDuel(t, "3421107")
	e.advanceMastery(skill, 0, 1)
	main := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	neighbor := placeUnit(baseCard(t, "1121102"), 1, 0, 2, e)
	main.CurrentLife, neighbor.CurrentLife = 10, 10
	action := modifierAttack(skill)
	action.Data["extra_targets"] = []any{map[string]any{"col": 0, "row": 1}}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if got := len(e.pendingSpellAffectedPositions(e.State.PendingSpell)); got != 5 {
		t.Fatalf("expected five unique cells, got %d", got)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if main.CurrentLife != 8 || neighbor.CurrentLife != 9 {
		t.Fatalf("overlap life=%d neighbor life=%d", main.CurrentLife, neighbor.CurrentLife)
	}
}

func TestBurrowStackingDamageAndHitLog(t *testing.T) {
	for _, bound := range []bool{false, true} {
		for level, want := range [][3][3]int{
			{{1, 1, 0}, {1, 0, 0}, {}},
			{{1, 2, 1}, {1, 0, 1}, {}},
			{{2, 3, 2}, {1, 1, 1}, {}},
		} {
			e, skill := displaySpellDuel(t, "3421107")
			if bound {
				e.State.Players[0].Skills[0] = nil
				e.State.Players[0].Hero.BoundSkills = []*CardInstance{skill}
			}
			e.advanceMastery(skill, 0, level)
			ps := e.State.Players[1]
			for col := range 3 {
				for row := range 3 {
					if col != 1 || row != 1 {
						placeUnit(baseCard(t, "1121102"), 1, col, row, e)
					}
					ps.Units[col][row].CurrentLife = 5
				}
			}
			ps.Units[2][0].Statuses[StatusStealth] = 1
			action := modifierAttack(skill)
			action.Data["extra_targets"] = []any{map[string]any{"col": 2, "row": 0}, map[string]any{"col": 1, "row": 0}}[:level]
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			var damage, logged [3][3]int
			for _, pos := range displaySpellEvent(t, e, "spell_hit")["affected_positions"].([]map[string]int) {
				logged[pos["row"]][pos["col"]]++
			}
			for col := range 3 {
				for row := range 3 {
					damage[row][col] = 5 - ps.Units[col][row].CurrentLife
				}
			}
			if damage != want || logged != want {
				t.Fatalf("bound=%v level=%d damage=%v logged=%v want=%v", bound, level, damage, logged, want)
			}
		}
	}
}

func TestErosionDefendedNoExtraMastery(t *testing.T) {
	for _, level := range []int{0, 3} {
		e, skill := displaySpellDuel(t, "3421106")
		e.advanceMastery(skill, 0, level)
		placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		defense := readySkill(baseCard(t, "3421001"), 1)
		defense.PowerBonus = 10
		e.State.Players[1].Skills[0] = defense
		if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
			t.Fatal(err)
		}
		if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{defense.InstanceID}}}); err != nil {
			t.Fatal(err)
		}
		if skill.Statuses[StatusMastery] != level+1 || defense.Statuses[StatusWeaken] != 0 {
			t.Fatal("blocked erosion triggered a hit effect")
		}
	}
}
