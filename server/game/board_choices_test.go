package game

import (
	"eraofarcane/model"
	"testing"
)

func TestTeleportPreviewCancel(t *testing.T) {
	e := setupEffectTest(t)
	mage := placeUnit(baseCard(t, "1321013"), 0, 0, 0, e)
	activate := ActionMessage{Action: "use_ability", Data: map[string]any{"instance_id": mage.InstanceID, "ability_type": "per_turn"}}
	cancel := ActionMessage{Action: "resolve_action", Data: map[string]any{"cancel_activation": true}}
	if err := e.HandleAction(0, activate); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, cancel); err == nil {
		t.Fatal("opponent cancelled activation")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{mage.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction == nil || len(e.State.PendingAction.Candidates) != 8 {
		t.Fatal("expected eight other cells")
	}
	if err := e.HandleAction(0, cancel); err != nil {
		t.Fatal(err)
	}
	if e.State.Phase != PhaseMain || mage.UsedThisTurn != 0 || e.State.Players[0].Units[0][0] != mage {
		t.Fatal("cancel changed game state")
	}
	if err := e.HandleAction(0, activate); err != nil {
		t.Fatal(err)
	}
}

func TestRainbowRepeatedHits(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	ring := NewCardInstance(baseCard(t, "2511102"), 0, e.State.TurnNumber)
	beam := readySkill(baseCard(t, "3501101"), 0)
	ring.BoundSkills = []*CardInstance{beam}
	p.Equipment[0] = ring
	p.Elements[model.ElementLight] = 6
	ring.Statuses[fiveRainbowMarkerStatus(model.ElementWater)] = 3
	a := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	b := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	a.CurrentLife, b.CurrentLife = 10, 10
	cell := func(col float64) any { return map[string]any{"col": col, "row": 0.0} }
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": beam.InstanceID, "target_type": "unit", "target_col": 0.0, "target_row": 0.0,
		"rainbow_markers": map[string]any{model.ElementWater: 3.0},
		"extra_targets":   []any{cell(0), cell(1), cell(1)},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if a.CurrentLife != 8 || b.CurrentLife != 8 {
		t.Fatalf("expected two hits per target, got life %d, %d", a.CurrentLife, b.CurrentLife)
	}
}
