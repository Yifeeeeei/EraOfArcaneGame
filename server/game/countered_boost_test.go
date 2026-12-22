package game

import (
	"testing"

	"eraofarcane/model"
)

func setBoostCounter(t *testing.T, e *Engine, owner, slot int) *CardInstance {
	t.Helper()
	seal := NewCardInstance(baseCard(t, "2221112"), owner, e.State.TurnNumber)
	seal.IsSetCounter = true
	e.State.Players[owner].Equipment[slot] = seal
	return seal
}

func TestOrinPaidBoostCounteredOnAttackAndDefense(t *testing.T) {
	for seat, name := range []string{"attack", "defense"} {
		t.Run(name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[seat]
			top := addOrinForReaction(t, e, seat)
			for range 3 {
				p.Deck = append(p.Deck, NewCardInstance(top.Card, seat, 1))
			}
			placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			lightning := baseCard(t, "3321002") // 驱动，不触发奥林
			main := readySkill(lightning, 0)
			e.State.Players[0].Skills[0] = main
			if seat == 1 {
				p.Skills[0] = readySkill(lightning, 1)
			}
			boost := readySkill(baseCard(t, "3221001"), seat) // 冰雹术 · 幻变
			p.Skills[1] = boost
			seal := setBoostCounter(t, e, 1-seat, 0)
			act := func(who int, action ActionMessage) {
				t.Helper()
				if err := e.HandleAction(who, action); err != nil {
					t.Fatalf("player %d %s: %v", who, action.Action, err)
				}
			}
			for round := 1; round <= 2; round++ {
				for _, player := range e.State.Players {
					setAllElements(player, 20)
				}
				hand := len(p.Hand)
				if seat == 0 {
					act(0, modifierAttack(main, boost))
				} else {
					act(0, modifierAttack(main))
					act(1, ActionMessage{Action: "defend", Data: map[string]any{
						"skill_ids": []any{p.Skills[0].InstanceID}, "boost_ids": []any{boost.InstanceID},
					}})
				}
				if !boost.IsHorizontal || p.Elements[model.ElementWater] != 18 {
					t.Fatal("boost must be paid and tapped before countering")
				}
				if round == 1 {
					resolvePendingSelection(t, e, 1-seat, seal.InstanceID)
					if seat == 0 {
						spell := e.State.PendingSpell
						if spell == nil || len(spell.BoostSkills) != 0 || spell.TotalPower != main.Card.Power || len(spell.PowerSources) != 1 {
							t.Fatal("countered boost still contributes attack power")
						}
					}
				}
				if seat == 0 {
					act(1, ActionMessage{Action: "no_defend"})
				}
				if e.State.Phase != PhaseMain || p.SpellsCastByNumberThisTurn[boost.Card.Number] != 1 {
					t.Fatal("the battle must finish with one recorded use of the boost")
				}
				if round == 1 {
					if len(p.Hand) != 1 || p.Hand[0] != top || top.Statuses["入场费用水-1"] != 1 || p.Hero.UsedThisTurn != 1 {
						t.Fatalf("countered paid boost did not trigger Orin once, hand=%d uses=%d", len(p.Hand), p.Hero.UsedThisTurn)
					}
					if boost.usePayment != nil || boost.Statuses[iceSoulSealCancelledBoostStatus] != 0 {
						t.Fatal("payment or cancellation leaked past the spell battle")
					}
					act(0, ActionMessage{Action: "end_turn"})
					act(1, ActionMessage{Action: "end_turn"})
				} else if len(p.Hand) != hand || p.Hero.UsedThisTurn != 0 {
					t.Fatal("a later use of the same kind drew again")
				}
			}
		})
	}
}

