package match

import (
	"context"
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"eraofarcane/model"
	"eraofarcane/plugin"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDreamWaterChallengeIsAssignedOnlyToItsBotSeat(t *testing.T) {
	checkBotSeatLearnCost(t, bot.DreamWaterProfileID, "3211101", map[string]int{model.ElementWater: 5})
}

func TestCorrosionAndRedMoonEnhancementsAreAssignedOnlyToTheirBotSeats(t *testing.T) {
	t.Run("corrosion", func(t *testing.T) {
		checkBotSeatLearnCost(t, bot.CorrosionProfileID, "3411102", map[string]int{model.ElementEarth: 3, model.ElementShadow: 1})
	})
	t.Run("red_moon", func(t *testing.T) {
		checkBotSeatLearnCost(t, bot.RedMoonProfileID, "3611101", map[string]int{model.ElementShadow: 0})
	})
}

func checkBotSeatLearnCost(t *testing.T, profileID, number string, enhanced map[string]int) {
	t.Helper()
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	game.RegisterAllCardEffects()
	bot.Install(t, profileID)
	_, deck := bot.Fixture(profileID)
	var err error
	for _, mode := range []game.MatchMode{game.ModeDuel, game.ModeTeams} {
		t.Run(string(mode), func(t *testing.T) {
			rm := NewRoomManager()
			var room *Room
			if mode == game.ModeTeams {
				room = rm.CreateTeamRoom(false)
			} else {
				room, err = rm.CreateSoloRoomWithProfile(profileID)
				if err != nil {
					t.Fatal(err)
				}
			}
			defer rm.RemoveRoom(room.ID)
			human, err := room.JoinRoom("human", "Human", deck, nil)
			if err != nil {
				t.Fatal(err)
			}
			if mode == game.ModeTeams {
				if err := human.AddBot(1, profileID); err != nil {
					t.Fatal(err)
				}
				if err := human.AddBot(2, bot.ProfileID); err != nil {
					t.Fatal(err)
				}
				otherHuman, err := room.JoinRoom("other-human", "Other Human", deck, nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, seat := range []PlayerSeat{human, otherHuman} {
					if err := seat.SetReady(true); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := room.StartGame(); err != nil {
				t.Fatal(err)
			}
			for seat, want := range []map[string]int{cards.PlayableCardDB[number].ElementsCost, enhanced} {
				view := room.PlayerStateView(seat)["you"].(map[string]any)
				found := false
				for _, skill := range view["skill_pool"].([]map[string]any) {
					if skill["number"] != number {
						continue
					}
					found = true
					if got := skill["effective_learn_cost"].(map[string]int); !maps.Equal(got, want) {
						t.Fatalf("seat %d: %s learn cost = %v, want %v", seat, number, got, want)
					}
				}
				if !found {
					t.Fatalf("seat %d has no %s in the skill pool", seat, number)
				}
			}
		})
	}
}

func TestSoloBotStopsAtGameOverAndOnRoomRemoval(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
		game.SetCardDB(cards.PlayableCardDB)
	}
	game.RegisterAllCardEffects()
	bot.Install(t)
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "game_over", true: "remove"}[remove], func(t *testing.T) {
			rm := NewRoomManager()
			r, err := rm.CreateSoloRoom()
			if err != nil {
				t.Fatal(err)
			}
			defer rm.RemoveRoom(r.ID)
			deck, _ := bot.Deck()
			if _, err = r.JoinRoom("human", "Human", deck, nil); err != nil {
				t.Fatal(err)
			}
			if err = r.StartGame(); err != nil {
				t.Fatal(err)
			}
			r.mu.Lock()
			done := r.botDone
			r.mu.Unlock()
			if done == nil {
				t.Fatal("AI worker did not start")
			}
			if remove {
				rm.RemoveRoom(r.ID)
			} else {
				if err = r.EngineSnapshot().HandleAction(0, game.ActionMessage{Action: "surrender"}); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("AI worker outlived its match")
			}
		})
	}
}

