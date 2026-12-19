package game

import (
	"testing"

	"eraofarcane/model"
)

func TestNaturalCommunionRequiresTwoUprightEarthCompanionsBeforePayment(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	item := e.newCardInstance(baseCard(t, "2421105"), 0, 1)
	p.Hand = []*CardInstance{item}
	p.Elements[model.ElementEarth] = 1
	a := placeUnit(baseCard(t, "1421101"), 0, 0, 0, e)
	tapped := placeUnit(baseCard(t, "1421102"), 0, 1, 0, e)
	tapped.IsHorizontal = true
	placeUnit(baseCard(t, "1121102"), 0, 2, 0, e)
	placeUnit(baseCard(t, "1421102"), 1, 0, 0, e)
	play := ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": item.InstanceID}}
	if info := e.cardToInfoForPlayer(p, item); info["unavailable_reason"] == nil {
		t.Fatal("a horizontal earth companion cannot make the item available")
	}
	if err := e.HandleAction(0, play); err == nil || len(p.Hand) != 1 || p.Elements[model.ElementEarth] != 1 || e.State.PendingAction != nil {
		t.Fatalf("failed prerequisite must not spend the item or its cost: %v", err)
	}
	b := placeUnit(baseCard(t, "1421102"), 0, 0, 2, e)
	setElementsGain(a, map[string]int{model.ElementEarth: 1})
	setElementsGain(b, map[string]int{model.ElementAir: 1})
	if err := e.HandleAction(0, play); err != nil {
		t.Fatal(err)
	}
	choice := e.State.PendingAction
	if choice == nil || len(choice.Candidates) != 2 || p.Elements[model.ElementEarth] != 0 || len(p.Hand) != 0 {
		t.Fatalf("only the two upright cards may be selected, choice=%+v", choice)
	}
	distribution := map[string]any{"load_distribution": map[string]any{
		a.InstanceID: map[string]any{model.ElementAir: 1},
		b.InstanceID: map[string]any{model.ElementEarth: 1},
	}}
	b.IsHorizontal = true
	if err := resolvePendingSelectionWithData(e, 0, []string{a.InstanceID, b.InstanceID}, distribution); err == nil || e.State.PendingAction != choice {
		t.Fatal("a stale tap must leave the choice and both loads unchanged")
	}
	b.IsHorizontal = false
	if err := resolvePendingSelectionWithData(e, 0, []string{a.InstanceID, b.InstanceID}, distribution); err != nil {
		t.Fatal(err)
	}
	if e.effectiveElementsGain(a)[model.ElementAir] != 1 || e.effectiveElementsGain(b)[model.ElementEarth] != 1 ||
		a.IsHorizontal || b.IsHorizontal || !tapped.IsHorizontal {
		t.Fatal("redistribution should only change the selected cards' loads")
	}
}
