package plugin

import (
	"context"
	"encoding/json"
	"eraofarcane/game"
	"errors"
)

// Session belongs to one scheduler and seat. Never send the account, room
// number, login token, journal or engine to a provider.
type Session struct {
	profile         Profile
	memory, pending json.RawMessage
	rejected        *game.ActionMessage
	failures        int
}

func (p Profile) Session() *Session { return &Session{profile: p} }
func (s *Session) Failed() bool     { s.failures++; return s.failures >= 5 }
func (s *Session) Feedback(action game.ActionMessage, accepted bool) {
	s.memory = s.pending
	if accepted {
		s.failures = 0
		s.rejected = nil
	} else {
		s.rejected = &action
	}
}
func redact(v any) {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "game_id")
		delete(x, "player_name")
		// Selection labels can embed nicknames. IDs, owners and positions
		// carry the same decision information without display text.
		if x["zone"] == "player" || x["zone"] == "area" {
			delete(x, "name")
		}
		for _, child := range x {
			redact(child)
		}
	case []any:
		for _, child := range x {
			redact(child)
		}
	}
}
func (s *Session) Decide(ctx context.Context, obs game.DecisionObservation) (game.ActionMessage, bool, error) {
	var state struct {
		Revision      uint64
		Phase         string
		Decision      int    `json:"decision_player"`
		Draw          int    `json:"draw_offer_by"`
		Mulligan      []bool `json:"mulligan_done"`
		CanAct        bool   `json:"can_act"`
		You, Opponent struct {
			ID       int `json:"player_id"`
			Defeated bool
		}
	}
	var zero game.ActionMessage
	if err := json.Unmarshal(obs.State, &state); err != nil {
		return zero, false, err
	}
	id := state.You.ID
	need := state.Decision == id || state.Phase == "main" && state.CanAct
	if state.Phase == "mulligan" {
		need = id >= 0 && id < len(state.Mulligan) && !state.Mulligan[id]
	}
	if state.Phase == "game_over" || state.You.Defeated || !need && state.Draw != state.Opponent.ID {
		return zero, false, nil
	}
	var view map[string]any
	if err := json.Unmarshal(obs.State, &view); err != nil {
		return zero, false, err
	}
	redact(view)
	obs.State, _ = json.Marshal(view)
	p := s.profile
	req := map[string]any{"profile": p.localID, "version": p.service.Version, "revision": state.Revision, "observation": obs, "memory": s.memory, "rejected": s.rejected}
	var out struct {
		Revision *uint64
		Version  string
		Action   *game.ActionMessage
		Memory   json.RawMessage
	}
	if err := p.service.call(ctx, "ai/decide", req, &out); err != nil {
		return zero, false, err
	}
	if out.Version != p.service.Version || out.Revision == nil || *out.Revision != state.Revision || len(out.Memory) > 65536 || out.Action == nil || out.Action.Action == "" {
		return zero, false, errors.New("invalid decision")
	}
	s.pending = out.Memory
	return game.ActionMessage{Action: out.Action.Action, Data: out.Action.Data, ExpectedRevision: &state.Revision}, true, nil
}
