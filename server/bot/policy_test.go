package bot

import (
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/internal/bottest"
	"fmt"
	"sync"
	"testing"
)

var loadOnce sync.Once

func fixture(t *testing.T, seed int64) *game.Engine {
	t.Helper()
	loadOnce.Do(func() {
		if err := cards.LoadCards(); err != nil {
			panic(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
		game.RegisterAllCardEffects()
	})
	d, err := bottest.Deck()
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
	e := game.NewEngineWithSeed(fmt.Sprintf("bot-%d", seed), nil, seed)
	if err = e.SetupGameWithFirstPlayer("A", d, "B", d, 0); err != nil {
		t.Fatal(err)
	}
	return e
}
func scenario(t *testing.T) *game.Engine {
	e := fixture(t, 17)
	e.State.Phase = game.PhaseMain
	e.State.CurrentTurn = 0
	e.State.TurnNumber = 2
	e.State.IsFirstTurn = false
	for _, p := range e.State.Players {
		p.Hand = nil
		p.SkillPool = nil
		for k := range p.Elements {
			p.Elements[k] = 0
		}
	}
	return e
}
func put(t *testing.T, e *game.Engine, number string, player, col, row int) *game.CardInstance {
	t.Helper()
	c := game.NewCardInstance(cards.PlayableCardDB[number], player, 1)
	c.IsHorizontal = false
	if c.Card.IsSkill() {
		e.State.Players[player].Skills[0] = c
	} else {
		c.Position = &game.Position{Col: col, Row: row}
		e.State.Players[player].Units[col][row] = c
	}
	return c
}
func next(t *testing.T, e *game.Engine, p *Policy, player int) Decision {
	t.Helper()
	obs, err := e.ObserveDecision(player)
	if err != nil {
		t.Fatal(err)
	}
	d, ok, err := p.Next(obs)
	if err != nil || !ok {
		t.Fatalf("no decision: %v", err)
	}
	return d
}
