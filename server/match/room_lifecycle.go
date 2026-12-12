package match

import "time"

// Match the browser's saved-seat lifetime in web/js/match-sessions.js.
// This also covers never-joined rooms and paused solo/tutorial matches.
const roomIdleTimeout = 24 * time.Hour

// The socket writer is the sole receiver. A normal close is the zero value,
// while a takeover must explicitly stop the displaced client's retries.
type ConnectionEnd uint8

const (
	ConnectionClosed ConnectionEnd = iota
	ConnectionReplaced
)

func endConnection(done *chan ConnectionEnd) {
	if *done != nil {
		close(*done)
		*done = nil
	}
}

func replaceConnection(done *chan ConnectionEnd) {
	if *done != nil {
		// One buffered notification keeps network writes out of the room lock.
		*done <- ConnectionReplaced
		endConnection(done)
	}
}

// Call with r.mu held. Reconnecting invalidates even an already-firing timer.
func (r *Room) updateIdleTimerLocked() {
	idle := r.manager != nil && !r.closed && !r.isFinished && len(r.Spectators) == 0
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
		var timer *time.Timer
		timer = time.AfterFunc(roomIdleTimeout, func() {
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
