package match

import (
	"context"
	"time"
)

// Keep the HTTP listener available for reconnects while existing matches finish.
func (rm *RoomManager) Drain(ctx context.Context) {
	rm.draining.Store(true)
	timer := time.NewTicker(250 * time.Millisecond)
	defer timer.Stop()
	for {
		active := false
		for _, r := range rm.ListRooms() {
			r.mu.Lock()
			running := r.isStarting || (r.IsStarted && !r.isFinished)
			r.mu.Unlock()
			if running {
				active = true
				break
			}
		}
		if !active {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// Match the browser's saved-seat lifetime in web/js/match-sessions.js.
// This also covers never-joined rooms and paused solo/tutorial matches.
const roomIdleTimeout = 24 * time.Hour

// A host can reuse a chosen number shortly after everyone leaves the lobby.
// Keep a short grace period for navigation, refresh and seat changes.
const customLobbyIdleTimeout = 30 * time.Second

const (
	cloudLobbyTimeout  = 15 * time.Minute
	cloudMatchTimeout  = 30 * time.Minute
	cloudResultTimeout = 5 * time.Minute
)

// Cloud rooms expire by human activity. Connections, spectators, heartbeats
// and bot actions never extend a deadline. Called with r.mu held.
func (r *Room) refreshDeadlineLocked() {
	if r.journal == nil || r.closed {
		return
	}
	timeout := cloudLobbyTimeout
	if r.isFinished {
		timeout = cloudResultTimeout
	} else if r.IsStarted {
		timeout = cloudMatchTimeout
	}
	if r.idleTimer != nil {
		r.idleTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(timeout, func() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		r.mu.Lock()
		if r.closed || r.idleTimer != timer {
			r.mu.Unlock()
			return
		}
		r.closed = true
		r.mu.Unlock()
		r.manager.removeRoom(r)
	})
	r.idleTimer = timer
}

// The socket writer is the sole receiver. A normal close is the zero value,
// while a takeover must explicitly stop the displaced client's retries.
type ConnectionEnd uint8

const (
	ConnectionClosed ConnectionEnd = iota
	ConnectionReplaced
	ConnectionPluginUnavailable
)

func endConnection(done *chan ConnectionEnd) {
	if *done != nil {
		close(*done)
		*done = nil
	}
}

func replaceConnection(done *chan ConnectionEnd) { finishConnection(done, ConnectionReplaced) }
func finishConnection(done *chan ConnectionEnd, reason ConnectionEnd) {
	if *done != nil {
		// One buffered notification keeps network writes out of the room lock.
		if reason != ConnectionClosed {
			*done <- reason
		}
		endConnection(done)
	}
}

// Call with r.mu held. Reconnecting invalidates even an already-firing timer.
func (r *Room) updateIdleTimerLocked() {
	if r.journal != nil && !r.closed {
		if r.idleTimer == nil {
			r.refreshDeadlineLocked()
		}
		return
	}
	// Spectators do not reserve a chosen number after the last human leaves
	// before play. Neither initial navigation nor a live match uses this rule.
	abandonedLobby := r.customNumber && r.hadHuman && !r.IsStarted && !r.isStarting
	idle := r.manager != nil && !r.closed && !r.isFinished && (abandonedLobby || len(r.Spectators) == 0)
	for _, p := range r.Players {
		if p != nil && p.IsConnected && !p.IsBot {
			idle = false
		}
	}
	if !idle {
		if r.idleTimer != nil {
			r.idleTimer.Stop()
			r.idleTimer = nil
		}
		return
	}
	if r.idleTimer == nil {
		timeout := roomIdleTimeout
		if abandonedLobby {
			timeout = customLobbyIdleTimeout
		}
		var timer *time.Timer
		timer = time.AfterFunc(timeout, func() {
			r.mu.Lock()
			if r.idleTimer != timer {
				r.mu.Unlock()
				return
			}
			r.closed = true
			r.mu.Unlock()
			r.manager.removeRoom(r)
		})
		r.idleTimer = timer
	}
}
