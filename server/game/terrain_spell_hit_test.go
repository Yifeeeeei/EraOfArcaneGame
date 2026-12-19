package game

import (
	"testing"

	"eraofarcane/model"
)

func placeSpellTerrain(e *Engine, owner int, pos Position, destructible bool) *CardInstance {
	card := e.newCardInstance(&model.Card{
		Number: "test-terrain-grid", Name: "测试地形", Type: model.CardTypeItem, Tag: "地形",
		Attack: -1, Power: -1, Life: -1,
	}, owner, 0)
	if destructible {
		card.Statuses[StatusDestructible] = 1
	}
	card.Position = &pos
	e.State.Players[owner].Terrain[pos.Col][pos.Row] = card
	return card
}

func TestDestructibleTerrainHitIsNotUnitDamage(t *testing.T) {
	e, skill := displaySpellDuel(t, "3121109") // 烈焰闪 gains three fire on a hit.
	p, q := e.State.Players[0], e.State.Players[1]
	q.Shield = 2
	terrain := placeSpellTerrain(e, 1, Position{}, true)
	if q.GetFrontRow() != 1 {
		t.Fatal("terrain changed front row")
	}
	for _, view := range []map[string]any{e.GetStateForPlayer(0), e.GetStateForSpectator()} {
		cell := view["opponent"].(map[string]any)["terrain"].([3][3]any)[0][0].(map[string]any)
		if cell["can_be_destroyed"] != true {
			t.Fatal("missing terrain marker")
		}
	}
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	if q.Terrain[0][0] != terrain || e.State.PendingSpell == nil {
		t.Fatal("terrain must stay in play during defense")
	}
	if pending := e.pendingSpellInfo().(map[string]any); pending["attack"] != 0 || pending["power"] != 5 {
		t.Fatalf("terrain-only preview: %v / %v", pending["attack"], pending["power"])
	}
	observation, err := e.ObserveDecision(1)
	if err != nil {
		t.Fatal(err)
	}
	if impact := observation.Cards[terrain.InstanceID].Incoming; impact == nil || !impact.Destroyed || impact.Damage != 0 {
		t.Fatalf("incorrect incoming terrain impact: %+v", impact)
	}
	before := p.Elements[model.ElementFire]
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if p.Elements[model.ElementFire] != before+3 || p.SpellHitsThisTurn != 1 || p.SpellHitTargetsThisTurn != 0 || p.SpellDamageThisTurn != 0 {
		t.Fatalf("expected one hit, +3 fire, no unit hit or damage: %d -> %d, %d/%d/%d", before, p.Elements[model.ElementFire], p.SpellHitsThisTurn, p.SpellHitTargetsThisTurn, p.SpellDamageThisTurn)
	}
	if q.Shield != 2 {
		t.Fatal("pure terrain hit consumed the player shield")
	}
	if q.Terrain[0][0] != nil || len(q.Graveyard) != 1 || q.Graveyard[0].InstanceID != terrain.InstanceID || q.Graveyard[0].Position != nil {
		t.Fatal("destroyed terrain should leave the board and enter its owner's graveyard once")
	}
	hit := displaySpellEvent(t, e, "spell_hit")
	if hit["damage"] != 0 || len(hit["affected_positions"].([]map[string]int)) != 1 {
		t.Fatal("terrain-only impact must be visible and have zero damage")
	}
	for _, event := range e.log {
		if event.Type == "damage" || event.Type == "spell_miss" || event.Type == "unit_died" {
			t.Fatalf("unexpected event %s", event.Type)
		}
	}
}

func TestTerrainOnlySquareCanBeDefended(t *testing.T) {
	for _, defend := range []bool{true, false} {
		e := setupReportedBugEngine(t)
		p, q := e.State.Players[0], e.State.Players[1]
		setAllElements(p, 20)
		setAllElements(q, 20)
		skill, ward := readySkill(baseCard(t, "3221001"), 0), readySkill(baseCard(t, "3421013"), 1)
		p.Skills[0], q.Skills[0] = skill, ward
		tile := placeSpellTerrain(e, 1, Position{Col: 0, Row: 1}, true)
		fixed := placeSpellTerrain(e, 1, Position{Col: 1, Row: 0}, false)
		outside := placeSpellTerrain(e, 1, Position{Col: 2, Row: 2}, true)
		cast := modifierAttack(skill)
		cast.Data["target_col"], cast.Data["area_col"], cast.Data["area_row"] = 1, 0, 0
		if err := e.HandleAction(0, cast); err != nil {
			t.Fatal(err)
		}
		requirePendingSquare(t, e, Position{})
		act := ActionMessage{Action: "no_defend"}
		if defend {
			act = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{ward.InstanceID}}}
		}
		if err := e.HandleAction(1, act); err != nil {
			t.Fatal(err)
		}
		if (q.Terrain[0][1] == tile) != defend || q.Terrain[1][0] != fixed || q.Terrain[2][2] != outside || e.State.PendingSpell != nil {
			t.Fatalf("incorrect terrain removal on defend=%t", defend)
		}
		if defend && p.SpellHitsThisTurn != 0 || !defend && p.SpellHitsThisTurn != 1 {
			t.Fatalf("defend=%t hits=%d", defend, p.SpellHitsThisTurn)
		}
	}
}

