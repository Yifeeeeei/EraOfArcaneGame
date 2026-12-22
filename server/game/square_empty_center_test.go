package game

import (
	"testing"

	"eraofarcane/cards"
)

func emptyCenterDuel(t *testing.T) (*Engine, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	for _, p := range e.State.Players {
		setAllElements(p, 20)
	}
	skill := readySkill(baseCard(t, "3221001"), 0)
	e.State.Players[0].Skills[0] = skill
	placeUnit(baseCard(t, "1121102"), 1, 0, 1, e)
	return e, skill
}

func requirePendingSquare(t *testing.T, e *Engine, origin Position) {
	t.Helper()
	s := e.State.PendingSpell
	if s == nil || s.Target.AreaOrigin == nil || *s.Target.AreaOrigin != origin {
		t.Fatalf("expected pending spell on square %+v, got %+v, prompt %+v", origin, s, e.State.PendingAction)
	}
	for i, view := range []map[string]any{e.GetStateForPlayer(0), e.GetStateForPlayer(1), e.GetStateForSpectator()} {
		cells := view["pending_spell"].(map[string]any)["affected_positions"].([]map[string]int)
		if len(cells) != 4 {
			t.Fatalf("viewer %d: expected four cells, got %v", i, cells)
		}
		for _, cell := range cells {
			if cell["owner_id"] != 1 || !squareContains(origin, Position{Col: cell["col"], Row: cell["row"]}) {
				t.Fatalf("viewer %d: wrong cells %v", i, cells)
			}
		}
	}
}

func TestSquareEmptyFrontCenterDefenseAndDamage(t *testing.T) {
	for _, response := range []string{"no_defend", "defend"} {
		t.Run(response, func(t *testing.T) {
			e, skill := emptyCenterDuel(t)
			left := e.State.Players[1].Units[0][1]
			right := placeUnit(baseCard(t, "1121102"), 1, 1, 1, e)
			front := placeUnit(baseCard(t, "1121102"), 1, 2, 0, e)
			back := placeUnit(baseCard(t, "1121102"), 1, 0, 2, e)
			full := left.CurrentLife
			def := readySkill(baseCard(t, "3121001"), 1)
			e.State.Players[1].Skills[0] = def
			action := modifierAttack(skill)
			action.Data["target_col"] = 1
			action.Data["area_col"], action.Data["area_row"] = 0, 0
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			requirePendingSquare(t, e, Position{})
			reply := ActionMessage{Action: response}
			want := full - 1
			if response == "defend" {
				reply.Data = map[string]any{"skill_ids": []any{def.InstanceID}}
				want = full
			}
			if err := e.HandleAction(1, reply); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingSpell != nil || left.CurrentLife != want || right.CurrentLife != want || front.CurrentLife != full || back.CurrentLife != full {
				t.Fatalf("inside=%d/%d (want %d), outside=%d/%d (want %d)", left.CurrentLife, right.CurrentLife, want, front.CurrentLife, back.CurrentLife, full)
			}
			if response == "no_defend" {
				for _, event := range e.log {
					if event.Type == "spell_hit" {
						positions := event.Data["affected_positions"].([]map[string]int)
						if len(positions) != 2 || positions[0]["row"] != 1 || positions[1]["row"] != 1 {
							t.Errorf("unexpected affected positions %v", positions)
						}
						return
					}
				}
				t.Error("missing spell_hit")
			}
		})
	}
}

