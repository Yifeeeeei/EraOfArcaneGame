package game

import (
	"eraofarcane/model"
	"testing"
)

func TestFireCombatHitDistinguishesScrollsFromSorceries(t *testing.T) {
	e := setupReportedBugEngine(t)
	p, opponent := e.State.Players[0], e.State.Players[1]
	passion := readySkill(baseCard(t, "3121007"), 0)
	enemyPassion := readySkill(baseCard(t, "3121007"), 1)
	enemyPassion.Statuses[StatusAbilityDuration] = 1
	p.Skills[0], opponent.Skills[0] = passion, enemyPassion
	scroll := NewCardInstance(baseCard(t, "2121003"), 0, 1)
	moth := NewCardInstance(baseCard(t, "1121112"), 0, 1)
	p.Hand = []*CardInstance{scroll, moth}
	p.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 0, 1)}
	opponent.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 1, 1)}
	p.Elements[model.ElementFire] = 10
	placeUnit(baseCard(t, "1021002"), 1, 1, 0, e).CurrentLife = 5

	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": passion.InstanceID, "target_type": "none",
	}}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction != nil || p.SpellHitsThisTurn != 0 || len(p.Hand) != 2 {
		t.Fatal("passion's own sorcery resolution must not count as a combat hit or trigger moth")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{
		"instance_id": scroll.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if len(p.Hand) != 2 || len(opponent.Hand) != 0 || p.SpellHitsThisTurn != 1 {
		t.Fatal("the scroll's fire hit should draw exactly one card for its caster")
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "spark_moth_reveal" {
		t.Fatalf("a real fire hit should still offer moth, pending=%+v", pa)
	}
}

func TestEarthshakerAuraCountsWhenDefending(t *testing.T) {
	e := setupReportedBugEngine(t)
	caster, defender := e.State.Players[0], e.State.Players[1]
	fireball := readySkill(baseCard(t, "3121001"), 0)
	earthshaker := readySkill(baseCard(t, "3421012"), 1)
	caster.Skills[0], defender.Skills[0] = fireball, earthshaker
	caster.Elements[model.ElementFire], defender.Elements[model.ElementEarth] = 5, 5
	ally := placeUnit(baseCard(t, "1421010"), 1, 1, 0, e)
	setElementsGain(ally, map[string]int{model.ElementEarth: 2})
	life := ally.CurrentLife
	if power := e.cardToInfoForPlayer(defender, earthshaker)["effective_defense_power"]; power != 3 {
		t.Fatalf("displayed defense power = %v, want 3", power)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": fireball.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids": []any{earthshaker.InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if ally.CurrentLife != life {
		t.Fatal("three-power Earthshaker should stop the three-power fireball")
	}
}

func TestEarthshakerAuraUpdatesOutsideSpellCombat(t *testing.T) {
	e := setupReportedBugEngine(t)
	player := e.State.Players[0]
	earthshaker := readySkill(baseCard(t, "3421012"), 0)
	player.Skills[0] = earthshaker
	earthshaker.IsHorizontal = true

	checkPower := func(want int) {
		t.Helper()
		field := e.GetStateForPlayer(0)["you"].(map[string]any)
		skills := field["skills"].([]any)
		if power := skills[0].(map[string]any)["power"]; power != want {
			t.Errorf("board power = %v, want %d", power, want)
		}
		if power := e.enemySkills(1, nil)[0]["power"]; power != want {
			t.Errorf("selection power = %v, want %d", power, want)
		}
	}
	checkPower(1)

	ally := placeUnit(baseCard(t, "1021002"), 0, 1, 0, e)
	setElementsGain(ally, map[string]int{model.ElementEarth: 2})
	enemy := placeUnit(baseCard(t, "1421010"), 1, 1, 0, e)
	setElementsGain(enemy, map[string]int{model.ElementEarth: 4})
	checkPower(3)

	e.addElementsGainBonus(ally, 0, model.ElementEarth, 1, nil)
	checkPower(4)
	if !e.exileCard(0, ally) {
		t.Fatal("failed to remove the friendly companion")
	}
	checkPower(1)
}

func TestIceSoulSealChecksEarthshakerAuraAgainstThreshold(t *testing.T) {
	for _, tc := range []struct {
		name string
		load int
	}{
		{"below five", 3},
		{"exactly five", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			caster, defender := e.State.Players[0], e.State.Players[1]
			fireball := readySkill(baseCard(t, "3121001"), 0)
			earthshaker := readySkill(baseCard(t, "3421012"), 0)
			caster.Skills[0], caster.Skills[1] = fireball, earthshaker
			caster.Elements[model.ElementFire], caster.Elements[model.ElementEarth] = 5, 5
			defender.Elements[model.ElementWater] = 1
			counter := NewCardInstance(baseCard(t, "2221112"), 1, e.State.TurnNumber)
			counter.IsSetCounter = true
			defender.Equipment[0] = counter
			ally := placeUnit(baseCard(t, "1421010"), 0, 1, 0, e)
			setElementsGain(ally, map[string]int{model.ElementEarth: tc.load})
			placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)

			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
				"instance_id": fireball.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
				"boost_ids": []any{earthshaker.InstanceID},
			}}); err != nil {
				t.Fatal(err)
			}
			pending := e.GetStateForPlayer(1)["pending_spell"].(map[string]any)
			boost := pending["boost_skills"].([]map[string]any)[0]
			if power := boost["power"]; power != tc.load+1 {
				t.Errorf("boost card power = %v, want %d", power, tc.load+1)
			}
			wantCounter := tc.load+1 < 5
			counterOffered := e.State.PendingAction != nil
			if counterOffered != wantCounter {
				t.Fatalf("counter offered = %v, want %v", counterOffered, wantCounter)
			}
		})
	}
}

