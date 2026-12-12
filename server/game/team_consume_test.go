package game

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"eraofarcane/model"
)

func teamConsumeAction(card *CardInstance, revision uint64) ActionMessage {
	return ActionMessage{
		Action: "consume", ExpectedRevision: &revision,
		Data: map[string]any{"instance_id": card.InstanceID},
	}
}

func requireTeamStale(t *testing.T, e *Engine, seat int, action ActionMessage) {
	t.Helper()
	before := e.revision
	rev, executed, err := e.HandleActionWithRevision(seat, action)
	if err == nil || !strings.Contains(err.Error(), "stale revision") || executed || rev != before || e.revision != before {
		t.Fatalf("expected preflight rejection of %s at revision %d, got (%d,%v,%v)", action.Action, before, rev, executed, err)
	}
}

func TestTeamConsumeAfterThreeIndependentTeammateTaps(t *testing.T) {
	for _, leader := range []int{0, 3} {
		e := setupTeamMatchTest(t)
		e.State.CurrentTurn = leader
		partner := leader ^ 1
		hero := e.State.Players[partner].Hero
		action := teamConsumeAction(hero, e.revision)
		for _, unit := range []*CardInstance{
			e.State.Players[leader].Hero,
			placeUnit(baseCard(t, "1421105"), leader, 0, 2, e),
			placeUnit(baseCard(t, "1421010"), leader, 2, 0, e),
		} {
			if err := e.HandleAction(leader, teamConsumeAction(unit, e.revision)); err != nil {
				t.Fatal(err)
			}
		}
		withTarget := action
		withTarget.Data = maps.Clone(action.Data)
		withTarget.Data["target_player"] = leader
		requireTeamStale(t, e, partner, withTarget)
		requireTeamStale(t, e, partner, teamConsumeAction(e.State.Players[leader].Hero, *action.ExpectedRevision))
		if rev, executed, err := e.HandleActionWithRevision(partner, action); err != nil || !executed || rev != 4 || !hero.IsHorizontal {
			t.Fatalf("independent consume should commit once: (%d,%v,%v)", rev, executed, err)
		}
		requireTeamStale(t, e, partner, action)
	}
}

func paidTeamSummon(t *testing.T, e *Engine) ActionMessage {
	t.Helper()
	ps := e.State.Players[1]
	card := e.newCardInstance(baseCard(t, "1421110"), 1, 1)
	ps.Hand = []*CardInstance{card}
	ps.Elements = maps.Clone(card.Card.ElementsCost)
	// Exercise the same numeric/collection types as a decoded browser request.
	raw, err := json.Marshal(ActionMessage{
		Action: "summon", ExpectedRevision: &e.revision,
		Data: map[string]any{"instance_id": card.InstanceID, "col": 0, "row": 0, "payment": ps.Elements},
	})
	if err != nil {
		t.Fatal(err)
	}
	var action ActionMessage
	if err := json.Unmarshal(raw, &action); err != nil {
		t.Fatal(err)
	}
	return action
}

func TestTeamConsumeDoesNotInvalidateIndependentPaidSummon(t *testing.T) {
	e := setupTeamMatchTest(t)
	action := paidTeamSummon(t, e)
	ps := e.State.Players[1]
	card := ps.Hand[0]
	if err := e.HandleAction(0, teamConsumeAction(e.State.Players[0].Hero, e.revision)); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(map[string]any){
		func(d map[string]any) { delete(d, "payment") },
		func(d map[string]any) { d["payment"] = map[string]any{model.ElementWater: 1} },
		func(d map[string]any) {
			payment := maps.Clone(d["payment"].(map[string]any))
			payment[model.ElementEarth] = float64(ps.Elements[model.ElementEarth]) + 0.5
			d["payment"] = payment
		},
		func(d map[string]any) { d["col"], d["row"] = 1, 1 },
		func(d map[string]any) { d["row"] = 0.5 },
		func(d map[string]any) { d["target_player"] = 2 },
		func(d map[string]any) { d["devour_ids"] = []any{ps.Hero.InstanceID} },
	} {
		bad := action
		bad.Data = maps.Clone(action.Data)
		change(bad.Data)
		requireTeamStale(t, e, 1, bad)
	}
	if len(ps.Hand) != 1 || ps.Hand[0] != card || !maps.Equal(ps.Elements, card.Card.ElementsCost) {
		t.Fatal("invalid drafts changed the hand or charged elements")
	}
	if rev, executed, err := e.HandleActionWithRevision(1, action); err != nil || !executed || rev != 2 {
		t.Fatalf("independent paid summon: (%d,%v,%v)", rev, executed, err)
	}
	if len(ps.Hand) != 0 || ps.Units[0][0] != card || totalElementCost(ps.Elements) != 0 {
		t.Fatal("summon did not commit exactly the submitted position and payment")
	}
	requireTeamStale(t, e, 1, action)
	requireTeamStale(t, e, 0, teamConsumeAction(e.State.Players[0].Hero, e.revision-1))
}

