package game

import (
	"slices"
	"strings"
	"testing"
)

func TestCouncilSpeakerShufflesBeforePlacingMark(t *testing.T) {
	e := setupReportedBugEngine(t)
	speaker := placeUnit(baseCard(t, "1521110"), 0, 0, 0, e)
	placeUnit(baseCard(t, "1511103"), 0, 1, 0, e)
	opponent := e.State.Players[1]
	for _, number := range []string{"1021001", "1021002", "1021004", "1021005", "1021013"} {
		opponent.Deck = append(opponent.Deck, e.newCardInstance(baseCard(t, number), 1, 1))
	}
	rest := slices.Clone(opponent.Deck)
	e.triggerEffects(TriggerOnDeath, speaker, nil, nil)
	if e.State.PendingAction != nil || !slices.Equal(opponent.Deck, rest) {
		t.Fatal("a deck without a mark must be untouched")
	}

	mark := e.newCardInstance(baseCard(t, jiuxiaoMarkNumber), 1, 1)
	opponent.Deck = slices.Insert(opponent.Deck, 2, mark)
	e.rng.Seed(42)
	NewEngineWithSeed("shuffle-check", nil, 42).shuffleCards(rest)
	e.triggerEffects(TriggerOnDeath, speaker, nil, nil)
	if !slices.Equal(opponent.Deck, rest) {
		t.Fatal("only the remaining cards should be shuffled")
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "rose_prophet_reorder" || len(pa.Candidates) != 3 {
		t.Fatal("the shuffle must trigger Rose Prophet before the mark is placed")
	}
	resolvePendingSelection(t, e, 0)
	if !slices.Equal(opponent.Deck, append([]*CardInstance{mark}, rest...)) {
		t.Fatal("the mark must be placed once, above the shuffled cards")
	}
}

func TestRedHawkPromptIncludesFourCostCompanions(t *testing.T) {
	e := setupReportedBugEngine(t)
	hawk := placeUnit(baseCard(t, "1121009"), 0, 0, 0, e)
	four := e.newCardInstance(baseCard(t, "1121007"), 0, 1)
	three := e.newCardInstance(baseCard(t, "1121006"), 0, 1)
	e.State.Players[0].Deck = []*CardInstance{three, four}
	e.triggerEffects(TriggerOnEnter, hawk, nil, nil)
	pa := e.State.PendingAction
	if pa == nil || !strings.Contains(pa.Prompt, "大于等于4") || len(pa.Candidates) != 1 || pa.Candidates[0]["instance_id"] != four.InstanceID {
		t.Fatalf("Red Hawk should offer a 4-cost Fire companion: %+v", pa)
	}
	resolvePendingSelection(t, e, 0, four.InstanceID)
	checkSearchFaces(t, e, 0, hawk, four)
}

func TestThunderlightWarriorMayTakeFewerRewards(t *testing.T) {
	for _, selection := range [][]string{nil, {"attack#1"}, {"attack#0", "attack#1"}} {
		e := setupReportedBugEngine(t)
		p := e.State.Players[0]
		warrior := placeUnit(baseCard(t, "1321111"), 0, 0, 0, e)
		p.Equipment[0] = e.newCardInstance(baseCard(t, "2321104"), 0, 1)
		p.Equipment[1] = e.newCardInstance(baseCard(t, "2321105"), 0, 1)
		e.triggerEffects(TriggerOnEnter, warrior, nil, nil)
		resolvePendingSelection(t, e, 0, selection...)
		if warrior.AttackBonus != len(selection) || warrior.CurrentLife != warrior.Card.Life || e.State.PendingAction != nil || e.State.Phase != PhaseMain {
			t.Fatalf("expected only the selected rewards and no extra decision for %v", selection)
		}
	}
}
