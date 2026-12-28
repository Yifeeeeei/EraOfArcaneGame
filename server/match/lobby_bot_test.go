package match

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
)

type lobbyBotJournal struct {
	deadlineJournal
	seats []JournalSeat
	views []ViewReplay
}

func (j *lobbyBotJournal) Begin(_ string, _ game.MatchMode, seats []JournalSeat, _ *ReplayStart) (string, error) {
	j.seats = seats
	return "bot-match", nil
}

func (*lobbyBotJournal) Record(string, uint64, int, json.RawMessage, string, uint64, *game.GameEvent, *ReplayCheck, *game.MatchUsage) error {
	return nil
}

func (j *lobbyBotJournal) SaveViews(_ string, views []ViewReplay) error {
	j.views = views
	return nil
}

func startInvitedBotMatch(t *testing.T, rm *RoomManager, mode game.MatchMode, grace int) (*Room, PlayerSeat) {
	t.Helper()
	return startTimedBotMatch(t, rm, mode, 0, grace)
}

func startTimedBotMatch(t *testing.T, rm *RoomManager, mode game.MatchMode, turn, grace int) (*Room, PlayerSeat) {
	t.Helper()
	room, err := rm.CreateMultiplayerRoom(RoomRequest{Mode: mode, TurnSeconds: turn, DisconnectSeconds: &grace}, false)
	if err != nil {
		t.Fatal(err)
	}
	deck, err := bot.Deck()
	if err != nil {
		t.Fatal(err)
	}
	human, err := room.JoinRoomAt("user:alice", "Alice", deck, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for slot := range room.Capacity() {
		if slot != human.Slot {
			if err := human.AddBot(slot, bot.ProfileID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := human.SetReady(true); err != nil {
		t.Fatal(err)
	}
	if err := room.StartGame(); err != nil {
		t.Fatal(err)
	}
	return room, human
}

func TestInvitedBotsPauseAndReleaseEmptyRooms(t *testing.T) {
	for _, mode := range []game.MatchMode{game.ModeDuel, game.ModeTeams} {
		t.Run(string(mode), func(t *testing.T) {
			rm := duelTestServer(t, t.TempDir(), 0)
			bot.Install(t)
			j := &lobbyBotJournal{}
			if mode == game.ModeDuel {
				rm.SetJournal(j)
			}
			synctest.Test(t, func(t *testing.T) {
				room, human := startInvitedBotMatch(t, rm, mode, 0)
				defer rm.RemoveRoom(room.ID)
				human.Disconnect()
				engine := room.EngineSnapshot()
				start := engine.ClockState().Revision
				time.Sleep(emptyMatchTimeout - time.Second)
				synctest.Wait()
				if rm.GetRoom(room.ID) != room || engine.ClockState().Revision != start {
					t.Fatal("a vacant game must pause its bots and allow reconnection")
				}
				resumed, err := room.ResumePlayer("user:alice", nil)
				if err != nil || !resumed.Reconnected {
					t.Fatalf("failed to reconnect: %v", err)
				}
				// Keep network requests outside the fake clock. The second
				// disconnect must allow another full reconnection window.
				resumed.Disconnect()
				time.Sleep(emptyMatchTimeout - time.Second)
				watcher, err := room.ConnectSpectator("viewer", "Viewer", nil)
				if err != nil {
					t.Fatal(err)
				}
				advanceClock(1)
				if rm.GetRoom(room.ID) != nil {
					t.Fatal("AI or spectator retained the abandoned game")
				}
				select {
				case <-watcher.Done:
				default:
					t.Fatal("spectator socket retained after expiry")
				}
				select {
				case <-room.botDone:
				default:
					t.Fatal("bot worker outlived its room")
				}
				if mode == game.ModeDuel && (j.interrupted != "bot-match" || len(j.views) != 0) {
					t.Fatal("abandoned game should be interrupted without a result")
				}
			})
		})
	}
}

func TestInvitedBotInFirstSeatResumesAfterReconnect(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	room, human := startTimedBotMatch(t, rm, game.ModeDuel, 60, 300)
	defer rm.RemoveRoom(room.ID)
	room.stopBot()
	<-room.botDone
	seat := room.Players[0]
	ai := roomBot{slot: 0, id: seat.ID, ctx: t.Context(), remote: seat.opponent.Session()}
	clockAction(t, human, "mulligan", map[string]any{"keep": true})
	human.Disconnect()
	if room.playBotAction(room.Engine, ai) {
		t.Fatal("a bot alone in seat 0 cannot act")
	}
	resumed, err := room.ResumePlayer("user:alice", nil)
	if err != nil || resumed.Slot != 1 || !resumed.Reconnected {
		t.Fatalf("unexpected reconnect in seat %d: %v", resumed.Slot, err)
	}
	if !room.playBotAction(room.Engine, ai) || !room.Engine.State.MulliganDone[0] {
		t.Fatal("a returning player in seat 1 must resume the AI in seat 0")
	}
}

func TestInvitedBotChoiceClockResumesWithRemainingTime(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	synctest.Test(t, func(t *testing.T) {
		room, human := startTimedBotMatch(t, rm, game.ModeDuel, 60, 300)
		defer rm.RemoveRoom(room.ID)
		// Submit the bot's reply directly to keep HTTP outside the fake clock.
		room.stopBot()
		<-room.botDone
		advanceClock(60) // both seats keep their opening hand
		engine := room.Engine
		active := engine.ClockState().Turn
		advanceClock(7)
		resolved := false
		engine.SetPendingAction(0, "choice", "choose", []map[string]any{{"instance_id": "ok"}}, 1, 1, func([]string) { resolved = true })
		room.BroadcastState()
		advanceClock(10)
		assertClock(t, room, "choice", []int{0}, 50)
		human.Disconnect()
		advanceClock(61)
		if engine.ClockState().Kind != "choice" || rm.GetRoom(room.ID) != room {
			t.Fatal("offline player won by timing out a paused bot")
		}
		room.BroadcastState()
		assertClock(t, room, "", nil, 0)
		advanceClock(3)
		if _, err := room.ResumePlayer("user:alice", nil); err != nil {
			t.Fatal(err)
		}
		assertClock(t, room, "choice", []int{0}, 50)
		advanceClock(49)
		_, done, err := room.playSeatAction(engine, 0, game.ActionMessage{
			Action: "resolve_action", Data: map[string]any{"selected": []any{"ok"}},
		})
		if err != nil || !done || !resolved {
			t.Fatalf("bot could not finish its choice on reconnect: %v", err)
		}
		assertClock(t, room, "turn", []int{active}, 53)
	})
}

func TestInvitedBotSharedClockStillCountsHumanTime(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	synctest.Test(t, func(t *testing.T) {
		room, human := startTimedBotMatch(t, rm, game.ModeTeams, 60, 300)
		defer rm.RemoveRoom(room.ID)
		room.stopBot()
		<-room.botDone
		human.Disconnect()
		advanceClock(12)
		assertClock(t, room, "mulligan", []int{0, 1, 2, 3}, 48)
		returned, err := room.ResumePlayer("user:alice", nil)
		if err != nil {
			t.Fatal(err)
		}
		clockAction(t, returned, "mulligan", map[string]any{"keep": true})
		returned.Disconnect()
		advanceClock(61)
		if _, err := room.ResumePlayer("user:alice", nil); err != nil {
			t.Fatal(err)
		}
		assertClock(t, room, "mulligan", []int{0, 2, 3}, 48)
	})
}

func TestInvitedBotHonorsDisconnectGraceBeforeCleanup(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	j := &lobbyBotJournal{}
	rm.SetJournal(j)
	synctest.Test(t, func(t *testing.T) {
		room, human := startTimedBotMatch(t, rm, game.ModeDuel, 60, 300)
		defer rm.RemoveRoom(room.ID)
		human.Disconnect()
		// A new AI decision while vacant must not start a competing clock.
		room.Engine.SetPendingAction(0, "choice", "choose", []map[string]any{{"instance_id": "ok"}}, 1, 1, func([]string) {})
		room.BroadcastState()
		assertClock(t, room, "", nil, 0)
		advanceClock(299)
		if rm.GetRoom(room.ID) != room {
			t.Fatal("vacancy cut the disconnect grace period short")
		}
		advanceClock(1)
		if rm.GetRoom(room.ID) != nil || j.interrupted != "" || len(j.views) != 1 || room.EngineSnapshot().State.Winner != 0 {
			t.Fatal("disconnect timeout should settle the result before cleanup")
		}
	})
}

func TestCloudInvitedBotRecordsOnlyTheHumanView(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	j := &lobbyBotJournal{}
	rm.SetJournal(j)
	room, human := startInvitedBotMatch(t, rm, game.ModeDuel, 0)
	if len(j.seats) != 2 || j.seats[0].User != "" || j.seats[0].BotProfile != bot.ProfileID || j.seats[1].User != "alice" {
		t.Fatal("expected a bot opponent and an authenticated player")
	}
	clockAction(t, human, "surrender", nil)
	v := room.PlayerStateView(human.Slot)
	if v["phase"] != "game_over" || v["bot_profile"] != bot.ProfileID || v["local_bot_match"] != nil {
		t.Fatal("cloud result must identify the AI without enabling local progress")
	}
	if v["archived"] != true || len(j.views) != 1 || j.views[0].Slot != human.Slot {
		t.Fatal("expected only the human replay")
	}
}

func TestSoloBotKeepsItsReservedSeatAndStartsImmediately(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	bot.Install(t)
	room, err := rm.CreateSoloRoom()
	if err != nil {
		t.Fatal(err)
	}
	deck, err := bot.Deck()
	if err != nil {
		t.Fatal(err)
	}
	human, err := room.JoinRoom("human", "Player", deck, nil)
	if err != nil {
		t.Fatal(err)
	}
	if human.RemoveBot(1) == nil || !room.ShouldStart() {
		t.Fatal("reserved solo opponent or automatic start lost")
	}
	if err := room.StartGame(); err != nil {
		t.Fatal(err)
	}
	if v := room.PlayerStateView(human.Slot); v["bot_profile"] != bot.ProfileID || v["local_bot_match"] != true {
		t.Fatal("local solo game missing AI metadata")
	}
}
