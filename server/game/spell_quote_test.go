package game

import (
	"testing"

	"eraofarcane/model"
)

// Exercise the projection of every printed power, including zero, with a
// reserved bonus and a debuff. A view must not consume either or alter the
// unmodified reference values used for the UI's signed differences.
func TestSupportedPowerViews(t *testing.T) {
	setupBaseCardSmokeSuite(t)
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	count := 0
	for _, card := range sortedSupportedCards(t) {
		if card.Power < 0 {
			continue
		}
		count++
		skill := readySkill(card, 0)
		ps.Skills[0], ps.Hand = nil, nil
		if isSpellScrollCard(card) {
			ps.Hand = []*CardInstance{skill}
		} else {
			ps.Skills[0] = skill
		}
		skill.Statuses[StatusWeaken] = 1
		ps.TempModifiers = []TemporaryModifier{{Type: TempModSkillPowerBonus, TargetInstanceID: skill.InstanceID, RemainingUses: 1, Amount: 3}}
		before := e.effectiveSpellPower(0, skill, nil)
		events := len(e.log)
		for range 2 {
			info := e.projectCardForPlayer(ps, skill, true)
			if info["base_power"] != card.Power || info["base_attack"] != card.Attack {
				t.Errorf("%s %s lost its printed reference stats", card.Number, card.Name)
			}
			for _, key := range []string{"power", "effective_attack_power", "effective_attack_boost_power", "effective_defense_power", "effective_defense_boost_power"} {
				if n, ok := info[key].(int); !ok || n < 0 {
					t.Errorf("%s %s: invalid %s = %v", card.Number, card.Name, key, info[key])
				}
			}
			if isCombatSpellCard(card) && card.IsSkill() && !cardImmuneToOtherEffects(skill) {
				want := e.currentSpellPower(skill, spellPowerBonuses{skill.InstanceID: 3})
				if info["next_use_power"] != want {
					t.Errorf("%s %s: reserved power=%v want %d", card.Number, card.Name, info["next_use_power"], want)
				}
			}
		}
		if len(e.log) != events || skill.IsHorizontal || skill.Statuses[StatusWeaken] != 1 || len(ps.TempModifiers) != 1 ||
			ps.TempModifiers[0].RemainingUses != 1 || e.effectiveSpellPower(0, skill, nil) != before {
			t.Errorf("%s %s: projection changed the next use", card.Number, card.Name)
		}
	}
	if count == 0 {
		t.Fatal("no cards were projected")
	}
	t.Logf("checked %d cards with printed power", count)
}

func TestSupportedAttackViews(t *testing.T) {
	setupBaseCardSmokeSuite(t)
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	direct, spells := 0, 0
	for _, card := range sortedSupportedCards(t) {
		if card.Attack < 0 {
			continue
		}
		source := NewCardInstance(card, 0, 1)
		source.AttackBonus = 1
		source.IsHorizontal = false
		ps.Skills[0], ps.Hand, ps.Equipment[0] = nil, nil, nil
		if isCombatSpellCard(card) {
			spells++
			if card.IsSkill() {
				ps.Skills[0] = source
			} else {
				ps.Hand = []*CardInstance{source}
			}
			view := e.projectCardForPlayer(ps, source, true)
			if view["base_attack"] != card.Attack || view["current_attack"] != view["attack"] {
				t.Errorf("%s %s: mismatch between printed and current attack fields: %v/%v/%v", card.Number, card.Name, view["base_attack"], view["attack"], view["current_attack"])
			}
			continue
		}
		direct++
		if card.IsCompanion() {
			ps.Units[0][0] = source
		} else {
			ps.Equipment[0] = source
		}
		for _, change := range []int{2, -1, -99} {
			source.TurnAttackBonus = change
			for _, own := range []bool{true, false} {
				view := e.projectCardForPlayer(ps, source, own)
				want := max(card.Attack+1+change, 0)
				if view["base_attack"] != card.Attack || view["current_attack"] != want || effectiveCurrentAttack(source) != want {
					t.Errorf("%s %s: current attack %v, want %d", card.Number, card.Name, view["current_attack"], want)
				}
			}
		}
		ps.Units[0][0] = nil
	}
	if direct == 0 || spells == 0 {
		t.Fatal("missing attack fixtures")
	}
	t.Logf("checked %d printed spell attacks and %d direct attacks", spells, direct)
}

