package game

import (
	"slices"
	"testing"

	"eraofarcane/model"
)

func encounterSetup(t *testing.T, first int, config AdventureConfig) *Engine {
	t.Helper()
	setupBaseCardSmokeSuite(t)
	e := NewEngineWithSeed("encounters", nil, 13)
	deck := &model.Deck{
		HeroID: "4511003", MainDeck: slices.Repeat([]string{"1521001"}, 30),
		SkillPool: []string{"3221002", "3621008", "3621105", "3621003", "3621010", "3621102"},
	}
	if err := e.SetupAdventureGame([2]MatchSeat{{Deck: deck}, {Deck: deck}}, first, config); err != nil {
		t.Fatal(err)
	}
	e.State.HandLimit = 30
	return e
}

func encounterKeep(t *testing.T, e *Engine) {
	t.Helper()
	for seat := range 2 {
		adventureAction(t, e, seat, "mulligan", map[string]any{"keep": true})
	}
}

func encounterPassRound(t *testing.T, e *Engine) {
	t.Helper()
	adventureAction(t, e, e.State.CurrentTurn, "end_turn", nil)
	adventureAction(t, e, e.State.CurrentTurn, "end_turn", nil)
}

func encounterIntent(t *testing.T, e *Engine, turn int, targets ...string) map[string]any {
	t.Helper()
	var intent map[string]any
	for seat := range 2 {
		intent, _ = adventureView(t, e, seat)["intent"].(map[string]any)
		if intent == nil || intent["turn"] != turn || intent["title"] == "" || intent["text"] == "" ||
			!slices.Equal(intent["targets"].([]string), targets) {
			t.Fatalf("seat %d: wanted forecast for turn %d and targets %v, got %v", seat, turn, targets, intent)
		}
	}
	return intent
}

func TestAdventureEncounterOpeningSkill(t *testing.T) {
	for node, number := range map[string]string{
		"shoal": "3221002", "bones": "3621008", "echo": "3621105", "pillars": "3621003", "gate": "3621010",
	} {
		t.Run(node, func(t *testing.T) {
			e := encounterSetup(t, 0, AdventureConfig{Node: node})
			p, b := e.State.Players[0], e.State.Players[1]
			if intent := encounterIntent(t, e, 1); intent["card"] != number {
				t.Fatalf("missing opening forecast %v", intent)
			}
			encounterKeep(t, e)
			if b.Skills[0] != nil {
				t.Fatal("foe learned before its first turn")
			}
			pool := slices.Clone(b.SkillPool)
			adventureAction(t, e, 0, "end_turn", nil)
			learned := b.Skills[0]
			if learned == nil || learned.Card.Number != number || !learned.IsHorizontal || !slices.Contains(pool, learned) ||
				slices.Contains(b.SkillPool, learned) || len(b.SkillPool) != len(pool)-1 || p.Skills[0] != nil {
				t.Fatalf("skill did not enter normally from the enemy pool: %+v", learned)
			}
			if !slices.ContainsFunc(e.log, func(event GameEvent) bool {
				return event.Type == "adventure" && event.Player == -1 && event.Data["kind"] == "encounter" &&
					event.Data["turn"] == 1 && event.Data["message"] != ""
			}) {
				t.Fatal("missing public encounter log")
			}
			encounterPassRound(t, e)
			if learned.IsHorizontal || b.Skills[1] != nil {
				t.Fatal("opening skill did not ready normally or learned twice")
			}
		})
	}
}

func TestAdventureEncounterKnightFeedsFury(t *testing.T) {
	e := encounterSetup(t, 1, AdventureConfig{Node: "bones"})
	encounterKeep(t, e)
	b := e.State.Players[1]
	front := placeUnit(baseCard(t, "1621008"), 1, 1, 0, e)
	encounterPassRound(t, e)
	knight := b.Units[1][2]
	if knight == nil || knight.Card.Number != "1621011" || b.Units[1][0] != front || b.Units[1][1] != b.Hero {
		t.Fatal("summon overwrote an occupied position or left the middle column")
	}
	before := e.currentSpellPower(b.Skills[0])
	e.dealDamage(knight, 99, 0)
	resolvePendingSelection(t, e, 1, knight.InstanceID)
	resolvePendingSelection(t, e, 1, positionSelectionID(Position{Col: 0, Row: 0}))
	if e.currentSpellPower(b.Skills[0]) != before+1 || !sameCardInstance(knight, b.Units[0][0]) ||
		cardHasActiveDeathrattle(b.Units[0][0]) {
		t.Fatal("the summoned knight did not feed fury and revive once")
	}
}