func TestFailedPluginInterruptsOnlyItsMatch(t *testing.T) {
	rm := NewRoomManager()
	j := &deadlineJournal{}
	rm.SetJournal(j)
	other := rm.CreateRoom()
	defer rm.RemoveRoom(other.ID)
	r := rm.CreateRoom()
	r.matchID = "plugin-test"
	r.IsStarted = true
	ai := roomBot{ctx: context.Background(), slot: 1, remote: plugin.Profile{}.Session()}
	r.seatMu.Lock()
	defer r.seatMu.Unlock()
	for range 4 {
		r.pluginFailureLocked(ai)
	}
	if rm.GetRoom(r.ID) == nil {
		t.Fatal("transient errors must allow retries")
	}
	r.pluginFailureLocked(ai)
	if j.interrupted != "plugin-test" || rm.GetRoom(r.ID) != nil || rm.GetRoom(other.ID) != other {
		t.Fatal("incorrect failure isolation")
	}
}

func TestDiscardSupersededPluginResult(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	for _, scenario := range []string{"disconnect", "reconnect", "disconnected_failure", "team_stale_failure", "team_reconnect", "team_disconnected_failure"} {
		t.Run(scenario, func(t *testing.T) {
			team := strings.HasPrefix(scenario, "team_")
			rm := NewRoomManager()
			r := rm.CreateRoom()
			defer rm.RemoveRoom(r.ID)
			e := game.NewEngineWithSeed("plugin", nil, 1)
			d, _ := bot.Deck()
			human := game.MatchSeat{Name: "human", Deck: d}
			pilot := game.MatchSeat{Name: "pilot", Deck: d, IsBot: true}
			var err error
			if team {
				r.Mode = game.ModeTeams
				err = e.SetupTeamGame([4]game.MatchSeat{human, pilot, human, human}, 0)
			} else {
				err = e.SetupDuelGame([2]game.MatchSeat{human, pilot}, 0)
			}
			if err != nil {
				t.Fatal(err)
			}
			r.Players[0] = &RoomPlayer{ID: "human", IsConnected: true, done: make(chan ConnectionEnd, 1)}
			r.Players[1] = &RoomPlayer{ID: "pilot", IsConnected: true, IsBot: true}
			r.Engine = e
			r.IsStarted = true
			called := make(chan struct{})
			bot.InstallWithHandler(t, func(w http.ResponseWriter, req *http.Request) {
				defer close(called)
				var q struct{ Revision uint64 }
				if err := json.NewDecoder(req.Body).Decode(&q); err != nil {
					t.Error(err)
					return
				}
				// Change the room while the HTTP decision is in flight.
				if scenario == "team_stale_failure" {
					r.seatMu.Lock()
					err := e.HandleAction(0, game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": true}})
					r.seatMu.Unlock()
					if err != nil {
						t.Error(err)
					}
				} else {
					r.DisconnectPlayer("human")
					if strings.HasSuffix(scenario, "reconnect") {
						if _, err := r.JoinRoom("human", "human", d, nil); err != nil {
							t.Error(err)
						}
					}
				}
				if strings.HasSuffix(scenario, "_failure") {
					w.WriteHeader(503)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"revision": q.Revision, "version": "1.0.0", "action": map[string]any{"action": "mulligan", "data": map[string]bool{"keep": true}}})
			})
			p, err := plugin.Lookup(bot.ProfileID)
			if err != nil {
				t.Fatal(err)
			}
			ai := roomBot{slot: 1, id: "pilot", ctx: t.Context(), remote: p.Session()}
			for range 4 {
				ai.remote.Failed()
			}
			if r.playBotAction(e, ai) {
				t.Fatal("applied outdated action")
			}
			select {
			case <-called:
			case <-time.After(3 * time.Second):
				t.Fatal("missing plugin request")
			}
			if rm.GetRoom(r.ID) != r || e.State.MulliganDone[1] {
				t.Fatal("superseded result changed match")
			}
		})
	}
}
