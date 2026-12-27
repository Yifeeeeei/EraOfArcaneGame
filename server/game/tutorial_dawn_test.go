package game

import (
	"eraofarcane/cards"
	"eraofarcane/model"
	"slices"
	"testing"
)

func TestDawnDuel(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	SetCardDB(cards.PlayableCardDB)
	RegisterAllCardEffects()
	for _, reverse := range []bool{false, true} {
		e := NewEngine("dawn", nil)
		if err := e.SetupTutorialLesson("光辉", "dawn-duel"); err != nil {
			t.Fatal(err)
		}
		for _, ps := range e.State.Players {
			d := ps.DeckDef
			for _, num := range slices.Concat([]string{d.HeroID}, d.MainDeck, d.SkillPool, d.ExtraDeck) {
				if getCardDB()[num].VersionName != "基础包" {
					t.Fatalf("non-base card %s", num)
				}
			}
			if ps.Hero.CurrentLife != 6 || len(ps.Hand) != 4 || len(ps.Deck) != 26 || len(ps.SkillPool) != 10 {
				t.Fatal("expected ordinary opening")
			}
		}
		if e.State.Phase != PhaseMulligan {
			t.Fatal("skipped opening")
		}
		p, enemy := e.State.Players[0], e.State.Players[1]
		roles := e.tutorial.roles
		field := func(role string) *CardInstance {
			t.Helper()
			c := e.findFieldCardByInstance(p, roles[role])
			if c == nil {
				t.Fatalf("step %d: expected %s on field", e.tutorial.index, role)
			}
			return c
		}
		summons, blocks, passes, attacks := 0, 0, 0, 0
		for i := range e.tutorial.steps {
			s := e.tutorial.steps[i]
			if e.tutorial.index != i || e.tutorial.failure != "" {
				t.Fatalf("index=%d, step=%s, failure=%s", e.tutorial.index, s.id, e.tutorial.failure)
			}
			info := e.tutorialInfo(0).(map[string]any)
			a := e.tutorialStepAction(s)
			if s.player == 1 {
				next := e.NextTutorialOpponentAction()
				if next == nil || info["allowed"] != nil {
					t.Fatalf("step %s: expected a private opponent action", s.id)
				}
				a = *next
			} else if s.groupConsume {
				ids := info["consume_ids"].([]string)
				if reverse {
					a.Data["instance_id"] = ids[len(ids)-1]
				}
				if len(ids) == 1 && e.State.TurnNumber == 4 && p.Elements[model.ElementLight]+e.effectiveElementsGain(field(s.card))[model.ElementLight] != 6 {
					t.Fatal("blessing before tapping must fund both the wand and Light Shelter")
				}
			} else if s.action == "consume" && e.State.TurnNumber == 4 {
				// Consuming the flower early would lose one light even though
				// the source itself is legal in a normal game.
				bad := e.tutorialStepAction(s)
				bad.Data["instance_id"] = roles["flower"]
				if err := e.HandleAction(0, bad); err == nil || e.tutorial.index != i || field("flower").IsHorizontal {
					t.Fatal("premature tap advanced the lesson")
				}
			}
			if a.Action == "defend" {
				moon := field("moon")
				if e.defenseSourcePower(0, moon, []*CardInstance{moon}) != 6 {
					t.Fatal("Moonlight must have 6 power on defense")
				}
			}
			if s.player == 0 && s.action == "cast_spell" && s.card == "dawn" {
				d := field("dawn")
				if d.IsHorizontal || d.Card.Power+d.PowerBonus != 9 || d.Card.Attack+d.AttackBonus != 3 || field("sun").UltimateUsed != (attacks == 1) {
					t.Fatalf("expected ready 9/3 Dawn before attack %d", attacks+1)
				}
				attacks++
			}
			if err := e.HandleAction(s.player, a); err != nil {
				t.Fatalf("%s %s action=%s %v phase=%s elements=%v pending=%v error=%v", s.id, s.title, a.Action, a.Data, e.State.Phase, e.State.Players[s.player].Elements, e.State.PendingAction, err)
			}
			if s.player == 1 {
				if s.action == "no_defend" && (enemy.Hero.CurrentLife != 6-3*attacks || enemy.Units[1][0] != nil || enemy.Units[0][2] != nil || !field("dawn").IsHorizontal) {
					t.Fatalf("unexpected board after Dawn attack %d", attacks)
				}
				continue
			}
			switch s.action {
			case "summon":
				summons++
				if field("dawn").PowerBonus != summons {
					t.Fatalf("summon %d did not increase Dawn's permanent power", summons)
				}
			case "defend":
				blocks++
				if !field("moon").IsHorizontal || !field("horse").IsHorizontal || field("horse").CurrentLife != 2 || p.Hero.IsHorizontal {
					t.Fatal("must save the horse by overexerting it, keeping the hero ready")
				}
			case "resolve_action":
				if s.card == "flower" && (field("flower").IsHorizontal || e.effectiveElementsGain(field("flower"))[model.ElementLight] != 2) {
					t.Fatal("blessing must add load to the still upright flower")
				}
			case "no_defend":
				passes++
				if passes <= 2 {
					if field("angel").CurrentLife != 1 || !e.lightShelterActive(field("angel")) || e.effectiveElementsGain(enemy.Hero)[model.ElementFire] != 4+passes {
						t.Fatal("both spells should hit, with only the lethal damage prevented")
					}
				} else if p.Units[1][0] != nil || field("dawn").IsHorizontal {
					t.Fatal("protection should have expired and Dawn should be ready to counterattack")
				}
			case "end_turn":
				if p.Elements[model.ElementLight] != 0 {
					t.Fatal("turn boundary did not clear remaining light")
				}
			}
		}
		if summons != 8 || blocks != 1 || passes != 3 || attacks != 2 || roles["twin"] == roles["otherTwin"] {
			t.Fatalf("unexpected path: summons=%d blocks=%d passes=%d attacks=%d", summons, blocks, passes, attacks)
		}
		if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || e.State.TurnNumber != 6 || !e.tutorialInfo(0).(map[string]any)["completed"].(bool) {
			t.Fatalf("end state: %v %d %s", e.State.Phase, e.State.Winner, e.tutorial.failure)
		}
	}
}
