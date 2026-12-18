package game

import "testing"

func spellCell(col, row int) SpellTarget {
	return SpellTarget{Type: "unit", Position: Position{Col: col, Row: row}}
}

func TestSpellRangeCellVisibilityAndTaunt(t *testing.T) {
	e := setupReportedBugEngine(t)
	hiddenFront := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	hiddenFront.Statuses[StatusStealth] = 1
	placeUnit(baseCard(t, "1121102"), 1, 0, 1, e)
	back := placeUnit(baseCard(t, "1121102"), 1, 2, 2, e)
	back.Statuses["引魔"] = 1
	single := readySkill(baseCard(t, "3121001"), 0)
	splash := readySkill(baseCard(t, "3221005"), 0)
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			if got := e.isPositionInSpellRangeOn(0, 1, col, row, false); got != (row <= 1 || col == 2) {
				t.Errorf("wrong spell range at (%d,%d): %v", col, row, got)
			}
		}
	}
	for _, skill := range []*CardInstance{single, splash} {
		if err := e.validateSpellTarget(0, skill, spellCell(2, 2)); err != nil {
			t.Errorf("taunt should extend range to its own cell: %v", err)
		}
		if err := e.validateSpellTarget(0, skill, spellCell(1, 2)); err == nil {
			t.Error("taunt extended range to an adjacent cell")
		}
	}
	back.Statuses[StatusStealth] = 1
	if e.isPositionInSpellRangeOn(0, 1, 2, 2, false) || e.validateSpellTarget(0, splash, spellCell(2, 2)) == nil {
		t.Error("hidden taunt extended spell range")
	}
	if err := e.validateSpellTargetWithPierce(0, splash, spellCell(2, 2), true); err != nil {
		t.Errorf("piercing area should be able to land on a hidden cell: %v", err)
	}
	placeUnit(baseCard(t, "1011002"), 0, 0, 0, e)
	for _, target := range []SpellTarget{spellCell(0, 0), spellCell(2, 2)} {
		target.ignoreRange = true
		if e.validateSpellTargetWithPierce(0, single, target, true) == nil {
			t.Error("range grants should not defeat stealth")
		}
	}
	if err := e.validateSpellTarget(0, readySkill(baseCard(t, "3221106"), 0), spellCell(2, 2)); err != nil {
		t.Errorf("explicit stealth exception lost: %v", err)
	}
}

func TestSpellRangeAreaCoverageAndCandidates(t *testing.T) {
	for _, tc := range []struct {
		card           string
		center, hidden Position
		choice         string
		cells          int
	}{
		{"3321011", Position{Col: 1}, Position{Col: 1, Row: 2}, "column:1:1:0", 3},
		{"3221006", Position{Col: 1}, Position{Col: 2, Row: 2}, "all:1:1:0", 9},
		{"3221005", Position{Col: 1}, Position{Col: 1, Row: 1}, "splash:1:1:0", 4},
		{"3221001", Position{}, Position{Col: 1, Row: 1}, "square:1:0:0", 4},
	} {
		t.Run(tc.card, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			skill := readySkill(baseCard(t, tc.card), 0)
			target := spellCell(tc.center.Col, tc.center.Row)
			if e.validateSpellTarget(0, skill, target) == nil {
				t.Error("area without a target was legal")
			}
			hidden := placeUnit(baseCard(t, "1121102"), 1, tc.hidden.Col, tc.hidden.Row, e)
			hidden.Statuses[StatusStealth] = 1
			if err := e.validateSpellTarget(0, skill, spellCell(tc.hidden.Col, tc.hidden.Row)); err != nil {
				t.Errorf("all-hidden board must permit a hidden center: %v", err)
			}
			if err := e.validateSpellTarget(0, skill, target); err != nil {
				t.Fatal(err)
			}
			candidates := e.spellTargetCandidates(0, skill)
			selected := selectedSpellTargetFromCandidates(e, 0, skill, tc.choice, candidates)
			if selected == nil || selected.Position != tc.center || len(e.spellAffectedPositions(1, skill, *selected)) != tc.cells {
				t.Fatalf("wrong area candidate for %s: %+v", tc.choice, selected)
			}
			found := false
			for _, choice := range e.decisionSpellTargets(e.State.Players[0], skill, 1, nil, false) {
				if choice.Position == tc.center && len(choice.Impacts) == 1 && choice.Impacts[0].InstanceID == hidden.InstanceID {
					found = true
				}
			}
			if !found {
				t.Error("missing legal area in AI choices")
			}
		})
	}
}

