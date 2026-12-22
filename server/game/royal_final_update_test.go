package game

import (
	"eraofarcane/model"
	"testing"
)

func TestVineRootPalacePowerFollowsShieldInEveryPurpose(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	palace := readySkill(baseCard(t, "3421111"), 0)
	ps.Skills[0] = palace
	if canUseSkillForPurpose(palace.Card, skillPurposeAttack) || !canUseSkillForPurpose(palace.Card, skillPurposeDefend) {
		t.Fatal("the palace must be a defense-only spell")
	}
	for _, shield := range []int{0, 1, 3, 0} {
		ps.Shield = shield
		want := 4
		if shield > 0 {
			want = 6
		}
		for _, power := range []int{e.currentSpellPower(palace), e.effectiveSkillPowerForPurpose(0, palace, skillPurposeDefend),
			e.effectiveSkillPowerForPurpose(0, palace, skillPurposeDefenseBoost)} {
			if power != want {
				t.Fatalf("shield=%d: palace power=%d, want %d", shield, power, want)
			}
		}
	}
}

func TestBattleMageYanPaysForOneOfTheFireSpellHitTargets(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	hero := NewCardInstance(baseCard(t, "4111103"), 0, 1)
	ps.Hero, ps.Units[1][2] = hero, hero
	target := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
	target.CurrentLife = 6
	other := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	fire := readySkill(baseCard(t, "3121001"), 0)
	ps.Skills[0] = fire
	ps.Elements[model.ElementFire] = 10
	if err := (Card4111103BattleMageYan{}).OnEnter(e.skillContext(0, hero)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": fire.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	p := e.State.PendingAction
	if p == nil || p.Type != "battle_mage_yan_damage" || !candidateContains(p.Candidates, target.InstanceID) ||
		candidateContains(p.Candidates, other.InstanceID) {
		t.Fatalf("expected a paid follow-up limited to hit targets: %+v", p)
	}
	before, fireBefore := target.CurrentLife, ps.Elements[model.ElementFire]
	resolvePendingSelection(t, e, 0, target.InstanceID)
	if target.CurrentLife != before-1 || ps.Elements[model.ElementFire] != fireBefore-1 ||
		hero.Statuses[battleMageYanCounter] != 2 || hero.UsedThisTurn != 1 {
		t.Fatal("Yan must pay one fire and one marker for one damage")
	}
}

func TestCliffMonkMasteryAndGlassPainterPayment(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	monk := NewCardInstance(baseCard(t, "4411103"), 0, 1)
	e.advanceMastery(monk, 0, 4)
	if e.effectiveElementsGain(monk)[model.ElementEarth] != 5 || effectiveCurrentAttack(monk) != 0 {
		t.Fatal("mastery 4 should grant only one earth load")
	}
	e.advanceMastery(monk, 0, 4)
	if e.effectiveElementsGain(monk)[model.ElementEarth] != 5 || effectiveCurrentAttack(monk) != 2 {
		t.Fatal("mastery 8 should grant two attack without repeating the load reward")
	}

	painter := NewCardInstance(baseCard(t, "4511103"), 0, 1)
	ctx := e.skillContext(0, painter)
	behavior := Card4511103GlassPainterField{}
	ps.Elements = map[string]int{model.ElementFire: 1, model.ElementWater: 1, model.ElementEarth: 1}
	before := len(ps.Hand)
	if err := behavior.OnPerTurn(ctx); err == nil || len(ps.Hand) != before || ps.Elements[model.ElementFire] != 1 {
		t.Fatal("a missing element must reject the activation without paying")
	}
	ps.Elements[model.ElementAir] = 1
	if err := behavior.OnPerTurn(ctx); err != nil {
		t.Fatal(err)
	}
	if len(ps.Hand) != before+1 || ps.Elements[model.ElementArcane] != 4 || totalElementCost(ps.Elements) != 4 {
		t.Fatal("the painter should pay four distinct elements, gain four arcane, and draw")
	}
}

func TestTrakiCollectsBothDiscardChoicesBeforeDiscarding(t *testing.T) {
	e := setupEffectTest(t)
	self, opponent := e.State.Players[0], e.State.Players[1]
	traki := NewCardInstance(baseCard(t, "4311103"), 0, 1)
	self.Elements[model.ElementAir] = 2
	ownHand, enemyHand := len(self.Hand), len(opponent.Hand)
	if err := (Card4311103DancerTraki{}).OnUltimate(e.skillContext(0, traki)); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, "discard")
	resolvePendingSelection(t, e, 0, self.Hand[0].InstanceID, self.Hand[1].InstanceID)
	if len(self.Hand) != ownHand || len(opponent.Hand) != enemyHand ||
		e.State.PendingAction == nil || e.State.PendingAction.PlayerID != 1 {
		t.Fatal("the first player's choice must remain hidden until the second player selects")
	}
	resolvePendingSelection(t, e, 1, opponent.Hand[0].InstanceID, opponent.Hand[1].InstanceID)
	if len(self.Hand) != ownHand-2 || len(opponent.Hand) != enemyHand-2 || self.Elements[model.ElementAir] != 0 {
		t.Fatal("both players should discard the cards they chose")
	}
}