func TestTerrainUnderHiddenUnitDoesNotBypassStealth(t *testing.T) {
	e, single := displaySpellDuel(t, "3121001")
	q := e.State.Players[1]
	unit := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	unit.Statuses[StatusStealth] = 1
	unit.Statuses["引魔"] = 1
	life := unit.CurrentLife
	placeSpellTerrain(e, 1, Position{}, true)
	placeSpellTerrain(e, 1, Position{Row: 1}, true)
	if err := e.validateSpellTargetWithPierce(0, single, SpellTarget{Type: "unit"}, true); err == nil {
		t.Fatal("cannot target terrain through a hidden unit")
	}
	square := readySkill(baseCard(t, "3221001"), 0)
	e.State.Players[0].Skills[1] = square
	cast := modifierAttack(square)
	cast.Data["area_col"], cast.Data["area_row"] = 0, 0
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if unit.CurrentLife != life-1 || q.Terrain[0][0] != nil || q.Terrain[0][1] != nil || len(q.Graveyard) != 2 {
		t.Fatal("the hidden unit and both destructible terrain cards must be hit")
	}
	if got := displaySpellEvent(t, e, "spell_hit")["affected_positions"].([]map[string]int); len(got) != 3 {
		t.Fatalf("expected one impact per occupied cell, got %v", got)
	}
}

func TestDestructibleTerrainLegalRangeAndTargetRestrictions(t *testing.T) {
	e, skill := displaySpellDuel(t, "3121001")
	placeSpellTerrain(e, 1, Position{Row: 2}, true)
	placeSpellTerrain(e, 1, Position{}, false)
	target := SpellTarget{Type: "unit", Position: Position{Row: 2}}
	if e.validateSpellTarget(0, skill, target) == nil || e.validateSpellTargetWithPierce(0, skill, target, true) != nil {
		t.Fatal("empty terrain cell must respect spell range and pierce")
	}
	target.Position = Position{}
	if e.validateSpellTarget(0, skill, target) == nil {
		t.Fatal("unmarked terrain is not a target")
	}
	e.State.Players[1].Terrain[0][0].Statuses[StatusDestructible] = 1
	for _, id := range []string{"3521011", "3221104"} {
		if e.validateSpellTarget(0, readySkill(baseCard(t, id), 0), target) == nil {
			t.Fatalf("unit-only effect %s selected empty terrain", id)
		}
	}
}

func TestFriendlyTerrainHitDoesNotChargeBloodPledge(t *testing.T) {
	e, skill := displaySpellDuel(t, "3621101")
	own := e.State.Players[0]
	placeSpellTerrain(e, 0, Position{}, true)
	cast := modifierAttack(skill)
	cast.Data["target_owner"] = 0
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if own.Terrain[0][0] != nil || len(own.TempModifiers) != 0 ||
		own.SpellHitsThisTurn != 1 || own.SpellDamageThisTurn != 0 || e.State.PendingSpell != nil {
		t.Fatal("a friendly terrain hit counted as unit damage or opened defense")
	}
}

func TestTerrainMarkersDoNotDependOnRulesProse(t *testing.T) {
	for _, tc := range []struct {
		number, tag string
		want        bool
	}{
		{"2401201", "衍生-地形", true},
		{"2011202", "传奇-地形", true},
		{"2221202", "地形", false},
		{"test-plain", "地形-不可摧毁", false},
		{"test-marked", "地形-可摧毁", true},
		{"2421201", "消耗品-卷轴", false},
	} {
		card := &CardInstance{Card: &model.Card{Number: tc.number, Type: model.CardTypeItem, Tag: tc.tag, Description: "可摧毁"}}
		if terrainCanBeDestroyed(card) != tc.want {
			t.Errorf("terrain marker for %s / %s", tc.number, tc.tag)
		}
	}
}

func TestHolyFireSelectsBoardBeforeInspectingSharedCoordinates(t *testing.T) {
	for _, mode := range []string{"enemy", "own", "implicit"} {
		t.Run(mode, func(t *testing.T) {
			e, skill := displaySpellDuel(t, "3521002")
			own := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
			enemy := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			own.Statuses[StatusBurn] = 1
			life := own.CurrentLife
			action := modifierAttack(skill)
			if mode == "enemy" {
				action.Data["target_owner"] = 1
			}
			if mode == "own" {
				action.Data["target_owner"] = 0
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			if mode == "own" {
				if e.State.PendingSpell != nil || own.CurrentLife != life || enemy.CurrentLife != life || own.Statuses[StatusBurn] != 0 {
					t.Fatal("expected a friendly cleanse only")
				}
				return
			}
			if e.State.PendingSpell == nil {
				t.Fatal("missing enemy defense window")
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			if own.CurrentLife != life || own.Statuses[StatusBurn] != 1 || enemy.CurrentLife != life-1 {
				t.Fatal("the unit on the caster’s board affected enemy damage")
			}
		})
	}
}
