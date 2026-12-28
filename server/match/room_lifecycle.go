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

const (
	// Leave time to refresh a lobby. Once playing, allow more than the
	// longest disconnect grace period (5 minutes) before interrupting it.
	emptyLobbyTimeout = 30 * time.Second
	emptyMatchTimeout = 10 * time.Minute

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
	r.resetExpiryLocked(&r.activityTimer, timeout)
}

// Either clock can retire a room. Serialize expiry with joins and journal
// writes, and ignore any callback invalidated while waiting for the locks.
func (r *Room) resetExpiryLocked(clock **time.Timer, timeout time.Duration) {
	if *clock != nil {
		(*clock).Stop()
		*clock = nil
	}
	if timeout == 0 {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(timeout, func() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		r.mu.Lock()
		if r.closed || *clock != timer {
			r.mu.Unlock()
			return
		}
		r.closed = true
		r.mu.Unlock()
		r.manager.removeRoom(r)
	})
	*clock = timer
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
	if r.closed || r.manager == nil {
		r.resetExpiryLocked(&r.activityTimer, 0)
		r.resetExpiryLocked(&r.idleTimer, 0)
		return
	}
	if r.journal != nil && r.activityTimer == nil {
		r.refreshDeadlineLocked()
	}
	if r.isFinished || r.hasHumanLocked() {
		r.resetExpiryLocked(&r.idleTimer, 0)
		return
	}
	if r.idleTimer != nil {
		return // Spectator activity must not restart the timer.
	}
	if r.hadHuman && r.requiresReadyLocked() && !r.TestMode {
		timeout := emptyLobbyTimeout
		if r.IsStarted || r.isStarting {
			timeout = emptyMatchTimeout
		}
		r.resetExpiryLocked(&r.idleTimer, timeout)
	} else if r.journal == nil {
		// Keep the local resume window for practice, campaigns, lessons
		// and the initial navigation from room creation to the first join.
		r.resetExpiryLocked(&r.idleTimer, roomIdleTimeout)
	}
}
