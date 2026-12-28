package match

import (
	"encoding/json"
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
