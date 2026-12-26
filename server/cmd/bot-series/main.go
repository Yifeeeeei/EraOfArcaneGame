// bot-series measures AI profiles against each other over many seeded matches,
// each seed played twice with the first turn swapped. For example, from server/:
//
//	go run ./cmd/bot-series -a royal-heavy-fire-v1 -pairs 3
//	go run ./cmd/bot-series -a planned -fast -pairs 40
//
// The ARCANE_AI_* limits apply here too. See docs/ai-opponents.md.
package main

import (
	"context"
	"eraofarcane/bot"
	"eraofarcane/bot/lookahead"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"sync"
)

var original = []string{bot.ProfileID, bot.ThunderlightProfileID, bot.DawnProfileID, bot.DreamWaterProfileID, bot.CorrosionProfileID, bot.RedMoonProfileID}

func profiles(list string) ([]string, error) {
	switch list {
	case "original":
		return original, nil
	case "planned":
		return bot.PlanIDs(), nil
	}
	ids := strings.Split(list, ",")
	for _, id := range ids {
		if _, err := bot.LookupProfile(id); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	return ids, nil
}

type policy interface {
	Next(game.DecisionObservation) (bot.Decision, bool, error)
	Accept()
	Reject(bot.Decision)
}

// play returns a's score, and whether the match ended by the rules within the
// round limit. A match that did not counts as half a win for both.
func play(a, b string, seed int64, first, rounds int, fast bool) (score float64, ended bool, err error) {
	var policies [2]policy
	var pilots [2]*lookahead.Pilot
	var seats [2]game.MatchSeat
	for i, id := range []string{a, b} {
		profile, err := bot.LookupProfile(id)
		if err != nil {
			return 0, false, err
		}
		deck, err := model.ParseDeckCode(profile.DeckCode)
		if err != nil {
			return 0, false, err
		}
		seats[i] = game.MatchSeat{Name: profile.Name, Deck: deck, IsBot: true,
			DreamWaterChallenge: id == bot.DreamWaterProfileID, Enhancement: bot.EnhancementForProfile(id)}
		if pilot, ok := lookahead.New(context.Background(), id); ok && !fast {
			policies[i], pilots[i] = pilot, pilot
		} else if policies[i], err = bot.NewForProfile(id); err != nil {
			return 0, false, err
		}
	}
	engine := game.NewEngineWithSeed("bot-series", func(ev game.GameEvent, seat int) {
		for i, pilot := range pilots {
			if pilot != nil && (seat < 0 || seat == i) {
				pilot.Observe(ev)
			}
		}
	}, seed)
	if err := engine.SetupDuelGame(seats, first); err != nil {
		return 0, false, err
	}
	refused := 0
	for refused < 200 {
		acted := false
		for seat, p := range policies {
			if engine.State.Phase == game.PhaseGameOver {
				switch engine.State.Winner {
				case 0:
					return 1, true, nil
				case 1:
					return 0, true, nil
				}
				return 0.5, true, nil
			}
			if engine.State.TurnNumber > rounds {
				return 0.5, false, nil
			}
			obs, err := engine.ObserveDecision(seat)
			if err != nil {
				return 0, false, err
			}
			d, ok, err := p.Next(obs)
			if err != nil {
				return 0, false, err
			}
			if !ok {
				continue
			}
			acted = true
			if err := engine.HandleAction(seat, d.Action); err != nil {
				p.Reject(d)
				refused++
			} else {
				p.Accept()
				refused = 0
			}
		}
		if !acted {
			break
		}
	}
	return 0.5, false, nil
}

type tally struct{ n, sum, squares, open float64 }

func (t *tally) add(score float64, ended bool) {
	t.n, t.sum, t.squares = t.n+1, t.sum+score, t.squares+score*score
	if !ended {
		t.open++
	}
}

func (t tally) String() string {
	mean := t.sum / t.n
	half := 1.96 * math.Sqrt(max(0.25/t.n, t.squares/t.n-mean*mean)/t.n)
	return fmt.Sprintf("%5.1f%% ±%.1f (%.0f)", 100*mean, 100*half, t.n)
}

func run() error {
	as := flag.String("a", "planned", "profile IDs, comma separated; or original, or planned")
	bs := flag.String("b", "original", "opponents, in the same form")
	pairs := flag.Int("pairs", 3, "seeds per pairing, two matches each")
	seed := flag.Int64("seed", 1, "first seed")
	parallel := flag.Int("parallel", 4, "simultaneous matches")
	rounds := flag.Int("rounds", 60, "score a longer match as a draw")
	fast := flag.Bool("fast", false, "play planned profiles without look-ahead")
	flag.Parse()
	log.SetOutput(io.Discard)
	if err := cards.LoadCards(); err != nil {
		return err
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	a, err := profiles(*as)
	if err != nil {
		return err
	}
	b, err := profiles(*bs)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var failed error
	table := map[[2]string]*tally{}
	gate := make(chan struct{}, max(1, *parallel))
	for g := range *pairs {
		for _, x := range a {
			for _, y := range b {
				for first := range 2 {
					gate <- struct{}{}
					wg.Add(1)
					go func() {
						defer func() { <-gate; wg.Done() }()
						score, ended, err := play(x, y, *seed+int64(g), first, *rounds, *fast)
						mu.Lock()
						defer mu.Unlock()
						if err != nil {
							failed = fmt.Errorf("%s against %s, seed %d: %w", x, y, *seed+int64(g), err)
							return
						}
						for _, key := range [][2]string{{x, y}, {x, ""}, {"", ""}} {
							if table[key] == nil {
								table[key] = &tally{}
							}
							table[key].add(score, ended)
						}
					}()
				}
			}
		}
	}
	wg.Wait()
	if failed != nil {
		return failed
	}
	for _, x := range a {
		fmt.Printf("%s\t%s", x, table[[2]string{x, ""}])
		for _, y := range b {
			t := table[[2]string{x, y}]
			fmt.Printf("\t%s %g/%.0f", y, t.sum, t.n)
		}
		fmt.Println()
	}
	if t := table[[2]string{}]; t != nil {
		fmt.Printf("total\t%s, unfinished %.0f\n", t, t.open)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
