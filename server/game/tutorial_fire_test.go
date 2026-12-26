package game

import (
	"slices"
	"testing"
)

func TestFireStory(t *testing.T) {
	for _, alternate := range []bool{false, true} {
		for _, id := range []string{"fire-wind", "fire-union", "fire-night"} {
			t.Run(id, func(t *testing.T) {
				newLesson(t) // initialize the published card pool and behaviors
				e := NewEngine("story", nil)
				if err := e.SetupTutorialLesson("player", id); err != nil {
					t.Fatal(err)
				}
				for _, ps := range e.State.Players {
					deck := ps.DeckDef
					for _, number := range slices.Concat([]string{deck.HeroID}, deck.MainDeck, deck.SkillPool) {
						if getCardDB()[number].VersionName != "基础包" {
							t.Fatalf("not a base card: %s", number)
						}
					}
				}
				if id == "fire-union" && (e.State.Players[1].Hero.Card.Name != "地脉掌门 六枝" || getCardDB()["4411003"].Name != "麦吉教授" || getCardDB()["tutorial-six"] != nil) {
					t.Fatal("scenario character leaked")
				}
				for i, s := range e.tutorial.steps {
					if s.question != nil || e.tutorial.index != i || e.tutorialInfo(1) != nil {
						t.Fatal("unexpected quiz, progress or opponent view")
					}
					if s.action == "no_defend" {
						ps := e.State.Players[1]
						for _, skill := range ps.Skills {
							if skill != nil && !skill.IsHorizontal {
								t.Fatalf("unused defense %s", skill.Card.Name)
							}
						}
						for _, card := range ps.Hand {
							if isSpellScrollCard(card.Card) {
								t.Fatalf("unused scroll %s", card.Card.Name)
							}
						}
					}
					if alternate && s.alternative > 0 {
						s = e.tutorial.steps[i+s.alternative]
					}

					a := e.tutorialStepAction(s)
					if s.freeSummon && alternate {
						a.Data["instance_id"] = e.State.Players[0].Hand[1].InstanceID
						a.Data["col"], a.Data["row"] = 1, 1
						if err := e.HandleAction(0, a); err == nil || e.tutorial.index != i {
							t.Fatal("occupied cell accepted")
						}
						a.ExpectedRevision = &e.revision
						a.Data["col"], a.Data["row"] = 2, 0
					}
					if err := e.HandleAction(s.player, a); err != nil {
						t.Fatalf("%s %s %v phase=%v err=%v", s.id, s.title, a.Data, e.State.Phase, err)
					}
				}
				if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || e.tutorial.failure != "" {
					t.Fatalf("phase %v enemy %d %s", e.State.Phase, e.State.Players[1].Hero.CurrentLife, e.tutorial.failure)
				}
			})
		}
	}
}
