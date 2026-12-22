package game

import (
	"eraofarcane/model"
	"testing"
)

func iceBoostDuel(t *testing.T, iceOwner int) (*Engine, *CardInstance, *CardInstance, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	for _, p := range e.State.Players {
		p.Elements[model.ElementFire] = 10
		p.Elements[model.ElementWater] = 10
	}
	main := readySkill(baseCard(t, "3121001"), 0)
	ice := readySkill(baseCard(t, "3221008"), iceOwner)
	e.State.Players[0].Skills[0] = main
	e.State.Players[iceOwner].Skills[4] = ice
	target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	return e, main, ice, target
}

func startIceOnAttack(t *testing.T, e *Engine, main, ice *CardInstance, boosts ...*CardInstance) {
	t.Helper()
	if err := e.HandleAction(0, modifierAttack(main, boosts...)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": ice.InstanceID}}); err != nil {
		t.Fatal(err)
	}
}

func requireIceBoost(t *testing.T, e *Engine, player, power int, ids ...string) {
	t.Helper()
	pa := e.State.PendingAction
	if pa == nil || pa.Type != "ice_dissolve_boost" || pa.PlayerID != player || pa.MinSelect != 0 || pa.MaxSelect != 1 || pa.Context["power"] != power || len(pa.Candidates) != len(ids) {
		t.Fatalf("expected ice boost choice for player %d at %d power, got %+v", player, power, pa)
	}
	for _, id := range ids {
		if !candidateContains(pa.Candidates, id) {
			t.Errorf("missing boost %s", id)
		}
	}
}

func TestIceDissolveAttackContinueAfterChoiceWithMoonlitSpirit(t *testing.T) {
	e, main, ice, target := iceBoostDuel(t, 1)
	p := e.State.Players[0]
	aura := placeUnit(baseCard(t, "1521101"), 0, 1, 0, e)
	first, next := readySkill(main.Card, 0), readySkill(main.Card, 0)
	p.Skills[1], p.Skills[2] = first, next
	p.Skills[3] = readySkill(baseCard(t, "3121012"), 0) // Defense only.
	scroll := NewCardInstance(baseCard(t, "2121112"), 0, 1)
	p.Hand = []*CardInstance{scroll}
	startIceOnAttack(t, e, main, ice, first)
	spell := e.State.PendingSpell
	if spell.TotalPower != 10 {
		t.Fatalf("initial power = %d", spell.TotalPower)
	}
	resolvePendingSelection(t, e, 1, first.InstanceID)
	requireIceBoost(t, e, 0, 5, next.InstanceID, scroll.InstanceID)
	before := p.Elements[model.ElementFire]
	for _, bad := range []map[string]any{
		{"selected": []any{main.InstanceID}},
		{"selected": []any{first.InstanceID}},
		{"selected": []any{next.InstanceID, next.InstanceID}},
		{"selected": []any{next.InstanceID}, "payment": map[string]any{"水": 1}},
		{"selected": []any{next.InstanceID}, "overexert_ids": []any{aura.InstanceID}},
	} {
		if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: bad}); err == nil {
			t.Fatalf("invalid continuation accepted: %v", bad)
		}
		if p.Elements[model.ElementFire] != before || next.IsHorizontal || spell.TotalPower != 5 {
			t.Fatal("invalid continuation changed the battle")
		}
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err == nil {
		t.Fatal("defense cannot interrupt boost choice")
	}
	resolvePendingSelection(t, e, 0, next.InstanceID)
	requireIceBoost(t, e, 0, 10, scroll.InstanceID)
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{next.InstanceID}}}); err == nil {
		t.Fatal("accepted the same boost twice")
	}
	resolvePendingSelection(t, e, 0, scroll.InstanceID)
	if e.State.PendingAction != nil || e.State.Phase != PhaseDefenseWindow || spell.TotalPower != 15 || len(spell.BoostSkills) != 3 || len(spell.PowerSources) != 4 {
		t.Fatalf("boosted attack did not return to defense: %+v", spell)
	}
	for i, source := range spell.PowerSources {
		if source.IsMain != (i == 0) || (i == 1 && source.Power != 0) || (i != 1 && source.Power != 5) {
			t.Fatalf("wrong source power or main role: %+v", spell.PowerSources)
		}
	}
	if p.Elements[model.ElementFire] != before-3 || !next.IsHorizontal || len(p.Hand) != 0 || p.graveyardCard(scroll.InstanceID) == nil || aura.Statuses[moonlitSpiritAuraSpentStatus] != 0 {
		t.Fatal("incorrect payment, card placement or early aura expiration")
	}
	if p.SpellsCastByNumberThisTurn[main.Card.Number] != 3 || p.SpellsCastByNumberThisTurn[scroll.Card.Number] != 1 {
		t.Errorf("expected each use once: %v", p.SpellsCastByNumberThisTurn)
	}
	life := target.CurrentLife
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	// The scroll contributed power only. It was never a second main attack.
	if aura.Statuses[moonlitSpiritAuraSpentStatus] != 1 || target.CurrentLife != life-1 || target.Statuses[StatusBurn] != 0 {
		t.Fatalf("spell or aura resolved incorrectly: target=%d burn=%d aura=%d", target.CurrentLife, target.Statuses[StatusBurn], aura.Statuses[moonlitSpiritAuraSpentStatus])
	}
}

