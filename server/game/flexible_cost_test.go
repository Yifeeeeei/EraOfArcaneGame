package game

import (
	"maps"
	"testing"
)

func TestTrainerDiscountCanRemoveAnyCost(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		available, payment, remaining map[string]int
	}{
		{"only fire available", map[string]int{"火": 3}, nil, map[string]int{}},
		{"reduce earth and fire", map[string]int{"火": 3, "地": 1}, map[string]int{"火": 3}, map[string]int{"地": 1}},
		{"reduce two fire", map[string]int{"火": 3, "地": 1}, map[string]int{"火": 2, "地": 1}, map[string]int{"火": 1}},
		{"use arcane", map[string]int{"火": 2, "无": 1}, map[string]int{"火": 2, "无": 1}, map[string]int{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			trainer := placeUnit(baseCard(t, "1121106"), 0, 0, 0, e)
			lion := NewCardInstance(baseCard(t, "1121004"), 0, e.State.TurnNumber)
			if err := (Card1121106FireBeastTrainer{}).OnEnter(&EffectContext{Engine: e, PlayerID: 0, Source: trainer}); err != nil {
				t.Fatal(err)
			}
			p.Hand = append(p.Hand, lion)
			p.Elements = maps.Clone(tc.available)
			info := e.cardsToInfoWithEffectiveCosts(p, []*CardInstance{lion}, false)[0]
			choices, _ := info["effective_elements_cost_options"].([]map[string]int)
			if len(choices) != 2 || !maps.Equal(lion.Card.ElementsCost, map[string]int{"火": 4, "地": 1}) {
				t.Fatalf("wrong options or changed printed cost: %v, %v", choices, lion.Card.ElementsCost)
			}
			if tc.payment == nil && info["effective_elements_cost"].(map[string]int)["火"] != 3 {
				t.Fatal("default quote should use a payable option")
			}
			data := map[string]any{"instance_id": lion.InstanceID, "col": float64(1), "row": float64(0)}
			data["payment"] = map[string]int{"火": 2}
			if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: data}); err == nil || !maps.Equal(p.Elements, tc.available) || len(p.TempModifiers) != 1 {
				t.Fatal("underpayment accepted or consumed the discount")
			}
			delete(data, "payment")
			if tc.payment != nil {
				data["payment"] = tc.payment
			}
			if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: data}); err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(copyElementCost(p.Elements), tc.remaining) || len(p.TempModifiers) != 0 || p.Units[1][0] != lion {
				t.Fatalf("wrong summon %v remaining=%v", p.Units[1][0], p.Elements)
			}
		})
	}
}

func TestFlexibleLearnDiscount(t *testing.T) {
	for _, tc := range []struct {
		name, card string
		pay        map[string]int
		left       int
	}{
		{"elder mixed discount", "3421105", map[string]int{"地": 2}, 0},
		{"elder strict discount", "3411101", map[string]int{"地": 1, "无": 1}, 0},
		{"medium learns mystery", "3511101", map[string]int{"光": 4, "气": 1}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			skill := NewCardInstance(baseCard(t, tc.card), 0, 1)
			p.SkillPool = []*CardInstance{skill}
			p.Elements = maps.Clone(tc.pay)
			ctx := &EffectContext{Engine: e, Source: p.Hero, PlayerID: 0}
			if tc.left == 1 {
				ctx.Source = NewCardInstance(baseCard(t, "4611103"), 0, 1)
				if err := (Card4611103SpiritMediumMei{}).OnGameStart(ctx); err != nil {
					t.Fatal(err)
				}
			} else if err := (Card1421011GreatElder{}).OnMastery(ctx, 1); err != nil {
				t.Fatal(err)
			}
			view := e.cardsToInfoWithEffectiveCosts(p, p.SkillPool, true)[0]
			if options, ok := view["effective_learn_cost_options"].([]map[string]int); !ok || len(options) < 2 {
				t.Fatal("missing learning cost choices")
			}
			if tc.card == "3411101" {
				p.Elements["水"] = 2
				if err := e.HandleAction(0, ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": skill.InstanceID, "payment": map[string]int{"水": 2}}}); err == nil || len(p.TempModifiers) != 1 {
					t.Fatal("strict payment bypassed")
				}
				delete(p.Elements, "水")
			}
			if err := e.HandleAction(0, ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": skill.InstanceID, "payment": tc.pay}}); err != nil {
				t.Fatal(err)
			}
			if totalElementCost(p.Elements) != 0 || len(p.TempModifiers) != tc.left || tc.left > 0 && p.TempModifiers[0].RemainingUses != 1 {
				t.Fatalf("wrong payment %v or counters %v", p.Elements, p.TempModifiers)
			}
		})
	}
}

