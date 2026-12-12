package game

import (
	"testing"

	"eraofarcane/model"
)

func TestQueenFreeDragonPaysDevourBeforeEntry(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	queen := placeUnit(baseCard(t, "1111101"), 0, 1, 0, e)
	a := placeUnit(baseCard(t, "1121001"), 0, 0, 0, e)
	b := placeUnit(baseCard(t, "1121001"), 0, 2, 0, e)
	setElementsGain(b, map[string]int{model.ElementFire: 2})
	dragon := e.newCardInstance(baseCard(t, "1111001"), 0, 1)
	next := e.newCardInstance(baseCard(t, "1121005"), 0, 1)
	p.Hand = []*CardInstance{dragon, next}
	// All adjacent cells are occupied. The two materials open both spaces.
	e.triggerEffects(TriggerOnEnter, queen, nil, nil)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "supreme_queen_summon_cards" {
		t.Fatal("devour should permit a summon on a full adjacent row")
	}
	resolvePendingSelection(t, e, 0, dragon.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "entry_devour" {
		t.Fatal("free dragon must still pay the entry requirement")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
		"selected": []any{a.InstanceID},
	}}); err == nil {
		t.Fatal("one fire is insufficient")
	}
	if len(p.Hand) != 2 || p.Units[0][0] != a || p.Units[2][0] != b || e.State.PendingAction.Type != "entry_devour" {
		t.Fatal("an incomplete selection must not spend cards")
	}
	resolvePendingSelection(t, e, 0, a.InstanceID, b.InstanceID)
	if p.Units[0][0] != a || p.Units[2][0] != b || len(p.Hand) != 2 || len(e.State.PendingAction.Candidates) != 2 {
		t.Fatal("position choice must project the future board without changing it")
	}
	resolvePendingSelection(t, e, 0, positionSelectionID(Position{Col: 0, Row: 0}))
	if p.Units[0][0] != dragon || len(dragon.BoundSkills) != 1 || !e.temporaryDamageAndNegativeImmunityActive(dragon) ||
		len(p.Hand) != 1 || p.Hand[0] != next || p.graveyardCard(a.InstanceID) == nil || p.graveyardCard(b.InstanceID) == nil {
		t.Fatal("queen should place the protected dragon and spend both materials exactly once")
	}
}

func TestQueenSequentialEntryPausesForDevour(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	queen := placeUnit(baseCard(t, "1111101"), 0, 1, 0, e)
	material := placeUnit(baseCard(t, "1121001"), 0, 0, 0, e)
	setElementsGain(material, map[string]int{model.ElementFire: 3})
	dragon := e.newCardInstance(baseCard(t, "1111001"), 0, 1)
	next := e.newCardInstance(baseCard(t, "1121005"), 0, 1)
	p.Hand = []*CardInstance{dragon, next}
	e.triggerEffects(TriggerOnEnter, queen, nil, nil)
	resolvePendingSelection(t, e, 0, dragon.InstanceID, next.InstanceID)
	resolvePendingSelection(t, e, 0, material.InstanceID)
	resolvePendingSelection(t, e, 0, "pos:0:0")
	if pa := e.State.PendingAction; pa == nil || pa.Type != "supreme_queen_summon_position" {
		t.Fatal("the second entry must resume after devour and placement")
	}
	resolvePendingSelection(t, e, 0, "pos:2:0")
	if p.Units[0][0] != dragon || p.Units[2][0] != next || len(p.Hand) != 0 || e.State.PendingAction != nil {
		t.Fatal("unexpected final board after the two entries")
	}
}

func TestSalamanderCannotCountItsSacrificeTwice(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	source := placeUnit(baseCard(t, "1121101"), 0, 0, 0, e)
	setElementsGain(source, map[string]int{model.ElementFire: 3})
	dragon := e.newCardInstance(baseCard(t, "1111001"), 0, 1)
	p.Hand = []*CardInstance{dragon}
	ctx := &EffectContext{Engine: e, PlayerID: 0, Source: source}
	mastery := Card1121101VolcanoSalamander{}
	if err := mastery.OnMastery(ctx, 2); err != nil || e.State.PendingAction != nil || p.Units[0][0] != source {
		t.Fatal("the reserved source must not make an unaffordable summon selectable")
	}
	material := placeUnit(baseCard(t, "1121001"), 0, 2, 0, e)
	setElementsGain(material, map[string]int{model.ElementFire: 3})
	if err := mastery.OnMastery(ctx, 2); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, dragon.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "entry_devour" || candidateContains(pa.Candidates, source.InstanceID) {
		t.Fatal("sacrifice cannot also pay devour")
	}
	resolvePendingSelection(t, e, 0, material.InstanceID)
	resolvePendingSelection(t, e, 0, "pos:0:0")
	if p.Units[0][0] != dragon || p.graveyardCard(source.InstanceID) == nil || p.graveyardCard(material.InstanceID) == nil {
		t.Fatal("the sacrifice and the devour must both be paid")
	}
}

func TestWaterPhantomCopyPaysItsOwnDevour(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	original := placeUnit(baseCard(t, "1621003"), 0, 0, 0, e)
	convertCardInstanceToWater(original)
	original.EnterTurn = e.State.TurnNumber
	original.CurrentLife = 1
	spell := readySkill(baseCard(t, "3221010"), 0)
	ctx := &EffectContext{Engine: e, PlayerID: 0, Source: spell, ExtraData: map[string]any{"cast_player": 0}}
	if err := (Card3221010WaterPhantom{}).OnSpellCast(ctx); err != nil || e.State.PendingAction != nil {
		t.Fatal("a one-life original cannot pay three life to copy itself")
	}
	material := placeUnit(baseCard(t, "1621003"), 0, 2, 0, e)
	if err := (Card3221010WaterPhantom{}).OnSpellCast(ctx); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, original.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "entry_devour" {
		t.Fatal("copy must not inherit the original's devour payment")
	}
	resolvePendingSelection(t, e, 0, material.InstanceID)
	resolvePendingSelection(t, e, 0, "pos:2:0")
	copy := p.Units[2][0]
	if copy == nil || copy == material || copy == original || copy.Card.Number != "1621003" ||
		copy.CurrentLife != 1 || copy.Card.Category != model.ElementWater || p.graveyardCard(material.InstanceID) == nil {
		t.Fatal("expected a separate one-life water copy in the material's former cell")
	}
}