func TestQuoteTargetBonusesAndFrontRowAttack(t *testing.T) {
	for _, tc := range []struct{ number, status string }{
		{"3121002", StatusBurn}, {"3421110", StatusPetrify}, {"3221106", StatusStealth},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e, skill := displaySpellDuel(t, tc.number)
			target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			target.Statuses[tc.status] = 1
			view := displayedSpell(t, e)
			plan, ok := view["attack_power_plan"].(*spellPowerPlan)
			if !ok || plan.ByTarget["1:0:0"] != skill.Card.Power+2 || plan.Main != skill.Card.Power || len(plan.ByTarget) != 1 {
				t.Fatalf("unexpected per-target preview: %+v", plan)
			}
			if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
				t.Fatal(err)
			}
			if got := e.State.PendingSpell.TotalPower; got != plan.ByTarget["1:0:0"] {
				t.Fatalf("declared %d, preview %+v", got, plan)
			}
		})
	}

	e, skill := displaySpellDuel(t, "3121107")
	for col := 0; col < 2; col++ {
		placeUnit(baseCard(t, "1121102"), 1, col, 0, e)
	}
	view := displayedSpell(t, e)
	if view["current_attack"] != 4 || view["attack_before_boosts"] != 2 {
		t.Fatalf("idle/against two units %v/%v", view["current_attack"], view["attack_before_boosts"])
	}
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	assertDisplayedCast(t, e, 7, 2, 7)
}

func TestScrollPowerPlanMatchesActualZoneChanges(t *testing.T) {
	for _, id := range []string{"3321102", "3321109"} {
		t.Run(id, func(t *testing.T) {
			e, main := displaySpellDuel(t, id)
			p := e.State.Players[0]
			scroll := NewCardInstance(baseCard(t, "2221008"), 0, 1)
			p.Hand = []*CardInstance{scroll}
			e.State.Players[1].Hand = nil
			p.Skills[1] = readySkill(baseCard(t, "3301001"), 0)
			p.Skills[1].Statuses[StatusAbilityDuration] = 1
			p.Skills[2] = readySkill(baseCard(t, "3321012"), 0)
			p.Skills[2].Statuses[StatusAbilityDuration] = 1
			e.State.CardEnteredGraveyardThisTurn = false
			view := displayedSpell(t, e)
			plan, ok := view["attack_power_plan"].(*spellPowerPlan)
			if !ok || len(plan.ScrollDelta) != 1 || plan.OutsideFront != 2 || e.State.CardEnteredGraveyardThisTurn || len(p.Hand) != 1 {
				t.Fatalf("expected public board aura and private scroll change: %+v", plan)
			}
			e.moveHandSpellScrollsToGraveyard(p, []*CardInstance{scroll}, "attack_boost")
			placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			target := SpellTarget{Type: "unit", Position: Position{Col: 1, Row: 1}}
			if got, want := e.effectiveSpellPower(0, main, nil, target), plan.Main+plan.ScrollDelta[0]+plan.OutsideFront; got != want {
				t.Fatalf("after scroll and off-front hit: got %d vs preview %d (%+v)", got, want, plan)
			}
		})
	}
}

func TestDefensePowerPlanQuotesOnceAndKeepsHandPrivate(t *testing.T) {
	e, main := displaySpellDuel(t, "3221004")
	p := e.State.Players[0]
	boost := readySkill(baseCard(t, "3221003"), 0)
	p.Skills[1] = boost
	e.addNextElementSpellPowerBonus(0, model.ElementWater, 2)
	attack := readySkill(baseCard(t, "3121001"), 1)
	e.State.Players[1].Skills[0] = attack
	e.State.CurrentTurn = 1
	placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	if err := e.HandleAction(1, modifierAttack(attack)); err != nil {
		t.Fatal(err)
	}
	m := displayedSpell(t, e)["defense_power_plan"].(*spellPowerPlan)
	b := e.projectCardForPlayer(p, boost, true)["defense_power_plan"].(*spellPowerPlan)
	if m.Main != main.Card.Power+2 || b.ByMain[main.InstanceID] != boost.Card.Power+4 || len(m.Charges) != 1 || len(b.Charges) != 1 || m.Charges[0] != b.Charges[0] {
		t.Fatalf("main and boost plans: %+v %+v", m, b)
	}
	if e.projectCardForPlayer(p, boost, false)["defense_power_plan"] != nil {
		t.Fatal("public view included a private plan")
	}
	want := m.Main + b.ByMain[main.InstanceID] - p.TempModifiers[m.Charges[0]].Amount
	if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	if got := displaySpellEvent(t, e, "defense_attempt")["defense_power"]; got != want {
		t.Fatalf("paid defense %v, quote %d", got, want)
	}
}
