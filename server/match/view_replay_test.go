package match

import (
	"context"
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/game"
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
	resultCommitted bool
	attempted       bool
}

func (j *failingArchive) Record(_ string, _ uint64, _ int, _ json.RawMessage, _ string, _ uint64, result *game.GameEvent, _ *ReplayCheck, usage *game.MatchUsage) error {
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
