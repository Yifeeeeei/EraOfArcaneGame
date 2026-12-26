package lookahead

import (
	"context"
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"io"
	"log"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	if err := cards.LoadCards(); err != nil {
		panic(err)
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	os.Exit(m.Run())
}

// small keeps the shape of a decision and makes it cheap.
var small = Options{Turns: 2, First: 2, Final: 4, Moves: 3, Keep: 2, Margin: 1, Edge: 0.01}

type table struct {
	engine *game.Engine
	pilot  *Pilot
	foe    *bot.Policy
}

func newTable(t *testing.T, id, foe string, opt Options, workers int) *table {
	t.Helper()
	x := &table{pilot: newPilot(context.Background(), bot.PlanFor(id), opt, make(chan struct{}, workers))}
	var err error
	if x.foe, err = bot.NewForProfile(foe); err != nil {
		t.Fatal(err)
	}
	var seats [2]game.MatchSeat
	for i, id := range []string{id, foe} {
		profile, err := bot.LookupProfile(id)
		if err != nil {
			t.Fatal(err)
		}
		deck, err := model.ParseDeckCode(profile.DeckCode)
		if err != nil {
			t.Fatal(err)
		}
		seats[i] = game.MatchSeat{Name: id, Deck: deck, IsBot: true}
	}
	x.engine = game.NewEngineWithSeed("lookahead", func(ev game.GameEvent, seat int) {
		if seat <= 0 {
			x.pilot.Observe(ev)
		}
	}, 7)
	if err := x.engine.SetupDuelGame(seats, 0); err != nil {
		t.Fatal(err)
	}
	return x
}

// run plays until the round is over and returns the pilot's actions.
func (x *table) run(t *testing.T, rounds int) (actions []string, refused int) {
	t.Helper()
	for range 3000 {
		if x.engine.State.Phase == game.PhaseGameOver || x.engine.State.TurnNumber > rounds {
			return
		}
		acted := false
		for seat, p := range []interface {
			Next(game.DecisionObservation) (bot.Decision, bool, error)
			Accept()
			Reject(bot.Decision)
		}{x.pilot, x.foe} {
			obs, err := x.engine.ObserveDecision(seat)
			if err != nil {
				t.Fatal(err)
			}
			d, ok, err := p.Next(obs)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				continue
			}
			acted = true
			if seat == 0 {
				a := d.Action
				a.ExpectedRevision = nil
				raw, _ := json.Marshal(a)
				actions = append(actions, string(raw))
			}
			if err := x.engine.HandleAction(seat, d.Action); err != nil {
				p.Reject(d)
				if seat == 0 {
					refused++
				}
			} else {
				p.Accept()
			}
		}
		if !acted {
			t.Fatalf("nobody acts in %v", x.engine.State.Phase)
		}
	}
	t.Fatal("no progress")
	return
}

func TestDecisionsDoNotDependOnWorkers(t *testing.T) {
	for _, id := range []string{"royal-heavy-fire-v1", "royal-daybreak-pressure-v1"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			one, _ := newTable(t, id, bot.ThunderlightProfileID, small, 1).run(t, 4)
			many, refused := newTable(t, id, bot.ThunderlightProfileID, small, 6).run(t, 4)
			if len(one) != len(many) {
				t.Fatalf("%d actions with one worker, %d with six", len(one), len(many))
			}
			for i := range one {
				if one[i] != many[i] {
					t.Fatalf("action %d: %s with one worker, %s with six", i, one[i], many[i])
				}
			}
			if refused > 2 {
				t.Errorf("%d actions refused", refused)
			}
		})
	}
}

// The seat may know how many cards the opponent holds, never which.
func TestHiddenCardsDoNotReachTheDecision(t *testing.T) {
	decide := func(swap bool) string {
		x := newTable(t, "royal-heavy-fire-v1", bot.DawnProfileID, small, 4)
		x.run(t, 3)
		if x.engine.PlanningDecider() != 0 || x.engine.State.Phase != game.PhaseMain {
			t.Fatal("expected the pilot to move")
		}
		if swap {
			foe := x.engine.State.Players[1]
			for i := range foe.Hand {
				if !foe.RevealedHand[foe.Hand[i].InstanceID] {
					foe.Hand[i], foe.Deck[i] = foe.Deck[i], foe.Hand[i]
				}
			}
			foe.SkillPool[0], foe.SkillPool[len(foe.SkillPool)-1] = foe.SkillPool[len(foe.SkillPool)-1], foe.SkillPool[0]
		}
		obs, err := x.engine.ObserveDecision(0)
		if err != nil {
			t.Fatal(err)
		}
		d, ok, err := x.pilot.Next(obs)
		if err != nil || !ok {
			t.Fatalf("no decision: %v", err)
		}
		d.Action.ExpectedRevision = nil
		raw, _ := json.Marshal(d)
		return string(raw)
	}
	if a, b := decide(false), decide(true); a != b {
		t.Fatalf("other hidden cards changed the play:\n%s\n%s", a, b)
	}
}

func TestLimitBoundsADecision(t *testing.T) {
	opt := Default
	opt.Limit = time.Millisecond
	x := newTable(t, "royal-bulwark-earth-v1", bot.RedMoonProfileID, opt, 2)
	begin := time.Now()
	actions, _ := x.run(t, 4)
	if spent := time.Since(begin) / time.Duration(max(1, len(actions))); spent > 2*time.Second {
		t.Errorf("%v per action with a limit of 1 ms", spent)
	}
}

func TestCancelledMatchStopsThinking(t *testing.T) {
	x := newTable(t, "royal-heavy-fire-v1", bot.ProfileID, small, 2)
	x.run(t, 2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	x.pilot.opt.ctx = ctx
	obs, err := x.engine.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	if x.engine.PlanningDecider() == 0 {
		if _, ok, _ := x.pilot.Next(obs); ok {
			t.Error("a cancelled match still got an action")
		}
	}
}

func TestSettings(t *testing.T) {
	t.Setenv(EnvSamples, "")
	if n := setting(EnvSamples, 16); n != 16 {
		t.Errorf("empty value: %d", n)
	}
	t.Setenv(EnvSamples, "8")
	if n := setting(EnvSamples, 16); n != 8 {
		t.Errorf("value 8: %d", n)
	}
	for _, bad := range []string{"-1", "many"} {
		t.Setenv(EnvSamples, bad)
		if n := setting(EnvSamples, 16); n != 16 {
			t.Errorf("value %q: %d", bad, n)
		}
	}
	if _, ok := New(context.Background(), bot.ProfileID); ok {
		t.Error("an original profile got a look-ahead pilot")
	}
}