func TestFlexibleDiscountsStayOnTheirOwnSpell(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	blessing := readySkill(baseCard(t, "3021104"), 0)
	blessing.Statuses[StatusAbilityDuration] = 1
	p.Skills[0] = blessing
	main := readySkill(baseCard(t, "3121015"), 0)
	boost := readySkill(baseCard(t, "3221105"), 0)
	p.Skills[1], p.Skills[2] = main, boost
	p.Elements = map[string]int{"火": 1, "气": 1, "水": 1, "暗": 1}
	target := e.State.Players[1].Hero.Position
	data := map[string]any{"instance_id": main.InstanceID, "target_type": "unit", "target_col": float64(target.Col), "target_row": float64(target.Row), "boost_ids": []any{boost.InstanceID}, "payment": map[string]int{"火": 1, "气": 1}}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: data}); err == nil || main.IsHorizontal || boost.IsHorizontal || totalElementCost(p.Elements) != 4 {
		t.Fatal("main spell paid for the boost")
	}
	data["payment"] = map[string]int{"火": 1, "水": 1}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: data}); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(copyElementCost(p.Elements), map[string]int{"气": 1, "暗": 1}) || main.usePayment["火"] != 1 || boost.usePayment["水"] != 1 {
		t.Fatalf("wrong attributed costs %v, %v, %v", p.Elements, main.usePayment, boost.usePayment)
	}
}

func TestFlexibleDefenseAndFixedReduction(t *testing.T) {
	e := setupEffectTest(t)
	p, d := e.State.Players[0], e.State.Players[1]
	fire := readySkill(baseCard(t, "3121001"), 0)
	p.Skills[0] = fire
	p.Elements["火"] = 1
	wall := readySkill(baseCard(t, "3121108"), 1)
	blessing := readySkill(baseCard(t, "3021104"), 1)
	blessing.Statuses[StatusAbilityDuration] = 1
	d.Skills[0], d.Skills[1] = wall, blessing
	d.Elements["火"] = 1
	d.Elements["地"] = 1
	target := d.Hero.Position
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": fire.InstanceID, "target_type": "unit", "target_col": float64(target.Col), "target_row": float64(target.Row)}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{wall.InstanceID}, "payment": map[string]int{"火": 1}}}); err != nil {
		t.Fatal(err)
	}
	if d.Elements["地"] != 1 || d.Elements["火"] != 0 {
		t.Fatal("defense ignored the selected element")
	}
	curse := readySkill(baseCard(t, "3221105"), 0)
	curse.Statuses["使用费用水-1"] = 1
	options := e.skillUseCostOptions(p, curse, skillPurposeAttack, nil, 0)
	if len(options) != 1 || options[0]["暗"] != 1 || options[0]["水"] != 0 {
		t.Fatal("water-specific reduction changed colors")
	}
	p.Skills[1] = readySkill(baseCard(t, "3021104"), 0)
	p.Skills[1].Statuses[StatusAbilityDuration] = 1
	options = e.skillUseCostOptions(p, curse, skillPurposeAttack, nil, 0)
	if len(options) != 1 || totalElementCost(options[0]) != 0 {
		t.Fatal("flexible discount lost after fixed reduction")
	}
}

func TestRainbowLightDiscountNeedsTargetAndOnlyPaysOwnCost(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	ring := NewCardInstance(baseCard(t, "2511102"), 0, 1)
	beam := readySkill(baseCard(t, "3501101"), 0)
	ring.BoundSkills = []*CardInstance{beam}
	ring.Statuses[fiveRainbowMarkerStatus("光")] = 1
	p.Equipment[0] = ring
	beam.Statuses[skillUseExtraCostStatus("火", 1)] = 1
	p.Elements = map[string]int{"光": 1}
	view := e.projectCardForPlayer(p, ring, true)["bound_skills"].([]map[string]any)[0]
	if view["needs_target"] != true || view["rainbow_light_markers"] != 1 {
		t.Fatal("beam cannot choose a target or light marker")
	}
	target := e.State.Players[1].Hero.Position
	data := map[string]any{"instance_id": beam.InstanceID, "target_type": "unit", "target_col": float64(target.Col), "target_row": float64(target.Row), "rainbow_markers": map[string]any{"光": 1.0}, "payment": map[string]int{"光": 1}}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: data}); err != nil {
		t.Fatal(err)
	}
	if totalElementCost(p.Elements) != 0 || ring.Statuses[fiveRainbowMarkerStatus("光")] != 0 {
		t.Fatal("discount did not span two colors")
	}
}