func TestSquareEmptyCenterBindsOnlyOccupiedOrientation(t *testing.T) {
	for _, mode := range []string{"legacy", "virtual", "virtual_boosted"} {
		t.Run(mode, func(t *testing.T) {
			e, skill := emptyCenterDuel(t)
			target := SpellTarget{Type: "unit", Position: Position{Col: 1, Row: 0}}
			var err error
			switch mode {
			case "legacy":
				action := modifierAttack(skill)
				action.Data["target_col"] = 1
				err = e.HandleAction(0, action)
			case "virtual":
				err = e.startVirtualSpellCastNoBoost(0, skill, target, nil)
			case "virtual_boosted":
				err = e.startVirtualSpellCastWithBoosts(0, skill, target, nil, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			requirePendingSquare(t, e, Position{})
		})
	}
}

func TestSquareEmptyCenterSkillsScrollsAndAreaModifier(t *testing.T) {
	e, _ := emptyCenterDuel(t)
	target := SpellTarget{Type: "unit", Position: Position{Col: 1}, AreaOrigin: &Position{}}
	for id, card := range cards.PlayableCardDB {
		spell := readySkill(card, 0)
		if spellArea(spell) != SpellAreaSquare {
			continue
		}
		if err := e.validateSpellTarget(0, spell, target); err != nil {
			t.Errorf("%s %s: %v", id, card.Name, err)
		}
	}
	earth := readySkill(baseCard(t, "3421001"), 0)
	if err := e.validateSpellTarget(0, earth, target); err == nil {
		t.Fatal("single-target earth spell accepted a square")
	}
	placeUnit(baseCard(t, "1411003"), 0, 0, 0, e)
	if err := e.validateSpellTarget(0, earth, target); err != nil {
		t.Fatalf("earth spell modified to square: %v", err)
	}
}

func TestSquareEmptyCenterValidationAndChoices(t *testing.T) {
	e, skill := emptyCenterDuel(t)
	action := modifierAttack(skill)
	action.Data["target_col"] = 1
	for _, origin := range []Position{{Col: 1}, {Row: 1}, {Col: -1}, {Col: 2}, {Row: 2}} {
		action.Data["area_col"], action.Data["area_row"] = origin.Col, origin.Row
		if err := e.HandleAction(0, action); err == nil || e.State.PendingSpell != nil || e.State.PendingAction != nil {
			t.Fatalf("accepted empty, detached or invalid square %+v", origin)
		}
	}
	if err := e.validateSpellTarget(0, readySkill(baseCard(t, "3121001"), 0), SpellTarget{Type: "unit", Position: Position{Col: 1}}); err == nil {
		t.Fatal("single-target spell accepted empty center")
	}
	found := false
	for _, candidate := range e.decisionSpellTargets(e.State.Players[0], skill, 1, nil, false) {
		if candidate.Position == (Position{Col: 1}) {
			if candidate.AreaOrigin == nil || *candidate.AreaOrigin != (Position{}) || len(candidate.Impacts) != 1 {
				t.Fatalf("wrong decision candidate %+v", candidate)
			}
			found = true
		}
	}
	if !found {
		t.Error("no decision candidate for empty center")
	}
	placeUnit(baseCard(t, "1121102"), 1, 2, 0, e)
	action = modifierAttack(skill)
	action.Data["target_col"], action.Data["target_row"] = 1, 1
	if err := e.HandleAction(0, action); err == nil || e.State.PendingAction != nil {
		t.Fatal("out-of-range center behind front row offered an area prompt")
	}
	action.Data["target_row"] = 0
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if pending := e.State.PendingAction; pending == nil || pending.Type != "spell_square_area" || len(pending.Candidates) != 2 {
		t.Fatalf("missing two-area choice: %+v", pending)
	}
	resolvePendingSelection(t, e, 0, "square:0:0")
	requirePendingSquare(t, e, Position{})
}

func TestSquareEmptyCenterCopiedAndSketchTargets(t *testing.T) {
	for _, mode := range []string{"mirror", "sketch"} {
		t.Run(mode, func(t *testing.T) {
			e, skill := emptyCenterDuel(t)
			p := e.State.Players[0]
			e.State.Players[1].Hero = placeUnit(baseCard(t, "4311003"), 1, 2, 1, e)
			if mode == "mirror" {
				e.recordSpellCast(0, skill)
				p.Skills[0] = nil
				scroll := NewCardInstance(baseCard(t, "2221104"), 0, e.State.TurnNumber)
				p.Hand = []*CardInstance{scroll}
				if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": scroll.InstanceID}}); err != nil {
					t.Fatal(err)
				}
			} else if err := e.resolveSketchScrollSkill(0, skill.InstanceID); err != nil {
				t.Fatal(err)
			}
			pending := e.State.PendingAction
			if pending == nil || !candidateContains(pending.Candidates, "square:1:0:0") || candidateContains(pending.Candidates, "square:1:1:0") != (mode == "mirror") {
				t.Fatalf("incorrect area candidates: %+v", pending)
			}
			resolvePendingSelection(t, e, 0, "square:1:0:0")
			requirePendingSquare(t, e, Position{})
		})
	}
}

func TestSquareEmptyCenterRetargetKeepsDeclaredArea(t *testing.T) {
	e, _ := emptyCenterDuel(t)
	caster := e.State.Players[0]
	caster.dreamWaterChallenge = true
	mind := readySkill(baseCard(t, "3211101"), 0)
	caster.Skills[0] = mind
	placeUnit(baseCard(t, "1121102"), 1, 2, 0, e)
	action := modifierAttack(mind)
	action.Data["area"] = string(SpellAreaSquare)
	action.Data["target_col"] = 2
	action.Data["area_col"], action.Data["area_row"] = 1, 0
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	requirePendingSquare(t, e, Position{Col: 1})
	e.promptIllusionScrollRetarget(1, nil, map[string]any{})
	resolvePendingSelection(t, e, 0, "square:1:0:0")
	requirePendingSquare(t, e, Position{})
	if e.State.PendingSpell.Target.Area != SpellAreaSquare {
		t.Fatal("lost declared square after retargeting")
	}
}
