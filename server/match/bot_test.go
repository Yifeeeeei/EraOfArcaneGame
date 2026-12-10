package match

import (
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"testing"
	"time"
)

func TestDreamWaterChallengeIsAssignedOnlyToItsBotSeat(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	deck, err := model.ParseDeckCode(bot.DreamWaterDeckCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []game.MatchMode{game.ModeDuel, game.ModeTeams} {
		t.Run(string(mode), func(t *testing.T) {
			rm := NewRoomManager()
			var room *Room
			if mode == game.ModeTeams {
				room = rm.CreateTeamRoom(false)
			} else {
				room, err = rm.CreateSoloRoomWithProfile(bot.DreamWaterProfileID)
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
				if err := human.AddBot(1, bot.DreamWaterProfileID); err != nil {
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
			for seat, want := range map[int]int{0: 6, 1: 5} {
				view := room.PlayerStateView(seat)["you"].(map[string]any)
				found := false
				for _, skill := range view["skill_pool"].([]map[string]any) {
					if skill["number"] != "3211101" {
						continue
					}
					found = true
					if got := skill["effective_learn_cost"].(map[string]int)[model.ElementWater]; got != want {
						t.Fatalf("seat %d: Mind Sea Maze learn cost = %d, want %d", seat, got, want)
					}
				}
				if !found {
					t.Fatalf("seat %d has no Mind Sea Maze in the skill pool", seat)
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
