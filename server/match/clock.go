package match

import (
	"eraofarcane/game"
	"fmt"
	"maps"
	"time"
)

// Protected by Room.mu. A timer belongs to a particular decision, not a
// socket, action revision, or state broadcast. The active team's time is
// banked while a defense or a separate card choice needs a response.
type matchClock struct {
	state    game.ClockState
	mainLeft time.Duration
	deadline time.Time // zero when there is no timed decision
	pausedAt time.Time
	timer    *time.Timer
}

func (c *matchClock) clearDecision() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.deadline = time.Time{}
	c.pausedAt = time.Time{}
}

func (r *Room) hasMatchClock() bool {
	// Untimed team matches still use their original 30s defense window.
	return r.Options.TurnSeconds > 0 || r.Mode == game.ModeTeams
}

// playSeatAction and the two expiry callbacks hold seatMu across the command.
// Engine callbacks can acquire Room.mu, so never enter the engine with it held.
func (r *Room) playSeatAction(engine *game.Engine, seat int, action game.ActionMessage) (uint64, bool, error) {
	if r.journal != nil {
		r.mu.Lock()
		closed := r.closed
		r.mu.Unlock()
		if closed {
			return 0, false, ErrSeatExpired
		}
	}
	if !r.hasMatchClock() {
		return r.playAndRefresh(engine, seat, action)
	}
	r.mu.Lock()
	clock := r.clock
	r.mu.Unlock()
	if clock.timer != nil && !time.Now().Before(clock.deadline) {
		return clock.state.Revision, false, fmt.Errorf("操作时间已到，请等待结算")
	}
	rev, executed, err := r.playAndRefresh(engine, seat, action)
	if executed {
		r.syncMatchClock(engine)
	}
	return rev, executed, err
}

func (r *Room) playAndRefresh(engine *game.Engine, seat int, action game.ActionMessage) (uint64, bool, error) {
	rev, executed, err := r.handleMatchAction(engine, seat, action)
	if r.journal != nil && executed && err == nil {
		r.mu.Lock()
		if !r.isFinished && !r.Players[seat].IsBot {
			r.refreshDeadlineLocked()
		}
		r.mu.Unlock()
	}
	return rev, executed, err
}

func (r *Room) syncMatchClock(engine *game.Engine) {
	if !r.hasMatchClock() {
		return
	}
	next := engine.ClockState()
	notifyPresence := false
	r.mu.Lock()
	defer func() {
		r.mu.Unlock()
		if notifyPresence {
			r.BroadcastLobby()
		}
	}()
	c := &r.clock
	if r.closed || r.isFinished || r.restoreWaiting || next.Revision < c.state.Revision {
		return
	}
	old := c.state
	c.state = next
	for i, timer := range r.reconnectTimers {
		if timer != nil && !next.Live[i] {
			r.cancelDisconnectLocked(i)
			notifyPresence = true
		}
	}
	sameTurn := old.Round == next.Round && old.Turn == next.Turn
	if sameTurn && !c.deadline.IsZero() && old.Kind == next.Kind && old.DecisionID == next.DecisionID {
		// E.g. one teammate has ended their phase or retracted that vote.
		r.updateDecisionTimerLocked()
		return
	}
	now := time.Now()
	limit := time.Duration(r.Options.TurnSeconds) * time.Second
	if !sameTurn || old.Kind == "" || old.Kind == "turn" && c.deadline.IsZero() {
		c.mainLeft = limit
	} else if old.Kind == "turn" {
		until := now
		if !c.pausedAt.IsZero() {
			until = c.pausedAt
		}
		c.mainLeft = max(0, c.deadline.Sub(until))
	}
	c.clearDecision()
	if len(next.Seats) == 0 || limit == 0 && next.Kind != "defense" {
		return
	}
	duration := limit
	switch next.Kind {
	case "turn":
		duration = c.mainLeft
	case "defense":
		duration = next.DefenseDuration
	}
	c.deadline = now.Add(duration)
	r.updateDecisionTimerLocked()
}

// Freeze the decision along with the bots unless a human also owes an
// action on this shared clock (mulligan or team turn).
func (r *Room) pauseBotDecisionLocked() bool {
	if r.hasHumanLocked() {
		return false
	}
	for _, seat := range r.clock.state.Seats {
		if p := r.Players[seat]; p == nil || !p.IsBot {
			return false
		}
	}
	return len(r.clock.state.Seats) != 0
}

