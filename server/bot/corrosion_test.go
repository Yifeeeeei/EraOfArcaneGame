package bot

import (
	"testing"

	"eraofarcane/game"
)

func corrosionScenario(t *testing.T) (*game.Engine, *Policy) {
	t.Helper()
	e, policies := profileFixture(t, CorrosionProfileID, ProfileID, 443)
	e.State.Phase, e.State.CurrentTurn, e.State.TurnNumber, e.State.IsFirstTurn = game.PhaseMain, 0, 4, false
	for _, ps := range e.State.Players {
		ps.Hand, ps.SkillPool = nil, nil
		clear(ps.Elements)
	}
	return e, policies[0]
}

func TestCorrosionCommunionLeavesBothUprightThenTapsDeerBeforeMedium(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	p.commitOffense()
	deer := put(t, e, corDeer, 0, 0, 2)
	donor := put(t, e, corParasite, 0, 2, 2)
	put(t, e, corEcho, 0, 0, 0)
	owner.Hand = []*game.CardInstance{dawnTestCard(corCommunion, 0)}
	playDawnDecision(t, e, p, 0, "consume")
	if deer.IsHorizontal || donor.IsHorizontal {
		t.Fatal("spent a communion partner to pay for the item")
	}
	playDawnDecision(t, e, p, 0, "use_item")
	playDawnDecision(t, e, p, 0, "resolve_action")
	if deer.ElementsGainSet["地"] != 3 || deer.ElementsGainSet["暗"] != 1 || sum(donor.ElementsGainSet) != 0 {
		t.Fatalf("unexpected redistribution: deer=%v donor=%v", deer.ElementsGainSet, donor.ElementsGainSet)
	}
	playDawnDecision(t, e, p, 0, "consume")
	if !deer.IsHorizontal {
		t.Fatal("deer must be consumed before the spell even with floating earth")
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
	if e.State.Phase == game.PhaseDefenseWindow {
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
	if deer.IsHorizontal || deer.UsedThisTurn == 0 {
		t.Fatal("the medium spell should have refreshed the loaded deer")
	}
}

func TestCorrosionDoesNotBreakItsOwnCommunionPrerequisite(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Hero.IsHorizontal = true
	put(t, e, corDeer, 0, 0, 2)
	put(t, e, corParasite, 0, 2, 2)
	owner.Hand = []*game.CardInstance{dawnTestCard(corCommunion, 0)}
	if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
		t.Fatalf("neither partner can pay: %+v", d)
	}
}

func TestCorrosionRefreshFundsExpensiveSkill(t *testing.T) {
	for _, source := range []string{corReset, corGem} {
		t.Run(source, func(t *testing.T) {
			e, p := corrosionScenario(t)
			owner := e.State.Players[0]
			owner.Hero.IsHorizontal = true
			p.commitOffense()
			owner.SkillPool = []*game.CardInstance{dawnTestCard(corAge, 0)}
			small := put(t, e, corParasite, 0, 0, 0)
			large := put(t, e, corDeer, 0, 2, 2)
			large.ElementsGainSet = map[string]int{"地": 3, "暗": 1}
			large.IsHorizontal, small.IsHorizontal = true, true
			if source == corReset {
				owner.Elements["地"] = 2
				put(t, e, corReset, 0, 0, 0)
				playDawnDecision(t, e, p, 0, "cast_spell")
			} else {
				gem := dawnTestCard(corGem, 0)
				gem.Statuses["秋枫宝钻标记物"] = 2
				owner.Equipment[0] = gem
				playDawnDecision(t, e, p, 0, "use_ability")
			}
			playDawnDecision(t, e, p, 0, "resolve_action")
			if large.IsHorizontal || !small.IsHorizontal {
				t.Fatal("did not reset the partner that can fund the skill")
			}
			playDawnDecision(t, e, p, 0, "consume")
			playDawnDecision(t, e, p, 0, "learn_skill")
		})
	}
}

func TestCorrosionPreservesHeroAndReplenishesShadow(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Elements["地"] = 3
	root := put(t, e, corRoot, 0, 0, 0)
	root.ElementsGainBonus = map[string]int{"地": 1}
	owner.Hand = []*game.CardInstance{dawnTestCard(corTreant, 0)}
	playDawnDecision(t, e, p, 0, "summon")
	playDawnDecision(t, e, p, 0, "resolve_action")
	if root.ElementsGainBonus["地"] != 0 || owner.Hero.ElementsGainSet != nil {
		t.Fatal("dragon-blood treant should prefer a renewable root")
	}
}

func TestCorrosionGrowthBeforeGem(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Hero.IsHorizontal = true
	owner.Elements["地"] = 1
	owner.Hand = []*game.CardInstance{dawnTestCard(corGuard, 0)}
	deer := put(t, e, corDeer, 0, 0, 2)
	deer.IsHorizontal = true
	gem := dawnTestCard(corGem, 0)
	gem.Statuses["秋枫宝钻标记物"] = 2
	owner.Equipment[0] = gem
	gem.IsHorizontal = true
	put(t, e, corGrowth, 0, 0, 0)
	playDawnDecision(t, e, p, 0, "cast_spell")
	playDawnDecision(t, e, p, 0, "resolve_action")
	playDawnDecision(t, e, p, 0, "use_ability")
	playDawnDecision(t, e, p, 0, "resolve_action")
	playDawnDecision(t, e, p, 0, "consume")
	if owner.Elements["地"] != 3 {
		t.Fatalf("growth should provide the third earth, got %v", owner.Elements)
	}
	playDawnDecision(t, e, p, 0, "summon")
}

func TestCorrosionEchoTakesBothHits(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Elements["地"] = 1
	e.State.Players[1].Hero.CurrentLife = 2
	root := put(t, e, corRoot, 0, 0, 0)
	root.ElementsGainBonus = map[string]int{"地": 1}
	known := put(t, e, corEcho, 0, 0, 0)
	known.IsHorizontal = true
	playDawnDecision(t, e, p, 0, "consume")
	playDawnDecision(t, e, p, 0, "use_ability")
	playDawnDecision(t, e, p, 0, "resolve_action")
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["extra_target_col"] == nil || d.Action.Data["extra_target_row"] == nil {
		t.Fatal("natural echo did not use its second target")
	}
	if e.State.Phase == game.PhaseDefenseWindow {
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
	if e.State.Phase != game.PhaseGameOver {
		t.Fatal("expected a two-hit finish")
	}
}

func TestCorrosionRedistributionRespectsFixedElements(t *testing.T) {
	p, _ := NewForProfile(CorrosionProfileID)
	var s state
	s.You.Units[0][0] = &card{ID: "a", Number: corDeer, Type: "伙伴", Category: "地", Gain: map[string]int{"地": 2}}
	s.You.Units[2][2] = &card{ID: "b", Number: corParasite, Type: "伙伴", Category: "地", Gain: map[string]int{"地": 1, "暗": 1}}
	s.Pending = &pending{Type: "natural_communion_distribute", Min: 2, Max: 2, Candidates: []map[string]any{
		{"instance_id": "a", "elements_gain": map[string]any{"地": 2}},
		{"instance_id": "b", "elements_gain": map[string]any{"地": 1, "暗": 1}, "fixed_load": map[string]any{"暗": 1}},
	}}
	d, ok := p.corrosionChoice(s, nil)
	dist := asMap(d.Action.Data["load_distribution"])
	host, donor := elements(dist["a"]), elements(dist["b"])
	if !ok || host["地"] != 3 || host["暗"] != 0 || donor["暗"] != 1 || donor["地"] != 0 {
		t.Fatalf("wrong fixed load distribution %+v", dist)
	}
}

func TestCorrosionSandPaymentUsesRenewableRoot(t *testing.T) {
	e, p := corrosionScenario(t)
	root := put(t, e, corRoot, 0, 0, 0)
	root.ElementsGainBonus = map[string]int{"地": 1}
	put(t, e, corSand, 0, 0, 0)
	if err := e.HandleAction(0, action("end_turn", nil)); err != nil {
		t.Fatal(err)
	}
	if pa := e.State.PendingAction; pa != nil && pa.Type == "blood_sand_array_payment" {
		playDawnDecision(t, e, New(), 1, "resolve_action")
	}
	if err := e.HandleAction(1, action("end_turn", nil)); err != nil {
		t.Fatal(err)
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "blood_sand_array_payment" {
		t.Fatalf("missing sand payment prompt %+v", pa)
	}
	d := playDawnDecision(t, e, p, 0, "resolve_action")
	if got := d.Action.Data["selected"].([]any)[0]; got != root.InstanceID+":地" {
		t.Fatalf("expected to spend the renewable root, got %v", got)
	}
}

func TestCorrosionBuildsBeforeLearningOrPoking(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Elements = map[string]int{"地": 3, "暗": 1}
	put(t, e, corParasite, 0, 0, 2)
	put(t, e, corStrike, 0, 0, 0)
	owner.Hand = []*game.CardInstance{dawnTestCard(corGardener, 0)}
	owner.SkillPool = []*game.CardInstance{dawnTestCard(corSand, 0), dawnTestCard(corAge, 0)}
	playDawnDecision(t, e, p, 0, "summon")
	// Both attacks are payable. The board is still developing and the visible
	// opponent threatens nothing, so neither should displace more income.
	playDawnDecision(t, e, p, 0, "end_turn")
	if len(owner.SkillPool) != 2 {
		t.Fatal("combat skill learned before building")
	}
}

func TestCorrosionSandWaitsForADevelopedBoardAndASecondSpell(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Elements = map[string]int{"地": 9, "暗": 3}
	donor := put(t, e, corParasite, 0, 0, 2)
	put(t, e, corGuard, 0, 2, 0)
	sand := dawnTestCard(corSand, 0)
	owner.SkillPool = []*game.CardInstance{sand}
	// Temporary elements alone must not commit us to paying Blood Sand.
	if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
		t.Fatalf("premature blood sand: %+v", d)
	}
	donor.ElementsGainSet = map[string]int{"地": 7, "暗": 3}
	if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
		t.Fatalf("blood sand as a lone opening skill: %+v", d)
	}
	put(t, e, corStrike, 0, 0, 0).IsHorizontal = true
	d := playDawnDecision(t, e, p, 0, "learn_skill")
	if d.Action.Data["instance_id"] != sand.InstanceID {
		t.Fatal("mature board should deploy Blood Sand")
	}
}

func TestCorrosionPressureContinuesAfterSpending(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	owner.Elements = map[string]int{"地": 10, "暗": 1}
	put(t, e, corStrike, 0, 0, 0)
	owner.Skills[1] = dawnTestCard(corRock, 0)
	owner.Skills[1].IsHorizontal = false
	owner.Hand = []*game.CardInstance{dawnTestCard(corGardener, 0)}
	for i := 0; i < 2; i++ {
		playDawnDecision(t, e, p, 0, "cast_spell")
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCorrosionStalledDevelopmentDoesNotPassForever(t *testing.T) {
	e, p := corrosionScenario(t)
	put(t, e, corStrike, 0, 0, 0)
	for i := 0; i < 3; i++ {
		if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
			t.Fatalf("early chip: %+v", d)
		}
		e.State.TurnNumber++
	}
	playDawnDecision(t, e, p, 0, "consume")
	playDawnDecision(t, e, p, 0, "cast_spell")
}

func TestCorrosionOnlyCountsRealResetWindows(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	deer := put(t, e, corDeer, 0, 0, 2)
	deer.ElementsGainSet = map[string]int{"地": 6, "暗": 1}
	owner.SkillPool = []*game.CardInstance{dawnTestCard(corSand, 0)}
	reset := put(t, e, corReset, 0, 0, 0)
	reset.IsHorizontal = true
	next(t, e, p, 0)
	if p.growth.committed {
		t.Fatal("a horizontal reset spell cannot finance a wave")
	}
	reset.IsHorizontal = false
	next(t, e, p, 0)
	if !p.growth.committed {
		t.Fatal("11 liquid plus a net 5 from Regeneration should be enough")
	}
}

func TestCorrosionDrawsBeforeLookingForFights(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	gardener := put(t, e, corGardener, 0, 0, 2)
	gardener.Statuses["地脉标记"] = 2
	put(t, e, corRoot, 0, 0, 0)
	put(t, e, corStrike, 0, 0, 0)
	merchant := dawnTestCard(corMerchant, 0)
	owner.Hand = []*game.CardInstance{merchant}
	owner.SkillPool = []*game.CardInstance{dawnTestCard(corSand, 0)}
	owner.Elements = map[string]int{"地": 3, "暗": 1}
	playDawnDecision(t, e, p, 0, "use_ability")
	if len(owner.Hand) != 2 {
		t.Fatal("gardener should draw before spending anything")
	}
	d := playDawnDecision(t, e, p, 0, "summon")
	if d.Action.Data["instance_id"] != merchant.InstanceID || len(owner.Hand) != 3 {
		t.Fatalf("expected merchant to draw twice, got %v", d)
	}
}

func TestCorrosionDefensiveSlotDoesNotStartAWave(t *testing.T) {
	e, p := corrosionScenario(t)
	owner := e.State.Players[0]
	for i := 0; i < 3; i++ {
		c := dawnTestCard(corStrike, 1)
		c.IsHorizontal = false
		e.State.Players[1].Skills[i] = c
	}
	owner.SkillPool = []*game.CardInstance{dawnTestCard(corStrike, 0), dawnTestCard(corSand, 0), dawnTestCard(corEcho, 0)}
	owner.Elements = map[string]int{"地": 6, "暗": 1}
	playDawnDecision(t, e, p, 0, "learn_skill")
	if owner.Skills[0].Card.Number != corStrike {
		t.Fatal("did not prepare the defensive slot")
	}
	owner.Skills[0].IsHorizontal = false
	playDawnDecision(t, e, p, 0, "end_turn")
}

func TestCorrosionPreparesForNextRoundWithoutRushing(t *testing.T) {
	e, p := corrosionScenario(t)
	own := e.State.Players[0]
	own.Elements["地"] = 5
	own.SkillPool = []*game.CardInstance{dawnTestCard(corStrike, 0), dawnTestCard(corRock, 0)}
	put(t, e, corParasite, 0, 0, 0)
	flash := put(t, e, "3121109", 1, 0, 0)
	flash.IsHorizontal = true
	d := playDawnDecision(t, e, p, 0, "learn_skill")
	if own.Skills[0].Card.Number != corRock || p.growth.committed {
		t.Fatalf("did not anticipate the incoming refund spell: %+v", d)
	}
	own.Skills[0].IsHorizontal = false
	playDawnDecision(t, e, p, 0, "end_turn")
}

func TestCorrosionDeniesFlameFlashRefund(t *testing.T) {
	e, p := corrosionScenario(t)
	e.State.CurrentTurn = 1
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Elements["地"] = 3
	put(t, e, corRock, 0, 0, 0)
	enemy.Elements["火"] = 2
	flash := put(t, e, "3121109", 1, 0, 0)
	if err := e.HandleAction(1, dawnCast(&card{ID: flash.InstanceID}, game.DecisionTarget{Type: "unit", Position: *own.Hero.Position}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	playDawnDecision(t, e, p, 0, "defend")
	if enemy.Elements["火"] > 0 || own.Hero.CurrentLife != 6 {
		t.Fatal("did not prevent the hit and follow-up funding")
	}
}
