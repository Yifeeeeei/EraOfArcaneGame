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
	if got := hero.Statuses[battleMageYanCounter]; got != 2 {
		t.Fatalf("Yan must enter with two markers, got %d", got)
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
		hero.Statuses[battleMageYanCounter] != 1 || hero.UsedThisTurn != 1 {
		t.Fatal("Yan must pay one fire and one marker for one damage")
	}
}

func TestBattleMageYanOptionalHitsSpendAtMostTwoMarkers(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	hero := placeUnit(baseCard(t, "4111103"), 0, 1, 2, e)
	ps.Hero = hero
	first := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	second := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
	first.CurrentLife, second.CurrentLife = 4, 4
	yan := Card4111103BattleMageYan{}
	ctx := e.skillContext(0, hero)
	if err := yan.OnEnter(ctx); err != nil {
		t.Fatal(err)
	}
	ctx.ExtraData = map[string]any{
		"attacker": 0, "spell_source": readySkill(baseCard(t, "3121004"), 0),
		"affected_units": []*CardInstance{first, second},
	}
	hit := func(wantChoice bool) {
		t.Helper()
		if err := yan.OnSpellHit(ctx); err != nil {
			t.Fatal(err)
		}
		p := e.State.PendingAction
		if (p != nil) != wantChoice || p != nil && (p.Type != "battle_mage_yan_damage" ||
			!candidateContains(p.Candidates, first.InstanceID) || !candidateContains(p.Candidates, second.InstanceID)) {
			t.Fatalf("expected Yan choice=%t, got %+v", wantChoice, p)
		}
	}
	ps.Elements = map[string]int{}
	hit(false)
	ps.Elements[model.ElementFire] = 3
	hit(true)
	resolvePendingSelection(t, e, 0)
	if hero.Statuses[battleMageYanCounter] != 2 || hero.UsedThisTurn != 0 || ps.Elements[model.ElementFire] != 3 {
		t.Fatal("declining must preserve both markers, the turn use and fire")
	}
	hit(true)
	resolvePendingSelection(t, e, 0, second.InstanceID)
	hit(false)
	e.refreshTurnAbilityUses(ps)
	hit(true)
	resolvePendingSelection(t, e, 0, second.InstanceID)
	e.refreshTurnAbilityUses(ps)
	hit(false)
	if hero.Statuses[battleMageYanCounter] != 0 || ps.Elements[model.ElementFire] != 1 ||
		first.CurrentLife != 4 || second.CurrentLife != 2 {
		t.Fatal("only the two paid hits should damage the selected target, with no marker refill")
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

func TestOrinRecordsAllThreeFirstUsesEvenInOneTurn(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	orin := placeUnit(baseCard(t, "4211103"), 0, 1, 2, e)
	ps.Hero = orin
	water := NewCardInstance(baseCard(t, "1221001"), 0, 1)
	second := NewCardInstance(baseCard(t, "1221001"), 0, 1)
	ps.Deck = []*CardInstance{water, second}
	ps.Hand = nil
	e.finishSkillUses(readySkill(baseCard(t, "3221002"), 0)) // 冰锥术 · 创造
	if len(ps.Hand) != 1 || ps.Hand[0] != water || water.Statuses["入场费用水-1"] != 1 || orin.UsedThisTurn != 1 {
		t.Fatal("the first skill of a subtype must draw one card and discount the drawn card")
	}

	e.finishSkillUses(readySkill(baseCard(t, "3421111"), 0)) // 藤须地宫 · 幻变
	e.finishSkillUses(readySkill(baseCard(t, "3621105"), 0)) // 恐吓 · 灵媒
	if len(ps.Hand) != 1 {
		t.Fatal("another first-use subtype cannot trigger a second draw in the same turn")
	}
	// Different cards of those kinds cannot claim a missed draw in later turns.
	for _, number := range []string{"3211102", "3021003", "3221004"} {
		e.refreshTurnAbilityUses(ps)
		e.finishSkillUses(readySkill(baseCard(t, number), 0))
		if len(ps.Hand) != 1 || len(ps.Deck) != 1 || ps.Deck[0] != second || orin.UsedThisTurn != 0 {
			t.Fatalf("skill %s claimed an already spent first use", number)
		}
	}
}

func TestOrinOnlyDrawsForThreeSkillKindsAndDiscountsWater(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	ps.Hero = placeUnit(baseCard(t, "4211103"), 0, 1, 2, e)
	ps.Hand, ps.Deck = nil, nil
	for range 4 {
		ps.Deck = append(ps.Deck, NewCardInstance(baseCard(t, "1021101"), 0, 1)) // 私家教师 · 3无1水
	}
	// 代赎、驱动、聚能、神秘、卷轴及对手的创造技能
	for _, number := range []string{"3621101", "3221006", "3221003", "3021012", "2221104"} {
		e.finishSkillUses(readySkill(baseCard(t, number), 0))
	}
	e.finishSkillUses(readySkill(baseCard(t, "3221002"), 1))
	if len(ps.Hand) != 0 || ps.Hero.UsedThisTurn != 0 {
		t.Fatal("an ineligible use consumed Orin's trigger")
	}
	for i, number := range []string{"3021003", "3211102", "3221002"} {
		top := ps.Deck[0]
		e.finishSkillUses(readySkill(baseCard(t, number), 0))
		if len(ps.Hand) != i+1 || ps.Hand[i] != top || ps.Hero.UsedThisTurn != 1 {
			t.Fatalf("missing draw for skill %s", number)
		}
		cost := e.effectiveCardPlayCost(ps, top)
		if totalElementCost(cost) != 3 || cost[model.ElementWater] != 0 || totalElementCost(e.effectiveCardPlayCost(ps, ps.Deck[0])) != 4 {
			t.Fatalf("only the drawn card's water cost should drop, got %v", cost)
		}
		e.refreshTurnAbilityUses(ps)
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
