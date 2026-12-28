package game

import (
	"eraofarcane/model"
	"testing"
)

func TestStatisticsOpeningAndActivations(t *testing.T) {
	base := setupEffectTest(t)
	d := *base.State.Players[0].DeckDef
	d.HeroID = "4611102"
	d.ExtraDeck = []string{"4011001"}
	e := NewEngine("stats", nil)
	e.EnableStatistics([]MatchSeat{{}, {}}, []string{"", ""})
	if err := e.SetupGameWithFirstPlayer("a", &d, "b", base.State.Players[1].DeckDef, 0); err != nil {
		t.Fatal(err)
	}
	for i, p := range e.State.Players {
		if len(p.Graveyard) < 4 {
			t.Fatal("expected Dom to mill four cards")
		}
		for _, c := range p.Graveyard {
			if e.usage.Seats[i].originals[c.InstanceID] != c.Card.Number {
				t.Fatal("milled original missing")
			}
		}
	}
	if _, ok := e.usage.Seats[0].originals[e.State.Players[0].ExtraDeck[0].InstanceID]; ok {
		t.Fatal("extra registered as original")
	}
	sword := base.newCardInstance(baseCard(t, "2411002"), 0, 1)
	base.EnableStatistics([]MatchSeat{{}, {}}, []string{"", ""})
	base.usage.Seats[0].originals[sword.InstanceID] = sword.Card.Number
	base.triggerEffects(TriggerOnConsume, sword, nil, nil)
	if base.usage.Seats[0].Cards[sword.Card.Number] != nil {
		t.Fatal("counted before choice")
	}
	resolvePendingSelection(t, base, 0, "column")
	if x := base.usage.Seats[0].Cards[sword.Card.Number]; x == nil || x.Activate != 1 {
		t.Fatal("sword activation", x)
	}
	for _, n := range []string{"2411002", "1221114"} {
		if !HasActivationMetric(baseCard(t, n)) {
			t.Fatal("missing activation", n)
		}
	}
}

func TestStatisticsAreSeatAndInstanceSpecific(t *testing.T) {
	e := NewEngine("stats", nil)
	e.State.TurnNumber = 4
	e.State.FirstPlayer = 1
	p := &PlayerState{}
	e.State.Players = []*PlayerState{p, {}}
	skill := NewCardInstance(&model.Card{Type: model.CardTypeSkill, Number: "3321002"}, 0, 0)
	unit := NewCardInstance(&model.Card{Type: model.CardTypeCompanion, Number: "1021001"}, 0, 0)
	p.Deck = []*CardInstance{unit}
	p.SkillPool = []*CardInstance{skill}
	e.EnableStatistics([]MatchSeat{{}, {IsBot: true}}, []string{"", "test"})
	e.registerOriginals()
	p.Hand, p.Deck = p.Deck, nil
	e.emit(GameEvent{Type: "game_start"})
	e.countCard(0, unit, "hand")
	e.countCard(0, unit, "play")
	e.countCard(0, skill, "learn")
	e.notifySkillUseCommitted(0, skill)
	e.countCard(1, unit, "play")
	e.countInstance(0, "copy", unit.Card.Number, "play")
	u := e.TakeStatistics()
	if u.First != 1 || u.Turns != 4 || !u.Seats[1].Bot || u.Seats[1].Profile != "test" {
		t.Fatal(u)
	}
	if x := u.Seats[0].Cards["1021001"]; x.Hand != 1 || x.Play != 1 || x.Generated != 1 || x.First != 4 {
		t.Fatal(x)
	}
	if x := u.Seats[0].Cards["3321002"]; x.Learn != 1 || x.Cast != 1 || x.First != 4 {
		t.Fatal(x)
	}
	if x := u.Seats[1].Cards["1021001"]; x.Play != 0 || x.Generated != 1 {
		t.Fatal(x)
	}
	if e.TakeStatistics() != nil {
		t.Fatal("repeated capture")
	}
}