func TestAdventureEncounterWeakenForecastAndTieBreak(t *testing.T) {
	e := encounterSetup(t, 1, AdventureConfig{Node: "echo", Relics: []string{"flask"}})
	encounterKeep(t, e)
	adventureAction(t, e, 1, "end_turn", nil)
	p := e.State.Players[0]
	encounterIntent(t, e, 2)
	a, b, c := readySkill(baseCard(t, "3521002"), 0), readySkill(baseCard(t, "3521003"), 0), readySkill(baseCard(t, "3521004"), 0)
	p.Skills[0], p.Skills[1], p.Skills[2], p.Skills[3] = a, b, c, readySkill(baseCard(t, "3521001"), 0)
	b.IsHorizontal = true
	encounterIntent(t, e, 2, c.InstanceID)
	a.PowerBonus = 1 // same current power as C, earlier slot
	encounterIntent(t, e, 2, a.InstanceID)["targets"].([]string)[0] = "tampered"
	encounterIntent(t, e, 2, a.InstanceID)
	adventureAction(t, e, 0, "end_turn", nil)
	if e.relicAvailable("flask") || a.Statuses[StatusWeaken] != 0 {
		t.Fatal("the first curse bypassed the flask")
	}
	encounterPassRound(t, e)
	adventureAction(t, e, 1, "end_turn", nil)
	a.IsHorizontal, b.IsHorizontal, c.IsHorizontal = true, true, true
	encounterIntent(t, e, 4, b.InstanceID)
	adventureAction(t, e, 0, "end_turn", nil)
	if b.Statuses[StatusWeaken] != 1 || a.Statuses[StatusWeaken] != 0 || c.Statuses[StatusWeaken] != 0 ||
		adventureView(t, e, 0)["intent"] != nil {
		t.Fatal("second curse did not use the highest-power exhausted spell")
	}
}

func TestAdventureEncounterFrostEntryAndCrowdedRow(t *testing.T) {
	t.Run("puppet with a target", func(t *testing.T) {
		e := encounterSetup(t, 0, AdventureConfig{Node: "frost"})
		encounterKeep(t, e)
		target := placeUnit(baseCard(t, "1621008"), 0, 0, 0, e)
		adventureAction(t, e, 0, "end_turn", nil)
		if pa := e.State.PendingAction; pa == nil || pa.Type != "frost_puppet_freeze" || pa.PlayerID != 1 {
			t.Fatalf("missing puppet entry choice %+v", pa)
		}
		resolvePendingSelection(t, e, 1, target.InstanceID)
		if target.Statuses[StatusFreeze] != 1 || e.State.PendingAction != nil || e.State.Phase != PhaseMain {
			t.Fatal("puppet entry did not resume the enemy turn")
		}
	})
	e := encounterSetup(t, 1, AdventureConfig{Node: "frost", Relics: []string{"mantle"}})
	encounterKeep(t, e)
	if puppet := e.State.Players[1].Units[1][0]; puppet == nil || puppet.Card.Number != "1221004" || e.State.PendingAction != nil {
		t.Fatal("no target should not block the opening summon")
	}
	encounterIntent(t, e, 3)
	encounterPassRound(t, e)
	adventureAction(t, e, 1, "end_turn", nil)
	dummy := baseCard(t, "1621008")
	left, right := placeUnit(dummy, 0, 0, 0, e), placeUnit(dummy, 0, 2, 0, e)
	backL, backR := placeUnit(dummy, 0, 0, 2, e), placeUnit(dummy, 0, 2, 2, e)
	encounterIntent(t, e, 3, left.InstanceID, right.InstanceID)
	adventureAction(t, e, 0, "end_turn", nil)
	if e.relicAvailable("mantle") || left.Statuses[StatusFreeze] != 0 || right.Statuses[StatusFreeze] != 1 ||
		backL.Statuses[StatusFreeze] != 0 || backR.Statuses[StatusFreeze] != 0 {
		t.Fatal("front row tie-break or first status relic failed")
	}
	backM := placeUnit(dummy, 0, 1, 2, e)
	encounterIntent(t, e, 5, backL.InstanceID, backM.InstanceID, backR.InstanceID)
	encounterPassRound(t, e)
	encounterPassRound(t, e)
	for _, unit := range []*CardInstance{backL, backM, backR} {
		if unit.Statuses[StatusFreeze] != 1 {
			t.Fatal("not every companion on the most crowded row was frozen")
		}
	}
	if e.State.Players[0].Hero.Statuses[StatusFreeze] != 0 || adventureView(t, e, 0)["intent"] != nil {
		t.Fatal("the hero was frozen or the forecast outlived its schedule")
	}
}

