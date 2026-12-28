package game

import (
	"eraofarcane/model"
	"testing"
)

func TestStatisticsAreSeatAndInstanceSpecific(t *testing.T) {
	e := NewEngine("stats", nil)
	e.State.TurnNumber = 4
	e.State.FirstPlayer = 1
	p := &PlayerState{}
	e.State.Players = []*PlayerState{p, {}}
	skill := NewCardInstance(&model.Card{Type: model.CardTypeSkill, Number: "3321002"}, 0, 0)
	unit := NewCardInstance(&model.Card{Type: model.CardTypeCompanion, Number: "1021001"}, 0, 0)
	p.Hand = []*CardInstance{unit}
	p.SkillPool = []*CardInstance{skill}
	e.EnableStatistics([]MatchSeat{{}, {IsBot: true}}, []string{"", "test"})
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