func TestFlexibleDiscountReactionAndSketch(t *testing.T) {
	t.Run("reaction", func(t *testing.T) {
		e := setupEffectTest(t)
		p := e.State.Players[1]
		blessing := readySkill(baseCard(t, "3021104"), 1)
		blessing.Statuses[StatusAbilityDuration] = 1
		siphon := readySkill(baseCard(t, "3621015"), 1)
		p.Skills[0], p.Skills[1] = blessing, siphon
		p.Elements = map[string]int{"暗": 2}
		applied := false
		e.offerSpellHitReaction(&EffectContext{PlayerID: 1, Source: siphon}, "siphon_convert_damage", "", func() bool { return true }, func() { applied = true })
		view, ok := e.GetStateForPlayer(1)["pending_action"].(map[string]any)
		if !ok || len(view["cost_options"].([]map[string]int)) != 2 || e.GetStateForPlayer(0)["pending_action"] != nil {
			t.Fatal("expected two private prices on pending reaction")
		}
		if err := e.HandleAction(1, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{siphon.InstanceID}, "payment": map[string]int{"暗": 2}}}); err != nil {
			t.Fatal(err)
		}
		if !applied || p.Elements["暗"] != 0 || !siphon.IsHorizontal {
			t.Fatal("reaction was not paid and applied")
		}
	})
	t.Run("sketch scroll", func(t *testing.T) {
		e := setupEffectTest(t)
		p := e.State.Players[0]
		p.Equipment[0] = NewCardInstance(baseCard(t, "2021108"), 0, 1)
		spell := readySkill(baseCard(t, "3421008"), 0)
		p.Skills[0] = spell
		p.Elements = map[string]int{"地": 1, "火": 1}
		unit := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
		if err := e.castSkillFromSketchScroll(0, spell, SpellTarget{Type: "unit", Position: *unit.Position}); err != nil {
			t.Fatal(err)
		}
		if pending := e.State.PendingAction; pending == nil || pending.Type != "sketch_scroll_payment" || len(pending.CostOptions) != 2 {
			t.Fatal("missing sketch discount choice")
		}
		if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{spell.InstanceID}, "payment": map[string]int{"火": 1}}}); err != nil {
			t.Fatal(err)
		}
		if e.State.PendingSpell == nil || p.Elements["地"] != 1 || p.Elements["火"] != 0 || spell.IsHorizontal {
			t.Fatal("sketch scroll must pay the selected option without tapping")
		}
	})
}

func TestFlexibleDiscountStacksAndNeutralCosts(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	lion := NewCardInstance(baseCard(t, "1121004"), 0, 1)
	trainer := placeUnit(baseCard(t, "1121106"), 0, 0, 0, e)
	for range 2 {
		if err := (Card1121106FireBeastTrainer{}).OnEnter(&EffectContext{Engine: e, PlayerID: 0, Source: trainer}); err != nil {
			t.Fatal(err)
		}
	}
	options := e.cardPlayCostOptions(p, lion)
	if len(options) != 2 || totalElementCost(options[0]) != 1 || totalElementCost(options[1]) != 1 {
		t.Fatalf("discount must stack without overspending %v", options)
	}
	lion.Statuses[StatusEntryCostNeutralAmount] = 5
	neutral := e.cardPlayCostOptions(p, lion)
	if len(neutral) != 1 || neutral[0]["无"] != 1 {
		t.Fatalf("neutral cost ignored generic discounts: %v", neutral)
	}
	spell := readySkill(baseCard(t, "3121015"), 0)
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModNextSkillUseCostMinus, Amount: 1, RemainingUses: 1})
	costs := e.skillUseCostOptions(p, spell, skillPurposeAttack, nil, 0)
	if len(costs) != 2 || totalElementCost(costs[0]) != 1 || totalElementCost(costs[1]) != 1 {
		t.Fatalf("generic modifier was applied to each color %v", costs)
	}
}