// Called with mu held on decision and presence changes. A reconnect sends
// the new socket its clock immediately, without waiting for another action.
func (r *Room) updateDecisionTimerLocked() {
	c := &r.clock
	if r.closed || r.isFinished || c.deadline.IsZero() {
		return
	}
	if r.pauseBotDecisionLocked() {
		if c.pausedAt.IsZero() {
			c.pausedAt = time.Now()
			if c.timer != nil {
				c.timer.Stop()
				c.timer = nil
			}
		}
		return
	}
	if c.timer != nil {
		return
	}
	if !c.pausedAt.IsZero() {
		c.deadline = c.deadline.Add(time.Since(c.pausedAt))
		c.pausedAt = time.Time{}
	}
	engine := r.Engine
	var timer *time.Timer
	timer = time.AfterFunc(time.Until(c.deadline), func() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		// A test-room edit or a previous action can precede its broadcast.
		// Recheck the decision before committing a timeout on that board.
		r.syncMatchClock(engine)
		r.mu.Lock()
		if r.closed || r.isFinished || r.clock.timer != timer {
			r.mu.Unlock()
			return
		}
		state := r.clock.state
		// Consume the timer even if an engine action is rejected. The final
		// broadcast will arm the current decision again in that case.
		r.clock.clearDecision()
		r.mu.Unlock()
		r.expireDecision(engine, state)
	})
	c.timer = timer
}

func (r *Room) expireDecision(engine *game.Engine, state game.ClockState) {
	for i, seat := range state.Seats {
		revision := state.Revision + uint64(i)
		action := game.ActionMessage{ExpectedRevision: &revision}
		switch state.Kind {
		case "mulligan":
			action.Action = "mulligan"
			action.Data = map[string]any{"keep": true}
		case "turn":
			action.Action = "end_turn"
		case "defense":
			action.Action = "no_defend"
			if state.DecisionID > 0 {
				action.Data = map[string]any{"window_id": int(state.DecisionID)}
			}
		case "choice":
			// A choice can require arbitrary payments or non-empty targets.
			// Never fabricate a selection or bypass the engine's validation.
			action.Action = "surrender"
			action.AutomaticReason = "choice_timeout"
		default:
			return
		}
		r.announceTimeout(seat, state.Kind)
		if _, _, err := r.handleMatchAction(engine, seat, action); err != nil {
			r.LogActionError(seat, "", action, err)
			break
		}
	}
	r.BroadcastState()
}

func (r *Room) announceTimeout(seat int, kind string) {
	r.sendGameEvent(game.GameEvent{Type: "timeout", Player: -1, Data: map[string]any{
		"seat": seat, "kind": kind,
	}}, -1)
}

func (r *Room) withTurnClock(view map[string]any) map[string]any {
	if view == nil {
		return nil
	}
	r.mu.Lock()
	c, waiting := r.clock, r.restoreWaiting
	r.mu.Unlock()
	showClock := c.timer != nil && c.state.Revision == view["revision"]
	if !waiting && !showClock && view["game_id"] == r.ID {
		return view
	}
	// Several spectator connections can still be encoding the same public view.
	out := maps.Clone(view)
	out["game_id"] = r.ID
	if waiting {
		out["restore_waiting"] = true
	} else if showClock {
		out["turn_clock"] = map[string]any{
			"kind": c.state.Kind, "seats": c.state.Seats,
			"deadline_ms": c.deadline.UnixMilli(), "server_ms": time.Now().UnixMilli(),
		}
	}
	return out
}

func (r *Room) cancelDisconnectLocked(seat int) {
	if timer := r.reconnectTimers[seat]; timer != nil {
		timer.Stop()
		r.reconnectTimers[seat] = nil
		r.reconnectEnds[seat] = 0
	}
}

func (r *Room) scheduleDisconnectLocked(seat int, connection *RoomPlayer) {
	if r.restoreWaiting || r.Options.DisconnectSeconds == 0 || connection.IsBot ||
		r.Mode == game.ModeTeams && r.clock.state.Revision > 0 && !r.clock.state.Live[seat] {
		return
	}
	r.cancelDisconnectLocked(seat)
	grace := time.Duration(r.Options.DisconnectSeconds) * time.Second
	r.reconnectEnds[seat] = time.Now().Add(grace).UnixMilli()
	var timer *time.Timer
	timer = time.AfterFunc(grace, func() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		r.mu.Lock()
		if r.reconnectTimers[seat] != timer || r.Players[seat] != connection || connection.IsConnected || r.isFinished || r.closed {
			r.mu.Unlock()
			return
		}
		r.cancelDisconnectLocked(seat)
		engine := r.Engine
		r.mu.Unlock()
		if engine != nil && engine.ClockState().Live[seat] {
			r.announceTimeout(seat, "disconnect")
			_, _, _ = r.handleMatchAction(engine, seat, game.ActionMessage{Action: "surrender", AutomaticReason: "disconnect"})
			r.BroadcastState()
		}
		r.BroadcastLobby()
	})
	r.reconnectTimers[seat] = timer
}

func (r *Room) stopMatchTimers() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clock.clearDecision()
	for seat := range r.reconnectTimers {
		r.cancelDisconnectLocked(seat)
	}
}
