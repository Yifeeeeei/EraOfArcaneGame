package game

import (
	"testing"

	"eraofarcane/model"
)

func TestContradictoryKnightResummonsTheGraveyardInstance(t *testing.T) {
	e := setupReportedBugEngine(t)
	knight := placeUnit(baseCard(t, "1521108"), 0, 0, 0, e)
	knight.Statuses[StatusFreeze] = 1
	for life := 3; life >= 0; life-- {
		original, owner := knight, knight.OwnerID
		e.ApplyDamage(DamageRequest{Target: knight, Amount: knight.CurrentLife})
		grave := e.State.Players[owner].Graveyard
		if len(grave) != 1 || grave[0] == original {
			t.Fatal("death should create a clean graveyard instance")
		}
		if life == 0 {
			if e.State.PendingAction != nil || grave[0].Card.Life != 0 {
				t.Fatal("the fourth death must end the cycle at zero maximum life")
			}
			break
		}
		returning := grave[0]
		other := 1 - owner
		resolvePendingSelection(t, e, other, positionSelectionID(Position{}))
		knight = e.State.Players[other].Units[0][0]
		if knight == nil || knight != returning || knight.OwnerID != other || len(e.State.Players[owner].Graveyard) != 0 {
			t.Fatalf("after death the opponent must receive the graveyard card, got %+v", knight)
		}
		if knight.Card.Life != life || knight.CurrentLife != life || knight.Statuses[StatusFreeze] != 0 ||
			!knight.IsHorizontal || original.OwnerID != owner || original.Card.Life != life+1 {
			t.Fatal("return should lower maximum life once and preserve last-known death information")
		}
	}
}

func TestRevivalRequiresPositiveMaximumLife(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	knight := placeUnit(baseCard(t, "1521108"), 0, 0, 0, e)
	lastLife := *knight.Card
	lastLife.Life = 1
	knight.Card, knight.CurrentLife = &lastLife, 1
	e.ApplyDamage(DamageRequest{Target: knight, Amount: 1})
	dead := p.graveyardCard(knight.InstanceID)
	if dead == nil || maxLife(dead) != 0 {
		t.Fatal("the knight should have no maximum life after its last death")
	}
	p.Elements[model.ElementLight] = 8
	scroll := e.newCardInstance(baseCard(t, "2521005"), 0, 1)
	p.Hand = []*CardInstance{scroll}
	tear := e.newCardInstance(baseCard(t, "2211001"), 0, 1)
	p.Equipment[0] = tear
	for _, action := range []ActionMessage{
		{Action: "use_item", Data: map[string]any{"instance_id": scroll.InstanceID}},
		{Action: "use_ability", Data: map[string]any{"instance_id": tear.InstanceID, "ability_type": "ultimate"}},
	} {
		if err := e.HandleAction(0, action); err == nil || e.State.PendingAction != nil {
			t.Fatalf("%s should reject a companion with zero maximum life", action.Action)
		}
	}
	if e.reviveCompanionAtPosition(0, dead.InstanceID, 1, Position{}, dead.Card.ElementsCost, nil) ||
		tear.UltimateUsed || p.Elements[model.ElementLight] != 8 || p.graveyardCard(dead.InstanceID) != dead {
		t.Fatal("failed revival must spend no resources or activation")
	}
}

func TestTwoSweepingWindsDestroyAUnitOnlyOnce(t *testing.T) {
	e := setupReportedBugEngine(t)
	for id, ps := range e.State.Players {
		ps.Skills[0] = readySkill(baseCard(t, "3321105"), id)
		ps.Skills[0].Statuses[StatusAbilityDuration] = 1
	}
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	target.CurrentLife = 2
	e.ApplyDamage(DamageRequest{Target: target, Amount: 1})
	p := e.State.Players[1]
	if len(p.Graveyard) != 1 || p.Units[0][0] != nil {
		t.Fatalf("two reactions to the same damage must produce one death, got %d", len(p.Graveyard))
	}
}

func TestRebirthScrollChecksAndCollectsEntryPayment(t *testing.T) {
	for _, tc := range []string{"no target", "short payment", "full board", "chosen payment"} {
		t.Run(tc, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			scroll := e.newCardInstance(baseCard(t, "2521005"), 0, 1)
			knight := e.newCardInstance(baseCard(t, "1521108"), 0, 1)
			p.Hand = []*CardInstance{scroll}
			p.Elements[model.ElementLight] = 2
			if tc != "no target" {
				e.addToGraveyard(0, knight)
			}
			if tc != "short payment" {
				p.Elements[model.ElementFire], p.Elements[model.ElementWater] = 1, 1
			}
			if tc == "full board" {
				for col := range 3 {
					for row := range 3 {
						placeUnit(baseCard(t, "1021001"), 0, col, row, e)
					}
				}
			}
			err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": scroll.InstanceID}})
			if tc != "chosen payment" {
				if err == nil || len(p.Hand) != 1 || p.Elements[model.ElementLight] != 2 || e.State.PendingAction != nil {
					t.Fatalf("an impossible revival should not spend the item or its cost, err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 0, knight.InstanceID)
			pa := e.State.PendingAction
			if pa == nil || pa.Cost[model.ElementLight] != 1 || pa.Cost[model.ElementArcane] != 1 {
				t.Fatalf("the position choice should show the entry cost, got %+v", pa)
			}
			resolve := func(payment map[string]int) error {
				return e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
					"selected": []any{positionSelectionID(Position{})}, "payment": payment,
				}})
			}
			if err := resolve(map[string]int{model.ElementLight: 1}); err == nil ||
				e.State.PendingAction != pa || p.Elements[model.ElementLight] != 1 || p.Units[0][0] != nil {
				t.Fatal("partial payment must leave the choice open without spending")
			}
			if err := resolve(map[string]int{model.ElementLight: 1, model.ElementWater: 1}); err != nil {
				t.Fatal(err)
			}
			if p.Units[0][0] != knight || p.Elements[model.ElementLight] != 0 || p.Elements[model.ElementWater] != 0 || p.Elements[model.ElementFire] != 1 {
				t.Fatalf("expected the chosen full payment exactly once, got %v", p.Elements)
			}
		})
	}
}