func TestFriendlyDeathAttributionSurvivesSacrificeAndDevour(t *testing.T) {
	for _, cause := range []string{DeathCauseSacrifice, DeathCauseDevour} {
		t.Run(cause, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			p.Elements[model.ElementShadow] = 4
			thorn := placeUnit(baseCard(t, "1611102"), 0, 0, 0, e)
			robert := placeUnit(baseCard(t, "1611103"), 0, 0, 1, e)
			executor := placeUnit(baseCard(t, "1611002"), 0, 1, 1, e)
			if cause == DeathCauseDevour {
				child := NewCardInstance(baseCard(t, "1621108"), 0, 1)
				p.Hand = []*CardInstance{child}
				if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
					"instance_id": child.InstanceID, "col": 2, "row": 1, "devour_ids": []any{thorn.InstanceID},
				}}); err != nil {
					t.Fatal(err)
				}
			} else {
				contract := NewCardInstance(baseCard(t, "2611002"), 0, 1)
				p.Hand = []*CardInstance{contract}
				enemy := placeUnit(baseCard(t, "1611102"), 1, 2, 0, e)
				e.State.Players[1].Elements[model.ElementShadow] = 1
				if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{
					"instance_id": contract.InstanceID,
				}}); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, thorn.InstanceID)
				resolvePendingSelection(t, e, 0, enemy.InstanceID)
			}
			if pa := e.State.PendingAction; pa == nil || pa.Type != "blood_thorn_resummon" {
				t.Fatalf("blood thorn resummon after %s: pending=%+v", cause, pa)
			}
			if robert.Statuses[robertBlackPineMarkerStatus] != 2 || executor.Statuses["暗影标记"] != thorn.Card.Life {
				t.Fatal("the same friendly death must reward both observers exactly once")
			}
			before := p.Elements[model.ElementShadow]
			resolvePendingSelection(t, e, 0, thorn.InstanceID)
			resolvePendingSelection(t, e, 0, positionSelectionID(Position{Col: 0, Row: 0}))
			if !sameCardInstance(p.Units[0][0], thorn) || p.Elements[model.ElementShadow] != before-1 {
				t.Fatal("the thorn should resummon to the selected space for exactly one shadow")
			}
			if e.State.PendingAction != nil {
				t.Fatal("the opponent's thorn should not get a friendly-death resummon")
			}
		})
	}
}

func TestDiscountedSpellUseQualifiesForWendyAndWaterMirror(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	p.Elements[model.ElementWater] = 10
	maze := readySkill(baseCard(t, "3211101"), 0)
	p.Skills[0] = maze
	placeUnit(baseCard(t, "1211103"), 0, 1, 0, e)
	placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
	e.addTemporaryModifier(0, TemporaryModifier{
		Type: TempModNextSkillUseCostMinus, TargetInstanceID: maze.InstanceID,
		Element: model.ElementWater, Amount: 1, RemainingUses: 1,
	})
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": maze.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
		"payment": map[string]int{model.ElementWater: 2},
	}}); err != nil {
		t.Fatal(err)
	}
	if len(p.TempModifiers) != 0 || p.Elements[model.ElementWater] != 8 {
		t.Fatal("the committed cast should spend two water and use up the discount")
	}
	if recorded := p.LastLowCostWaterSpell; recorded == nil || recorded.Card.Number != maze.Card.Number {
		t.Fatal("water mirror should remember the discounted Mind Sea Maze")
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "coral_wendy_reset_spell" {
		t.Fatalf("Wendy should offer to reset the spell paid for with two water, pending=%+v", pa)
	}
	resolvePendingSelection(t, e, 0, maze.InstanceID)
	if maze.IsHorizontal || p.Elements[model.ElementWater] != 6 {
		t.Fatal("Wendy should reset the spell and charge two water")
	}
}
