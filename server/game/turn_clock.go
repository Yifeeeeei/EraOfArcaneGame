package game

import "time"

// ClockState is the public decision owner, read atomically without projecting
// a hand or exposing any private choice. A round contains two distinct turns.
type ClockState struct {
	Revision        uint64
	Round, Turn     int
	Kind            string
	DecisionID      uint64
	Seats           []int
	Live            [4]bool
	DefenseDuration time.Duration
}

func (e *Engine) ClockState() ClockState {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.State
	c := ClockState{Revision: e.revision, Round: s.TurnNumber, Turn: s.CurrentTurn}
	for i := range s.Players {
		c.Live[i] = e.liveSeat(i)
	}
	switch {
	case s.Phase == PhaseGameOver:
	case s.Phase == PhaseMulligan:
		c.Kind = "mulligan"
		for i, done := range s.MulliganDone {
			if !done && c.Live[i] {
				c.Seats = append(c.Seats, i)
			}
		}
	case s.PendingAction != nil:
		c.Kind = "choice"
		c.DecisionID = s.PendingAction.DecisionID
		c.Seats = []int{s.PendingAction.PlayerID}
	case s.Phase == PhaseDefenseWindow && s.PendingSpell != nil:
		c.Kind = "defense"
		if d := s.PendingSpell.defense; d != nil {
			c.DecisionID = d.id
		}
		c.Seats = []int{e.defenseSeat(s.PendingSpell)}
		c.DefenseDuration = defenseWindowSeconds * time.Second
	case s.Phase == PhaseMain:
		c.Kind = "turn"
		for i := range s.Players {
			if e.mayPlay(i) {
				c.Seats = append(c.Seats, i)
			}
		}
	}
	return c
}
