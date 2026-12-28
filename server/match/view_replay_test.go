package match

import (
	"context"
	"encoding/json"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"testing"
)

func TestViewPatchWireFormat(t *testing.T) {
	a := map[string]any{"keep": true, "array": []any{1, "a"}, "resize": []any{1}, "gone": nil, "value": "x"}
	b := map[string]any{"keep": true, "array": []any{1, "b"}, "resize": []any{1, 2}, "added": nil, "value": nil}
	patch, changed := viewDiff(a, b)
	raw, err := json.Marshal(patch)
	if err != nil || !changed || string(raw) != `{"added":[null],"array":{"1":["b"]},"gone":null,"resize":[[1,2]],"value":[null]}` {
		t.Fatalf("unexpected patch: %s %v", raw, err)
	}
	if _, changed := viewDiff(b, b); changed {
		t.Fatal("duplicate sync")
	}
}
func TestViewCuesExcludePrivateAndTransportEvents(t *testing.T) {
	r := Room{collectViews: true}
	for _, ev := range []game.GameEvent{{Type: "turn_start", Player: 1}, {Type: "game_setup", Player: -1}, {Type: "room_update", Player: -1}, {Type: "seat_presence", Player: -1}, {Type: "turn_start", Player: -1}} {
		r.queueViewEvent(ev, ev.Player)
	}
	if len(r.cues) != 1 {
		t.Fatal("expected only public turn cue")
	}
}

type failingArchive struct {
	*forkJournal
	usage           *game.MatchUsage
	resultCommitted bool
	attempted       bool
}

func (j *failingArchive) Record(_ string, _ uint64, _ int, _ json.RawMessage, _ string, _ uint64, result *game.GameEvent, _ *ReplayCheck, usage *game.MatchUsage) error {
	j.usage = usage
	j.resultCommitted = result != nil
	return nil
}
func (j *failingArchive) SaveViews(_ string, views []ViewReplay) error {
	j.attempted = j.resultCommitted && len(views) == 2
	return context.DeadlineExceeded
}

func TestArchiveTimeoutLeavesCommittedResultPlayable(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	j := &failingArchive{forkJournal: &forkJournal{}}
	rm.SetJournal(j)
	r := rm.CreateRoom()
	var players [2]PlayerSeat
	for i, id := range []string{"user:a", "user:b"} {
		deck, err := bot.Deck()
		if err != nil {
			t.Fatal(err)
		}
		p, err := r.JoinRoom(id, id, deck, nil)
		if err != nil {
			t.Fatal(err)
		}
		players[i] = p
		if err := p.SetReady(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.StartGame(); err != nil {
		t.Fatal(err)
	}
	clockAction(t, players[0], "surrender", nil)
	if !j.attempted || !r.isFinished {
		t.Fatal("result must commit before archiving")
	}
	for i := range players {
		v := r.PlayerStateView(i)
		if v["phase"] != "game_over" || v["archived"] == true {
			t.Fatal("expected final state without archive flag")
		}
	}
}

func TestExternalControllerIsOnlyStatisticsMetadata(t *testing.T) {
	rm := duelTestServer(t, t.TempDir(), 0)
	j := &failingArchive{forkJournal: &forkJournal{}}
	rm.SetJournal(j)
	r := rm.CreateRoom()
	for i, id := range []string{"user:a", "user:b"} {
		deck, err := bot.Deck()
		if err != nil {
			t.Fatal(err)
		}
		profile := ""
		if i == 0 {
			profile = bot.DreamWaterProfileID
		}
		seat, err := r.JoinRoomWithAgent(id, id, deck, i, profile, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := seat.SetReady(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.StartGame(); err != nil {
		t.Fatal(err)
	}
	if r.Players[0].IsBot || r.Players[0].botProfile != "" {
		t.Fatal("agent given builtin behavior")
	}
	seat, err := r.ResumePlayer("user:a", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.ResumePlayerWithAgent("user:a", "changed", nil); err == nil || !seat.IsCurrent() {
		t.Fatal("changed agent replaced seat")
	}
	if _, err = r.JoinRoomWithAgent("user:b", "b", nil, -1, "late", nil); err == nil {
		t.Fatal("late declaration")
	}
	clockAction(t, seat, "surrender", nil)
	if j.usage == nil || !j.attempted {
		t.Fatal("missing counters or replay")
	}
	a, b := j.usage.Seats[0], j.usage.Seats[1]
	if !a.Bot || !a.External || a.Profile != bot.DreamWaterProfileID || b.Bot || b.External || b.Profile != "" {
		t.Fatal("wrong controller metadata")
	}
}
