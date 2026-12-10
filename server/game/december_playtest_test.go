package game

import (
	"eraofarcane/model"
	"testing"
)

func TestSplashScrollCanLandOnAnEmptyCellInRange(t *testing.T) {
	e := setupReportedBugEngine(t)
	ps := e.State.Players[0]
	scroll := NewCardInstance(baseCard(t, "2221009"), 0, e.State.TurnNumber)
	ps.Hand = append(ps.Hand, scroll)
	ps.Elements[model.ElementWater] = 4
	left := placeUnit(baseCard(t, "1421101"), 1, 0, 0, e)
	right := placeUnit(baseCard(t, "1421101"), 1, 2, 0, e)
	left.CurrentLife, right.CurrentLife = 5, 5
	cast := ActionMessage{Action: "use_item", Data: map[string]any{
		"instance_id": scroll.InstanceID, "target_type": "unit", "target_owner": 1, "target_col": 0, "target_row": 1,
	}}
	if err := e.HandleAction(0, cast); err == nil || ps.Elements[model.ElementWater] != 4 {
		t.Fatal("a cross hitting a front-row unit must still land inside spell range")
	}
	cast.Data["target_col"], cast.Data["target_row"] = 1, 0
	if e.State.Players[1].Units[1][0] != nil {
		t.Fatal("fixture must have an empty center")
	}
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingSpell == nil || len(e.pendingSpellAffectedPositions(e.State.PendingSpell)) != 4 {
		t.Fatal("the announced area must retain the empty center and its adjacent cells")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if left.CurrentLife != 4 || right.CurrentLife != 4 || left.Statuses[StatusFreeze] != 1 || right.Statuses[StatusFreeze] != 1 {
		t.Fatal("both sides of the empty center must take the scroll's damage and freeze")
	}
}

func TestDeepSwordComparesCurrentPowerAndResolvesOneDamageBatch(t *testing.T) {
	e := setupReportedBugEngine(t)
	p0, p1 := e.State.Players[0], e.State.Players[1]
	p0.Skills[0] = readySkill(baseCard(t, "3121001"), 0)
	p1.Skills[0] = readySkill(baseCard(t, "3521105"), 1)
	p1.Equipment[0] = NewCardInstance(baseCard(t, "2021009"), 1, e.State.TurnNumber)
	sword := NewCardInstance(baseCard(t, "2211101"), 0, e.State.TurnNumber)
	p0.Deck = []*CardInstance{sword}
	guard := placeUnit(baseCard(t, "1521113"), 1, 0, 0, e)
	other := placeUnit(baseCard(t, "1021001"), 1, 2, 0, e)
	p1.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021002"), 1, e.State.TurnNumber)}

	e.drawCards(0, 1)
	if e.State.PendingAction == nil || e.State.PendingAction.Type != "deep_sword_reveal_damage" {
		t.Fatal("the enemy still leads in current power while their Oath Ring only penalizes attacks")
	}
	resolvePendingSelection(t, e, 0, sword.InstanceID)
	if !p0.RevealedHand[sword.InstanceID] || e.unitStillOnField(guard) || e.unitStillOnField(other) {
		t.Fatal("the sword must reveal itself and settle both lethal hits together")
	}
	if len(p1.Hand) == 0 || len(p1.Deck) != 0 {
		t.Fatal("the guard's deathrattle must recognize the sword as enemy damage")
	}
}