func TestAdventureEncounterReservesAndBlockedRow(t *testing.T) {
	e := encounterSetup(t, 1, AdventureConfig{Node: "pillars"})
	encounterKeep(t, e)
	blocker := placeUnit(baseCard(t, "1621008"), 1, 1, 2, e)
	encounterPassRound(t, e)
	b := e.State.Players[1]
	if hunter := b.Units[0][2]; hunter == nil || hunter.Card.Number != "1621106" || b.Units[1][2] != blocker {
		t.Fatal("soul hunter did not take the next open back row slot")
	}
	e = encounterSetup(t, 1, AdventureConfig{Node: "gate"})
	encounterKeep(t, e)
	encounterPassRound(t, e)
	b = e.State.Players[1]
	slave := b.Units[1][0]
	if slave == nil || slave.Card.Number != "1621008" {
		t.Fatal("no sacrifice on the gate's second turn")
	}
	setAllElements(b, 10)
	hero := e.State.Players[0].Hero
	before := hero.CurrentLife
	adventureAction(t, e, 1, "cast_spell", map[string]any{"instance_id": b.Skills[0].InstanceID, "target_type": "none"})
	resolvePendingSelection(t, e, 1, slave.InstanceID)
	resolvePendingSelection(t, e, 1, hero.InstanceID)
	if hero.CurrentLife != before-slave.Card.Life || b.Units[1][0] != nil {
		t.Fatal("the reinforcement could not be sacrificed to blood demon blast")
	}
	for col := range b.Units {
		placeUnit(baseCard(t, "1621008"), 1, col, 0, e)
	}
	occupied := b.Units
	encounterIntent(t, e, 4)
	encounterPassRound(t, e)
	encounterPassRound(t, e)
	if b.Units != occupied || adventureView(t, e, 0)["intent"] != nil {
		t.Fatal("a blocked reinforcement must expire without displacing any unit")
	}
}

func TestAdventureEncounterBridgeTwoEqualBlades(t *testing.T) {
	e := adventureSetup(t, 1, AdventureConfig{Node: "bridge"})
	e.State.HandLimit = 30
	p := e.State.Players[0]
	encounterIntent(t, e, 2, p.Hero.InstanceID)
	encounterKeep(t, e)
	for _, turn := range []int{2, 4} {
		adventureAction(t, e, 1, "end_turn", nil)
		encounterIntent(t, e, turn, p.Hero.InstanceID)
		if e.adventure.warning != 5 {
			t.Fatal("bridge warning must stay at 5")
		}
		adventureAction(t, e, 0, "end_turn", nil)
		if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != 5 || spell.Skill.Card.Attack != 2 {
			t.Fatalf("wrong bridge blade %v", spell)
		}
		adventureAction(t, e, 0, "no_defend", nil)
		encounterPassRound(t, e)
	}
	if p.Hero.CurrentLife != 2 || adventureView(t, e, 0)["intent"] != nil || e.adventureBladeTurn() {
		t.Fatal("bridge should stop after two blades")
	}
}

func TestAdventureEncounterEmberAltarBetweenBlades(t *testing.T) {
	for _, tc := range []struct {
		name     string
		hard     bool
		forecast []int
	}{
		{"ordinary", false, []int{2, 2, 4, 4, 6, 6}},
		{"embers", true, []int{1, 2, 3, 4, 6, 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := encounterSetup(t, 0, AdventureConfig{Node: "altar", Aid: true, Hard: tc.hard})
			p, b := e.State.Players[0], e.State.Players[1]
			if got := adventureView(t, e, 0)["intent"].(map[string]any)["turn"]; got != tc.forecast[0] {
				t.Fatalf("incorrect opening forecast %v", got)
			}
			encounterKeep(t, e)
			for i, next := range tc.forecast {
				turn := i + 1
				if next%2 == 0 {
					if view := encounterIntent(t, e, next, p.Hero.InstanceID); view["card"] != nil || view["title"] != "归剑" {
						t.Fatalf("blade forecast leaked a hard-only encounter %v", view)
					}
				} else {
					number := map[int]string{1: "3621102", 3: "1621107"}[next]
					if view := encounterIntent(t, e, next); view["card"] != number {
						t.Fatalf("wrong hard encounter %v", view)
					}
				}
				if turn == 4 {
					adventureAction(t, e, 0, "adventure_aid", map[string]any{"enabled": true})
				}
				adventureAction(t, e, 0, "end_turn", nil)
				switch turn {
				case 1:
					spell := b.Skills[0]
					if tc.hard && (spell == nil || spell.Card.Number != "3621102" || !spell.IsHorizontal) ||
						!tc.hard && spell != nil {
						t.Fatalf("unexpected opening skill %+v", spell)
					}
				case 3:
					unit := b.Units[1][0]
					if tc.hard && (unit == nil || unit.Card.Number != "1621107") || !tc.hard && unit != nil {
						t.Fatalf("unexpected front line %+v", unit)
					}
				case 2, 6:
					if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != turn+3 || spell.Target.lockedUnit != p.Hero {
						t.Fatalf("altered blade timing or power %+v", spell)
					}
					adventureAction(t, e, 0, "no_defend", nil)
				case 4:
					if e.State.PendingSpell != nil || e.AdventureAidIndex() != 2 || e.adventure.Aid {
						t.Fatal("intervening events changed the intercepted blade")
					}
				}
				adventureAction(t, e, 1, "end_turn", nil)
			}
			if adventureView(t, e, 0)["intent"] != nil || p.Hero.CurrentLife != p.Hero.Card.Life-4 || e.adventure.blade != 3 {
				t.Fatal("altar schedule continued beyond its three blades")
			}
		})
	}
}
