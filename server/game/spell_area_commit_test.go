package game

import (
	"testing"

	"eraofarcane/model"
)

func consumeEarthsplitter(t *testing.T, e *Engine, mode string) {
	t.Helper()
	sword := NewCardInstance(baseCard(t, "2411002"), 0, e.State.TurnNumber)
	sword.IsHorizontal = false
	e.State.Players[0].Equipment[0] = sword
	if err := e.HandleAction(0, ActionMessage{Action: "consume", Data: map[string]any{"instance_id": sword.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, mode)
}

func setWindHoleScroll(t *testing.T, e *Engine) *CardInstance {
	t.Helper()
	counter := NewCardInstance(baseCard(t, "2321111"), 1, e.State.TurnNumber)
	counter.IsSetCounter = true
	e.State.Players[1].Equipment[0] = counter
	return counter
}

func TestWindHoleUsesDefendedSpellArea(t *testing.T) {
	for _, tc := range []struct {
		mode string
		area SpellArea
	}{
		{"", SpellAreaSingle},
		{"front", SpellAreaFrontRow},
		{"column", SpellAreaColumn},
	} {
		t.Run(string(tc.area), func(t *testing.T) {
			e, fireball := displaySpellDuel(t, "3121001")
			defender := e.State.Players[1]
			// All three attacks cover one unit. Reflection depends on the area,
			// even when the sword's temporary modifier has already been spent.
			target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
			reflectTo := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
			counter := setWindHoleScroll(t, e)
			defense := readySkill(baseCard(t, "3121009"), 1) // 爆焰一击，7 威
			defender.Skills[0] = defense

			if tc.mode != "" {
				consumeEarthsplitter(t, e, tc.mode)
			}
			if err := e.HandleAction(0, modifierAttack(fireball)); err != nil {
				t.Fatal(err)
			}
			if spell := e.State.PendingSpell; spell == nil || e.spellAreaForTarget(fireball, spell.Target) != tc.area {
				t.Fatalf("expected %s fireball, got %+v", tc.area, spell)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{defense.InstanceID}}}); err != nil {
				t.Fatal(err)
			}
			if !defense.IsHorizontal || target.CurrentLife != target.Card.Life {
				t.Fatal("the defense should block the fireball")
			}
			pending := e.State.PendingAction
			if tc.area != SpellAreaSingle {
				if pending != nil {
					t.Fatalf("unexpected %s after defending a %s fireball", pending.Type, tc.area)
				}
				if defender.Equipment[0] != counter || !counter.IsSetCounter || e.State.PendingSpell != nil || e.State.Phase != PhaseMain {
					t.Fatal("a defended area spell should finish with Wind Hole still set")
				}
				return
			}
			if pending == nil || pending.Type != "counter_trigger" || !candidateContains(pending.Candidates, counter.InstanceID) {
				t.Fatal("a defended single-target fireball must offer Wind Hole")
			}
			resolvePendingSelection(t, e, 1, counter.InstanceID)
			resolvePendingSelection(t, e, 1, reflectTo.InstanceID)
			if reflected := e.State.PendingSpell; reflected == nil || reflected.AttackerID != 1 || reflected.Skill.Card.Number != fireball.Card.Number {
				t.Fatal("Wind Hole should send the original single-target fireball back")
			}
		})
	}
}

