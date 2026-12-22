package game

import (
	"testing"

	"eraofarcane/model"
)

func activateMarisAgainstRipple(t *testing.T, e *Engine, first, second *CardInstance) {
	t.Helper()
	ripple := e.newCardInstance(baseCard(t, "2201103"), 0, 1)
	e.State.Players[0].Hand = []*CardInstance{ripple}

	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": ripple.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
		"selected":    []any{first.InstanceID, second.InstanceID},
		"allocations": map[string]any{first.InstanceID: 2, second.InstanceID: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" {
		t.Fatalf("expected Maris before allocated damage, got %v", p)
	}
	resolvePendingSelection(t, e, 1, e.State.Players[1].Hero.InstanceID)
}

func TestMarisAllocatedDamageSkipsSacrificedDolphin(t *testing.T) {
	e, _ := displaySpellDuel(t, "3121001")
	defender := e.State.Players[1]
	defender.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
	defender.Elements[model.ElementLight] = 0
	beast := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	beast.CurrentLife = 1
	dolphin := placeUnit(baseCard(t, "1221001"), 1, 1, 0, e)
	activateMarisAgainstRipple(t, e, beast, dolphin)
	if p := e.State.PendingAction; p == nil || p.Type != "prevent_lethal_sacrifice" || !candidateContains(p.Candidates, dolphin.InstanceID) {
		t.Fatalf("expected Dolphin's sacrifice option, got %v", p)
	}
	resolvePendingSelection(t, e, 1, dolphin.InstanceID)

	if e.State.PendingAction != nil || !defender.Hero.UltimateUsed || beast.CurrentLife != 1 ||
		defender.Units[1][0] != nil || len(defender.Graveyard) != 1 || defender.Graveyard[0].InstanceID != dolphin.InstanceID {
		t.Fatal("the Dolphin should be sacrificed exactly once, saving the Beast")
	}
	sacrifices := 0
	for _, event := range e.log {
		switch event.Type {
		case "unit_destroyed":
			if event.Data["cause"] == DeathCauseSacrifice && event.Data["card"].(map[string]any)["instance_id"] == dolphin.InstanceID {
				sacrifices++
			}
		case "damage":
			t.Errorf("unexpected damage to %v", event.Data["target"].(map[string]any)["name"])
		}
	}
	if sacrifices != 1 || defender.Elements[model.ElementLight] != 0 || defender.friendlyUnitDamageThisTurn != 0 {
		t.Fatalf("sacrifices=%d, light=%d, damage=%d", sacrifices, defender.Elements[model.ElementLight], defender.friendlyUnitDamageThisTurn)
	}
}

func TestMarisDelayedDamageFollowsOnlyTheOriginalFieldVisit(t *testing.T) {
	for _, scenario := range []string{"move", "revive"} {
		t.Run(scenario, func(t *testing.T) {
			e, spell := displaySpellDuel(t, "3121001")
			p := e.State.Players[1]
			p.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
			p.Elements[model.ElementLight] = 0
			target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
			life := target.CurrentLife
			e.ApplyDamage(DamageRequest{Target: target, Source: spell, Amount: 1, Kind: "effect"})
			if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" {
				t.Fatal("damage should wait for Maris")
			}
			switch scenario {
			case "move":
				if !e.moveUnitToPosition(1, target.InstanceID, Position{Col: 2, Row: 0}) {
					t.Fatal("could not move target")
				}
				resolvePendingSelection(t, e, 1, p.Hero.InstanceID)
				if target.CurrentLife != life-1 || p.Elements[model.ElementLight] != 2 {
					t.Fatal("moving the same unit should not prevent its damage")
				}
			case "revive":
				e.destroyUnit(target, 1)
				if !e.reviveCompanionFromGraveyardWithLifeAtPosition(1, target.InstanceID, 0, false, Position{Col: 0, Row: 0}) {
					t.Fatal("could not revive target")
				}
				revived := p.Units[0][0]
				if revived == nil || revived == target || revived.InstanceID != target.InstanceID {
					t.Fatal("expected a new field visit with the same instance ID")
				}
				resolvePendingSelection(t, e, 1, p.Hero.InstanceID)
				if revived.CurrentLife != life || target.CurrentLife != life || p.Elements[model.ElementLight] != 0 {
					t.Fatal("neither the departed nor revived unit should take the delayed hit")
				}
			}
		})
	}
}

func TestMarisLethalAllocationsRemainInOneDeathBatch(t *testing.T) {
	e, _ := displaySpellDuel(t, "3121001")
	p := e.State.Players[1]
	p.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
	p.Elements[model.ElementLight] = 0
	a := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	b := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
	a.CurrentLife, b.CurrentLife = 2, 1
	activateMarisAgainstRipple(t, e, a, b)
	hits := 0
	for _, event := range e.log {
		switch event.Type {
		case "damage":
			hits++
		case "unit_destroyed":
			if hits != 2 {
				t.Fatal("an allocated target left before its batch finished taking damage")
			}
		}
	}
	if hits != 2 || len(p.Graveyard) != 2 || p.Elements[model.ElementLight] != 4 {
		t.Fatalf("hits=%d, casualties=%d, light=%d", hits, len(p.Graveyard), p.Elements[model.ElementLight])
	}
}
