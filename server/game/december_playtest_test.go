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

func TestCombatViewShowsLiveStatsAndPendingAttack(t *testing.T) {
	e := setupReportedBugEngine(t)
	p0 := e.State.Players[0]
	skill := readySkill(baseCard(t, "3421003"), 0)
	skill.Statuses[StatusMastery] = 3
	skill.Statuses[StatusWeaken] = 1
	p0.Skills[0] = skill
	p0.Elements[model.ElementEarth] = 10
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModGameSkillAttackBonus, Amount: 2, TargetInstanceID: skill.InstanceID})
	unit := placeUnit(baseCard(t, "1121007"), 1, 0, 0, e)
	unit.TurnAttackBonus = 2
	unit.CurrentLife = 8

	info := e.cardToInfo(skill)
	if info["base_attack"] != 1 || info["current_attack"] != 5 || info["base_power"] != 4 || info["power"] != 5 {
		t.Fatalf("view should report printed values and effective mastery, weaken and attack bonuses: %v", info)
	}
	if unitInfo := e.cardToInfo(unit); unitInfo["current_attack"] != effectiveCurrentAttack(unit) || unitInfo["base_attack"] != unit.Card.Attack {
		t.Fatalf("unit view should report the temporary attack change: %v", unitInfo)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": skill.InstanceID, "target_type": "unit", "target_col": float64(0), "target_row": float64(0),
	}}); err != nil {
		t.Fatal(err)
	}
	pending, ok := e.pendingSpellInfo().(map[string]any)
	if !ok || pending["power"] != 5 || pending["attack"] != 5 {
		t.Fatalf("pending view should report the declared spell's power and attack: %v", pending)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if unit.CurrentLife != 3 {
		t.Fatalf("spell hit should use the displayed attack, target life=%d", unit.CurrentLife)
	}
}
