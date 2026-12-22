package game

import (
	"maps"
	"testing"

	"eraofarcane/model"
)

func TestFixedAbilityPaymentAndMetadata(t *testing.T) {
	for _, tc := range []struct {
		number, ability string
		cost            map[string]int
	}{
		{"2521007", "ultimate", map[string]int{model.ElementLight: 5}},
		{"4311103", "ultimate", map[string]int{model.ElementAir: 2}},
		{"4511103", "per_turn", map[string]int{model.ElementFire: 1, model.ElementWater: 1, model.ElementEarth: 1, model.ElementAir: 1}},
	} {
		for _, mode := range []string{"explicit", "auto", "invalid"} {
			t.Run(tc.number+"/"+mode, func(t *testing.T) {
				e := setupTeamMatchTest(t)
				ps, ally := e.State.Players[0], e.State.Players[1]
				card := NewCardInstance(baseCard(t, tc.number), 0, e.State.TurnNumber)
				if card.Card.IsHero() {
					card = placeUnit(card.Card, 0, 1, 1, e)
					ps.Hero = card
				} else {
					ps.Equipment[0] = card
				}
				count := totalElementCost(tc.cost)
				ps.Elements = cloneElements(tc.cost)
				ps.Elements[model.ElementArcane] = count
				ally.Elements[model.ElementArcane] = count
				before := len(ps.Hand)
				action := ActionMessage{Action: "use_ability", Data: map[string]any{"instance_id": card.InstanceID, "ability_type": tc.ability}}
				if mode == "explicit" {
					action.Data["payment"] = map[string]any{model.ElementArcane: float64(count)}
				} else if mode == "invalid" {
					action.Data["payment"] = map[string]int{model.ElementArcane: count - 1}
				}
				err := e.HandleAction(0, action)
				if mode == "invalid" {
					if err == nil || card.UltimateUsed || card.UsedThisTurn != 0 || e.State.PendingAction != nil || len(ps.Hand) != before || totalElementCost(ps.Elements) != 2*count {
						t.Fatalf("invalid payment should preserve all resources and ability uses: %v, %v", err, ps.Elements)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				want := cloneElements(tc.cost)
				if mode == "auto" {
					want = cloneElements(map[string]int{model.ElementArcane: count})
				}
				if tc.number == "4511103" {
					want[model.ElementArcane] += 4
				}
				if !maps.Equal(ps.Elements, want) || ally.Elements[model.ElementArcane] != count {
					t.Fatalf("resources=%v want=%v ally=%v", ps.Elements, want, ally.Elements)
				}
				costs, _ := e.cardToInfo(card)["ability_costs"].(map[string]map[string]int)
				if len(costs) != 1 || !maps.Equal(costs[tc.ability], tc.cost) {
					t.Fatalf("public ability costs=%v", costs)
				}
			})
		}
	}
}

func TestFlexibleLightPaymentReservesWildcardsForOtherColors(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		rainbow, radiant         bool
		available, cost, payment map[string]int
	}{
		{"arcane reserved for shadow", false, true,
			map[string]int{model.ElementArcane: 1, model.ElementFire: 1},
			map[string]int{model.ElementLight: 1, model.ElementShadow: 1},
			map[string]int{model.ElementArcane: 1, model.ElementFire: 1}},
		{"light reserved for water", true, true,
			map[string]int{model.ElementLight: 1, model.ElementFire: 1},
			map[string]int{model.ElementLight: 1, model.ElementWater: 1},
			map[string]int{model.ElementLight: 1, model.ElementFire: 1}},
		{"multiple wildcards and generic cost", true, true,
			map[string]int{model.ElementLight: 2, model.ElementFire: 2, model.ElementArcane: 1},
			map[string]int{model.ElementLight: 1, model.ElementWater: 2, model.ElementShadow: 1, model.ElementArcane: 1},
			map[string]int{model.ElementLight: 2, model.ElementFire: 2, model.ElementArcane: 1}},
		{"exact light still preferred", true, true,
			map[string]int{model.ElementLight: 1, model.ElementFire: 1, model.ElementArcane: 1},
			map[string]int{model.ElementLight: 1}, map[string]int{model.ElementLight: 1}},
		{"other colors cannot transitively pay water", true, true,
			map[string]int{model.ElementFire: 2},
			map[string]int{model.ElementLight: 1, model.ElementWater: 1}, nil},
		{"rainbow alone cannot pay light with fire", true, false,
			map[string]int{model.ElementLight: 1, model.ElementFire: 1},
			map[string]int{model.ElementLight: 1, model.ElementWater: 1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			ps := e.State.Players[0]
			if tc.rainbow {
				placeUnit(baseCard(t, "1521007"), 0, 0, 0, e)
			}
			if tc.radiant {
				placeUnit(baseCard(t, "1521109"), 0, 1, 0, e)
			}
			ps.Elements = cloneElements(tc.available)
			got, _, ok := e.calculatePaymentPlan(ps, tc.cost)
			if ok != (tc.payment != nil) {
				t.Fatalf("available=%v cost=%v plan=%v payable=%v", ps.Elements, tc.cost, got, ok)
			}
			for _, elem := range model.AllElements {
				if got[elem] != tc.payment[elem] {
					t.Fatalf("auto pay=%v want %v", got, tc.payment)
				}
			}
			if ok && !e.payCostForAction(ps, tc.cost, ActionMessage{Data: map[string]any{"payment": tc.payment}}) {
				t.Fatal("explicit equivalent payment rejected")
			}
			for _, elem := range model.AllElements {
				if ps.Elements[elem] != tc.available[elem]-tc.payment[elem] {
					t.Fatalf("payment changed unexpected resources %v", ps.Elements)
				}
			}
		})
	}
}

func TestFlexibleLightDoesNotUnlockRestrictedArcane(t *testing.T) {
	e := setupReportedBugEngine(t)
	ps := e.State.Players[0]
	placeUnit(baseCard(t, "1521109"), 0, 1, 0, e)
	ps.Elements = cloneElements(nil)
	ps.StrictArcane = 1
	if e.canPayCost(ps, map[string]int{model.ElementLight: 1}) || ps.StrictArcane != 1 {
		t.Fatal("strict arcane should remain restricted to actual arcane costs")
	}
}
