package game

import (
	"maps"
	"testing"

	"eraofarcane/model"
)

func TestEnhancedBotLearningPreservesPrintedAndCastCosts(t *testing.T) {
	for _, tc := range []struct {
		number string
		bonus  BotEnhancement
		cost   map[string]int
	}{
		{"3411102", BotCorrosion, map[string]int{model.ElementEarth: 3, model.ElementShadow: 1}},
		{"3611101", BotRedMoon, map[string]int{model.ElementShadow: 0}},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			p.IsBot, p.botEnhancement = true, tc.bonus
			skill := readySkill(baseCard(t, tc.number), 0)
			printed := maps.Clone(skill.Card.ElementsCost)
			p.SkillPool = []*CardInstance{skill}
			p.Elements = maps.Clone(tc.cost)
			action := ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": skill.InstanceID}}
			if tc.bonus == BotCorrosion {
				p.Elements[model.ElementEarth], p.Elements[model.ElementShadow] = 4, 0
				if err := e.HandleAction(0, action); err == nil || p.Elements[model.ElementEarth] != 4 {
					t.Fatal("blood sand must still require one shadow")
				}
				p.Elements = maps.Clone(tc.cost)
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			if p.Skills[0] != skill || totalElementCost(p.Elements) != 0 || !maps.Equal(skill.Card.ElementsCost, printed) {
				t.Fatalf("wrong entry payment or changed definition: %v, %v", p.Elements, skill.Card.ElementsCost)
			}
			if cost := e.effectiveSkillUseCost(p, skill); !maps.Equal(cost, skill.Card.ElementsExpense) {
				t.Fatalf("cast cost %v, want %v", cost, skill.Card.ElementsExpense)
			}
		})
	}
}

func TestEnhancedRedMoonCooldownStacksWithProphetOnEveryCast(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	p.IsBot, p.botEnhancement = true, BotRedMoon
	moon := readySkill(baseCard(t, "3611101"), 0)
	p.Skills[0] = moon
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": moon.InstanceID, "target_type": "none"}}
	if err := e.HandleAction(0, cast); err == nil {
		t.Fatal("a free learn must not grant a free cast")
	}
	checkCast := func(want int) {
		t.Helper()
		p.Elements[model.ElementShadow] = 1
		if err := e.HandleAction(0, cast); err != nil {
			t.Fatal(err)
		}
		if moon.Statuses[StatusCooldown] != want || p.NextRedMoonCooldown != 0 || p.Elements[model.ElementShadow] != 0 {
			t.Fatalf("cooldown %d, want %d, pending discount %d, elements %v", moon.Statuses[StatusCooldown], want, p.NextRedMoonCooldown, p.Elements)
		}
		e.resetCardOrientations(p)
		e.processEndOfTurnStatuses(p)
		e.processAbilityDurations(p)
		if moon.IsHorizontal != (want > 0) {
			t.Fatalf("unexpected orientation after cooldown %d", want)
		}
		e.resetCardOrientations(p)
	}
	checkCast(1)
	prophet := placeUnit(baseCard(t, "1621111"), 0, 0, 0, e)
	e.triggerEffects(TriggerOnEnter, prophet, nil, nil)
	checkCast(0)
	checkCast(1)
}

func TestPracticeBonusesExcludedFromHumansAndAdventure(t *testing.T) {
	deck := setupCoreRulesEngine(t).State.Players[0].DeckDef
	seats := [2]MatchSeat{
		{Deck: deck, Enhancement: BotCorrosion},
		{Deck: deck, IsBot: true, Enhancement: BotRedMoon},
	}
	e := NewEngineWithSeed("duel", nil, 13)
	if err := e.SetupDuelGame(seats, 0); err != nil {
		t.Fatal(err)
	}
	if e.State.Players[0].botEnhancement != "" || e.State.Players[1].botEnhancement != BotRedMoon {
		t.Fatal("a human seat must never gain a practice bonus")
	}
	e = NewEngineWithSeed("adventure", nil, 13)
	seats[1].DreamWaterChallenge = true
	if err := e.SetupAdventureGame(seats, 0, AdventureConfig{Node: "bridge"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range e.State.Players {
		if p.botEnhancement != "" || p.dreamWaterChallenge {
			t.Fatal("adventure inherited practice bonuses")
		}
	}
}
