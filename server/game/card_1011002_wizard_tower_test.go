package game

import (
	"testing"

	"eraofarcane/model"
)

func TestWizardTowerCountsOnlyOwnSlottedSkills(t *testing.T) {
	e := setupEffectTest(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	feast := readySkill(baseCard(t, "3601101"), 0)
	own.Skills[0] = feast
	own.Elements[model.ElementShadow] = 1
	if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": feast.InstanceID, "ability_type": "per_turn",
	}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, own.Hero.InstanceID)
	if own.Skills[0] != nil || len(own.Hero.BoundSkills) != 1 {
		t.Fatal("Blood Feast did not move from its skill slot to the hero")
	}

	// Only the replacement in the freed slot should contribute shadow.
	own.Skills[0] = readySkill(baseCard(t, "3621007"), 0)
	own.Skills[1] = readySkill(baseCard(t, "3021004"), 0)
	ring := NewCardInstance(baseCard(t, "2511102"), 0, 1)
	ring.SlotIndex = 0
	own.Equipment[0] = ring
	e.triggerEffects(TriggerOnEnter, ring, nil, nil)
	if len(ring.BoundSkills) != 1 {
		t.Fatal("Five Rainbow Ring did not bind its skill")
	}
	enemy.Skills[0] = readySkill(baseCard(t, "3121001"), 1)
	enemy.Hero.BoundSkills = []*CardInstance{readySkill(baseCard(t, "3321002"), 1)}
	own.SkillPool = []*CardInstance{readySkill(baseCard(t, "3421011"), 0)}

	tower := NewCardInstance(baseCard(t, "1011002"), 0, 1)
	own.Hand = []*CardInstance{tower}
	own.Elements[model.ElementArcane] = 8
	if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
		"instance_id": tower.InstanceID, "col": 0, "row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{model.ElementShadow: 1, model.ElementArcane: 1}
	for _, elem := range model.AllElements {
		if own.Elements[elem] != want[elem] {
			t.Fatalf("after Tower entered, got %v, want %v", own.Elements, want)
		}
	}
}