func TestMermaidTearRevivalAppliesRushAndNewEntryTurn(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	tear := e.newCardInstance(baseCard(t, "2211001"), 0, 1)
	p.Equipment[0] = tear
	fallen := placeUnit(baseCard(t, "1021011"), 0, 0, 0, e)
	e.ApplyDamage(DamageRequest{Target: fallen, Amount: 1})
	e.State.TurnNumber++
	if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": tear.InstanceID, "ability_type": "ultimate",
	}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, fallen.InstanceID)
	resolvePendingSelection(t, e, 0, positionSelectionID(Position{}))
	revived := p.Units[0][0]
	if revived == nil || revived.IsHorizontal || revived.EnterTurn != e.State.TurnNumber ||
		revived.CurrentLife != 1 || revived.graveyardFromDeath || revived.Statuses[enteredGraveyardTurnStatus] != 0 {
		t.Fatalf("revival must begin a fresh visit with rush, got %+v", revived)
	}
}

func TestPrayerDiscountEndsOnReplacementButGameRewardsSurvive(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	p.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), 1, 1)}
	placeUnit(baseCard(t, "1221115"), 1, 0, 0, e)
	maze := readySkill(baseCard(t, "3211101"), 1)
	p.Skills[0] = maze
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if len(p.Hand) != 1 || e.effectiveSkillUseCost(p, maze)[model.ElementWater] != 2 {
		t.Fatal("Winterfell Anti-Mage must discount Mind Sea Maze after drawing")
	}
	e.addTemporaryModifier(1, TemporaryModifier{Type: TempModSkillPowerBonus, TargetInstanceID: maze.InstanceID, Amount: 2, RemainingUses: 1})
	e.addTemporaryModifier(1, TemporaryModifier{Type: TempModGameSkillPowerBonus, TargetInstanceID: maze.InstanceID, Amount: 3})
	other := e.newCardInstance(baseCard(t, "3221001"), 1, 1)
	p.SkillPool = []*CardInstance{other}
	p.Elements[model.ElementWater] = 20
	for _, data := range []map[string]any{
		{"instance_id": other.InstanceID, "replace_id": maze.InstanceID},
		{"instance_id": maze.InstanceID},
	} {
		if err := e.HandleAction(1, ActionMessage{Action: "learn_skill", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	relearned := e.findSkill(p, maze.InstanceID)
	if relearned == nil || e.effectiveSkillUseCost(p, relearned)[model.ElementWater] != 3 ||
		e.temporarySpellPowerBonus(1, relearned) != 3 || len(p.TempModifiers) != 1 {
		t.Fatalf("only game-long bonuses should survive replacement, got %+v", p.TempModifiers)
	}
}

func TestWhiteRobeSageTransfersBoundSkillEffectsFromSelectedBoard(t *testing.T) {
	e := setupTeamMatchTest(t)
	p, first, second := e.State.Players[0], e.State.Players[2], e.State.Players[3]
	p.Elements[model.ElementArcane] = 10
	sage := placeUnit(baseCard(t, "1511001"), 0, 0, 0, e)
	untouched := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
	host := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	bound := readySkill(baseCard(t, "3211101"), 3)
	markTransferredBoundSkill(bound)
	host.BoundSkills = []*CardInstance{bound}
	e.addTemporaryModifier(3, TemporaryModifier{Type: TempModNextSkillUseCostMinus,
		TargetInstanceID: bound.InstanceID, Element: model.ElementWater, Amount: 1, RemainingUses: 1})
	if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": sage.InstanceID, "ability_type": "ultimate",
	}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, host.InstanceID)
	resolvePendingSelection(t, e, 0, positionSelectionID(Position{Col: 2, Row: 2}))
	resolvePendingSelection(t, e, 0, host.InstanceID)
	if first.Units[0][0] != untouched || second.Units[0][0] != nil || p.Units[2][2] != host {
		t.Error("control transfer must clear only the original square on the selected board")
	}
	if bound.OwnerID != 0 || e.effectiveSkillUseCost(p, bound)[model.ElementWater] != 2 || len(second.TempModifiers) != 0 {
		t.Error("the bound skill and its unused discount must move with the host")
	}
	e.destroyUnit(host, 0)
	if len(p.TempModifiers) != 0 || !containsCardInstance(p.Exile, bound) {
		t.Fatal("exiling the bound skill must end its discount")
	}
}
