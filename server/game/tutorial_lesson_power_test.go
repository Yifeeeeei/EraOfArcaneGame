package game

import (
	"eraofarcane/cards"
	"reflect"
	"testing"
)

// The lesson asks the learner to predict these exact numbers. A later card
// balance change can invalidate the explanation even if the player still wins.
func TestPowerLessonMatchesCombatAndBurn(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	SetCardDB(cards.PlayableCardDB)
	RegisterAllCardEffects()
	e := NewEngine("lesson-power", nil)
	if err := e.SetupTutorialLesson("学员", "power-v1"); err != nil {
		t.Fatal(err)
	}
	p, enemy := e.State.Players[0], e.State.Players[1]
	var powers, life []int
	for _, step := range e.tutorial.steps {
		a := e.tutorialStepAction(step)
		if step.player == 0 && a.Data["boost_ids"] != nil {
			// Both mains could be used alone in a normal room. In this lesson,
			// omitting a boost must not spend the cards or advance the script.
			before := e.GetStateForPlayer(0)
			solo := a
			solo.Data = copyTutorialData(a.Data)
			delete(solo.Data, "boost_ids")
			solo.Data["payment"] = map[string]any{"火": float64(2)}
			if err := e.HandleAction(0, solo); err == nil || !reflect.DeepEqual(before, e.GetStateForPlayer(0)) {
				t.Fatalf("accepted or committed an unboosted %s", step.action)
			}
		}
		before := enemy.Hero.CurrentLife
		if err := e.HandleAction(step.player, a); err != nil {
			t.Fatalf("%s: %v", step.title, err)
		}
		if enemy.Hero.CurrentLife != before {
			life = append(life, enemy.Hero.CurrentLife)
		}
		if step.action == "cast_spell" {
			if e.State.PendingSpell == nil {
				t.Fatal("missing defense window")
			}
			powers = append(powers, e.State.PendingSpell.TotalPower)
		}
		if step.player == 0 && step.action == "defend" {
			if p.Hero.CurrentLife != 6 || enemy.Hero.Statuses[StatusBurn] != 1 {
				t.Fatal("tied defense must protect the hero and ignite the attacker")
			}
			for _, col := range []int{0, 2} {
				sprite := p.Units[col][2]
				if sprite == nil || !sprite.IsHorizontal || sprite.CurrentLife != 1 || sprite.Statuses[StatusBurn] != 0 {
					t.Fatalf("sprite in column %d must burn once on consume and stay unburned after overexertion", col)
				}
			}
		}
	}
	if !reflect.DeepEqual(powers, []int{7, 7, 4, 3}) || !reflect.DeepEqual(life, []int{4, 3, 1, 0}) {
		t.Fatalf("unexpected attack powers %v or enemy life totals %v", powers, life)
	}
}