func TestWindHoleIgnoresAbsorbedWizardVolleyAfterRangeExpires(t *testing.T) {
	e, fireball := displaySpellDuel(t, "3121001")
	defender := e.State.Players[1]
	counter := setWindHoleScroll(t, e)
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	defender.Shield = 1
	fireball.Statuses[StatusNextFrontRowRange] = 1 // 巫师齐射线列
	if err := e.HandleAction(0, modifierAttack(fireball)); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || e.spellAreaForTarget(fireball, spell.Target) != SpellAreaFrontRow {
		t.Fatal("Wizard Volley should change this fireball to front row")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if defender.Shield != 0 || target.CurrentLife != target.Card.Life || fireball.Statuses[StatusNextFrontRowRange] != 0 {
		t.Fatal("the shield must absorb the hit and the one-shot area must expire")
	}
	if e.State.PendingAction != nil || e.State.PendingSpell != nil || e.State.Phase != PhaseMain || defender.Equipment[0] != counter || !counter.IsSetCounter {
		t.Fatal("Wind Hole must not trigger when the shield absorbs a front-row fireball")
	}
}

func TestEarthsplitterColumnBoostKeepsMainAttackBonus(t *testing.T) {
	e, fireball := displaySpellDuel(t, "3121001")
	p := e.State.Players[0]
	boost := readySkill(baseCard(t, "3121009"), 0)
	p.Skills[1] = boost
	unit := baseCard(t, "1021013")
	front := placeUnit(unit, 1, 0, 0, e)
	back := placeUnit(unit, 1, 0, 2, e)

	consumeEarthsplitter(t, e, "column")
	if err := e.HandleAction(0, modifierAttack(fireball, boost)); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || spell.Target.Area != SpellAreaColumn || spell.TotalPower != 10 {
		t.Fatal("expected a 10-power column fireball")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if e.nextAreaOverride(fireball) != "" || e.temporarySpellDamageBonus(0, fireball) != 0 {
		t.Fatal("Earthsplitter must not carry over to another attack")
	}
	for _, enemy := range []*CardInstance{front, back} {
		if damage := unit.Life - enemy.CurrentLife; damage != 3 {
			t.Errorf("boosted fireball dealt %d damage at %+v, want 1 + 2 from the sword", damage, enemy.Position)
		}
	}
}

func TestEmbersFreeCastKeepsEarthsplitterArea(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		area   SpellArea
		power  int
		damage [3]int // target, other front unit, unit behind the target
	}{
		{"front", SpellAreaFrontRow, 5, [3]int{1, 1, 0}},
		{"column", SpellAreaColumn, 1, [3]int{3, 0, 3}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			p.Skills[0] = readySkill(baseCard(t, "3121105"), 0)
			unit := baseCard(t, "1021013")
			enemies := []*CardInstance{
				placeUnit(unit, 1, 0, 0, e),
				placeUnit(unit, 1, 2, 0, e),
				placeUnit(unit, 1, 0, 2, e),
			}

			consumeEarthsplitter(t, e, tc.mode)
			if p.Elements[model.ElementFire] != 0 {
				t.Fatal("Embers requires zero fire at turn end")
			}
			if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
			if a := e.State.PendingAction; a == nil || a.Type != "embers_free_cast_target" {
				t.Fatalf("expected free Embers target, got %+v", a)
			}
			resolvePendingSelection(t, e, 0, enemies[0].InstanceID)
			spell := e.State.PendingSpell
			if spell == nil || e.State.Phase != PhaseDefenseWindow {
				t.Fatal("expected a defense window for Embers")
			}
			if spell.Target.Area != tc.area || spell.TotalPower != tc.power {
				t.Errorf("pending Embers area %q, power %d, want %q and %d", spell.Target.Area, spell.TotalPower, tc.area, tc.power)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			for i, enemy := range enemies {
				if damage := unit.Life - enemy.CurrentLife; damage != tc.damage[i] {
					t.Errorf("unit at %+v took %d damage, want %d", enemy.Position, damage, tc.damage[i])
				}
			}
		})
	}
}

func TestEarthsplitterAreaOnSketchAndVirtualSpells(t *testing.T) {
	for _, via := range []string{"sketch", "virtual", "virtual_with_boost"} {
		t.Run(via, func(t *testing.T) {
			e, fireball := displaySpellDuel(t, "3121001")
			front := placeUnit(baseCard(t, "1021013"), 1, 0, 0, e)
			other := placeUnit(baseCard(t, "1021013"), 1, 2, 0, e)
			consumeEarthsplitter(t, e, "front")
			target := SpellTarget{Type: "unit", Position: *front.Position}
			var err error
			switch via {
			case "sketch":
				err = e.castSkillFromSketchScroll(0, fireball, target)
			case "virtual":
				err = e.startVirtualSpellCastNoBoost(0, e.cloneVirtualSpell(fireball, 0, e.State.TurnNumber), target, nil)
			case "virtual_with_boost":
				boost := readySkill(baseCard(t, "3121009"), 0)
				err = e.startVirtualSpellCastWithBoosts(0, e.cloneVirtualSpell(fireball, 0, e.State.TurnNumber), target, []*CardInstance{boost}, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			if spell := e.State.PendingSpell; spell == nil || spell.Target.Area != SpellAreaFrontRow || e.nextAreaOverride(fireball) != "" {
				t.Fatal("spell should keep the front row after spending the sword bonus")
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			if front.CurrentLife != front.Card.Life-1 || other.CurrentLife != other.Card.Life-1 {
				t.Fatal("both front-row units should take damage")
			}
		})
	}
}
