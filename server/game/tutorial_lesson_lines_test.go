package game

import (
	"testing"

	"eraofarcane/cards"
)

// A victory alone would not catch a splash that also hits the diagonal,
// or a change that lets a single-target spell bypass this formation.
func TestLinesLessonFrontRowAndSplash(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	SetCardDB(cards.PlayableCardDB)
	RegisterAllCardEffects()
	e := NewEngine("lesson-formation", nil)
	if err := e.SetupTutorialLesson("学员", "lines-v1"); err != nil {
		t.Fatal(err)
	}
	foe := e.State.Players[1]
	casts := 0
	for _, step := range e.tutorial.steps {
		if err := e.HandleAction(step.player, e.tutorialStepAction(step)); err != nil {
			t.Fatalf("%s: %v", step.title, err)
		}
		if step.player != 1 || step.action != "no_defend" {
			continue
		}
		casts++
		diagonal := foe.Units[0][1]
		if diagonal == nil || diagonal.CurrentLife != 1 || diagonal.Statuses[StatusFreeze] != 0 {
			t.Fatal("the diagonal apprentice must stay clear of the cross")
		}
		switch casts {
		case 1:
			if foe.Units[1][0] != nil || foe.Hero.CurrentLife != 3 || e.isInSpellRangeOn(0, 1, 1, 1, false) {
				t.Fatal("the gap must allow splash but still shield the hero from ordinary targeting")
			}
			guard := foe.Units[2][0]
			if foe.Units[0][0] != nil || guard == nil || guard.CurrentLife != 1 || guard.Statuses[StatusFreeze] != 1 || foe.Hero.Statuses[StatusFreeze] != 1 {
				t.Fatal("the blood puppet should fall, leaving the other guard and the hero frozen")
			}
		case 2:
			if foe.Hero.CurrentLife != 2 || foe.GetFrontRow() != 1 || !e.isInSpellRangeOn(0, 1, 1, 1, false) {
				t.Fatal("clearing both guards should bring the hero into range")
			}
			return
		}
	}
	t.Fatal("missing second splash")
}