func TestTeamConsumeWindowStopsAtStateAndDecisionBoundaries(t *testing.T) {
	for _, name := range []string{"fixture", "own action", "trigger", "decision", "error"} {
		t.Run(name, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			other := placeUnit(baseCard(t, "1421105"), 0, 0, 2, e)
			action := teamConsumeAction(e.State.Players[1].Hero, e.revision)
			if err := e.HandleAction(0, teamConsumeAction(e.State.Players[0].Hero, e.revision)); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "fixture":
				if err := e.DebugUpdateElements(1, map[string]int{model.ElementWater: 1}, "set"); err != nil {
					t.Fatal(err)
				}
			case "own action":
				own := placeUnit(baseCard(t, "1421010"), 1, 0, 2, e)
				if err := e.HandleAction(1, teamConsumeAction(own, e.revision)); err != nil {
					t.Fatal(err)
				}
			case "trigger":
				trigger := placeUnit(baseCard(t, "1121001"), 0, 2, 0, e)
				current := teamConsumeAction(e.State.Players[1].Hero, e.revision)
				if err := e.HandleAction(0, teamConsumeAction(trigger, e.revision)); err != nil {
					t.Fatal(err)
				}
				requireTeamStale(t, e, 1, current)
			case "decision":
				e.SetPendingAction(0, "test", "choose", nil, 0, 0, func([]string) {})
				requireTeamStale(t, e, 1, action)
				resolvePendingSelection(t, e, 0)
			case "error":
				if err := e.HandleAction(0, teamConsumeAction(e.State.Players[0].Hero, e.revision)); err == nil {
					t.Fatal("double consume should fail")
				}
			}
			if err := e.HandleAction(0, teamConsumeAction(other, e.revision)); err != nil {
				t.Fatal(err)
			}
			requireTeamStale(t, e, 1, action)
		})
	}
}

// A silent passive can change a partner's legal payment or element yield.
// Neither change is discoverable by looking at the public event count alone.
type teamPartnerPassive struct {
	AlwaysActive
	cost bool
}

func (teamPartnerPassive) ID() string   { return "1021001" }
func (teamPartnerPassive) Name() string { return "teammate passive fixture" }
func (b teamPartnerPassive) ModifyGlobalCardPlayCost(ctx *EffectContext, _ *CardInstance, cost map[string]int) {
	if b.cost && ctx.Engine.State.Players[0].Hero.IsHorizontal {
		cost[model.ElementEarth]++
	}
}

func (b teamPartnerPassive) ModifyElementsGain(ctx *EffectContext, _ *CardInstance, gains map[string]int) {
	if !b.cost && ctx.Engine.State.Players[0].Elements[model.ElementEarth] > 0 {
		gains[model.ElementWater]++
	}
}

func TestTeamConsumeCannotCrossSilentChangesToPartnerOptions(t *testing.T) {
	for _, option := range []string{"cost", "gain"} {
		t.Run(option, func(t *testing.T) {
			previous := globalRegistry
			t.Cleanup(func() { globalRegistry = previous })
			globalRegistry = NewEffectRegistry()
			e := setupTeamMatchTest(t)
			globalRegistry.RegisterBehaviorFactory("1021001", func() CardBehavior { return teamPartnerPassive{cost: option == "cost"} })
			placeUnit(baseCard(t, "1021001"), 1, 0, 2, e)
			setElementsGain(e.State.Players[0].Hero, map[string]int{model.ElementEarth: 2})
			summon := paidTeamSummon(t, e)
			action := teamConsumeAction(e.State.Players[1].Hero, e.revision)
			if err := e.HandleAction(0, teamConsumeAction(e.State.Players[0].Hero, e.revision)); err != nil {
				t.Fatal(err)
			}
			requireTeamStale(t, e, 1, action)
			requireTeamStale(t, e, 1, summon)
		})
	}
}
