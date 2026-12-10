package game

import (
	"eraofarcane/model"
	"testing"
)

func TestDreamWaterChallengeChangesLearningAndFirstCast(t *testing.T) {
	e := setupEffectTest(t)
	challenge, human := e.State.Players[0], e.State.Players[1]
	challenge.IsBot, challenge.dreamWaterChallenge = true, true
	mind := readySkill(baseCard(t, "3211101"), challenge.PlayerID)
	humanMind := readySkill(mind.Card, human.PlayerID)
	challenge.SkillPool = []*CardInstance{mind}
	challenge.Elements[model.ElementWater] = 5
	if got := e.effectiveSkillLearnCost(human, humanMind)[model.ElementWater]; got != 6 {
		t.Fatalf("human Mind Sea Maze learn cost = %d, want 6", got)
	}
	if got := e.spellAreaChoices(humanMind); len(got) != 0 {
		t.Fatalf("human Mind Sea Maze must start without selectable shapes: %v", got)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": mind.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	if challenge.Elements[model.ElementWater] != 0 || mind.Card.ElementsCost[model.ElementWater] != 6 {
		t.Fatal("learning should cost five water and preserve the printed cost")
	}
	mind.IsHorizontal = false
	challenge.Elements[model.ElementWater] = 9
	first := placeUnit(baseCard(t, "1421101"), 1, 0, 0, e)
	second := placeUnit(baseCard(t, "1421101"), 1, 2, 0, e)
	first.CurrentLife, second.CurrentLife = 10, 10
	otherSpell := readySkill(baseCard(t, "3221002"), challenge.PlayerID)
	e.triggerSpellObservers(TriggerOnSpellCast, challenge.PlayerID, otherSpell, map[string]any{"purpose": string(skillPurposeAttack)})
	obs, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	shapes := map[SpellArea]bool{}
	for _, target := range obs.Cards[mind.InstanceID].Targets {
		shapes[target.Area] = true
	}
	for _, area := range mindSeaMazeAreas {
		if !shapes[area] {
			t.Errorf("the opening declaration has no %s targeting option", area)
		}
	}
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": mind.InstanceID, "target_type": "unit", "target_col": float64(0), "target_row": float64(0),
		"area": string(SpellAreaFrontRow),
	}}
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	spell := e.State.PendingSpell
	if spell == nil || spell.Target.Area != SpellAreaFrontRow || spell.TotalPower != 6 || challenge.Elements[model.ElementWater] != 6 {
		t.Fatal("the opening attack should use the chosen shape, printed power and normal use cost")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if first.CurrentLife != 9 || second.CurrentLife != 9 || e.State.PendingAction == nil || e.State.PendingAction.Type != "mind_sea_maze_next_area" {
		t.Fatal("the opening attack should hit both units and then open the usual next-range choice")
	}
	resolvePendingSelection(t, e, 0, string(SpellAreaColumn))
	mind.IsHorizontal = false
	cast.Data["area"] = string(SpellAreaFrontRow)
	if err := e.HandleAction(0, cast); err == nil || challenge.Elements[model.ElementWater] != 6 {
		t.Fatal("the opening choice should be spent once and reject out-of-band range selection before payment")
	}
	delete(cast.Data, "area")
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || e.spellAreaForTarget(mind, spell.Target) != SpellAreaColumn || spell.TotalPower != 7 {
		t.Fatal("subsequent attacks should follow the card's normal stored range and power bonus")
	}
}