func TestOrinRecordsFirstSkillOfEachSubtypeForTheGame(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	orin := placeUnit(baseCard(t, "4211103"), 0, 1, 2, e)
	ps.Hero = orin
	water := NewCardInstance(baseCard(t, "1221001"), 0, 1)
	second := NewCardInstance(baseCard(t, "1221001"), 0, 1)
	ps.Deck = []*CardInstance{water, second}
	ps.Hand = nil
	firstType := readySkill(baseCard(t, "3421111"), 0)
	e.finishSkillUses(firstType)
	if len(ps.Hand) != 1 || ps.Hand[0] != water || water.Statuses["入场费用水-1"] != 1 || orin.UsedThisTurn != 1 {
		t.Fatal("the first skill of a subtype must draw one card and discount the drawn card")
	}

	newType := readySkill(baseCard(t, "3621105"), 0)
	e.finishSkillUses(newType)
	if len(ps.Hand) != 1 {
		t.Fatal("another first-use subtype cannot trigger a second draw in the same turn")
	}
	orin.UsedThisTurn = 0
	e.finishSkillUses(firstType, newType)
	if len(ps.Hand) != 1 {
		t.Fatal("the already-used subtypes must remain recorded across rounds")
	}
	e.finishSkillUses(readySkill(baseCard(t, "3621101"), 0))
	if len(ps.Hand) != 2 || ps.Hand[1] != second {
		t.Fatal("a fresh subtype must trigger again after the turn ability refreshes")
	}
}

func TestMeiUsesEffectiveLearnCostAndSpendsOnCommittedLearn(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	mei := NewCardInstance(baseCard(t, "4611103"), 0, 1)
	if err := (Card4611103SpiritMediumMei{}).OnGameStart(e.skillContext(0, mei)); err != nil {
		t.Fatal(err)
	}
	first := readySkill(baseCard(t, "3621107"), 0)
	first.Statuses["入场费用暗-1"] = 1
	eligible := readySkill(baseCard(t, "3621108"), 0)
	free := readySkill(baseCard(t, "3621106"), 0)
	ps.SkillPool = []*CardInstance{first, eligible, free}
	if got := totalElementCost(e.effectiveSkillLearnCost(ps, first)); got != 3 {
		t.Fatalf("a skill already reduced below 4 must not qualify, got %d", got)
	}
	learnFirst := ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": first.InstanceID}}
	learnEligible := ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": eligible.InstanceID}}
	ps.Elements = map[string]int{model.ElementShadow: 2}
	if err := e.HandleAction(0, learnEligible); err == nil || ps.TempModifiers[0].RemainingUses != 2 {
		t.Fatal("a failed learn must not spend a charge")
	}
	ps.Elements[model.ElementShadow] = 8
	if err := e.HandleAction(0, learnFirst); err != nil {
		t.Fatal(err)
	}
	if ps.Elements[model.ElementShadow] != 5 || ps.TempModifiers[0].RemainingUses != 2 {
		t.Fatal("learning a skill at 3 must preserve the charges")
	}
	if err := e.HandleAction(0, learnEligible); err != nil {
		t.Fatal(err)
	}
	if ps.Elements[model.ElementShadow] != 2 || ps.TempModifiers[0].RemainingUses != 1 {
		t.Fatal("a discounted learn must pay the computed cost and spend one charge")
	}
	if !e.learnSkillFromPoolWithoutCost(0, free.InstanceID, "") || ps.TempModifiers[0].RemainingUses != 1 {
		t.Fatal("a free learn must not spend a charge")
	}
}