func TestOrinCounteredAdditionalAttackBoost(t *testing.T) {
	e, _, ice, _ := iceBoostDuel(t, 1)
	p := e.State.Players[0]
	top := addOrinForReaction(t, e, 0)
	p.Elements[model.ElementAir] = 5
	main := readySkill(baseCard(t, "3321002"), 0)
	boost := readySkill(baseCard(t, "3221001"), 0)
	p.Skills[0], p.Skills[1] = main, boost
	seal := setBoostCounter(t, e, 1, 0)
	startIceOnAttack(t, e, main, ice)
	requireIceBoost(t, e, 0, 0, boost.InstanceID)
	resolvePendingSelection(t, e, 0, boost.InstanceID)
	resolvePendingSelection(t, e, 1, seal.InstanceID)
	if s := e.State.PendingSpell; s == nil || s.TotalPower != 0 || len(s.BoostSkills) != 0 || e.State.PendingAction != nil {
		t.Fatal("countered additional boost must leave only the nullified main spell")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	checkOrinReaction(t, e, 0, top, true)
	if boost.usePayment != nil || p.SpellsCastByNumberThisTurn[boost.Card.Number] != 1 {
		t.Fatal("additional boost must be counted and cleaned up exactly once")
	}
}

func TestOrinKeepsLaterBoostAfterEarlierCancellation(t *testing.T) {
	e, _, ice, _ := iceBoostDuel(t, 1)
	p := e.State.Players[0]
	setAllElements(p, 20)
	top := addOrinForReaction(t, e, 0)
	main := readySkill(baseCard(t, "3321002"), 0)
	early := readySkill(baseCard(t, "3421008"), 0) // 灵媒
	later := readySkill(baseCard(t, "3221001"), 0) // 幻变
	p.Skills[0], p.Skills[1], p.Skills[2] = main, early, later
	seal := setBoostCounter(t, e, 1, 0)
	if err := e.HandleAction(0, modifierAttack(main, early)); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1, seal.InstanceID)
	if err := e.HandleAction(1, ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": ice.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	requireIceBoost(t, e, 0, 0, later.InstanceID)
	resolvePendingSelection(t, e, 0, later.InstanceID)
	s := e.State.PendingSpell
	if s == nil || len(s.BoostSkills) != 1 || s.BoostSkills[0] != later || s.TotalPower != later.Card.Power {
		t.Fatal("only the later boost should contribute power")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	checkOrinReaction(t, e, 0, top, true)
	if p.Hero.Statuses["orin_seen_skill_kind:灵媒"] != 1 || p.Hero.Statuses["orin_seen_skill_kind:幻变"] != 1 ||
		early.usePayment != nil || later.usePayment != nil {
		t.Fatal("both committed boosts must consume their first use and finish cleanup")
	}
}

func TestCounteredAttackBoostDoesNotSkipNextCounterOrApplyHitEffects(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	for _, player := range e.State.Players {
		setAllElements(player, 20)
	}
	target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	main := readySkill(baseCard(t, "3221003"), 0)
	first := readySkill(baseCard(t, "3221111"), 0)  // Would add freeze to a water spell.
	second := readySkill(baseCard(t, "3421008"), 0) // Would add one attack.
	last := readySkill(baseCard(t, "3521009"), 0)   // Power 6 is outside the seal's range.
	p.Skills[0], p.Skills[1], p.Skills[2], p.Skills[3] = main, first, second, last
	one := setBoostCounter(t, e, 1, 0)
	two := setBoostCounter(t, e, 1, 1)
	if err := e.HandleAction(0, modifierAttack(main, first, second, last)); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1, one.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "counter_trigger" || pa.Context["source"].(map[string]any)["instance_id"] != second.InstanceID {
		t.Fatal("the second seal must be offered against the next eligible boost")
	}
	resolvePendingSelection(t, e, 1, two.InstanceID)
	s := e.State.PendingSpell
	if s == nil || len(s.BoostSkills) != 1 || s.BoostSkills[0] != last || s.TotalPower != main.Card.Power+last.Card.Power {
		t.Fatal("canceling one boost skipped or displaced a later source")
	}
	before := target.CurrentLife
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != before-main.Card.Attack || target.Statuses[StatusFreeze] > 0 {
		t.Fatalf("canceled boost modified hit, life=%d statuses=%v", target.CurrentLife, target.Statuses)
	}
	for _, card := range []*CardInstance{first, second, last} {
		if card.usePayment != nil || p.SpellsCastByNumberThisTurn[card.Card.Number] != 1 {
			t.Fatalf("incorrect use lifecycle for %s", card.Card.Name)
		}
	}
}
