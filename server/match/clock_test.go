package match

import (
	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"eraofarcane/model"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func testMatchClock(t *testing.T, mode game.MatchMode, turn, disconnect int, exercise func(*testing.T, *Room, []PlayerSeat)) {
	t.Helper()
	t.Setenv("ARCANE_ROOM_LOG_DIR", t.TempDir())
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	synctest.Test(t, func(t *testing.T) {
		manager := NewRoomManager()
		r, err := manager.CreateMultiplayerRoom(RoomRequest{
			Mode: mode, TurnSeconds: turn, DisconnectSeconds: &disconnect,
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		defer manager.RemoveRoom(r.ID)
		players := make([]PlayerSeat, r.Capacity())
		for i := range players {
			deck, err := bot.Deck()
			if err != nil {
				t.Fatal(err)
			}
			id := fmt.Sprintf("p%d", i)
			players[i], err = r.JoinRoom(id, id, deck, func(game.GameEvent) {})
			if err != nil {
				t.Fatal(err)
			}
			if err := players[i].SetReady(true); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.StartGame(); err != nil {
			t.Fatal(err)
		}
		exercise(t, r, players)
	})
}

func clockAction(t *testing.T, seat PlayerSeat, action string, data map[string]any) {
	t.Helper()
	if _, done, err := seat.HandleAction(game.ActionMessage{Action: action, Data: data}); !done || err != nil {
		t.Fatalf("%s: %v", action, err)
	}
}

func assertClock(t *testing.T, r *Room, kind string, seats []int, remaining int) {
	t.Helper()
	for _, slot := range []int{-1, 0} {
		r.SendState(slot, func(event game.GameEvent) {
			clock, ok := event.Data["turn_clock"].(map[string]any)
			if kind == "" && !ok {
				return
			}
			if !ok || clock["kind"] != kind || !slices.Equal(clock["seats"].([]int), seats) ||
				clock["deadline_ms"].(int64)-clock["server_ms"].(int64) != int64(remaining*1000) {
				t.Fatalf("slot %d: expected %s %v %ds, got %v", slot, kind, seats, remaining, clock)
			}
		})
	}
}

func advanceClock(seconds int) {
	time.Sleep(time.Duration(seconds) * time.Second)
	synctest.Wait()
}

func TestTurnClockOpeningReconnectAndTurnChange(t *testing.T) {
	testMatchClock(t, game.ModeDuel, 60, 30, func(t *testing.T, r *Room, players []PlayerSeat) {
		assertClock(t, r, "mulligan", []int{0, 1}, 60)
		advanceClock(20)
		clockAction(t, players[1], "mulligan", map[string]any{"keep": true})
		r.BroadcastState()
		assertClock(t, r, "mulligan", []int{0}, 40)
		advanceClock(40)
		active := r.Engine.ClockState().Turn
		assertClock(t, r, "turn", []int{active}, 60)
		advanceClock(10)
		players[active].Disconnect()
		advanceClock(15)
		if _, err := r.ResumePlayer(fmt.Sprintf("p%d", active), func(game.GameEvent) {}); err != nil {
			t.Fatal(err)
		}
		assertClock(t, r, "turn", []int{active}, 35)
		advanceClock(35)
		assertClock(t, r, "turn", []int{1 - active}, 60)
	})
}

func castTimedSpell(t *testing.T, r *Room, seats []PlayerSeat, attacker, target int) {
	t.Helper()
	// Keep the opening shuffle from supplying random hand reactions.
	for _, p := range r.Engine.State.Players {
		p.Hand = nil
	}
	p := r.Engine.State.Players[attacker]
	spell := game.NewCardInstance(cards.PlayableCardDB["3621011"], attacker, 1)
	spell.IsHorizontal = false
	p.Skills[0] = spell
	p.Elements[model.ElementLight], p.Elements[model.ElementShadow] = 1, 4
	unit := game.NewCardInstance(cards.PlayableCardDB["1421010"], target, 1)
	unit.Position = &game.Position{Col: 1, Row: 0}
	r.Engine.State.Players[target].Units[1][0] = unit
	clockAction(t, seats[attacker], "cast_spell", map[string]any{
		"instance_id": spell.InstanceID, "target_type": "unit", "target_owner": target,
		"target_col": 1, "target_row": 0, "area_col": 1, "area_row": 0,
	})
}

func TestTurnClockPausesForOtherSeatsChoiceAndDefense(t *testing.T) {
	testMatchClock(t, game.ModeDuel, 60, 0, func(t *testing.T, r *Room, players []PlayerSeat) {
		advanceClock(80)
		e := r.Engine
		active := e.ClockState().Turn
		other := 1 - active
		e.SetPendingAction(other, "choice", "choose", []map[string]any{{"instance_id": "ok"}}, 1, 1, func([]string) {})
		r.BroadcastState()
		assertClock(t, r, "choice", []int{other}, 60)
		advanceClock(45)
		clockAction(t, players[other], "resolve_action", map[string]any{"selected": []any{"ok"}})
		assertClock(t, r, "turn", []int{active}, 40)
		advanceClock(10)
		castTimedSpell(t, r, players, active, other)
		assertClock(t, r, "defense", []int{other}, 30)
		advanceClock(30)
		assertClock(t, r, "turn", []int{active}, 30)
	})
}

func TestTurnClockTeamPassesDefenseToAlly(t *testing.T) {
	testMatchClock(t, game.ModeTeams, 60, 0, func(t *testing.T, r *Room, seats []PlayerSeat) {
		advanceClock(80)
		a := r.Engine.ClockState().Turn
		castTimedSpell(t, r, seats, a, 2-a)
		assertClock(t, r, "defense", []int{2 - a}, 30)
		advanceClock(30)
		assertClock(t, r, "defense", []int{3 - a}, 30)
		advanceClock(30)
		assertClock(t, r, "turn", []int{a, a + 1}, 40)
	})
}

func TestTurnClockPendingChoiceTimeoutAndInvalidSelection(t *testing.T) {
	testMatchClock(t, game.ModeDuel, 60, 0, func(t *testing.T, r *Room, players []PlayerSeat) {
		advanceClock(60)
		r.Engine.SetPendingAction(0, "choice", "choose", []map[string]any{{"instance_id": "ok"}}, 1, 1, func([]string) {})
		r.BroadcastState()
		advanceClock(50)
		if _, _, err := players[0].HandleAction(game.ActionMessage{Action: "resolve_action"}); err == nil {
			t.Fatal("invalid choice accepted")
		}
		assertClock(t, r, "choice", []int{0}, 10)
		advanceClock(10)
		if r.Engine.State.Winner != 1 {
			t.Fatal("choice timeout did not forfeit the responsible player")
		}
		assertClock(t, r, "", nil, 0)
	})
}

func TestTurnClockTeamSharesDeadlineEvenAfterResume(t *testing.T) {
	testMatchClock(t, game.ModeTeams, 60, 0, func(t *testing.T, r *Room, players []PlayerSeat) {
		advanceClock(70)
		a := r.Engine.ClockState().Turn
		clockAction(t, players[a], "end_turn", nil)
		assertClock(t, r, "turn", []int{a + 1}, 50)
		advanceClock(10)
		clockAction(t, players[a], "resume_turn", nil)
		assertClock(t, r, "turn", []int{a, a + 1}, 40)
		advanceClock(40)
		assertClock(t, r, "turn", []int{2 - a, 3 - a}, 60)
	})
}

func TestTurnClockStaleTimeoutRearms(t *testing.T) {
	testMatchClock(t, game.ModeDuel, 60, 0, func(t *testing.T, r *Room, seats []PlayerSeat) {
		advanceClock(60)
		a := r.Engine.ClockState().Turn
		// Simulate a concurrent engine-side edit between observing a due
		// decision and its guarded end-turn command. Its revision must fail.
		var intervened bool
		_, err := r.ConnectSpectator("watch", "viewer", func(evt game.GameEvent) {
			if evt.Type == "timeout" && !intervened {
				intervened = r.Engine.HandleAction(a, game.ActionMessage{Action: "offer_draw"}) == nil
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		advanceClock(60)
		if !intervened {
			t.Fatal("missing timeout")
		}
		assertClock(t, r, "turn", []int{a}, 60)
		clockAction(t, seats[a], "end_turn", nil)
		assertClock(t, r, "turn", []int{1 - a}, 60)
	})
}

func TestDisconnectClockResetsOnlyOnReconnectAndExpiresInDuel(t *testing.T) {
	testMatchClock(t, game.ModeDuel, 0, 30, func(t *testing.T, r *Room, players []PlayerSeat) {
		players[0].Disconnect()
		r.BroadcastLobby()
		advanceClock(17)
		var remaining int64
		r.SyncLobby(func(e game.GameEvent) {
			remaining = e.Data["disconnect_deadlines_ms"].([4]int64)[0] - e.Data["server_ms"].(int64)
		})
		if remaining != 13000 {
			t.Fatalf("late viewer got %dms", remaining)
		}
		replacement, err := r.ResumePlayer("p0", func(game.GameEvent) {})
		if err != nil {
			t.Fatal(err)
		}
		players[0].Disconnect()
		advanceClock(15)
		if r.Engine.State.Phase == game.PhaseGameOver {
			t.Fatal("stale timeout")
		}
		replacement.Disconnect()
		advanceClock(30)
		if r.Engine.State.Winner != 1 {
			t.Fatal("offline seat should lose")
		}
	})
}

func TestDisconnectClockTeamForfeitOrDisable(t *testing.T) {
	for _, limit := range []int{0, 30} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			testMatchClock(t, game.ModeTeams, 0, limit, func(t *testing.T, r *Room, players []PlayerSeat) {
				players[1].Disconnect()
				advanceClock(100)
				s := r.Engine.ClockState()
				if s.Live[1] != (limit == 0) || !s.Live[0] || s.Kind != "mulligan" {
					t.Fatalf("wrong seat outcome %+v", s)
				}
				assertClock(t, r, "", nil, 0)
			})
		})
	}
}
