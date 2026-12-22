package game

import (
	"eraofarcane/model"
	"testing"
)

func addOrinForReaction(t *testing.T, e *Engine, seat int) *CardInstance {
	t.Helper()
	ps := e.State.Players[seat]
	ps.Hero = placeUnit(baseCard(t, "4211103"), seat, 1, 2, e)
	draw := NewCardInstance(baseCard(t, "1021101"), seat, 1)
	ps.Deck = []*CardInstance{draw, NewCardInstance(draw.Card, seat, 1)}
	return draw
}

func checkOrinReaction(t *testing.T, e *Engine, seat int, top *CardInstance, used bool) {
	t.Helper()
	ps := e.State.Players[seat]
	if !used {
		if ps.Hero.UsedThisTurn != 0 || len(ps.Hand) != 0 || len(ps.Deck) != 2 || ps.Deck[0] != top {
			t.Fatal("an uncommitted reaction triggered Orin")
		}
		return
	}
	if ps.Hero.UsedThisTurn != 1 || len(ps.Hand) != 1 || ps.Hand[0] != top || len(ps.Deck) != 1 || top.Statuses["入场费用水-1"] != 1 {
		t.Fatal("a completed reaction must trigger Orin once and discount only the drawn card")
	}
	if cost := e.effectiveCardPlayCost(ps, top); cost[model.ElementArcane] != 3 || totalElementCost(cost) != 3 {
		t.Fatalf("only the 1 water entry cost should be removed, got %v", cost)
	}
}

// Use a drive spell so the attack itself cannot grant Orin a draw.
func TestOrinAfterReactionSkills(t *testing.T) {
	for _, tc := range []struct {
		name, id, choice string
		seat             int
	}{
		{"wind hole", "3321008", "wind_hole_cancel_hit", 1},
		{"regroup", "3521109", "regroup_buff_companion", 1},
		{"dispel defense", "3021010", "dispel_defense_spell", 0},
		{"ice on defense", "3221008", "dispel_defense_spell", 0},
		{"ice on attack", "3221008", "", 1},
	} {
		for _, use := range []bool{false, true} {
			action := "skip"
			if use {
				action = "use"
			}
			t.Run(tc.name+"/"+action, func(t *testing.T) {
				e := setupReportedBugEngine(t)
				for _, p := range e.State.Players {
					setAllElements(p, 10)
				}
				top := addOrinForReaction(t, e, tc.seat)
				target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
				attack := readySkill(baseCard(t, "3321002"), 0)
				reaction := readySkill(baseCard(t, tc.id), tc.seat)
				e.State.Players[0].Skills[0] = attack
				e.State.Players[tc.seat].Skills[1] = reaction
				def := readySkill(baseCard(t, "3121012"), 1)
				if tc.seat == 0 {
					e.State.Players[1].Skills[0] = def
				}
				if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
					t.Fatal(err)
				}
				if tc.choice == "" && use {
					if err := e.HandleAction(1, ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": reaction.InstanceID}}); err != nil {
						t.Fatal(err)
					}
					checkOrinReaction(t, e, tc.seat, top, true)
				}
				reply := ActionMessage{Action: "no_defend"}
				if tc.seat == 0 {
					reply = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{def.InstanceID}}}
				}
				if err := e.HandleAction(1, reply); err != nil {
					t.Fatal(err)
				}
				if tc.choice != "" {
					pa := e.State.PendingAction
					if pa == nil || pa.Type != tc.choice || pa.PlayerID != tc.seat {
						t.Fatalf("expected %s, got %+v", tc.choice, pa)
					}
					checkOrinReaction(t, e, tc.seat, top, false)
					var selection []string
					if use {
						id := reaction.InstanceID
						switch tc.choice {
						case "regroup_buff_companion":
							id = target.InstanceID
						case "dispel_defense_spell":
							id = def.InstanceID
						}
						selection = []string{id}
					}
					resolvePendingSelection(t, e, tc.seat, selection...)
				}
				if reaction.IsHorizontal != use || e.State.PendingAction != nil || e.State.PendingSpell != nil || e.State.Phase != PhaseMain {
					t.Fatalf("unexpected reaction result, paid=%t pending=%+v phase=%v", reaction.IsHorizontal, e.State.PendingAction, e.State.Phase)
				}
				checkOrinReaction(t, e, tc.seat, top, use)
			})
		}
	}
}

func TestOrinIceReactionWaitsForPowerChoiceAndDraw(t *testing.T) {
	e, main, ice, _ := iceBoostDuel(t, 1)
	attacker, defender := e.State.Players[0], e.State.Players[1]
	top := addOrinForReaction(t, e, 1)
	defender.Deck = nil
	placeUnit(baseCard(t, "1311102"), 1, 2, 2, e)
	attacker.Deck = []*CardInstance{NewCardInstance(top.Card, 0, 1)}
	first, next := readySkill(main.Card, 0), readySkill(main.Card, 0)
	attacker.Skills[1], attacker.Skills[2] = first, next
	startIceOnAttack(t, e, main, ice, first)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "ice_dissolve_power_source" || defender.Hero.UsedThisTurn != 0 {
		t.Fatal("Orin must wait for Ice Dissolve to choose a source")
	}
	resolvePendingSelection(t, e, 1, first.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "cloud_top_optional_draw" || len(e.State.PendingActionQueue) != 0 || defender.Hero.UsedThisTurn != 1 {
		t.Fatal("the attacker's next boost must wait for Orin's replacement draw")
	}
	resolvePendingSelection(t, e, 1, "draw:1")
	if len(defender.Hand) != 1 || defender.Hand[0].Statuses["入场费用水-1"] != 1 {
		t.Fatal("the chosen replacement draw must receive Orin's discount")
	}
	requireIceBoost(t, e, 0, main.Card.Power, next.InstanceID)
	resolvePendingSelection(t, e, 0)
	if e.State.Phase != PhaseDefenseWindow || e.State.PendingAction != nil {
		t.Fatal("expected to return to defense")
	}
}

func TestOrinReactionCountsOnlyPaidFirstUse(t *testing.T) {
	for _, earlierKind := range []bool{false, true} {
		e, main, ice, _ := iceBoostDuel(t, 1)
		top := addOrinForReaction(t, e, 1)
		ps := e.State.Players[1]
		if earlierKind {
			e.finishSkillUses(readySkill(baseCard(t, "3221002"), 1)) // Creation
		}
		if err := e.HandleAction(0, modifierAttack(main)); err != nil {
			t.Fatal(err)
		}
		react := ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": ice.InstanceID}}
		ps.Elements = map[string]int{}
		if err := e.HandleAction(1, react); err == nil || ice.IsHorizontal {
			t.Fatal("an unpaid Ice Dissolve was accepted")
		}
		checkOrinReaction(t, e, 1, top, earlierKind)
		ps.Elements[model.ElementWater] = 2
		if err := e.HandleAction(1, react); err != nil {
			t.Fatal(err)
		}
		checkOrinReaction(t, e, 1, top, true)
		if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
			t.Fatal(err)
		}
		ps.Hero.UsedThisTurn = 0
		e.finishSkillUses(readySkill(baseCard(t, "3221001"), 1)) // Another transformation
		if len(ps.Hand) != 1 || ps.Hero.UsedThisTurn != 0 {
			t.Fatal("the paid reaction used up the subtype even if another kind triggered earlier")
		}
	}
}
