package match

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"eraofarcane/game"
	"log"
)

// ViewReplay is distinct from the private seed/command journal used by forks.
// Only seat-filtered state and public cues can enter the portable format.
type ViewReplay struct {
	Slot, Turns, Steps int
	Partial            bool
	Gzip               []byte
}

type viewRecorder struct {
	slot              int
	bot, partial      bool
	last              any
	steps, raw, turns int
	buf               bytes.Buffer
	zip               *gzip.Writer
}

// Format 1 mirrors web/js/replays.js. A singleton array replaces a subtree,
// null deletes a property, and a map patches the changed children.
func viewDiff(old, next any) (any, bool) {
	switch n := next.(type) {
	case map[string]any:
		if o, ok := old.(map[string]any); ok {
			var d map[string]any
			for k, x := range n {
				y, found := o[k]
				if !found {
					if d == nil {
						d = map[string]any{}
					}
					d[k] = []any{x}
					continue
				}
				if v, changed := viewDiff(y, x); changed {
					if d == nil {
						d = map[string]any{}
					}
					d[k] = v
				}
			}
			for k := range o {
				if _, ok := n[k]; !ok {
					if d == nil {
						d = map[string]any{}
					}
					d[k] = nil
				}
			}
			return d, len(d) > 0
		}
	case []any:
		if o, ok := old.([]any); ok && len(o) == len(n) {
			d := map[int]any{}
			for i, x := range n {
				if v, changed := viewDiff(o[i], x); changed {
					d[i] = v
				}
			}
			return d, len(d) > 0
		}
	default:
		if old == next {
			return nil, false
		}
	}
	return []any{next}, true
}

// Called under seatMu, outside the engine callback. Retain no live card references.
func (v *viewRecorder) add(e *game.Engine, events []json.RawMessage) bool {
	state := e.GetStateForPlayer(v.slot)
	state["bot_opponent"] = v.bot
	v.turns, _ = state["turn_number"].(int)
	raw, err := json.Marshal(state)
	if err != nil {
		return false
	}
	var current any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&current) != nil {
		return false
	}
	patch, changed := viewDiff(v.last, current)
	if !changed {
		return true
	}
	if events == nil {
		events = []json.RawMessage{}
	}
	frame, err := json.Marshal(map[string]any{"patch": patch, "events": events, "gap": v.steps == 0 && v.partial})
	if err != nil {
		return false
	}
	v.raw += len(frame) + 1
	// Protect the host from a pathological single match. The result survives.
	if v.raw > 32<<20 || v.steps >= 10000 {
		return false
	}
	if v.steps == 0 {
		v.zip = gzip.NewWriter(&v.buf)
		v.zip.Write([]byte(`{"format":1,"frames":[`))
	} else {
		v.zip.Write([]byte(","))
	}
	v.zip.Write(frame)
	v.last = current
	v.steps++
	return v.buf.Len() <= 8<<20
}

func (r *Room) captureViews(engine *game.Engine, events []json.RawMessage, finish bool) []ViewReplay {
	var out []ViewReplay
	for i, v := range r.viewRecorders {
		if v == nil {
			continue
		}
		if !v.add(engine, events) {
			log.Printf("view recording unavailable match=%s seat=%d", r.matchID, i)
			r.viewRecorders[i] = nil
			continue
		}
		if finish {
			v.zip.Write([]byte("]}"))
			v.zip.Close()
			if v.buf.Len() <= 8<<20 {
				out = append(out, ViewReplay{Slot: i, Turns: v.turns, Steps: v.steps, Partial: v.partial, Gzip: v.buf.Bytes()})
			}
			r.viewRecorders[i] = nil
		}
	}
	return out
}

// Only synchronous public engine events from the current command are queued.
// Reconnects, private prompts, credentials and join frames are never recorded.
func (r *Room) queueViewEvent(ev game.GameEvent, target int) {
	if !r.collectViews || target != -1 || ev.Player != -1 || ev.Type == "room_update" || ev.Type == "game_setup" || ev.Type == "seat_presence" {
		return
	}
	if cue, ok := spectatorGameEvent(ev); ok {
		if raw, err := json.Marshal(cue); err == nil && r.cueBytes+len(raw) <= 1<<20 {
			r.cues = append(r.cues, raw)
			r.cueBytes += len(raw)
		}
	}
}
