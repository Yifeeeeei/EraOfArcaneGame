package game

import (
	"eraofarcane/model"
	"testing"
)

func TestPlantationGardenerMarksOnlyFriendlyLoadGains(t *testing.T) {
	e := setupEffectTest(t)
	gardener := placeUnit(baseCard(t, "1421010"), 0, 0, 0, e)
	ally := placeUnit(baseCard(t, "1021002"), 0, 1, 0, e)
	enemy := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	for _, seat := range []int{0, 1} {
		if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.HandleAction(0, ActionMessage{Action: "consume", Data: map[string]any{"instance_id": ally.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	e.addElementsGainBonus(enemy, 1, model.ElementEarth, 1, enemy)
	if marks := gardener.Statuses["地脉标记"]; marks != 0 {
		t.Fatalf("turn start, consuming for elements and enemy load gains must not add marks, got %d", marks)
	}
	e.addElementsGainBonus(ally, 0, model.ElementEarth, 2, gardener)
	e.addElementsGainBonus(gardener, 0, model.ElementEarth, 1, gardener)
	e.reduceCardElementLoadWithTriggers(0, ally, model.ElementEarth, 1, enemy)
	if marks := gardener.Statuses["地脉标记"]; marks != 2 {
		t.Fatalf("each friendly load gain should add one mark, including a gain on the gardener itself, got %d", marks)
	}
}

func TestBoundBloodSandKeepsTurnStartEffectAndCooldown(t *testing.T) {
	e := setupEffectTest(t)
	owner := e.State.Players[0]
	setAllElements(owner, 20)
	host := placeUnit(baseCard(t, "1421010"), 0, 0, 0, e)
	host.CurrentLife = 6
	target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	target.CurrentLife = 8
	setElementsGain(target, map[string]int{model.ElementEarth: 2})
	array := readySkill(baseCard(t, "3411102"), 0)
	owner.Skills[0] = array
	contract := e.newCardInstance(baseCard(t, "2421104"), 0, e.State.TurnNumber)
	owner.Hand = []*CardInstance{contract}
	e.State.Players[1].Hand = nil

	act := func(seat int, action string, data map[string]any) {
		t.Helper()
		if err := e.HandleAction(seat, ActionMessage{Action: action, Data: data}); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	payBloodSand := func(seat int, paymentID string) {
		t.Helper()
		if p := e.State.PendingAction; p == nil || p.PlayerID != seat || p.Type != "blood_sand_array_payment" {
			t.Fatalf("expected Blood Sand payment for seat %d, pending=%+v", seat, p)
		}
		resolvePendingSelection(t, e, seat, paymentID)
		if e.State.PendingAction != nil || e.State.Phase != PhaseMain {
			t.Fatalf("payment should resume the active player's turn, phase=%s pending=%+v", e.State.Phase, e.State.PendingAction)
		}
	}
	act(0, "use_item", map[string]any{"instance_id": contract.InstanceID})
	resolvePendingSelection(t, e, 0, array.InstanceID)
	resolvePendingSelection(t, e, 0, host.InstanceID)
	if owner.Skills[0] != nil || len(host.BoundSkills) != 1 || host.BoundSkills[0] != array {
		t.Fatal("Blood Sand must retain its instance when the contract binds it")
	}
	act(0, "cast_spell", map[string]any{"instance_id": array.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0})
	act(1, "no_defend", nil)
	if array.Statuses[StatusCooldown] != 1 || !array.IsHorizontal {
		t.Fatal("using bound Blood Sand should apply cooldown 1")
	}
	marks := array.Statuses[bloodSandArrayMarkerStatus]
	power := e.currentSpellPower(array)
	act(0, "end_turn", nil)
	if array.Statuses[StatusCooldown] != 0 || !array.IsHorizontal {
		t.Fatal("the first owner end turn must tick cooldown after the reset step")
	}
	payBloodSand(1, target.InstanceID+":"+model.ElementEarth)
	if e.effectiveElementsGain(target)[model.ElementEarth] != 1 || array.Statuses[bloodSandArrayMarkerStatus] != marks+1 || e.currentSpellPower(array) != power+1 {
		t.Fatal("the bound array must still gain one power from the opponent's load payment")
	}
	act(1, "end_turn", nil)
	payBloodSand(0, host.InstanceID+":")
	if !array.IsHorizontal || host.CurrentLife != 5 || array.Statuses[bloodSandArrayMarkerStatus] != marks+2 {
		t.Fatal("the bound array must also observe its owner's payment and remain horizontal this turn")
	}
	act(0, "end_turn", nil)
	if array.IsHorizontal {
		t.Fatalf("the next owner end turn must reset the skill, phase=%s cooldown=%d", e.State.Phase, array.Statuses[StatusCooldown])
	}
	payBloodSand(1, target.InstanceID+":")
	e.destroyUnit(host, 0)
	if e.cardStillOnField(array) || !containsCardInstance(owner.Exile, array) {
		t.Fatal("Blood Sand must leave play with the contract host")
	}
	act(1, "end_turn", nil)
	if e.State.PendingAction != nil || e.State.Phase != PhaseMain {
		t.Fatalf("the array must stop asking for payment after leaving play: %+v", e.State.PendingAction)
	}
}

func TestBoundBloodSandForEachStartingSeatInTeamMatch(t *testing.T) {
	e := setupTeamMatchTest(t)
	array := readySkill(baseCard(t, "3411102"), 1)
	array.IsHorizontal = true
	array.Statuses[StatusCooldown] = 1
	e.State.Players[1].Hero.BoundSkills = []*CardInstance{array}
	for _, seat := range []int{0, 1} {
		if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
	}
	if array.Statuses[StatusCooldown] != 0 || !array.IsHorizontal {
		t.Fatal("team cleanup must tick its owner's bound skill exactly once after reset")
	}
	for _, seat := range []int{2, 3} {
		p := e.State.PendingAction
		if p == nil || p.PlayerID != seat || p.Type != "blood_sand_array_payment" {
			t.Fatalf("expected each starting seat to pay, seat=%d pending=%+v", seat, p)
		}
		resolvePendingSelection(t, e, seat, e.State.Players[seat].Hero.InstanceID+":")
	}
	if e.State.Phase != PhaseMain || e.State.PendingAction != nil || array.Statuses[bloodSandArrayMarkerStatus] != 2 {
		t.Fatal("both payments should count and allow the team turn to proceed")
	}
}

func TestBoundSkillsRetainActionRestrictionsAndOtherFieldEffects(t *testing.T) {
	t.Run("time cycle restriction and expiration", func(t *testing.T) {
		e := setupEffectTest(t)
		cycle := readySkill(baseCard(t, "3411101"), 0)
		cycle.Statuses[StatusAbilityDuration] = 1
		e.State.Players[0].Hero.BoundSkills = []*CardInstance{cycle}
		if !e.actionRestricted(RuleSummon, e.State.Players[1].Hero) {
			t.Fatal("binding Time Cycle must not stop its field restriction")
		}
		if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
		if cycle.Statuses[StatusAbilityDuration] != 0 || e.actionRestricted(RuleSummon, e.State.Players[1].Hero) {
			t.Fatal("the bound restriction must expire on schedule")
		}
	})

	t.Run("energy potion resets only eligible bound spells", func(t *testing.T) {
		e := setupEffectTest(t)
		ready := readySkill(baseCard(t, "3121001"), 1)
		cooling := readySkill(baseCard(t, "3411102"), 1)
		ready.IsHorizontal, cooling.IsHorizontal = true, true
		cooling.Statuses[StatusCooldown] = 1
		e.State.Players[1].Hero.BoundSkills = []*CardInstance{ready, cooling}
		if err := (Card2221005EnergyPotion{}).OnUseItem(e.skillContext(1, e.newCardInstance(baseCard(t, "2221005"), 1, 1))); err != nil {
			t.Fatal(err)
		}
		e.applyOpponentTurnEndTemporaryModifiers(0)
		if ready.IsHorizontal || !cooling.IsHorizontal || cooling.Statuses[StatusCooldown] != 1 {
			t.Fatal("the potion should reset eligible bound spells and preserve the owner's cooldown rule")
		}
	})

	t.Run("mastery boost includes bound spells", func(t *testing.T) {
		e := setupEffectTest(t)
		ps := e.State.Players[0]
		skill := readySkill(baseCard(t, "3421003"), 0)
		ps.Hero.BoundSkills = []*CardInstance{skill}
		e.advanceAllMasteryToMax(ps)
		if skill.Statuses[StatusMastery] != 3 {
			t.Fatal("a bound spell must receive the field-wide mastery effect")
		}
	})
}