func TestSpellRangeColumnUsesLandingCellAndHitsWholeColumn(t *testing.T) {
	e := setupReportedBugEngine(t)
	skill := readySkill(baseCard(t, "3321011"), 0)
	e.State.Players[0].Skills[0] = skill
	setAllElements(e.State.Players[0], 20)
	front := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	mid := placeUnit(baseCard(t, "1121102"), 1, 2, 1, e)
	back := placeUnit(baseCard(t, "1121102"), 1, 2, 2, e)
	back.Statuses[StatusStealth] = 1
	life := mid.CurrentLife
	if e.validateSpellTarget(0, skill, spellCell(2, 1)) == nil || e.validateSpellTarget(0, skill, spellCell(1, 0)) == nil {
		t.Error("accepted out-of-range center or empty column")
	}
	if err := e.validateSpellTargetWithPierce(0, skill, spellCell(2, 1), true); err != nil {
		t.Fatalf("pierce should allow a deep center: %v", err)
	}
	action := modifierAttack(skill)
	action.Data["target_col"] = 2
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if front.CurrentLife != life || mid.CurrentLife != life-2 || back.CurrentLife != life-2 {
		t.Errorf("wrong column damage: front %d, middle %d, back %d", front.CurrentLife, mid.CurrentLife, back.CurrentLife)
	}
}

func TestSpellRangeImmediateScrollUsesEmptyColumnCenter(t *testing.T) {
	e := setupReportedBugEngine(t)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	placeUnit(baseCard(t, "1121102"), 1, 2, 2, e)
	scroll := NewCardInstance(baseCard(t, "2121112"), 0, 1)
	e.State.Players[0].Hand = []*CardInstance{scroll}
	e.promptCursedFireImmediateScrollUse(0, readySkill(baseCard(t, "3121110"), 0), scroll)
	if pending := e.State.PendingAction; pending == nil || !candidateContains(pending.Candidates, "column:1:2:0") {
		t.Fatalf("cursed fire scroll did not offer an empty front landing: %+v", pending)
	}
	resolvePendingSelection(t, e, 0, "column:1:2:0")
	if spell := e.State.PendingSpell; spell == nil || spell.Target.Position != (Position{Col: 2}) || spell.Skill != scroll {
		t.Fatalf("unexpected immediate scroll: %+v", spell)
	}
}