func TestIceDissolveAttackOptionalAndAffordable(t *testing.T) {
	for _, fire := range []int{1, 2} {
		e, main, ice, _ := iceBoostDuel(t, 1)
		p := e.State.Players[0]
		p.Elements[model.ElementFire] = fire
		next := readySkill(main.Card, 0)
		p.Skills[1] = next
		startIceOnAttack(t, e, main, ice)
		if fire == 2 {
			requireIceBoost(t, e, 0, 0, next.InstanceID)
			resolvePendingSelection(t, e, 0)
		}
		if e.State.PendingAction != nil || e.State.Phase != PhaseDefenseWindow || next.IsHorizontal || e.State.PendingSpell.TotalPower != 0 || p.Elements[model.ElementFire] != fire-1 {
			t.Fatal("decline or no affordable boost must leave a zero-power attack pending")
		}
	}
}

func TestIceDissolveDefenseKeepsOneMainAndCanOverexert(t *testing.T) {
	for _, use := range []bool{false, true} {
		e, attack, _, target := iceBoostDuel(t, 0)
		p := e.State.Players[1]
		life := target.CurrentLife
		main := readySkill(baseCard(t, "3121001"), 1)
		next := readySkill(baseCard(t, "3121012"), 1)
		p.Skills[0], p.Skills[1] = main, next
		p.Elements[model.ElementFire] = 1
		setElementsGain(target, map[string]int{model.ElementFire: 1})
		if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
			t.Fatal(err)
		}
		if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}}}); err != nil {
			t.Fatal(err)
		}
		resolvePendingSelection(t, e, 0, main.InstanceID)
		requireIceBoost(t, e, 1, 0, next.InstanceID)
		if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{next.InstanceID}}}); err == nil {
			t.Fatal("accepted another main")
		}
		if err := e.HandleAction(1, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{next.InstanceID}}}); err == nil || next.IsHorizontal {
			t.Fatal("accepted unaffordable boost")
		}
		if use {
			if err := e.HandleAction(1, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{next.InstanceID}, "overexert_ids": []any{target.InstanceID}}}); err != nil {
				t.Fatal(err)
			}
		} else {
			resolvePendingSelection(t, e, 1)
		}
		if e.State.PendingSpell != nil || e.State.PendingAction != nil || next.IsHorizontal != use || target.IsHorizontal != use || (target.CurrentLife == life) != use {
			t.Fatalf("defense did not settle once, use=%t target=%d", use, target.CurrentLife)
		}
		event := displaySpellEvent(t, e, "defense_attempt")
		sources := event["power_sources"].([]SpellPowerSource)
		if !sources[0].IsMain || sources[0].Power != 0 || len(sources) > 2 || (use && (len(sources) != 2 || sources[1].IsMain || sources[1].Power != 3 || event["overexerted"] != 1)) {
			t.Errorf("wrong defense sources: %+v", sources)
		}
	}
}

func TestIceDissolveCounteredLateBoostKeepsMainZero(t *testing.T) {
	e, main, ice, _ := iceBoostDuel(t, 1)
	p := e.State.Players[0]
	boost, next := readySkill(main.Card, 0), readySkill(main.Card, 0)
	p.Skills[1], p.Skills[2] = boost, next
	counter := NewCardInstance(baseCard(t, "2221112"), 1, 1)
	counter.IsSetCounter = true
	e.State.Players[1].Equipment[0] = counter
	startIceOnAttack(t, e, main, ice)
	requireIceBoost(t, e, 0, 0, boost.InstanceID, next.InstanceID)
	resolvePendingSelection(t, e, 0, boost.InstanceID)
	resolvePendingSelection(t, e, 1, counter.InstanceID)
	if boost.Statuses[iceSoulSealCancelledBoostStatus] != 0 {
		t.Fatal("counter left a permanent marker on the canceled boost")
	}
	requireIceBoost(t, e, 0, 0, next.InstanceID)
	resolvePendingSelection(t, e, 0, next.InstanceID)
	spell := e.State.PendingSpell
	if spell.TotalPower != 3 || len(spell.BoostSkills) != 1 || spell.BoostSkills[0] != next || spell.PowerSources[0].Power != 0 {
		t.Fatalf("counter restored dissolved power or removed another source: %+v", spell)
	}
}

func TestIceDissolveDefenseBoostCounterDoesNotFinishEarly(t *testing.T) {
	e, attack, _, target := iceBoostDuel(t, 0)
	life := target.CurrentLife
	main := readySkill(attack.Card, 1)
	boost := readySkill(attack.Card, 1)
	next := readySkill(attack.Card, 1)
	p := e.State.Players[1]
	p.Skills[0], p.Skills[1] = main, boost
	target.BoundSkills = []*CardInstance{next}
	counter := NewCardInstance(baseCard(t, "2221112"), 0, 1)
	counter.IsSetCounter = true
	e.State.Players[0].Equipment[0] = counter
	if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, main.InstanceID)
	requireIceBoost(t, e, 1, 0, boost.InstanceID, next.InstanceID)
	resolvePendingSelection(t, e, 1, boost.InstanceID)
	resolvePendingSelection(t, e, 0, counter.InstanceID)
	requireIceBoost(t, e, 1, 0, next.InstanceID)
	resolvePendingSelection(t, e, 1, next.InstanceID)
	if target.CurrentLife != life || !next.IsHorizontal || !boost.IsHorizontal || e.State.PendingSpell != nil || p.Elements[model.ElementFire] != 7 {
		t.Fatal("expected two paid boosts with only the second effective")
	}
	if p.SpellsCastByNumberThisTurn[main.Card.Number] != 3 {
		t.Fatal("use counts must include the canceled boost exactly once")
	}
	events := 0
	for _, event := range e.log {
		if event.Type == "defense_attempt" {
			events++
			sources := event.Data["power_sources"].([]SpellPowerSource)
			if len(sources) != 2 || sources[0].Power != 0 || sources[1].InstanceID != next.InstanceID || sources[1].Power != 3 {
				t.Errorf("incorrect defense breakdown: %+v", sources)
			}
		}
	}
	if events != 1 {
		t.Errorf("defense resolved %d times", events)
	}
}
