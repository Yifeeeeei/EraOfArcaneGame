package game

import (
	"testing"

	"eraofarcane/cards"
	"eraofarcane/model"
)

// Victory alone would not catch an incorrect answer to the reset question:
// the script never asks the opponent to pay to defend the last two spells.
func TestTimingLessonCheckpoints(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	SetCardDB(cards.PlayableCardDB)
	RegisterAllCardEffects()
	e := NewEngine("timing-checkpoints", nil)
	if err := e.SetupTutorialLesson("学员", "timing-v1"); err != nil {
		t.Fatal(err)
	}
	p, enemy := e.State.Players[0], e.State.Players[1].Hero
	var prayer, frozen, missedReset, ultimate bool
	for _, step := range e.tutorial.steps {
		if err := e.HandleAction(step.player, e.tutorialStepAction(step)); err != nil {
			t.Fatalf("%s: %v", step.title, err)
		}
		switch {
		case step.action == "consume" && step.card == "lotus":
			prayer = p.Elements[model.ElementWater] == 2 && p.Hero.CurrentLife == 5 && p.Hero.Statuses[StatusFreeze] == 0
		case step.question != nil:
			frozen = enemy.Statuses[StatusFreeze] == 1 && !enemy.IsHorizontal
		case step.action == "resolve_action" && step.card == "secondDiscard":
			missedReset = e.State.CurrentTurn == 0 && enemy.IsHorizontal && enemy.Statuses[StatusFreeze] == 0
		case step.action == "use_ability":
			ultimate = p.Hero.IsHorizontal && enemy.CurrentLife == 2 && enemy.Statuses[StatusFreeze] == 1 &&
				e.State.PendingAction != nil && e.State.PendingAction.Type == "sophia_thaw_strike"
		}
	}
	if !prayer || !frozen || !missedReset || !ultimate || enemy.CurrentLife != 0 {
		t.Fatalf("prayer=%v frozen=%v missedReset=%v ultimate=%v enemy life=%d", prayer, frozen, missedReset, ultimate, enemy.CurrentLife)
	}
}
