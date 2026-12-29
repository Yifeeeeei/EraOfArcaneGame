package game

import (
	"testing"

	"eraofarcane/model"
)

func TestHolyChildSingleChoiceForLifeAndLoad(t *testing.T) {
	for _, tc := range []struct {
		source, choice     string
		manual             bool
		lifeGain, loadGain int
	}{
		{"3521014", "gain_life", false, 2, 1},
		{"2521101", "gain_light_load", false, 1, 2},
		{"3521014", "gain_light_load", true, 1, 2},
	} {
		t.Run(tc.source+"/"+tc.choice, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			e.SetManualTriggerOrder(0, tc.manual)
			p := e.State.Players[0]
			child := NewCardInstance(baseCard(t, "1521102"), 0, 1)
			p.Hand = []*CardInstance{child}
			p.Elements[model.ElementLight] = 4
			if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
				"instance_id": child.InstanceID, "col": float64(0), "row": float64(0),
			}}); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingAction != nil || child.UltimateUsed {
				t.Fatal("the printed life and load must not trigger the ultimate on entry")
			}

			source := NewCardInstance(baseCard(t, tc.source), 0, 1)
			action := ActionMessage{Data: map[string]any{"instance_id": source.InstanceID}}
			if source.Card.IsItem() {
				p.Hand = []*CardInstance{source}
				action.Action = "use_item"
			} else {
				source.IsHorizontal = false
				p.Skills[0] = source
				action.Action = "cast_spell"
				action.Data["target_type"] = "none"
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 0, child.InstanceID)
			if pa := e.State.PendingAction; pa == nil || pa.Type != "holy_child_bonus" {
				t.Fatalf("expected the ultimate choice, got %+v", pa)
			}
			resolvePendingSelection(t, e, 0, tc.choice)
			lifeGain := child.CurrentLife - child.Card.Life
			loadGain := effectiveElementsGain(child)[model.ElementLight] - child.Card.ElementsGain[model.ElementLight]
			if !child.UltimateUsed || lifeGain != tc.lifeGain || loadGain != tc.loadGain {
				t.Fatalf("life gain=%d light load gain=%d ultimate spent=%v", lifeGain, loadGain, child.UltimateUsed)
			}
			if e.State.PendingAction != nil || len(e.State.PendingActionQueue) != 0 || e.State.Phase != PhaseMain {
				t.Fatalf("expected to resume play after one choice, got phase=%s pending=%+v", e.State.Phase, e.State.PendingAction)
			}
		})
	}
}

func TestHolyChildQueuedChoiceBelongsToOneInstance(t *testing.T) {
	e := setupReportedBugEngine(t)
	first := placeUnit(baseCard(t, "1521102"), 0, 0, 0, e)
	second := placeUnit(baseCard(t, "1521102"), 0, 1, 0, e)
	source := readySkill(baseCard(t, "3521014"), 0)
	e.gainLife(first, 1, source)
	e.addElementsGainBonus(first, 0, model.ElementLight, 1, source)
	e.gainLife(second, 1, source)

	resolvePendingSelection(t, e, 0, "gain_life")
	if pa := e.State.PendingAction; pa == nil || pa.Type != "holy_child_bonus" || pa.Candidates[0]["source_instance_id"] != second.InstanceID {
		t.Fatalf("expected only the second child's choice, got %+v", pa)
	}
	resolvePendingSelection(t, e, 0, "gain_light_load")
	if !first.UltimateUsed || !second.UltimateUsed || e.State.PendingAction != nil {
		t.Fatal("each child should resolve its own ultimate once")
	}
}
