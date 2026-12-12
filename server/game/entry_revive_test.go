package game

import (
	"testing"

	"eraofarcane/model"
)

func fillRevivalBoard(t *testing.T, e *Engine) {
	t.Helper()
	for col, cells := range e.State.Players[0].Units {
		for row, unit := range cells {
			if unit == nil {
				placeUnit(baseCard(t, "1021001"), 0, col, row, e)
			}
		}
	}
}

func TestDuelReviveTearDevoursBeforeTakingTheLastSlot(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	tear := e.newCardInstance(baseCard(t, "2211001"), 0, 1)
	p.Equipment[0] = tear
	fear := placeUnit(baseCard(t, "1621003"), 0, 0, 0, e)
	e.destroyUnitWithCause(fear, 0, DeathCauseSacrifice)
	fallen := p.graveyardCard(fear.InstanceID)
	activate := ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": tear.InstanceID, "ability_type": "ultimate",
	}}
	if err := e.HandleAction(0, activate); err == nil || e.State.PendingAction != nil || p.Equipment[0] != tear {
		t.Fatal("the tear must not activate when the only target cannot devour three life")
	}

	material := placeUnit(baseCard(t, "1621014"), 0, 0, 0, e)
	fillRevivalBoard(t, e)
	if err := e.HandleAction(0, activate); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, fear.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "entry_devour" || pa.PlayerID != 0 {
		t.Fatal("a full board must still allow devouring the occupied destination")
	}
	if err := resolvePendingSelectionWithData(e, 0, []string{p.Units[0][1].InstanceID}, nil); err == nil {
		t.Fatal("a one-life material cannot pay for the fear demon")
	}
	resolvePendingSelection(t, e, 0, material.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "mermaid_tear_position" ||
		len(pa.Candidates) != 1 || !candidateContains(pa.Candidates, "pos:0:0") {
		t.Fatal("only the chosen material's slot should be available")
	}

	// The equipment, the fallen card and the strength of the material must
	// still match when the destination is confirmed.
	confirm := func() error { return resolvePendingSelectionWithData(e, 0, []string{"pos:0:0"}, nil) }
	p.Equipment[0] = snapshotFieldCard(tear)
	if err := confirm(); err == nil {
		t.Fatal("a later visit of the same equipment must not pay for the old one")
	}
	p.Equipment[0] = tear
	p.Graveyard[0] = snapshotFieldCard(fallen)
	if err := confirm(); err == nil {
		t.Fatal("a different graveyard visit cannot replace the chosen companion")
	}
	p.Graveyard[0] = fallen
	material.CurrentLife = 2
	if err := confirm(); err == nil || p.Equipment[0] != tear || p.Units[0][0] != material ||
		p.graveyardCard(fear.InstanceID) != fallen || len(p.Exile) != 0 {
		t.Fatal("failed confirmation must leave the equipment, material and graveyard intact")
	}
	material.CurrentLife = 3
	if err := confirm(); err != nil {
		t.Fatal(err)
	}
	if p.Units[0][0] != fallen || fallen.CurrentLife != 1 || p.Equipment[0] != nil ||
		!containsCardInstance(p.Exile, tear) || !containsCardInstance(p.Graveyard, material) ||
		p.graveyardCard(fear.InstanceID) != nil || p.CountUnits() != 9 || e.State.PendingAction != nil {
		t.Fatal("revival should exile the tear, devour once and take the vacated slot at one life")
	}
}

func TestDuelReviveFireCounterWaivesElementsOnly(t *testing.T) {
	e := setupEffectTest(t)
	e.State.CurrentTurn = 1
	p := e.State.Players[0]
	p.Hand, e.State.Players[1].Hand = nil, nil
	p.Elements[model.ElementFire] = 2
	scroll := e.newCardInstance(baseCard(t, "2121104"), 0, 1)
	scroll.IsSetCounter, scroll.IsHorizontal, scroll.SlotIndex = true, true, 0
	p.Equipment[0] = scroll
	dragon := placeUnit(baseCard(t, "1111001"), 0, 0, 0, e)
	e.destroyUnitWithCause(dragon, 0, DeathCauseSacrifice)
	first := placeUnit(baseCard(t, "1121006"), 0, 0, 0, e)
	if e.triggerFieldEffectsWithData(TriggerOnTurnEnd, 0, nil, map[string]any{"ended_player": 1}) ||
		e.State.PendingAction != nil || p.Equipment[0] != scroll {
		t.Fatal("two fire load is insufficient to offer the dragon's revival")
	}
	second := placeUnit(baseCard(t, "1121001"), 0, 0, 1, e)
	fillRevivalBoard(t, e)
	if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, scroll.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "entry_devour" || pa.PlayerID != 0 ||
		p.Elements[model.ElementFire] != 0 || !containsCardInstance(p.Graveyard, scroll) {
		t.Fatal("revealing the paid scroll must still require devour")
	}
	if err := resolvePendingSelectionWithData(e, 0, []string{first.InstanceID}, nil); err == nil {
		t.Fatal("an incomplete payment of fire load must be rejected")
	}
	resolvePendingSelection(t, e, 0, first.InstanceID, second.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "fire_rebirth_scroll_position" || len(pa.Candidates) != 2 ||
		p.Units[0][0] != first || p.Units[0][1] != second || !containsCardInstance(p.Graveyard, dragon) {
		t.Fatal("the materials and dragon must wait for the final placement")
	}
	resolvePendingSelection(t, e, 0, "pos:0:1")
	revived := p.Units[0][1]
	if !sameCardInstance(revived, dragon) || revived.IsHorizontal || revived.CurrentLife != maxLife(revived) ||
		len(revived.BoundSkills) != 1 || !containsCardInstance(p.Graveyard, first) ||
		!containsCardInstance(p.Graveyard, second) || p.graveyardCard(dragon.InstanceID) != nil {
		t.Fatal("the dragon must enter upright at full life and bind its skill after devour")
	}
}

func TestDuelReviveFixedPositionPaysForDevourAndEntryTogether(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	p.Elements[model.ElementShadow] = 1
	child := placeUnit(baseCard(t, "1621108"), 0, 0, 0, e)
	e.destroyUnitWithCause(child, 0, DeathCauseSacrifice)
	revive := func() bool {
		return e.reviveCompanionFromGraveyardWithLifeAtPosition(0, child.InstanceID, 0, true, Position{})
	}
	if revive() || p.Elements[model.ElementShadow] != 1 || !containsCardInstance(p.Graveyard, child) {
		t.Fatal("an empty slot and enough elements do not waive devour")
	}
	material := placeUnit(baseCard(t, "1621014"), 0, 0, 0, e)
	if !revive() || e.State.PendingAction == nil || e.State.PendingAction.Type != "entry_devour" ||
		p.Elements[model.ElementShadow] != 1 || p.Units[0][0] != material {
		t.Fatal("a fixed destination occupied by a valid material should wait for devour")
	}
	p.Elements[model.ElementShadow] = 0
	if err := resolvePendingSelectionWithData(e, 0, []string{material.InstanceID}, nil); err == nil ||
		p.Units[0][0] != material || !containsCardInstance(p.Graveyard, child) {
		t.Fatal("failed payment must not devour or move the target")
	}
	p.Elements[model.ElementShadow] = 1
	resolvePendingSelection(t, e, 0, material.InstanceID)
	if !sameCardInstance(p.Units[0][0], child) || !containsCardInstance(p.Graveyard, material) ||
		p.Elements[model.ElementShadow] != 0 || e.State.PendingAction != nil {
		t.Fatal("fixed-position revival must collect both payments exactly once")
	}
}