func TestSpellRangeFrontRowSkipsOnlyHiddenRows(t *testing.T) {
	e := setupReportedBugEngine(t)
	skill := readySkill(baseCard(t, "3121004"), 0)
	e.State.Players[0].Skills[0] = skill
	setAllElements(e.State.Players[0], 20)
	first := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	first.Statuses[StatusStealth] = 1
	if e.validateSpellTarget(0, skill, spellCell(0, 0)) == nil {
		t.Error("hidden-only board has no front row")
	}
	visible := placeUnit(baseCard(t, "1121102"), 1, 0, 1, e)
	hidden := placeUnit(baseCard(t, "1121102"), 1, 2, 1, e)
	hidden.Statuses[StatusStealth] = 1
	life := visible.CurrentLife
	for col := 0; col < 3; col++ {
		if err := e.validateSpellTarget(0, skill, spellCell(col, 1)); err != nil {
			t.Errorf("front row cell %d: %v", col, err)
		}
	}
	if e.validateSpellTargetWithPierce(0, skill, spellCell(0, 0), true) == nil {
		t.Error("hidden-only first row is ahead of the actual front")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": skill.InstanceID, "target_type": "none"}}); err != nil {
		t.Fatal(err)
	}
	if pending := e.State.PendingSpell; pending == nil || pending.Target.Position != (Position{Col: 1, Row: 1}) {
		t.Fatalf("missing automatic front-row selection: %+v", pending)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if first.CurrentLife != life || visible.CurrentLife != life-1 || hidden.CurrentLife != life-1 {
		t.Errorf("wrong front-row damage: first %d, visible %d, hidden %d", first.CurrentLife, visible.CurrentLife, hidden.CurrentLife)
	}
}

func TestSpellRangeSkySenseCountsHiddenUnitsBeforeTheFront(t *testing.T) {
	e := setupReportedBugEngine(t)
	sense := readySkill(baseCard(t, "3321012"), 0)
	sense.Statuses[StatusAbilityDuration] = 1
	e.State.Players[0].Skills[0] = sense
	splash := readySkill(baseCard(t, "3221005"), 0)
	target := spellCell(1, 0)
	visible := placeUnit(baseCard(t, "1121102"), 1, 1, 1, e)
	if got := e.effectiveSpellPower(0, splash, nil, target); got != splash.Card.Power {
		t.Fatalf("an empty center ahead of the front row is not a unit: %d", got)
	}
	hidden := placeUnit(baseCard(t, "1121102"), 1, 1, 0, e)
	hidden.Statuses[StatusStealth] = 1
	if got := e.effectiveSpellPower(0, splash, nil, target); got != splash.Card.Power+2 {
		t.Fatalf("the hidden unit ahead of the actual front is a non-front unit: %d", got)
	}
	visible.Statuses[StatusStealth] = 1
	if got := e.effectiveSpellPower(0, splash, nil, target); got != splash.Card.Power+2 {
		t.Fatalf("with no front, the area still includes non-front units: %d", got)
	}
}

func TestSpellRangeIndependentExtraTargets(t *testing.T) {
	e := setupReportedBugEngine(t)
	main := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	hidden := placeUnit(baseCard(t, "1121102"), 1, 1, 0, e)
	hidden.Statuses[StatusStealth] = 1
	placeUnit(baseCard(t, "1121102"), 1, 0, 2, e)
	beam := readySkill(baseCard(t, "3501101"), 0)
	extra := func(col, row int, pierce bool) error {
		action := ActionMessage{Data: map[string]any{"extra_targets": []any{map[string]any{"col": col, "row": row}}}}
		_, err := e.fiveRainbowBeamExtraTargetsFromAction(0, beam, spellCell(0, 0), action, 1, pierce)
		return err
	}
	if extra(1, 0, true) == nil || extra(2, 0, true) == nil || extra(0, 2, false) == nil || extra(0, 2, true) != nil {
		t.Fatal("each extra target requires a visible legal unit in range")
	}
	area := readySkill(baseCard(t, "3221005"), 0)
	if err := e.validateSpellExtraTargetForSkill(0, area, SpellTarget{Type: "unit", Position: *main.Position}, spellCell(1, 0), true); err == nil {
		t.Fatal("an independent selection inherited the main area attack's stealth rules")
	}
}

func TestSpellRangeDestructibleTerrainCandidates(t *testing.T) {
	e := setupReportedBugEngine(t)
	tile := placeSpellTerrain(e, 1, Position{Col: 1, Row: 1}, true)
	for _, tc := range []struct{ card, id string }{
		{"3121001", "terrain:1:1:1"},
		{"3221005", "splash:1:1:0"},
		{"3321011", "column:1:1:0"},
		{"3221006", "all:1:0:0"},
		{"3221001", "square:1:0:0"},
	} {
		skill := readySkill(baseCard(t, tc.card), 0)
		candidates := e.spellTargetCandidates(0, skill)
		if target := selectedSpellTargetFromCandidates(e, 0, skill, tc.id, candidates); target == nil || len(e.spellAffectedUnits(1, skill, *target)) != 0 {
			t.Errorf("expected terrain-only choice for %s", tc.id)
		}
		decisions := e.decisionSpellTargets(e.State.Players[0], skill, 1, nil, true)
		if len(decisions) == 0 {
			t.Errorf("%s has no terrain candidates", tc.card)
		}
		for _, d := range decisions {
			if d.Damage != 0 || len(d.Impacts) != 1 || !d.Impacts[0].Destroyed || d.Impacts[0].InstanceID != tile.InstanceID || d.Impacts[0].Damage != 0 || len(d.StrongerImpacts) != 1 || d.StrongerImpacts[0] != d.Impacts[0] {
				t.Errorf("%s expected a terrain destruction with no damage: %+v", tc.card, d)
			}
		}
	}
	for _, id := range []string{"3521001", "3221104", "3121004"} {
		if got := e.spellTargetCandidates(0, readySkill(baseCard(t, id), 0)); len(got) != 0 {
			t.Errorf("%s targeted terrain without a unit or a front row: %v", id, got)
		}
	}
	beam := readySkill(baseCard(t, "3501101"), 0)
	player := e.State.Players[0]
	player.TempModifiers = append(player.TempModifiers, TemporaryModifier{Type: TempModNextSpellExtraTarget, RemainingUses: 1, AllowSameTarget: true})
	terrain := spellCell(1, 1)
	if err := e.validateSpellExtraTargetForSkill(0, beam, terrain, terrain, true); err == nil {
		t.Error("repeat-target permission bypassed the extra unit requirement")
	}
	action := ActionMessage{Data: map[string]any{"extra_targets": []any{map[string]any{"col": 1, "row": 1}}}}
	if _, err := e.fiveRainbowBeamExtraTargetsFromAction(0, beam, terrain, action, 1, true); err == nil {
		t.Error("five rainbow beam treated empty terrain as an additional unit")
	}
}

func TestSpellRangeHeroShortcutUsesOwnBoardUnit(t *testing.T) {
	e, heal := displaySpellDuel(t, "3521001")
	own, enemy := e.State.Players[0].Hero, e.State.Players[1].Hero
	own.CurrentLife = 3
	enemy.Statuses[StatusStealth] = 1
	action := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": heal.InstanceID, "target_type": "hero", "target_owner": 1}}
	if err := e.HandleAction(0, action); err == nil || heal.IsHorizontal {
		t.Fatal("a hostile hero was selectable through the friendly shortcut")
	}
	target := SpellTarget{Type: "hero"}
	own.Statuses[StatusStealth] = 1
	for _, id := range []string{"3121001", "3221104", "3521011"} {
		if err := e.validateSpellTarget(0, readySkill(baseCard(t, id), 0), target); err == nil {
			t.Errorf("%s bypassed unit restrictions through hero shortcut", id)
		}
	}
	own.Statuses[StatusStealth] = 0
	e.State.Players[0].Units[1][1] = nil
	if err := e.validateSpellTarget(0, heal, target); err == nil {
		t.Error("missing hero accepted")
	}
	e.State.Players[0].Units[1][1] = own
	delete(action.Data, "target_owner")
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	used := displaySpellEvent(t, e, "spell_cast")["target"].(SpellTarget)
	if used.Type != "unit" || used.OwnerID == nil || *used.OwnerID != 0 || used.Position != *own.Position || own.CurrentLife != 5 {
		t.Fatalf("hero shortcut must resolve on the actual friendly unit, got %+v life=%d", used, own.CurrentLife)
	}
}

func TestSpellRangeImplicitOwnerIsFixedBeforeResolution(t *testing.T) {
	for _, tc := range []struct {
		name            string
		enemy, explicit bool
		expected        int
	}{
		{"friendly only", false, false, 0},
		{"same coordinates", true, false, 1},
		{"explicit friendly", true, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, skill := displaySpellDuel(t, "3221104")
			own := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
			var enemy *CardInstance
			if tc.enemy {
				enemy = placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			}
			action := modifierAttack(skill)
			if tc.explicit {
				action.Data["target_owner"] = 0
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			used := displaySpellEvent(t, e, "spell_cast")["target"].(SpellTarget)
			if used.OwnerID == nil || *used.OwnerID != tc.expected {
				t.Fatalf("spell cast did not bind to board %d: %+v", tc.expected, used)
			}
			if (own.Statuses[StatusStealth] > 0) != (tc.expected == 0) || (enemy != nil && enemy.Statuses[StatusStealth] > 0) != (tc.expected == 1) {
				t.Error("spell resolved on a different board")
			}
		})
	}
}
