package game

import (
	"testing"

	"eraofarcane/model"
)

func TestBloodDemonBlastRejectsHorizontalOfferingBeforePayment(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	skill := readySkill(baseCard(t, "3621010"), 0)
	p.Skills[0] = skill
	p.Elements[model.ElementShadow] = 2
	spent := placeUnit(baseCard(t, "1621016"), 0, 0, 0, e)
	spent.IsHorizontal = true
	placeUnit(baseCard(t, "1621016"), 0, 0, 1, e)
	placeUnit(baseCard(t, "1421101"), 0, 1, 0, e)
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": skill.InstanceID, "target_type": "none"}}
	if e.cardToInfoForPlayer(p, skill)["can_attack"] != false {
		t.Fatal("cast action should be unavailable until a legal sacrifice is ready")
	}
	if err := e.HandleAction(0, cast); err == nil || p.Elements[model.ElementShadow] != 2 || skill.IsHorizontal ||
		skill.Statuses[StatusCooldown] != 0 || e.State.PendingAction != nil {
		t.Fatalf("an illegal cast must not pay, tap or cool down: %v", err)
	}
	offering := placeUnit(baseCard(t, "1621016"), 0, 2, 0, e)
	offering.CurrentLife = 1
	if e.cardToInfoForPlayer(p, skill)["can_attack"] != true {
		t.Fatal("a fresh upright offering must unlock the action")
	}
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	choice := e.State.PendingAction
	if choice == nil || len(choice.Candidates) != 1 || choice.Candidates[0]["instance_id"] != offering.InstanceID {
		t.Fatalf("only the upright front-row shadow companion is eligible: %+v", choice)
	}
	offering.IsHorizontal = true
	if err := resolvePendingSelectionWithData(e, 0, []string{offering.InstanceID}, nil); err == nil ||
		e.State.PendingAction != choice || p.Units[2][0] != offering {
		t.Fatal("stale selection should not pay the sacrifice")
	}
	offering.IsHorizontal = false
	resolvePendingSelection(t, e, 0, offering.InstanceID)
	target := e.State.Players[1].Hero
	before := target.CurrentLife
	resolvePendingSelection(t, e, 0, target.InstanceID)
	if before-target.CurrentLife != 1 || p.Elements[model.ElementShadow] != 0 || p.Units[2][0] != nil || p.Units[0][0] != spent {
		t.Fatal("the spell must charge once, sacrifice the selected companion and use its remaining life")
	}
}
